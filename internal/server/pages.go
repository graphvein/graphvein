package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/testcode"
	"github.com/graphvein/graphvein/internal/pages"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
)

// This file serves the overview page the user's own agent wrote (ADR 0132, ADR
// 0133): GET /api/v0/pages/overview. It only reads. The page comes from the
// file beside the index, and every place it names is compared with the current
// index on each request.

const overviewPagePath = "/api/v0/pages/overview"

// The states of the page.
const (
	pageNone       = "none"
	pageWritten    = "written"
	pageUnreadable = "unreadable"
)

// The one value of the parameters version and only.
const (
	pageVersionPrevious = "previous"
	pageOnlyState       = "state"
)

// overviewPageResponse answers GET /api/v0/pages/overview.
type overviewPageResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	// IDE says which editor the links of the references open.
	IDE   ideStatus `json:"ide"`
	State string    `json:"state"`
	// Allowed is false when graphvein.yaml rules such text out; Reason then
	// says where. For an unreadable file Reason says why.
	Allowed bool        `json:"allowed"`
	Reason  *string     `json:"reason"`
	Written *pageSource `json:"written"`
	// LeftAside says that a page file inside the repository was not read.
	LeftAside *string `json:"left_aside"`
	// Instruction is what the user copies into their agent; null when there
	// is no checkout or no index the agent could use.
	Instruction *string `json:"instruction"`
	// NoInstruction says why there is none, null when there is one.
	NoInstruction *string `json:"no_instruction"`
	// Characters is the length of the package the agent would get now.
	Characters *int `json:"characters"`
	// Package is that text, only with package=true.
	Package  *string       `json:"package,omitempty"`
	Sections []pageSection `json:"sections"`
	// Documents are the lines of documents the page refers to, each run once.
	Documents []pageDocument `json:"documents"`
	// Changed of Total statements refer to code that changed since.
	Changed int `json:"changed"`
	Total   int `json:"total"`
	// NewSince are parts, tables and outside systems the index did not have
	// when the page was written.
	NewSince []string `json:"new_since"`
	// Reasons are the distinct reasons of changed statements with the number
	// of statements each explains, the most first: a view states each once.
	Reasons     []pageReason `json:"reasons"`
	HasPrevious bool         `json:"has_previous"`
}

type pageReason struct {
	Text       string `json:"text"`
	Statements int    `json:"statements"`
}

type pageSource struct {
	At    string  `json:"at"`
	Agent *string `json:"agent"`
	Model *string `json:"model"`
}

type pageSection struct {
	ID         string          `json:"id"`
	Heading    string          `json:"heading"`
	Statements []pageStatement `json:"statements"`
}

type pageStatement struct {
	Text   string    `json:"text"`
	State  string    `json:"state"`
	Reason *string   `json:"reason"`
	Refs   []pageRef `json:"refs"`
}

// pageDocument is a run of lines of a document that a stored page refers to.
// Only the page chooses them: no request names a document.
type pageDocument struct {
	File      string   `json:"file"`
	FirstLine int      `json:"first_line"`
	Lines     []string `json:"lines"`
}

// pageRef is one place a statement rests on.
type pageRef struct {
	Kind string `json:"kind"`
	// Word says what kind of code it is ("function"), where it is one.
	Word string `json:"word,omitempty"`
	Name string `json:"name"`
	// Node is the identity the source view and the call chain take; null for
	// a document, a link and a line about what is not read.
	Node *string `json:"node"`
	File *string `json:"file"`
	Line *int    `json:"line"`
	// Facts are what the agent would be given about the place now, "reads item"
	// for a route; empty for a document and a place that is gone.
	Facts []string       `json:"facts"`
	IDE   *query.IDELink `json:"ide"`
	// Document is the position of the lines in the answer's documents, null
	// for anything but a document and for one whose lines are not shown.
	Document *int    `json:"document"`
	State    string  `json:"state"`
	Reason   *string `json:"reason"`
}

// overviewPages keeps the places of the latest run: making them reads several
// views, and the page is asked for again with every status poll.
type overviewPages struct {
	opt   Options
	mu    sync.Mutex
	run   string
	index *pages.Index
}

func newOverviewPageHandler(opt Options) http.Handler {
	o := &overviewPages{opt: opt}
	return &apiHandler{opt: opt, compute: o.compute}
}

func (o *overviewPages) compute(h *apiHandler, q url.Values) (readFunc, error) {
	version, present, err := param(q, "version")
	if err != nil {
		return nil, err
	}
	if present && version != pageVersionPrevious {
		return nil, badRequest("version must be %s, not %q", pageVersionPrevious, version)
	}
	with, present, err := param(q, "package")
	if err != nil {
		return nil, err
	}
	if present && with != "true" {
		return nil, badRequest("package must be true, not %q", with)
	}
	only, present, err := param(q, "only")
	if err != nil {
		return nil, err
	}
	if present && only != pageOnlyState {
		return nil, badRequest("only must be %s, not %q", pageOnlyState, only)
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	ask := pageRequest{previous: version == pageVersionPrevious, withPackage: with == "true", onlyState: only == pageOnlyState, editor: editor}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		return o.read(ctx, h, rd, runs, ask)
	}, nil
}

// pageRequest is what a request asks for.
type pageRequest struct {
	previous, withPackage bool
	// onlyState leaves out everything that needs the package, so that a page
	// that only draws the tab does not make it.
	onlyState bool
	editor    *editorChoice
}

func (o *overviewPages) read(ctx context.Context, h *apiHandler, rd *reader, runs []store.Run, ask pageRequest) (any, error) {
	out := overviewPageResponse{Repository: o.opt.Repository, Index: indexOf(runs), State: pageNone, Allowed: true, Sections: []pageSection{}, Documents: []pageDocument{}, NewSince: []string{}, Reasons: []pageReason{}}
	out.IDE, _ = resolveIDE(o.opt, ask.editor)
	cfg, err := o.opt.loadConfig()
	if err != nil {
		return nil, badRequest("reading graphvein.yaml: %v", err)
	}
	if !cfg.Understanding.Overview() {
		out.Allowed, out.Reason = false, newPtr(cfg.Understanding.Refusal())
		return out, nil
	}
	if o.opt.PageLeftAside != nil && !o.opt.noCheckout {
		if path := o.opt.PageLeftAside(); path != "" {
			root := o.opt.Root
			if o.opt.project != nil {
				root = o.opt.project.project.Dir
			}
			out.LeftAside = newPtr(pages.LeftAside(root, path))
		}
	}
	latest := latestStoreRun(runs)
	var page *pages.Page
	var unreadable *pages.UnreadableError
	file, err := o.opt.pageFile()
	if err != nil {
		return nil, err
	}
	if file != nil {
		content, err := file.Read()
		switch {
		case errors.As(err, &unreadable):
			out.State, out.Reason = pageUnreadable, newPtr(unreadable.Error())
		case err != nil:
			return nil, err
		default:
			out.HasPrevious = content.Previous != nil
			page = content.Page
			if ask.previous {
				page = content.Previous
			}
		}
	}
	if page != nil {
		// Also without an index: that a page exists is known then too.
		out.State = pageWritten
		out.Written = &pageSource{At: page.At.Format("2006-01-02T15:04:05Z07:00"), Agent: orNil(page.Agent), Model: orNil(page.Model)}
	}
	out.NoInstruction = o.opt.noInstruction(file, latest, unreadable)
	if latest == nil || ask.onlyState {
		// Without an index there is nothing to hand out and nothing to
		// compare a page with.
		return out, nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if key := latest.ID + "\x00" + latest.FinishedAt; o.index == nil || o.run != key {
		if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
			return nil, err
		}
		index, err := pages.ReadIndex(ctx, pageSourceOf(o.opt, cfg))
		if err != nil {
			return nil, err
		}
		o.index, o.run = index, key
	}
	o.index.Refresh()
	out.Characters = newPtr(utf8.RuneCountInString(o.index.Package.Text))
	if ask.withPackage {
		out.Package = newPtr(o.index.Package.Text)
	}
	if out.NoInstruction == nil {
		out.Instruction = newPtr(pages.Instruction(o.opt.program(), o.opt.pageTarget()))
	}
	if page == nil {
		return out, nil
	}
	review, err := o.index.Compare(ctx, page)
	if err != nil {
		return nil, err
	}
	hashes, err := rd.fileHashes()
	if err != nil {
		return nil, err
	}
	links := h.newPresenter(hashes, ask.editor)
	documents := map[string]*int{}
	documentOf := func(id string) *int {
		p := review.Places[id]
		if at, ok := documents[id]; ok || p.Lines == nil {
			return at
		}
		documents[id] = newPtr(len(out.Documents))
		out.Documents = append(out.Documents, pageDocument{File: p.Now.File, FirstLine: p.Now.Line, Lines: p.Lines})
		return documents[id]
	}
	out.Changed, out.Total = review.Changed, review.Total
	if review.NewSince != nil && !ask.previous {
		out.NewSince = review.NewSince
	}
	for _, s := range page.Sections {
		section := pageSection{ID: s.ID, Statements: []pageStatement{}}
		if i := slices.IndexFunc(pages.Sections, func(x pages.Section) bool { return x.ID == s.ID }); i >= 0 {
			section.Heading = pages.Sections[i].Heading
		}
		for _, st := range s.Statements {
			state, reason := review.Statement(st)
			if reason != "" {
				if i := slices.IndexFunc(out.Reasons, func(r pageReason) bool { return r.Text == reason }); i >= 0 {
					out.Reasons[i].Statements++
				} else {
					out.Reasons = append(out.Reasons, pageReason{reason, 1})
				}
			}
			statement := pageStatement{Text: st.Text, State: state, Reason: orNil(reason), Refs: []pageRef{}}
			for _, id := range st.Refs {
				ref := refOfPlace(review.Places[id], links)
				ref.Document = documentOf(id)
				statement.Refs = append(statement.Refs, ref)
			}
			section.Statements = append(section.Statements, statement)
		}
		out.Sections = append(out.Sections, section)
	}
	slices.SortStableFunc(out.Reasons, func(a, b pageReason) int { return b.Statements - a.Statements })
	return out, nil
}

func refOfPlace(p pages.PlaceState, links *presenter) pageRef {
	out := pageRef{Kind: p.Now.Kind, Word: p.Now.Word, Name: p.Now.Name, File: orNil(p.Now.File), State: p.State, Reason: orNil(p.Reason), Facts: []string{}}
	if p.Now.Line > 0 {
		out.Line = newPtr(p.Now.Line)
	}
	if p.State == pages.Gone {
		return out
	}
	out.Facts = append(out.Facts, p.Now.Facts...)
	if len(p.Now.Anchors) > 0 {
		out.Node = newPtr(p.Now.Anchors[0].Identity)
	}
	if p.Now.File != "" && !links.noCheckout {
		line := max(p.Now.Line, 1)
		out.IDE = links.node(contract.Node{File: p.Now.File, Span: &contract.Span{StartLine: line, EndLine: line}}).IDE
	}
	return out
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// pageFile is the file of the page of this repository, nil without one.
func (o Options) pageFile() (*pages.File, error) {
	if o.PageFile == nil {
		return nil, nil
	}
	member := ""
	if o.project != nil {
		member = o.Repository
	}
	path, err := o.PageFile(member)
	if err != nil {
		return nil, err
	}
	return &pages.File{Path: path, Repository: o.Repository, Now: o.Now}, nil
}

// noInstruction says why the user's agent cannot write a page here, nil when
// it can.
func (o Options) noInstruction(file *pages.File, latest *store.Run, unreadable *pages.UnreadableError) *string {
	switch {
	case o.noCheckout:
		return newPtr("The files of " + o.Repository + " are not on this computer. Your agent needs them to write a page.")
	case file == nil:
		return newPtr("This server has no place to keep an overview page.")
	case unreadable != nil && !unreadable.Broken:
		return newPtr("Your agent can write a new page once " + file.Path + " is moved away.")
	case latest == nil:
		return newPtr("Your agent can write a page once " + o.Repository + " is indexed.")
	}
	return nil
}

func (o Options) program() string {
	return pages.Program(o.Program)
}

// pageTarget names the repository on the command line: its folder, or the
// project and the member.
func (o Options) pageTarget() string {
	if o.project != nil {
		return "--project " + pages.Folder(o.project.project.Dir) + " --repository " + pages.Name(o.Repository)
	}
	return pages.Folder(o.Root)
}

// PageSource is what the package of the overview page of repository is made
// from: the views this server answers, in process. opt names one repository,
// or a project and repository one of its members.
func PageSource(opt Options, repository string) (pages.Source, error) {
	opt.Locker, opt.OpenWriter = nil, nil
	if opt.Project != nil {
		member, err := newProjectState(opt).member(url.Values{"repository": {repository}})
		if err != nil {
			return pages.Source{}, err
		}
		opt = newProjectState(opt).members[member.Repository]
	}
	cfg, err := opt.loadConfig()
	if err != nil {
		return pages.Source{}, err
	}
	if cfg.Tests, err = testcode.WithStored(context.Background(), opt.Store, opt.Repository, cfg.Tests); err != nil {
		return pages.Source{}, err
	}
	return pageSourceOf(opt, cfg), nil
}

func pageSourceOf(opt Options, cfg config.Config) pages.Source {
	return pages.Source{View: pageView{opt}, Store: opt.Store, Repository: opt.Repository, Root: opt.Root, Tests: cfg.Tests}
}

// pageView answers the views the package is made from.
type pageView struct{ opt Options }

func (v pageView) Read(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	var h http.Handler
	switch path {
	case "/api/v0/architecture":
		h = &apiHandler{opt: v.opt, compute: computeArchitecture}
	case "/api/v0/api/endpoints":
		h = &apiHandler{opt: v.opt, compute: computeEndpoints}
	case "/api/v0/schema/sets":
		h = &apiHandler{opt: v.opt, compute: computeSchemaSets}
	case "/api/v0/schema/summary":
		h = &apiHandler{opt: v.opt, compute: computeSchemaSummary}
	case unreadPath:
		h = unreadHandler{opt: v.opt}
	default:
		return nil, &ReadError{Status: http.StatusNotFound, Code: "not_found", Message: "no readable view at " + strings.ToValidUTF8(path, "")}
	}
	return readHandler(ctx, h, path, q)
}
