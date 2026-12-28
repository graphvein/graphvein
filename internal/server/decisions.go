package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
)

// This file serves the decision records of a repository (ADR 0138) as the
// index run stored them: GET /api/v0/decisions lists them and GET
// /api/v0/decision answers one with everything it names. Rows DL-1..DL-11 of
// docs/contract/claims/decision-records.md.

const (
	decisionsPath = "/api/v0/decisions"
	decisionPath  = "/api/v0/decision"

	decisionsDefaultLimit = 200
	decisionsMaxLimit     = 2000

	// firstDecisionVersion is the first aggregate extractor version that
	// reads decision records (row DL-1).
	firstDecisionVersion = 72
)

// Values of the status filter beside the meanings (row DL-3).
const (
	statusAsWritten = "as_written"
	statusNotRead   = "not_read"
)

// decisionRow names a row of the claim contract and its test.
type decisionRow struct{ ID, Topic, Test string }

var decisionRows = []decisionRow{
	{"DL-1", "whether records are known", "TestDecisionsNotKnown"},
	{"DL-2", "list", "TestDecisions"},
	{"DL-3", "status filter", "TestDecisions"},
	{"DL-4", "folder filter", "TestDecisions"},
	{"DL-5", "records that name something", "TestDecisions"},
	{"DL-6", "replaced by another record", "TestDecisions"},
	{"DL-7", "files left out", "TestDecisions"},
	{"DL-8", "one record", "TestDecision"},
	{"DL-9", "texts", "TestDecision"},
	{"DL-10", "code named by most records", "TestDecisionsNamed"},
	{"DL-11", "text of a record", "TestDecisionText"},
	{"DL-D", "everything else", "TestDecisions"},
}

// decisionsResponse answers GET /api/v0/decisions.
type decisionsResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	// IDE says whether the ide links of the answer could be built; null when
	// known is false.
	IDE *ideStatus `json:"ide"`
	// Known is false when the last run did not read records; the empty list
	// then says nothing about the repository.
	Known  bool    `json:"known"`
	Reason *string `json:"reason"`
	// Folders and Statuses count every record, before the filters.
	Folders  []decisionFolder `json:"folders"`
	Statuses map[string]int   `json:"statuses"`
	Total    int              `json:"total"`
	Limit    int              `json:"limit"`
	Offset   int              `json:"offset"`
	Records  []decisionItem   `json:"records"`
	// LeftOutTotal counts the files of record folders that are no records;
	// LeftOut lists them only when the request asks for them.
	LeftOutTotal int                `json:"left_out_total"`
	LeftOut      []decision.LeftOut `json:"left_out"`
	// Reasons are the sentences of the reason codes in this answer.
	Reasons map[decision.Reason]string `json:"reasons"`
}

// decisionFolder is a record folder with the records of each status.
type decisionFolder struct {
	Folder   string         `json:"folder"`
	Records  int            `json:"records"`
	Statuses map[string]int `json:"statuses"`
}

// decisionItem is one record of the list.
type decisionItem struct {
	ID     string          `json:"id"`
	Path   string          `json:"path"`
	Folder string          `json:"folder"`
	Number string          `json:"number,omitempty"`
	Title  decision.Field  `json:"title"`
	Status decision.Status `json:"status"`
	// StatusGroup is the meaning, as_written or not_read.
	StatusGroup string        `json:"status_group"`
	Date        decision.Date `json:"date"`
	// ReplacedBy, Replaces, AmendedBy and Amends are the records this one is
	// linked with, whichever of the two files states it.
	ReplacedBy []decisionRef `json:"replaced_by,omitempty"`
	Replaces   []decisionRef `json:"replaces,omitempty"`
	AmendedBy  []decisionRef `json:"amended_by,omitempty"`
	Amends     []decisionRef `json:"amends,omitempty"`
	// Names counts what the record names by kind; missing counts the files
	// and routes that were not found.
	Names map[string]int `json:"names"`
	// NamesReason is set when what the record names was not read to the end.
	NamesReason decision.Reason `json:"names_reason,omitempty"`
	IDE         *query.IDELink  `json:"ide"`
}

// decisionRef is another record and the places that state the link.
type decisionRef struct {
	ID     string          `json:"id"`
	Path   string          `json:"path"`
	Title  string          `json:"title"`
	Stated []decisionPlace `json:"stated"`
}

// decisionPlace is where a link is stated. Text is the statement of a
// replacement in part.
type decisionPlace struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text,omitempty"`
}

// decisionResponse answers GET /api/v0/decision.
type decisionResponse struct {
	APIVersion int          `json:"api_version"`
	Repository string       `json:"repository"`
	Index      *lastRun     `json:"index"`
	IDE        ideStatus    `json:"ide"`
	Record     decisionItem `json:"record"`
	// Text is there only when text=1 asks for it (row DL-11).
	Text *decisionText `json:"text,omitempty"`
	// Relations are the replacements this file states, the ones that were
	// not followed with their reason.
	Relations []decision.Relation `json:"relations"`
	Mentions  []decisionMention   `json:"mentions"`
	// NamedBy are the other records that link to this one.
	NamedBy []decisionRef `json:"named_by"`
	// NamesReason is the record's: set when Mentions is not complete.
	NamesReason decision.Reason            `json:"names_reason,omitempty"`
	Assumptions map[string]string          `json:"assumptions"`
	Reasons     map[decision.Reason]string `json:"reasons"`
}

// decisionMention is a mention with what it leads to.
type decisionMention struct {
	decision.Mention
	Targets []decisionTarget `json:"targets"`
}

type decisionTarget struct {
	ID    string         `json:"id"`
	Label string         `json:"label"`
	File  string         `json:"file"`
	Line  *int           `json:"line"`
	IDE   *query.IDELink `json:"ide"`
}

// decisionSet is the stored records of a repository with their links.
type decisionSet struct {
	records []contract.Node
	byID    map[string]contract.Node
	// links holds the replace and amend edges at both of their ends.
	replaces, amends []contract.Edge
	// texts are the statements of replacements in part, by their place.
	texts map[decisionPlace]string
}

// decisionsKnown is row DL-1.
func decisionsKnown(last *lastRun) (bool, string) {
	known, reason := notReadKnown(last)
	if known {
		if n, err := strconv.Atoi(extractorsVersion.FindStringSubmatch(last.Indexer.Version)[1]); err != nil || n < firstDecisionVersion {
			return false, reasonBeforePass
		}
	}
	return known, reason
}

func readDecisions(rd *reader) (*decisionSet, error) {
	set := &decisionSet{byID: map[string]contract.Node{}}
	var err error
	if set.records, err = rd.nodes(decision.KindRecord); err != nil {
		return nil, err
	}
	slices.SortFunc(set.records, func(a, b contract.Node) int { return strings.Compare(a.File, b.File) })
	for _, n := range set.records {
		set.byID[n.Identity] = n
	}
	if set.replaces, err = rd.s.EdgesOfKind(rd.ctx, rd.repo, decision.EdgeReplaces); err != nil {
		return nil, fmt.Errorf("reading %s edges: %w", decision.EdgeReplaces, err)
	}
	if set.amends, err = rd.s.EdgesOfKind(rd.ctx, rd.repo, decision.EdgeAmends); err != nil {
		return nil, fmt.Errorf("reading %s edges: %w", decision.EdgeAmends, err)
	}
	stating := map[string]bool{}
	for _, e := range set.amends {
		stating[e.Source], stating[e.Target] = true, true
	}
	set.texts = map[decisionPlace]string{}
	for _, n := range set.records {
		if !stating[n.Identity] {
			continue
		}
		r, err := recordOf(n)
		if err != nil {
			return nil, err
		}
		for _, o := range r.Relations {
			if o.Text != "" {
				set.texts[decisionPlace{File: o.File, Line: o.Line}] = o.Text
			}
		}
	}
	return set, nil
}

// recordOf reads a stored record back.
func recordOf(n contract.Node) (decision.Record, error) {
	var r decision.Record
	data, err := json.Marshal(n.Attributes)
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	if err != nil {
		return r, fmt.Errorf("reading the stored record %s: %w", n.File, err)
	}
	r.Path = n.File
	return r, nil
}

func statusGroup(s decision.Status) string {
	switch {
	case s.Meaning != "":
		return string(s.Meaning)
	case s.Text != "":
		return statusAsWritten
	}
	return statusNotRead
}

// refs are the records at the other end of edges, from which id is the
// target (incoming) or the source.
func (set *decisionSet) refs(edges []contract.Edge, id string, incoming bool) []decisionRef {
	var out []decisionRef
	for _, e := range edges {
		at, other := e.Source, e.Target
		if incoming {
			at, other = e.Target, e.Source
		}
		n, ok := set.byID[other]
		if at != id || !ok {
			continue
		}
		ref := decisionRef{ID: other, Path: n.File, Title: n.Name}
		for _, ev := range e.Evidence {
			at := decisionPlace{File: ev.File, Line: ev.Span.StartLine}
			if e.Kind == decision.EdgeAmends {
				at.Text = set.texts[at]
			}
			ref.Stated = append(ref.Stated, at)
		}
		out = append(out, ref)
	}
	return out
}

func (set *decisionSet) item(n contract.Node, r decision.Record, p *presenter) decisionItem {
	out := decisionItem{ID: n.Identity, Path: n.File, Folder: r.Folder, Number: r.Number, Title: r.Title, Status: r.Status, StatusGroup: statusGroup(r.Status), Date: r.Date, Names: map[string]int{}, NamesReason: r.NamesReason,
		ReplacedBy: set.refs(set.replaces, n.Identity, true), Replaces: set.refs(set.replaces, n.Identity, false),
		AmendedBy: set.refs(set.amends, n.Identity, true), Amends: set.refs(set.amends, n.Identity, false), IDE: p.node(n).IDE}
	for _, m := range r.Mentions {
		switch {
		case len(m.Targets) > 0:
			out.Names[m.Kind] += len(m.Targets)
		case m.Reason == decision.FileMissing || m.Reason == decision.RouteMissing:
			out.Names["missing"]++
		}
	}
	return out
}

func (i decisionItem) reasons() []decision.Reason {
	return []decision.Reason{i.Title.Reason, i.Status.Reason, i.Date.Reason, i.NamesReason}
}

func addReasons(texts map[decision.Reason]string, reasons ...decision.Reason) {
	for _, r := range reasons {
		if r != "" {
			texts[r] = decision.ReasonTexts[r]
		}
	}
}

func computeDecisions(h *apiHandler, q url.Values) (readFunc, error) {
	status, _, err := param(q, "status")
	if err != nil {
		return nil, err
	}
	groups := []string{string(decision.Proposed), string(decision.Accepted), string(decision.Rejected), string(decision.Deprecated), string(decision.Superseded), statusAsWritten, statusNotRead}
	if status != "" && !slices.Contains(groups, status) {
		return nil, badRequest("status must be one of %s; not %q", strings.Join(groups, ", "), status)
	}
	folder, _, err := param(q, "folder")
	if err != nil {
		return nil, err
	}
	names, _, err := param(q, "names")
	if err != nil {
		return nil, err
	}
	leftOut, err := boolParam(q, "left_out")
	if err != nil {
		return nil, err
	}
	if leftOut && (status != "" || names != "" || folder != "") {
		return nil, badRequest("left_out lists files that are no records; leave status, folder and names out")
	}
	limit, err := numberParam(q, "limit", decisionsDefaultLimit, 1, decisionsMaxLimit)
	if err != nil {
		return nil, err
	}
	offset, err := numberParam(q, "offset", 0, 0, 1<<30)
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		out := decisionsResponse{Repository: h.opt.Repository, Index: indexOf(runs), Folders: []decisionFolder{}, Statuses: map[string]int{}, Limit: limit, Offset: offset,
			Records: []decisionItem{}, LeftOut: []decision.LeftOut{}, Reasons: map[decision.Reason]string{}}
		known, reason := decisionsKnown(out.Index)
		if out.Known = known; !known {
			out.Reason = &reason
			return out, nil
		}
		set, err := readDecisions(rd)
		if err != nil {
			return nil, err
		}
		var naming map[string]bool
		if names != "" {
			if naming, err = recordsNaming(rd, names); err != nil {
				return nil, err
			}
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		out.IDE = &p.ide
		at := map[string]int{}
		for _, n := range set.records {
			r, err := recordOf(n)
			if err != nil {
				return nil, err
			}
			group := statusGroup(r.Status)
			i, ok := at[r.Folder]
			if !ok {
				i = len(out.Folders)
				at[r.Folder] = i
				out.Folders = append(out.Folders, decisionFolder{Folder: r.Folder, Statuses: map[string]int{}})
			}
			out.Folders[i].Records++
			out.Folders[i].Statuses[group]++
			out.Statuses[group]++
			if status != "" && status != group || folder != "" && folder != r.Folder || naming != nil && !naming[n.Identity] || leftOut {
				continue
			}
			out.Total++
			if out.Total <= offset || len(out.Records) == limit {
				continue
			}
			item := set.item(n, r, p)
			addReasons(out.Reasons, item.reasons()...)
			out.Records = append(out.Records, item)
		}
		slices.SortFunc(out.Folders, func(a, b decisionFolder) int { return strings.Compare(a.Folder, b.Folder) })
		left, err := rd.nodes(decision.KindLeftOut)
		if err != nil {
			return nil, err
		}
		out.LeftOutTotal = len(left)
		if !leftOut {
			return out, nil
		}
		out.Total = len(left)
		slices.SortFunc(left, func(a, b contract.Node) int { return strings.Compare(a.File, b.File) })
		for _, n := range left[min(offset, len(left)):min(offset+limit, len(left))] {
			l := decision.LeftOut{Path: n.File}
			if v := stringAttr(n, "row"); v != nil {
				l.Row = *v
			}
			if v := stringAttr(n, "reason"); v != nil {
				l.Reason = decision.Reason(*v)
			}
			if v := stringAttr(n, "of"); v != nil {
				l.Of = *v
			}
			addReasons(out.Reasons, l.Reason)
			out.LeftOut = append(out.LeftOut, l)
		}
		return out, nil
	}, nil
}

// recordsNaming are the records that name a stored file (by its path) or
// node (by its identity), row DL-5.
func recordsNaming(rd *reader, name string) (map[string]bool, error) {
	id := name
	if _, _, _, err := contract.ParseIdentity(name); err != nil {
		var ok error
		if id, ok = contract.Identity("file", name, name); ok != nil {
			return nil, badRequest("names must be a file of the repository or a node identity, not %q", name)
		}
	}
	stored, err := rd.byIdentity([]string{id})
	if err != nil {
		return nil, err
	}
	if _, ok := stored[id]; !ok {
		return nil, &apiError{http.StatusNotFound, "not_found", "no stored file or node " + name}
	}
	edges, err := rd.edges([]string{id}, decision.EdgeNames, store.Incoming)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, e := range edges {
		out[e.Source] = true
	}
	return out, nil
}

func computeDecision(h *apiHandler, q url.Values) (readFunc, error) {
	path, present, err := param(q, "path")
	if err != nil {
		return nil, err
	}
	if !present || path == "" {
		return nil, badRequest("parameter path is required")
	}
	id, err := contract.Identity(decision.KindRecord, path, path)
	if err != nil {
		return nil, badRequest("path must be a file of the repository, not %q", path)
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	withText, _, err := param(q, "text")
	if err != nil {
		return nil, err
	}
	if withText != "" && withText != "1" {
		return nil, badRequest("text must be 1, not %q", withText)
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		set, err := readDecisions(rd)
		if err != nil {
			return nil, err
		}
		n, ok := set.byID[id]
		if !ok {
			return nil, &apiError{http.StatusNotFound, "not_found", "no decision record " + path}
		}
		r, err := recordOf(n)
		if err != nil {
			return nil, err
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		out := decisionResponse{Repository: h.opt.Repository, Index: indexOf(runs), IDE: p.ide, Record: set.item(n, r, p), Relations: r.Relations,
			Mentions: []decisionMention{}, NamedBy: []decisionRef{}, NamesReason: r.NamesReason, Assumptions: map[string]string{}, Reasons: map[decision.Reason]string{}}
		if withText == "1" && !h.opt.noCheckout {
			out.Text = readDecisionText(h.opt.Root, n.File, hashes)
		}
		if out.Relations == nil {
			out.Relations = []decision.Relation{}
		}
		addReasons(out.Reasons, out.Record.reasons()...)
		for _, o := range r.Relations {
			addReasons(out.Reasons, o.Reason)
		}
		var ids []string
		for _, m := range r.Mentions {
			ids = append(ids, mentionIDs(m)...)
		}
		nodes, err := rd.byIdentity(ids)
		if err != nil {
			return nil, err
		}
		for _, m := range r.Mentions {
			v := decisionMention{Mention: m, Targets: []decisionTarget{}}
			for _, id := range mentionIDs(m) {
				t, ok := nodes[id]
				if !ok {
					continue
				}
				label := t.Name
				if t.Kind == "file" {
					label = t.File
				}
				v.Targets = append(v.Targets, decisionTarget{ID: id, Label: label, File: t.File, Line: lineOf(t), IDE: p.node(t).IDE})
			}
			if m.Assumption != "" {
				out.Assumptions[m.Assumption] = decision.AssumptionTexts[m.Assumption]
			}
			addReasons(out.Reasons, m.Reason)
			out.Mentions = append(out.Mentions, v)
		}
		naming, err := rd.edges([]string{id}, decision.EdgeNames, store.Incoming)
		if err != nil {
			return nil, err
		}
		out.NamedBy = append(out.NamedBy, set.refs(naming, id, true)...)
		return out, nil
	}, nil
}

// mentionIDs are the node identities a stored mention leads to.
func mentionIDs(m decision.Mention) []string {
	kind := ""
	switch m.Kind {
	case "file":
		kind = "file"
	case "record":
		kind = decision.KindRecord
	default:
		return m.Targets
	}
	var out []string
	for _, t := range m.Targets {
		if id, err := contract.Identity(kind, t, t); err == nil {
			out = append(out, id)
		}
	}
	return out
}
