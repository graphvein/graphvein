package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/storeloc"
)

const accessUsage = "usage: graphvein access [path] [--format csv|json] [--state seen|declared|none-seen|not-known]... [--without-open] [--only-behind-checks] [--project DIR --repository MEMBER] [--out file] [--repository ID]"

// accessCommand writes the login check of every stored route (ADR 0131). It
// reads the store and graphvein.yaml (access), and the file of a function marked
// as a login check to compare it: no index run, no network.
func accessCommand(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("access", flag.ContinueOnError)
	f.SetOutput(stderr)
	repo := f.String("repository", "", "logical repository ID (defaults to graphvein.yaml, then the directory name)")
	format := f.String("format", "csv", "csv or json")
	out := f.String("out", "", "write to this file instead of standard output")
	noOpen := f.Bool("without-open", false, "leave out the routes opened on purpose")
	behind := f.Bool("only-behind-checks", false, "only routes without a login check that nothing but routes with one were found to call")
	project := f.String("project", "", "the folder of a graphvein-project.yaml: follow login checks and callers to the project's other members; needs --repository")
	var states []logincheck.State
	f.Func("state", "only routes of this state: seen, declared, none-seen or not-known; may be repeated", func(v string) error {
		for _, s := range strings.Split(v, ",") {
			st, ok := access.ParseState(s)
			if !ok {
				return fmt.Errorf("%q is not seen, declared, none-seen or not-known", s)
			}
			states = append(states, st)
		}
		return nil
	})
	var positional []string
	rest := args
	for len(rest) > 0 {
		if err := f.Parse(rest); err != nil {
			return 2
		}
		if f.NArg() == 0 {
			break
		}
		positional = append(positional, f.Arg(0))
		rest = f.Args()[1:]
	}
	if len(positional) > 1 || *format != "csv" && *format != "json" {
		fmt.Fprintln(stderr, accessUsage)
		return 2
	}
	var override *string
	f.Visit(func(fl *flag.Flag) {
		if fl.Name == "repository" {
			override = repo
		}
	})
	ctx := context.Background()
	opt := access.Options{Tables: true, Front: true}
	var (
		s          store.Store
		repository string
		checkout   string
	)
	if *project != "" {
		if len(positional) > 0 {
			fmt.Fprintln(stderr, accessUsage)
			return 2
		}
		var err error
		if s, repository, checkout, opt, err = projectAccess(ctx, *project, *repo, override != nil, opt); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	} else {
		root := "."
		if len(positional) == 1 {
			root = positional[0]
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		checkout = abs
		if repository, err = config.ResolveRepository(abs, override); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		cfg, err := config.Load(abs)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		opt.Access = cfg.Access
		loc, err := locate(abs)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if loc.Origin != storeloc.OriginPostgres && !loc.Exists {
			fmt.Fprintf(stderr, "repository %s is not indexed (no store at %s); run graphvein index first\n", repository, loc.Path)
			return 1
		}
		if s, err = openReadStore(ctx, abs); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	defer s.Close()
	if len(opt.Access.Checks) > 0 {
		marks, err := server.NewTextMarks(ctx, s, repository, checkout)
		if err == nil {
			opt.Access, err = marks.Access(opt.Access)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	rep, err := access.Read(ctx, s, repository, opt)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if rep.Run == "" {
		fmt.Fprintf(stderr, "repository %s is not indexed; run graphvein index first\n", repository)
		return 1
	}
	for _, u := range rep.Unused {
		fmt.Fprintf(stderr, "%s:%d: not used: %s\n", config.File, u.Line, u.Text)
	}
	rep.Filter(states, !*noOpen, *behind)
	var buf bytes.Buffer
	if *format == "json" {
		err = rep.WriteJSON(&buf)
	} else {
		err = rep.WriteCSV(&buf)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *out != "" {
		data := buf.Bytes()
		if *format == "csv" {
			data = append([]byte(export.BOM), data...)
		}
		if err := os.WriteFile(*out, data, 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if _, err := stdout.Write(buf.Bytes()); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// projectAccess opens the store of a project and the options with which one
// of its members is read: its own marks and the links to the other members.
func projectAccess(ctx context.Context, manifest, repository string, given bool, opt access.Options) (store.Store, string, string, access.Options, error) {
	s, member, checkout, cfg, _, err := openProjectMember(ctx, manifest, repository, given)
	if err != nil {
		return nil, "", "", opt, err
	}
	opt.Access = cfg.Access
	dir, err := projectDir(manifest)
	if err != nil {
		s.Close()
		return nil, "", "", opt, err
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		s.Close()
		return nil, "", "", opt, err
	}
	v, err := projectlink.ReadView(ctx, s, p)
	if err != nil {
		s.Close()
		return nil, "", "", opt, err
	}
	opt.Across = access.AcrossOf(p.Name, v)
	return s, member, checkout, opt, nil
}
