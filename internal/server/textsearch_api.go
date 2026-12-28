package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
)

// This file serves GET /api/v0/search/text, the text search of the jump-to
// palette (ADR 0127) under the claim contract
// docs/contract/claims/text-search.md (rows TX-1..TX-17 and D). The search is
// SearchText, the one graphvein search and the MCP server run.

// searchTextPath is the text search endpoint.
const searchTextPath = "/api/v0/search/text"

// Bounds of a page, in matching lines (row TX-6).
const (
	textDefaultLimit = 100
	textMaxLimit     = 500
)

// searchTextRows is the claim contract in table order;
// TestSearchTextContractTable keeps it 1:1 with the document.
var searchTextRows = []searchRow{
	{"TX-1", "query", "TestSearchTextParameters"},
	{"TX-2", "expression", "TestSearchTextParameters"},
	{"TX-3", "case", "TestSearchTextFixture"},
	{"TX-4", "path", "TestSearchTextFixture"},
	{"TX-5", "scope", "TestSearchTextFixture"},
	{"TX-6", "page", "TestSearchTextPages"},
	{"TX-7", "order", "TestSearchTextPages"},
	{"TX-8", "matched parts", "TestSearchTextParts"},
	{"TX-9", "place", "TestSearchTextFixture"},
	{"TX-10", "credentials", "TestSearchTextMasked"},
	{"TX-11", "time limit", "TestSearchTextLimits"},
	{"TX-12", "not read", "TestSearchTextLimits"},
	{"TX-13", "changed files", "TestSearchTextChanged"},
	{"TX-14", "cancellation", "TestSearchTextCancelled"},
	{"TX-15", "project", "TestSearchTextProject"},
	{"TX-16", "links", "TestSearchTextFixture"},
	{"TX-17", "in-process reader", "TestSearchTextReader"},
	{"D", "default", "TestSearchTextFixture"},
}

// textRequest is a parsed text search request.
type textRequest struct {
	query  TextQuery
	editor *editorChoice
}

// flagParam reads a parameter that is 1 or 0; absent is 0.
func flagParam(q url.Values, name string) (bool, error) {
	v, present, err := param(q, name)
	if err != nil || !present {
		return false, err
	}
	if v != "0" && v != "1" {
		return false, badRequest("%s must be 1 or 0, not %q", name, v)
	}
	return v == "1", nil
}

// numberParam reads an integer from least to most.
func numberParam(q url.Values, name string, byDefault, least, most int) (int, error) {
	v, present, err := param(q, name)
	if err != nil || !present {
		return byDefault, err
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < least || n > most {
		return 0, badRequest("%s must be an integer from %d to %d, not %q", name, least, most, v)
	}
	return n, nil
}

// parseTextSearch reads the parameters (rows TX-1 to TX-6, TX-16). The text
// itself is checked by compileText, whose message is the answer's.
func parseTextSearch(q url.Values) (textRequest, error) {
	out := textRequest{query: TextQuery{DotFoldersLast: true}}
	text, present, err := param(q, "q")
	if err != nil {
		return out, err
	}
	if !present {
		return out, badRequest("parameter q is required")
	}
	out.query.Pattern = text
	if out.query.Regexp, err = flagParam(q, "regexp"); err != nil {
		return out, err
	}
	if out.query.CaseSensitive, err = flagParam(q, "case"); err != nil {
		return out, err
	}
	if out.query.Path, _, err = param(q, "path"); err != nil {
		return out, err
	}
	scope, present, err := param(q, "scope")
	if err != nil {
		return out, err
	}
	out.query.Scope = TextProduction
	if present {
		known := scope == TextAll
		for _, c := range TextCategories {
			known = known || scope == c
		}
		if !known {
			return out, badRequest("scope must be production, test, documentation, generated or all, not %q", scope)
		}
		out.query.Scope = scope
	}
	if out.query.Limit, err = numberParam(q, "limit", textDefaultLimit, 1, textMaxLimit); err != nil {
		return out, err
	}
	if out.query.Offset, err = numberParam(q, "offset", 0, 0, 1<<31-1); err != nil {
		return out, err
	}
	out.editor, err = editorParam(q)
	return out, err
}

// Response bodies. A repository and a project answer the same shape.

type searchTextResponse struct {
	APIVersion int `json:"api_version"`
	// Project is the project's name when every member was searched.
	Project *string `json:"project"`
	Query   string  `json:"query"`
	Scope   string  `json:"scope"`
	// Total counts the matching lines of the scope, ByScope those of every
	// scope; both are exact for the files searched.
	Total   TextCount            `json:"total"`
	ByScope map[string]TextCount `json:"by_scope"`
	textReach
	TimeLimitSeconds int              `json:"time_limit_seconds"`
	Offset           int              `json:"offset"`
	Limit            int              `json:"limit"`
	Members          []textMemberDoc  `json:"members"`
	Files            []textFileResult `json:"files"`
}

// textReach says what a search read (rows TX-4, TX-11, TX-12).
type textReach struct {
	Searched   int `json:"searched"`
	NotReached int `json:"not_reached"`
	NotRead    int `json:"not_read"`
	LongLines  int `json:"long_lines"`
	PathFiles  int `json:"path_files"`
}

func (r *textReach) add(o textReach) {
	r.Searched += o.Searched
	r.NotReached += o.NotReached
	r.NotRead += o.NotRead
	r.LongLines += o.LongLines
	r.PathFiles += o.PathFiles
}

// textMemberDoc is one repository's part of a search.
type textMemberDoc struct {
	Repository string `json:"repository"`
	Indexed    bool   `json:"indexed"`
	// Checkout is false for a project member whose files are not here: it is
	// not searched.
	Checkout bool      `json:"checkout"`
	IDE      ideStatus `json:"ide"`
	Total    TextCount `json:"total"`
	textReach
}

type textFileResult struct {
	Repository string `json:"repository"`
	File       string `json:"file"`
	// ID is the file's stored node, which GET /api/v0/source reads the file
	// by; null without one.
	ID    *string `json:"id"`
	Scope string  `json:"scope"`
	// Changed: the file is not the indexed one any more.
	Changed bool `json:"changed"`
	// Lines counts the matching lines of the whole file.
	Lines   int               `json:"lines"`
	Matches []textMatchResult `json:"matches"`
}

type textMatchResult struct {
	Line   int            `json:"line"`
	Text   string         `json:"text"`
	Ranges [][2]int       `json:"ranges"`
	In     *textPlaceDoc  `json:"in"`
	IDE    *query.IDELink `json:"ide"`
}

// textPlaceDoc is the stored function, route or declaration around a match
// (row TX-9).
type textPlaceDoc struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	Name   string  `json:"name"`
	Method *string `json:"method"`
	Path   *string `json:"path"`
	Test   bool    `json:"test"`
}

// textPlace names the node around a match as the names search does; nil for
// the file itself.
func textPlace(g TextGroup, withheld map[routepaths.RouteSite]bool) *textPlaceDoc {
	n := g.Node
	if n == nil || n.Kind == "file" {
		return nil
	}
	name := n.QualifiedName
	if name == "" {
		name = n.Name
	}
	out := &textPlaceDoc{ID: n.Identity, Kind: n.Kind, Name: name, Method: stringAttr(*n, "method"), Test: g.TestCode || n.Attributes["scope"] == scopeTest}
	switch n.Kind {
	case "cli_command":
		// As the user types it, never the node's internal name.
		words := []string{}
		if program := stringAttr(*n, "program"); program != nil && *program != "" {
			words = append(words, *program)
		}
		list, _ := n.Attributes["path"].([]any)
		for _, w := range list {
			if s, ok := w.(string); ok && s != "" {
				words = append(words, s)
			}
		}
		if len(words) > 0 {
			out.Name = strings.Join(words, " ")
		}
	case "mcp_tool":
		if tool := stringAttr(*n, "name"); tool != nil && *tool != "" {
			out.Name = *tool
		}
	case "route":
		label := routeLabel(*n, withheld)
		out.Path = &label
	case "api_operation":
		out.Path = stringAttr(*n, "path")
	}
	return out
}

// searchTextMember runs one repository's search with q's page and budget.
func searchTextMember(ctx context.Context, opt Options, pattern textPattern, q TextQuery, editor *editorChoice) (textMemberDoc, map[string]TextCount, []textFileResult, error) {
	doc := textMemberDoc{Repository: opt.Repository, Checkout: !opt.noCheckout}
	if opt.noCheckout {
		doc.IDE, _ = resolveIDE(opt, editor)
		runs, err := (&reader{ctx: ctx, s: opt.Store, repo: opt.Repository}).runs()
		doc.Indexed = indexOf(runs) != nil
		return doc, nil, nil, err
	}
	h := &apiHandler{opt: opt}
	files := []textFileResult{}
	out, err := searchText(ctx, h, pattern, q, time.Now(), func(rd *reader, runs []store.Run, hashes map[string]string, a TextAnswer) error {
		files = []textFileResult{}
		doc.Indexed = indexOf(runs) != nil
		confined := &confinedReader{root: opt.Root, hashes: hashes, reads: map[string]fileRead{}}
		p := h.newPresenterReading(hashes, editor, confined.bytes)
		doc.IDE = p.ide
		var withheld map[routepaths.RouteSite]bool
		for _, g := range a.Groups {
			if withheld == nil && g.Node != nil && g.Node.Kind == "route" {
				var err error
				if withheld, err = rd.withheldSites(); err != nil {
					return err
				}
			}
			if k := len(files) - 1; k < 0 || files[k].File != g.File {
				f := textFileResult{Repository: opt.Repository, File: g.File, Scope: g.Category, Changed: g.FileState != "unchanged", Lines: g.FileLines}
				if g.FileID != "" {
					f.ID = &g.FileID
				}
				files = append(files, f)
			}
			f := &files[len(files)-1]
			place := textPlace(g, withheld)
			for _, m := range g.Matches {
				at := contract.Span{StartLine: m.Line, StartColumn: m.Column, EndLine: m.Line, EndColumn: m.Column}
				f.Matches = append(f.Matches, textMatchResult{Line: m.Line, Text: m.Text, Ranges: m.Ranges, In: place, IDE: p.link(g.File, at)})
			}
		}
		return nil
	})
	if err != nil {
		return doc, nil, nil, err
	}
	doc.Total = out.Total
	doc.textReach = textReach{Searched: out.Searched, NotReached: out.NotReached, NotRead: len(out.Unreadable), LongLines: out.LongLines, PathFiles: out.PathFiles}
	return doc, out.ByCategory, files, nil
}

// searchTexts searches members one after the other with one budget and one
// page for all of them (rows TX-6, TX-11, TX-15).
func searchTexts(ctx context.Context, members []Options, req textRequest) (searchTextResponse, error) {
	q := req.query
	out := searchTextResponse{Query: q.Pattern, Scope: q.Scope, ByScope: map[string]TextCount{}, Offset: q.Offset, Limit: q.Limit, Members: []textMemberDoc{}, Files: []textFileResult{}}
	for _, c := range TextCategories {
		out.ByScope[c] = TextCount{}
	}
	pattern, err := compileText(q)
	if err != nil {
		return out, err
	}
	budget := TextSearchBudget
	for _, m := range members {
		if m.textBudget != 0 {
			budget = m.textBudget
		}
	}
	out.TimeLimitSeconds = int(TextSearchBudget / time.Second)
	deadline := time.Now().Add(budget)
	for _, m := range members {
		if q.Budget = time.Until(deadline); q.Budget == 0 {
			q.Budget = -1
		}
		doc, byScope, files, err := searchTextMember(ctx, m, pattern, q, req.editor)
		if err != nil {
			return out, err
		}
		out.Members = append(out.Members, doc)
		out.Files = append(out.Files, files...)
		out.Total.Lines, out.Total.Files = out.Total.Lines+doc.Total.Lines, out.Total.Files+doc.Total.Files
		out.textReach.add(doc.textReach)
		for c, n := range byScope {
			t := out.ByScope[c]
			out.ByScope[c] = TextCount{Lines: t.Lines + n.Lines, Files: t.Files + n.Files}
		}
		shown := 0
		for _, f := range files {
			shown += len(f.Matches)
		}
		q.Offset, q.Limit = max(0, q.Offset-doc.Total.Lines), q.Limit-shown
	}
	return out, nil
}

// answerText writes a text search's answer. A text that cannot be searched
// is 400 with the search's own message; a file saved while it was searched
// is the 503 of an index that changed, which a client asks once more.
func answerText(w http.ResponseWriter, r *http.Request, opt Options, body any, err error) {
	var pe *TextPatternError
	switch {
	case errors.As(err, &pe):
		err = badRequest("%s", pe.Message)
	case errors.Is(err, ErrTextChanged):
		err = &apiError{http.StatusServiceUnavailable, "index_changed", err.Error()}
	}
	answer(w, r, opt, body, err)
}

// searchTextHandler answers GET /api/v0/search/text for one repository or
// one project member.
type searchTextHandler struct{ opt Options }

func (h searchTextHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req, err := parseTextSearch(q)
	if _, present := q["first"]; err == nil && present {
		err = badRequest("first is for graphvein serve --project without repository")
	}
	var body any
	if err == nil {
		body, err = searchTexts(r.Context(), []Options{h.opt}, req)
	}
	answerText(w, r, h.opt, body, err)
}

// searchTextProjectHandler answers GET /api/v0/search/text on a project
// server: with repository= the member's search, else every member's.
type searchTextProjectHandler struct {
	ps       *projectState
	dispatch http.Handler
}

func (h searchTextProjectHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if _, present := q["repository"]; present {
		h.dispatch.ServeHTTP(w, r)
		return
	}
	req, err := parseTextSearch(q)
	var order []string
	if err == nil {
		order, err = h.ps.memberOrder(q)
	}
	var body any
	if err == nil {
		var members []Options
		for _, name := range order {
			members = append(members, h.ps.members[name])
		}
		var out searchTextResponse
		if out, err = searchTexts(r.Context(), members, req); err == nil {
			out.Project = &h.ps.project.Name
			body = out
		}
	}
	answerText(w, r, h.ps.opt, body, err)
}
