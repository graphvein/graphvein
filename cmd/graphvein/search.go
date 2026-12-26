package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/server"
)

// searchFlags are the flags of graphvein search that take no value.
var searchFlags = map[string]bool{"regexp": true, "case-sensitive": true, "json": true, "h": true, "help": true}

// searchGroup is one group of matches as --json writes it.
type searchGroup struct {
	server.TextGroup
	Category  string  `json:"category"`
	Node      *string `json:"node"`
	FileState string  `json:"file_state"`
}

// searchOutput is graphvein search --json.
type searchOutput struct {
	Text          string                      `json:"text"`
	Scope         string                      `json:"scope"`
	MatchingLines int                         `json:"matching_lines"`
	Files         int                         `json:"files"`
	ByCategory    map[string]server.TextCount `json:"by_category"`
	FilesSearched int                         `json:"files_searched"`
	NotReached    int                         `json:"files_not_reached"`
	Unreadable    []string                    `json:"files_not_read"`
	LongLines     int                         `json:"long_lines"`
	Results       []searchGroup               `json:"results"`
}

// searchCommand is graphvein search (ADR 0127): the text search of the MCP
// server's search_text tool, for one repository in the terminal.
func searchCommand(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("search", flag.ContinueOnError)
	f.SetOutput(stderr)
	q := server.TextQuery{}
	repo := f.String("repository", "", "logical repository ID (defaults to directory name)")
	jsonOutput := f.Bool("json", false, "emit stable JSON")
	f.BoolVar(&q.Regexp, "regexp", false, "read the text as a regular expression")
	f.BoolVar(&q.CaseSensitive, "case-sensitive", false, "tell upper and lower case apart")
	f.StringVar(&q.Path, "in", "", "search only this file or folder, or the files a pattern matches (web/**/*.ts)")
	f.StringVar(&q.Scope, "scope", server.TextProduction, "production, test, documentation, generated or all")
	f.IntVar(&q.Context, "context", 0, "lines shown before and after each match")
	f.IntVar(&q.Limit, "limit", 50, "maximum matching lines")
	var positional, options []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			positional = append(positional, a)
			continue
		}
		options = append(options, a)
		if name := strings.TrimLeft(a, "-"); !strings.Contains(a, "=") && !searchFlags[name] && i+1 < len(args) {
			i++
			options = append(options, args[i])
		}
	}
	if err := f.Parse(options); err != nil {
		return 2
	}
	scopes := append(append([]string{}, server.TextCategories...), server.TextAll)
	known := false
	for _, s := range scopes {
		known = known || s == q.Scope
	}
	if len(positional) < 1 || len(positional) > 2 || q.Limit <= 0 || q.Context < 0 || q.Context > server.MaxTextContext || !known {
		fmt.Fprintf(stderr, "usage: graphvein search <text> [path] [flags]; limit must be positive, context 0 to %d, scope one of %s\n", server.MaxTextContext, strings.Join(scopes, ", "))
		return 2
	}
	q.Pattern = positional[0]
	root := "."
	if len(positional) == 2 {
		root = positional[1]
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var override *string
	f.Visit(func(fl *flag.Flag) {
		if fl.Name == "repository" {
			override = repo
		}
	})
	if *repo, err = config.ResolveRepository(abs, override); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	ctx := context.Background()
	s, err := openReadStore(ctx, abs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer s.Close()
	runs, err := s.Runs(ctx, *repo)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(runs) == 0 {
		fmt.Fprintln(stderr, "Not indexed: run graphvein index first")
		return 1
	}
	out, err := server.SearchText(ctx, abs, *repo, s, q)
	if err != nil {
		fmt.Fprintln(stderr, err)
		var pe *server.TextPatternError
		if errors.As(err, &pe) {
			return 2
		}
		return 1
	}
	if *jsonOutput {
		doc := searchOutput{Text: q.Pattern, Scope: q.Scope, MatchingLines: out.Total.Lines, Files: out.Total.Files, ByCategory: out.ByCategory,
			FilesSearched: out.Searched, NotReached: out.NotReached, Unreadable: append([]string{}, out.Unreadable...), LongLines: out.LongLines, Results: []searchGroup{}}
		for _, g := range out.Groups {
			row := searchGroup{TextGroup: g, Category: g.Category, FileState: g.FileState}
			if g.Node != nil {
				row.Node = &g.Node.Identity
			}
			doc.Results = append(doc.Results, row)
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(doc); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	printSearch(stdout, q, out)
	return 0
}

// printSearch prints the matches as file:line: text below the node around
// them, then what was not shown and not searched.
func printSearch(w io.Writer, q server.TextQuery, out server.TextAnswer) {
	shown := 0
	for _, g := range out.Groups {
		if g.Node != nil {
			fmt.Fprintln(w, g.Node.Identity)
		} else {
			fmt.Fprintln(w, g.File)
		}
		for _, m := range g.Matches {
			shown++
			for i, l := range m.Before {
				fmt.Fprintf(w, "  %s-%d- %s\n", g.File, m.Line-len(m.Before)+i, l)
			}
			fmt.Fprintf(w, "  %s:%d: %s\n", g.File, m.Line, m.Text)
			for i, l := range m.After {
				fmt.Fprintf(w, "  %s-%d- %s\n", g.File, m.Line+1+i, l)
			}
		}
	}
	fmt.Fprintf(w, "%s in %s (scope %s); %s searched\n", counted(out.Total.Lines, "matching line"), counted(out.Total.Files, "file"), q.Scope, counted(out.Searched, "indexed file"))
	if more := out.Total.Lines - shown; more > 0 {
		fmt.Fprintf(w, "%d more not shown; raise --limit\n", more)
	}
	for _, c := range server.TextCategories {
		if n := out.ByCategory[c]; q.Scope != server.TextAll && q.Scope != c && n.Lines > 0 {
			fmt.Fprintf(w, "%s in %s; use --scope %s\n", counted(n.Lines, "more line"), counted(n.Files, c+" file"), c)
		}
	}
	if out.NotReached > 0 {
		fmt.Fprintf(w, "The search stopped after %d seconds: %s not searched\n", int(server.TextSearchBudget.Seconds()), counted(out.NotReached, "file"))
	}
	if n := len(out.Unreadable); n > 0 {
		fmt.Fprintf(w, "%s could not be read now\n", counted(n, "indexed file"))
	}
	if out.LongLines > 0 {
		fmt.Fprintf(w, "%s longer than %d bytes: only the start was searched\n", counted(out.LongLines, "line"), server.MaxTextLine)
	}
}

// counted is "1 file" or "3 files".
func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
