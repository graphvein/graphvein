package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/storeloc"
)

const exportUsage = "usage: graphvein export <security|routes|tables|decisions|links> [path] [--format xlsx|csv|json] [--sheet KEY] [--tests] [--docs] [--out file|-] [--repository ID] | graphvein export <workbook> --project DIR --repository MEMBER [the same flags]"

// exportCommand saves the file that the Export button of the web UI saves
// (ADR 0143, docs/cli/export.md). It reads the store and graphvein.yaml only: no
// index run, no source file, no network.
func exportCommand(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("export", flag.ContinueOnError)
	f.SetOutput(stderr)
	repo := f.String("repository", "", "logical repository ID (defaults to graphvein.yaml, then the directory name); with --project, the member")
	format := f.String("format", "xlsx", "xlsx, csv (a zip with one CSV file per sheet) or json")
	sheet := f.String("sheet", "", "write this sheet alone as one CSV file, for example passwords; needs --format csv")
	tests := f.Bool("tests", false, "add what stands in tests")
	docs := f.Bool("docs", false, "add the calls in documentation examples")
	out := f.String("out", "", "write to this file, or to standard output with - (default: a file named after the project, in the current folder)")
	project := f.String("project", "", "the folder of a graphvein-project.yaml: export one member with its links to the others; needs --repository")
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
	if len(positional) == 0 || len(positional) > 2 || !slices.Contains(server.ExportWorkbooks, positional[0]) || *project != "" && len(positional) > 1 {
		fmt.Fprintln(stderr, exportUsage)
		return 2
	}
	var override *string
	f.Visit(func(fl *flag.Flag) {
		if fl.Name == "repository" {
			override = repo
		}
	})
	ctx := context.Background()
	opt := server.Options{Version: version, Logger: slog.New(slog.DiscardHandler)}
	var s store.Store
	if *project != "" {
		var err error
		if s, opt.Repository, _, _, _, err = openProjectMember(ctx, *project, *repo, override != nil); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		defer s.Close()
		dir, err := projectDir(*project)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		p, err := config.LoadProject(dir)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		opt.Project = &server.ProjectOptions{Project: p}
	} else {
		root := "."
		if len(positional) == 2 {
			root = positional[1]
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		opt.Root = abs
		if opt.Repository, err = config.ResolveRepository(abs, override); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		loc, err := locate(abs)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if loc.Origin != storeloc.OriginPostgres && !loc.Exists {
			fmt.Fprintf(stderr, "repository %s is not indexed (no store at %s); run graphvein index first\n", opt.Repository, loc.Path)
			return 1
		}
		if s, err = openReadStore(ctx, abs); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer s.Close()
	}
	opt.Store = s
	file, err := server.Export(ctx, opt, opt.Repository, server.ExportRequest{Workbook: positional[0], Format: *format, Sheet: *sheet, Tests: *tests, Docs: *docs})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if file.Note != "" {
		fmt.Fprintln(stderr, file.Note)
	}
	if *out == "-" {
		// Another program reads this: no byte order mark in front.
		if _, err := stdout.Write(bytes.TrimPrefix(file.Data, []byte(export.BOM))); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	name, zipped := *out, filepath.Ext(file.Name) == ".zip"
	if ext := filepath.Ext(name); zipped && name != "" && !strings.EqualFold(ext, ".zip") {
		// The name is not a zip's, but there is one CSV file for each sheet: the
		// zip gets the name of a zip, and replaces nothing under it.
		if strings.EqualFold(ext, ".csv") {
			name = strings.TrimSuffix(name, ext)
		}
		file.Name, name = name+".zip", ""
	}
	if err := saveExport(name, file); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch {
	case zipped:
		if name == "" {
			name = file.Name
		}
		fmt.Fprintf(stdout, "Saved %s (one CSV file per sheet; --sheet KEY writes a single CSV file)\n", name)
	case *out == "":
		fmt.Fprintln(stdout, "Saved "+file.Name)
	}
	return 0
}

// saveExport writes the file under the name the user gave, or under its own
// name, which never replaces a file that is there.
func saveExport(out string, file server.ExportFile) error {
	if out != "" {
		if err := os.WriteFile(out, file.Data, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", out, err)
		}
		return nil
	}
	w, err := os.OpenFile(file.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s is there already; name another file with --out, or the same one to replace it", file.Name)
	}
	if err != nil {
		return fmt.Errorf("creating %s: %w", file.Name, err)
	}
	_, err = w.Write(file.Data)
	if err := errors.Join(err, w.Close()); err != nil {
		return fmt.Errorf("writing %s: %w", file.Name, err)
	}
	return nil
}
