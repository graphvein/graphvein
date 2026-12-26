package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/server"
)

// This file holds the search_text tool (row MC-53, ADR 0127) and the text
// matches the other tools add to an answer without a match (row MC-54).

// textArgs are the search_text tool's arguments.
type textArgs struct {
	Text          string `json:"text" jsonschema:"the text to find on one line, for example a setting, a topic, an error message or a piece of SQL; an expression with regexp"`
	Regexp        bool   `json:"regexp,omitempty" jsonschema:"read text as a regular expression (Go syntax, one line at a time; no look-around)"`
	CaseSensitive bool   `json:"case_sensitive,omitempty" jsonschema:"tell upper and lower case apart (default: no)"`
	Path          string `json:"path,omitempty" jsonschema:"search only this file or folder, or the files a pattern matches: *.sql, web/**/*.ts"`
	Scope         string `json:"scope,omitempty" jsonschema:"production (default), test, documentation, generated (lock files, minified and generated code) or all; what a scope leaves out is counted"`
	Context       int    `json:"context,omitempty" jsonschema:"lines shown before and after each match (default 0, at most 5)"`
	Repository    string `json:"repository,omitempty" jsonschema:"project mode: search only this member (default: every member)"`
	Limit         int    `json:"limit,omitempty" jsonschema:"matching lines per page (default 30, at most 500)"`
	Cursor        string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous page"`
}

// defaultTextLimit is search_text's default page, in matching lines.
const defaultTextLimit = 30

// textLabel is on every list of text matches.
const textLabel = "text match, not a fact"

// textRoot is one repository to search. A project member without a
// checkout has no root.
type textRoot struct{ repository, root string }

// textRoots are the repositories a search reads: the one named, else every
// member of the project.
func (s *Server) textRoots(repository string) ([]textRoot, error) {
	if s.opt.Project == nil || repository != "" {
		root, repo, err := s.member(repository, true)
		if err != nil {
			return nil, err
		}
		return []textRoot{{repo, root}}, nil
	}
	var out []textRoot
	for _, m := range s.opt.Project.Members {
		r := textRoot{repository: m.Repository}
		if m.Checkout {
			r.root = m.Path
		}
		out = append(out, r)
	}
	return out, nil
}

// textFound is the answer of one search over all its repositories.
type textFound struct {
	total                     server.TextCount
	byCategory                map[string]server.TextCount
	searched, notReached      int
	longLines, pathFiles      int
	groups, unreadable        []any
	changed, noCheckout, none []string
}

// searchTexts runs q over roots, one after the other, with q's page counted
// across them.
func (s *Server) searchTexts(ctx context.Context, e *Envelope, roots []textRoot, q server.TextQuery) (textFound, error) {
	out := textFound{byCategory: map[string]server.TextCount{}, groups: []any{}}
	budget := q.Budget
	if budget <= 0 {
		budget = server.TextSearchBudget
	}
	deadline := time.Now().Add(budget)
	for _, r := range roots {
		if r.root == "" {
			out.noCheckout = append(out.noCheckout, r.repository)
			continue
		}
		q.Budget = max(time.Millisecond, time.Until(deadline))
		a, err := server.SearchText(ctx, r.root, r.repository, s.opt.Store, q)
		if err != nil {
			var pe *server.TextPatternError
			switch {
			case errors.As(err, &pe):
				return out, badRequest("%s", pe.Message)
			case errors.Is(err, server.ErrTextChanged):
				return out, &toolError{code: "index_changed", message: err.Error()}
			}
			return out, err
		}
		if a.PathFiles == 0 {
			out.none = append(out.none, r.repository)
		}
		out.total.Lines, out.total.Files = out.total.Lines+a.Total.Lines, out.total.Files+a.Total.Files
		for c, n := range a.ByCategory {
			t := out.byCategory[c]
			out.byCategory[c] = server.TextCount{Lines: t.Lines + n.Lines, Files: t.Files + n.Files}
		}
		out.searched, out.notReached, out.longLines, out.pathFiles = out.searched+a.Searched, out.notReached+a.NotReached, out.longLines+a.LongLines, out.pathFiles+a.PathFiles
		for _, f := range a.Unreadable {
			if s.opt.Project != nil {
				f = r.repository + " " + f
			}
			out.unreadable = append(out.unreadable, f)
		}
		shown := 0
		for _, g := range a.Groups {
			shown += len(g.Matches)
			m := map[string]any{"file": g.File, "matches": g.Matches}
			if g.Node != nil {
				in := map[string]any{"id": g.Node.Identity}
				if g.Node.Kind != "file" && g.Node.Span != nil {
					in["lines"] = fmt.Sprintf("%d-%d", g.Node.Span.StartLine, g.Node.Span.EndLine)
				}
				m["in"] = in
			}
			if s.opt.Project != nil {
				m["repository"] = r.repository
			}
			if q.Scope == server.TextAll {
				m["category"] = g.Category
			}
			if g.TestCode {
				m["test_code"] = true
				e.label("test_scope", "test_code")
			}
			if g.FileState != "unchanged" {
				m["file_state"] = g.FileState
				if len(out.changed) == 0 || out.changed[len(out.changed)-1] != g.File {
					out.changed = append(out.changed, g.File)
				}
				e.fileState(g.File, g.FileState)
			}
			out.groups = append(out.groups, m)
		}
		q.Offset, q.Limit = max(0, q.Offset-a.Total.Lines), q.Limit-shown
	}
	return out, nil
}

// filesText is "1 file" or "12 files".
func filesText(n int) string { return countPhrase(n, "file", "files") }

func searchTextTool(ctx context.Context, s *Server, in textArgs, e *Envelope) error {
	tagRow("MC-53")
	if err := requireIndexed(s, e); err != nil {
		return err
	}
	if in.Limit == 0 {
		in.Limit = defaultTextLimit
	}
	offset, n, err := pageParams(in.Limit, in.Cursor)
	if err != nil {
		return err
	}
	scope := orDefault(in.Scope, server.TextProduction)
	if scope != server.TextAll && !contains(server.TextCategories, scope) {
		return badRequest("scope must be %s or all, not %q", strings.Join(server.TextCategories, ", "), scope)
	}
	if in.Context < 0 || in.Context > server.MaxTextContext {
		return badRequest("context must be 0 to %d, not %d", server.MaxTextContext, in.Context)
	}
	roots, err := s.textRoots(in.Repository)
	if err != nil {
		return err
	}
	tagRow("MC-2")
	e.Request["text"], e.Request["regexp"], e.Request["case_sensitive"], e.Request["path"], e.Request["scope"] = in.Text, in.Regexp, in.CaseSensitive, in.Path, scope
	e.Request["context"], e.Request["limit"], e.Request["cursor"] = in.Context, n, in.Cursor
	if in.Repository != "" {
		e.Request["repository"] = in.Repository
	}
	found, err := s.searchTexts(ctx, e, roots, server.TextQuery{Pattern: in.Text, Regexp: in.Regexp, CaseSensitive: in.CaseSensitive, Path: in.Path, Scope: scope, Context: in.Context, Offset: offset, Limit: n})
	if err != nil {
		return err
	}
	e.Results = found.groups
	shown := 0
	for _, g := range found.groups {
		shown += len(g.(map[string]any)["matches"].([]server.TextMatch))
	}
	// The page counts matching lines, not the groups that hold them.
	page(e, make([]struct{}, found.total.Lines), offset, n)
	e.Page.List, e.Page.Returned = "results[].matches", shown
	e.Summary = map[string]any{"label": textLabel, "matching_lines": found.total.Lines, "files": found.total.Files, "files_searched": found.searched,
		"not_searched": "files the index leaves out: ignored files, folders such as node_modules, binary files, and files added since the last index. Credentials in the code are shown as * and are never found."}
	for _, c := range server.TextCategories {
		if t := found.byCategory[c]; scope != server.TextAll && c != scope && t.Lines > 0 {
			e.omitHow("matches in "+c+" files", fmt.Sprintf("%s in %s: call search_text with scope %s", countPhrase(t.Lines, "line", "lines"), filesText(t.Files), c))
		}
	}
	textLimits(e, found, in.Path)
	if found.total.Lines == 0 && (in.Path == "" || found.pathFiles > 0) {
		e.unknown("MC-53", "no_text_match", noTextMatch(in, scope, found), nil)
	}
	return nil
}

// noTextMatch says what a search without a match read.
func noTextMatch(in textArgs, scope string, found textFound) string {
	files := "indexed " + map[bool]string{true: "file", false: "files"}[found.searched == 1]
	where := fmt.Sprintf("the %d %s searched", found.searched, files)
	if in.Path != "" {
		where += " (path " + in.Path + ")"
	}
	elsewhere := 0
	for _, c := range server.TextCategories {
		if c != scope {
			elsewhere += found.byCategory[c].Lines
		}
	}
	if scope != server.TextAll && elsewhere > 0 {
		return fmt.Sprintf("%q is on no line of a %s file; omitted counts the other files that hold it", in.Text, scope)
	}
	if in.Regexp {
		return fmt.Sprintf("no line of %s matches %q", where, in.Text)
	}
	return fmt.Sprintf("%q is not in %s", in.Text, where)
}

// textLimits states what a search could not read: the time limit, files
// that are gone, long lines, changed files and members without a checkout.
func textLimits(e *Envelope, found textFound, path string) {
	if found.notReached > 0 {
		tagRow("MC-3")
		e.label("bound", "search_time")
		seconds := int(server.TextSearchBudget / time.Second)
		e.Bounds = append(e.Bounds, Bound{Cap: "search_time", Limit: seconds, Beyond: intp(found.notReached), Row: "MC-3",
			Text: fmt.Sprintf("the search stopped after %d seconds: %s not searched. Give a path or a longer text", seconds, filesText(found.notReached))})
	}
	if path != "" && found.pathFiles == 0 {
		e.unknown("MC-53", "no_file_at_path", fmt.Sprintf("no indexed file is at or below %q, so nothing was searched", path), nil)
	}
	if len(found.unreadable) > 0 {
		e.unknown("MC-53", "files_not_read", fmt.Sprintf("%s in the index could not be read now (deleted, too large or no longer text)", filesText(len(found.unreadable))), e.listPage(found.unreadable[:min(len(found.unreadable), DefaultUnknownsLimit)]))
	}
	if found.longLines > 0 {
		e.unknown("MC-53", "long_lines", fmt.Sprintf("%s longer than %d bytes: only the start was searched", countPhrase(found.longLines, "line is", "lines are"), server.MaxTextLine), nil)
	}
	if len(found.changed) > 0 {
		e.unknown("MC-53", "changed_files", "these files changed since the index: the lines shown are the current ones, and a function is named only where its own code did not change", found.changed)
	}
	if len(found.noCheckout) > 0 {
		e.unknown("MC-53", "members_not_searched", "these project members have no checkout here, so their files were not searched: "+strings.Join(found.noCheckout, ", "), nil)
	}
}
