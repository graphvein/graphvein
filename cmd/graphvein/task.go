package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/pages"
	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/storeloc"
)

const taskUsage = `usage: graphvein task show overview [path]
       graphvein task submit overview [path] --file FILE|- [--agent NAME] [--model NAME] [--check]
       graphvein task submit overview [path] --remove
       graphvein task list [path] [--json]
A member of a project: --project DIR --repository NAME instead of the path.`

// taskOverview is the one task there is.
const taskOverview = "overview"

// taskCommand is graphvein task show|submit|list (ADR 0133): the user's own
// agent reads what Graphvein found, writes the overview page and hands it in.
// Graphvein calls no model and opens no connection.
func taskCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, taskUsage)
		return 2
	}
	command := args[0]
	flags := flag.NewFlagSet("task "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, taskUsage) }
	repository := flags.String("repository", "", "logical repository ID (defaults to directory name)")
	projectArg := flags.String("project", "", "project manifest or its directory; name the member with --repository")
	var file, agent, model string
	var check, remove, jsonOutput bool
	switch command {
	case "show":
	case "submit":
		flags.StringVar(&file, "file", "", "the answer; - reads standard input")
		flags.StringVar(&agent, "agent", "", "name of the agent that wrote the answer")
		flags.StringVar(&model, "model", "", "the model, as the agent names it")
		flags.BoolVar(&check, "check", false, "check the answer and store nothing")
		flags.BoolVar(&remove, "remove", false, "remove the stored page")
	case "list":
		flags.BoolVar(&jsonOutput, "json", false, "emit stable JSON")
	default:
		fmt.Fprintln(stderr, taskUsage)
		return 2
	}
	var positional []string
	for rest := args[1:]; len(rest) > 0; {
		if err := flags.Parse(rest); err != nil {
			return 2
		}
		if rest = flags.Args(); len(rest) > 0 {
			positional, rest = append(positional, rest[0]), rest[1:]
		}
	}
	usage := func(message string) int {
		if message != "" {
			fmt.Fprintln(stderr, message)
		}
		fmt.Fprintln(stderr, taskUsage)
		return 2
	}
	if command != "list" {
		if len(positional) == 0 {
			return usage("")
		}
		if positional[0] != taskOverview {
			return usage(fmt.Sprintf("there is no task %q; the only task is %s", positional[0], taskOverview))
		}
		positional = positional[1:]
	}
	if len(positional) > 1 || *projectArg != "" && (len(positional) > 0 || *repository == "") {
		return usage("")
	}
	if command == "submit" && (file == "") != remove || remove && check {
		return usage("")
	}
	for _, n := range []struct {
		flag  string
		value *string
	}{{"--agent", &agent}, {"--model", &model}} {
		name, ok := pages.ReportedName(*n.value)
		if !ok {
			return usage(n.flag + " takes a short name: at most 60 letters, digits, spaces and . _ - : / @ + ( ) [ ]")
		}
		*n.value = name
	}
	root := "."
	if len(positional) == 1 {
		root = positional[0]
	}
	var override *string
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "repository" {
			override = repository
		}
	})
	t, code, err := openTask(root, override, *projectArg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return code
	}
	ctx := context.Background()
	switch command {
	case "show":
		return t.show(ctx, stdout, stderr)
	case "list":
		return t.list(ctx, jsonOutput, stdout, stderr)
	}
	if remove {
		return t.remove(stdout, stderr)
	}
	return t.submit(file, agent, model, check, stdin, stdout, stderr)
}

// task is one repository the commands work on.
type task struct {
	root, repository string
	project          *config.Project
	config           config.Config
	storeRoot        string
	indexed          bool // a local store file exists, or team mode
	file             pages.File
	leftAside        string // a sentence, or ""
}

// openTask finds the repository, its settings and its page file, and the exit
// code of a failure.
func openTask(root string, override *string, projectArg string) (*task, int, error) {
	t := &task{}
	member := ""
	if projectArg != "" {
		dir, err := projectDir(projectArg)
		if err != nil {
			return nil, 2, err
		}
		project, err := config.LoadProject(dir)
		if err != nil {
			return nil, 2, err
		}
		t.project, t.storeRoot, t.repository, member = &project, project.Dir, *override, *override
		found := false
		for _, m := range project.Members {
			if m.Repository == member {
				found = true
				if m.Checkout {
					t.root = m.Path
				}
			}
		}
		if !found {
			return nil, 2, fmt.Errorf("%s is not a member of project %s", member, project.Name)
		}
	} else {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, 1, err
		}
		if t.repository, err = config.ResolveRepository(abs, override); err != nil {
			return nil, 2, err
		}
		t.root, t.storeRoot = abs, abs
	}
	t.config = config.Defaults()
	if t.root != "" {
		var err error
		if t.config, err = config.Load(t.root); err != nil {
			return nil, 2, err
		}
	}
	r, err := storeResolver()
	if err != nil {
		return nil, 1, err
	}
	loc, err := r.Resolve(t.storeRoot, storeloc.Scope{CommandLine: true})
	if err != nil {
		return nil, 1, err
	}
	t.indexed = loc.Exists || loc.Origin == storeloc.OriginPostgres
	path, err := r.PagePath(loc, member)
	if err != nil {
		return nil, 1, err
	}
	t.file = pages.File{Path: path, Repository: t.repository, Prepare: func() error { return r.PreparePage(loc) }}
	if aside := loc.PageLeftAside(); aside != "" {
		t.leftAside = pages.LeftAside(loc.Folder, aside)
	}
	return t, 0, nil
}

// source opens the store and returns what the package is made from; ok is
// false when the repository has no finished index run.
func (t *task) source(ctx context.Context) (src pages.Source, s store.Store, ok bool, err error) {
	if !t.indexed {
		return src, nil, false, nil
	}
	if s, err = openReadStore(ctx, t.storeRoot); err != nil {
		return src, nil, false, err
	}
	runs, err := s.Runs(ctx, t.repository)
	if err != nil || store.LatestRun(runs) == nil {
		s.Close()
		return src, nil, false, err
	}
	opt := server.Options{Root: t.root, Repository: t.repository, Version: version, Store: s, Logger: slog.New(slog.DiscardHandler)}
	if t.project != nil {
		opt.Project = &server.ProjectOptions{Project: *t.project}
	}
	if src, err = server.PageSource(opt, t.repository); err != nil {
		s.Close()
		return src, nil, false, err
	}
	return src, s, true, nil
}

func (t *task) notIndexed() string {
	if t.project != nil {
		return fmt.Sprintf("%s is not indexed yet. Run: graphvein index --project %s", t.repository, pages.Folder(t.project.Dir))
	}
	return fmt.Sprintf("%s is not indexed yet. Run: graphvein index %s", t.repository, pages.Folder(t.root))
}

func (t *task) show(ctx context.Context, stdout, stderr io.Writer) int {
	if !t.config.Understanding.Overview() {
		fmt.Fprintln(stderr, t.config.Understanding.Refusal())
		return 1
	}
	src, s, ok, err := t.source(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !ok {
		fmt.Fprintln(stderr, t.notIndexed())
		return 1
	}
	defer s.Close()
	if t.root != "" {
		changed, err := index.Freshness(ctx, t.root, t.repository, s)
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "Graphvein could not check whether the index is current: %v\n", err)
		case len(changed) == 1:
			fmt.Fprintln(stderr, "The index is older than 1 changed file. Run graphvein index first for a page about the current code.")
		case len(changed) > 1:
			fmt.Fprintf(stderr, "The index is older than %d changed files. Run graphvein index first for a page about the current code.\n", len(changed))
		}
	}
	p, err := pages.Build(ctx, src)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	// Written before it is printed: an agent that may not write here learns
	// it before it wrote the page.
	if err := t.file.HandOut(p); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := io.WriteString(stdout, p.Text); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func (t *task) submit(file, agent, model string, check bool, stdin io.Reader, stdout, stderr io.Writer) int {
	if !t.config.Understanding.Overview() {
		fmt.Fprintln(stderr, t.config.Understanding.Refusal())
		return 1
	}
	in := stdin
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, pages.MaxAnswer+1))
	if err != nil {
		fmt.Fprintf(stderr, "reading the answer: %v\n", err)
		return 1
	}
	var page *pages.Page
	if check {
		var a *pages.Answer
		if a, err = t.file.Review(data); err == nil {
			page = &pages.Page{Sections: a.Sections}
		}
	} else {
		page, err = t.file.Submit(data, agent, model)
	}
	var refused *pages.Refused
	switch {
	case errors.As(err, &refused):
		fmt.Fprintf(stdout, "%s, nothing was stored:\n", refused.Error())
		for _, p := range refused.Listed() {
			fmt.Fprintln(stdout, "- "+p)
		}
		fmt.Fprintln(stdout, "Correct them and send the whole answer again.")
		return 1
	case err != nil:
		fmt.Fprintln(stderr, err)
		return 1
	case check:
		fmt.Fprintf(stdout, "The answer has no problems: %s, %s. Nothing was stored (--check).\n", pages.Count(page.Statements(), "statement"), pages.Count(page.References(), "reference"))
		return 0
	}
	fmt.Fprintf(stdout, "Stored the overview page of %s: %s, %s. Open Overview in graphvein serve to read it.\n", t.repository, pages.Count(page.Statements(), "statement"), pages.Count(page.References(), "reference"))
	return 0
}

func (t *task) remove(stdout, stderr io.Writer) int {
	had, err := t.file.Remove()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if had {
		fmt.Fprintf(stdout, "Removed the overview page of %s.\n", t.repository)
	} else {
		fmt.Fprintf(stdout, "%s has no overview page.\n", t.repository)
	}
	return 0
}

// taskState is one line of task list.
type taskState struct {
	Task string `json:"task"`
	// State is none, written, unreadable or not_allowed.
	State  string  `json:"state"`
	At     *string `json:"at"`
	Agent  *string `json:"agent"`
	Model  *string `json:"model"`
	Reason *string `json:"reason"`
	// Changed of Total statements refer to code that changed since; Changed
	// is null when there is no index to compare with.
	Changed *int `json:"changed"`
	Total   *int `json:"total"`
	// LeftAside says that a page file inside the repository was not read.
	LeftAside *string `json:"left_aside"`
}

func (t *task) list(ctx context.Context, jsonOutput bool, stdout, stderr io.Writer) int {
	out := taskState{Task: taskOverview, State: "none"}
	text := "not written yet"
	content, err := t.file.Read()
	var unreadable *pages.UnreadableError
	switch {
	case !t.config.Understanding.Overview():
		text = t.config.Understanding.Refusal()
		out.State, out.Reason = "not_allowed", &text
	case errors.As(err, &unreadable):
		text = unreadable.Error()
		out.State, out.Reason = "unreadable", &text
	case err != nil:
		fmt.Fprintln(stderr, err)
		return 1
	case content.Page != nil:
		p := content.Page
		at, total := p.At.Format(time.RFC3339), p.Statements()
		out.State, out.At, out.Total = "written", &at, &total
		by := "your agent"
		if p.Agent != "" {
			by, out.Agent = p.Agent, &p.Agent
		}
		if p.Model != "" {
			out.Model = &p.Model
		}
		text = fmt.Sprintf("written by %s on %s", by, p.At.Local().Format("2 Jan 2006"))
		if p.Model != "" {
			text += fmt.Sprintf("; model, as %s named it: %s", by, p.Model)
		}
		src, s, ok, err := t.source(ctx)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if ok {
			defer s.Close()
			changed, err := changedStatements(ctx, src, p)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			out.Changed = &changed
			if changed > 0 {
				text += fmt.Sprintf("; %d of %d statements refer to changed code", changed, total)
			}
		}
	}
	if t.leftAside != "" {
		out.LeftAside = &t.leftAside
	}
	if jsonOutput {
		e := json.NewEncoder(stdout)
		e.SetIndent("", "  ")
		if err := e.Encode(map[string]any{"repository": t.repository, "tasks": []taskState{out}}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "%s: %s\n", taskOverview, strings.TrimSpace(text))
	if t.leftAside != "" {
		fmt.Fprintln(stdout, t.leftAside)
	}
	return 0
}

func changedStatements(ctx context.Context, src pages.Source, p *pages.Page) (int, error) {
	x, err := pages.ReadIndex(ctx, src)
	if err != nil {
		return 0, err
	}
	r, err := x.Compare(ctx, p)
	return r.Changed, err
}
