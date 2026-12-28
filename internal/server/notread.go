package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file holds the architecture answer's frameworks_not_read (T084,
// ADR 0095, server rows FN-S1..FN-S5 and FN-SD of
// docs/extract/frameworks-not-read.md): the frameworks the manifests
// declare and no reader reads, counts only. The Overview, the API page
// (T096 B: whether or not a transport has endpoints) and the MCP overview
// tool read it.

// notReadRow is one server row of the claim table; notReadRows and the
// document are kept 1:1 by TestNotReadServerContract.
type notReadRow struct {
	ID   string
	Test string
}

// notReadRows are the server rows in table order.
var notReadRows = []notReadRow{
	{"FN-S1", "TestNotReadServerKnown"},
	{"FN-S2", "TestNotReadServerItems"},
	{"FN-S3", "TestNotReadServerItems"},
	{"FN-S4", "TestNotReadServerItems"},
	{"FN-S5", "TestNotReadServerItems"},
	{"FN-S6", "TestNotReadServerView"},
	{"FN-S7", "TestNotReadComponentReason"},
	{"FN-S8", "TestNotReadServerReadInPart"},
	{"FN-S9", "TestNotReadServerCode"},
	{"FN-SD", "TestNotReadServerItems"},
}

// firstNotReadVersion is the first aggregate extractor version whose run
// proves the not-read pass ran over every area (row FN-S1): extractors-65
// read http_routes, rpc and orm only; extractors-66 (T104) added cli and
// mcp, so an older run's empty cli list would read as "none declared".
const firstNotReadVersion = 66

// Reasons the list is not known (row FN-S1); not_indexed and
// external_indexer are the couldn't-read page's.
const (
	reasonVersionUnreadable = "version_unreadable"
	reasonBeforePass        = "before_pass"
)

// archNotRead is frameworks_not_read. Frameworks is empty when Known is
// false; that never means "none declared". ReadInPart lists the build
// manifests read only in part (row FN-S8, review finding F6): Complete is
// true only when the list is known and no manifest was read in part, so
// an empty Frameworks list is never presented as complete while a
// manifest's declarations went unread.
type archNotRead struct {
	Known      bool                   `json:"known"`
	Reason     *string                `json:"reason"`
	Frameworks []archNotReadFramework `json:"frameworks"`
	Complete   bool                   `json:"complete"`
	ReadInPart []archReadInPart       `json:"read_in_part"`
}

// archReadInPart is one manifest read only in part (row FN-P): the forms
// it did not read, the declarations counted in them (null when a whole
// file, section or rest of a script was not read) and the reason.
type archReadInPart struct {
	Manifest            string   `json:"manifest"`
	Forms               []string `json:"forms"`
	DeclarationsNotRead *int     `json:"declarations_not_read"`
	Reason              string   `json:"reason"`
}

// archNotReadFramework is one framework and area (row FN-S4): the
// manifests that declare it, never whether it is used (row FN-S5).
type archNotReadFramework struct {
	Framework     string   `json:"framework"`
	Area          string   `json:"area"`
	Packages      []string `json:"packages"`
	Manifests     []string `json:"manifests"`
	ManifestCount int      `json:"manifest_count"`
	// Evidence is "code" for what the files themselves show (servlets, JSP
	// pages; row FN-S9): Files are the first of them, FileCount their
	// number and Folders the folders that hold them. No manifest is named.
	Evidence  string   `json:"evidence,omitempty"`
	Files     []string `json:"files,omitempty"`
	FileCount int      `json:"file_count,omitempty"`
	Folders   []string `json:"folders,omitempty"`
}

// maxNotReadFiles bounds the files an item lists (row FN-S9).
const maxNotReadFiles = 20

// notReadKnown is row FN-S1: whether the latest run proves the pass ran.
func notReadKnown(last *lastRun) (bool, string) { return factsKnown(last, firstNotReadVersion) }

// factsKnown reports whether the latest run is of a version from first on, so
// that facts it does not hold were looked for.
func factsKnown(last *lastRun, first int) (bool, string) {
	switch {
	case last == nil:
		return false, reasonNotIndexed
	case last.Indexer.Name != builtinIndexer:
		return false, reasonExternalIndexer
	}
	m := extractorsVersion.FindStringSubmatch(last.Indexer.Version)
	if m == nil {
		return false, reasonVersionUnreadable
	}
	n, err := strconv.Atoi(m[1])
	switch {
	case err != nil:
		return false, reasonVersionUnreadable
	case n < first:
		return false, reasonBeforePass
	}
	return true, ""
}

// readNotRead builds frameworks_not_read from the stored diagnostics and
// the manifests' file node attributes (rows FN-S2..FN-S4). rules are the
// test rules applied under scope production (row FN-S3).
func readNotRead(rd *reader, last *lastRun, rules testscope.Rules, scope string) (archNotRead, error) {
	out := archNotRead{Frameworks: []archNotReadFramework{}, ReadInPart: []archReadInPart{}}
	known, reason := notReadKnown(last)
	if !known {
		out.Reason = &reason
		return out, nil
	}
	out.Known = true
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{notread.Code, notread.PartialCode}, nil)
	if err != nil {
		return out, fmt.Errorf("reading framework_not_read diagnostics: %w", err)
	}
	files := map[string]string{}
	var ids []string
	for _, d := range diags {
		if d.File == "" || files[d.File] != "" {
			continue
		}
		if scope == scopeProduction && testscope.Classify(d.File, rules) == testscope.Test {
			continue
		}
		id, err := contract.Identity("file", d.File, d.File)
		if err != nil {
			continue
		}
		files[d.File] = id
		ids = append(ids, id)
	}
	nodes, err := rd.byIdentity(ids)
	if err != nil {
		return out, err
	}
	area := map[string]int{}
	for i, a := range notread.Areas {
		area[a] = i
	}
	type key struct{ framework, area, evidence string }
	groups := map[key]*archNotReadFramework{}
	for file, id := range files {
		n, ok := nodes[id]
		if !ok {
			continue
		}
		for _, e := range notReadEntries(n.Attributes[notread.Attribute]) {
			k := key{e.Framework, e.Area, e.Evidence}
			g := groups[k]
			if g == nil {
				g = &archNotReadFramework{Framework: e.Framework, Area: e.Area, Manifests: []string{}, Evidence: e.Evidence}
				groups[k] = g
			}
			g.Packages = appendDistinct(g.Packages, e.Package)
			if e.Evidence == notread.EvidenceCode {
				if n := len(g.Files); n == 0 || g.Files[n-1] != file {
					g.Files = append(g.Files, file)
				}
				continue
			}
			g.Manifests = appendDistinct(g.Manifests, file)
		}
	}
	for file, id := range files {
		if n, ok := nodes[id]; ok {
			if p, ok := readInPart(file, n.Attributes[notread.PartialAttribute]); ok {
				out.ReadInPart = append(out.ReadInPart, p)
			}
		}
	}
	sort.Slice(out.ReadInPart, func(i, j int) bool { return out.ReadInPart[i].Manifest < out.ReadInPart[j].Manifest })
	out.Complete = len(out.ReadInPart) == 0
	for _, g := range groups {
		sort.Strings(g.Packages)
		sort.Strings(g.Manifests)
		g.ManifestCount = len(g.Manifests)
		sort.Strings(g.Files)
		g.FileCount = len(g.Files)
		folders := map[string]bool{}
		for _, f := range g.Files {
			folders[path.Dir(f)] = true
		}
		g.Folders = sortedKeys(folders)
		if len(g.Files) > maxNotReadFiles {
			g.Files = g.Files[:maxNotReadFiles]
		}
		out.Frameworks = append(out.Frameworks, *g)
	}
	sort.Slice(out.Frameworks, func(i, j int) bool {
		a, b := out.Frameworks[i], out.Frameworks[j]
		if a.Area != b.Area {
			return area[a.Area] < area[b.Area]
		}
		if a.Framework != b.Framework {
			return a.Framework < b.Framework
		}
		return a.Evidence < b.Evidence
	})
	return out, nil
}

// readInPart reads a stored manifest_read_in_part attribute (row FN-S8);
// a value without a reason is not shown.
func readInPart(file string, v any) (archReadInPart, bool) {
	m, _ := v.(map[string]any)
	reason, _ := m["reason"].(string)
	if reason == "" {
		return archReadInPart{}, false
	}
	out := archReadInPart{Manifest: file, Reason: reason, Forms: []string{}}
	list, _ := m["forms"].([]any)
	for _, f := range list {
		if s, ok := f.(string); ok {
			out.Forms = append(out.Forms, s)
		}
	}
	switch n := m["declarations_not_read"].(type) {
	case float64:
		k := int(n)
		out.DeclarationsNotRead = &k
	case int:
		out.DeclarationsNotRead = &n
	case json.Number:
		if k, err := n.Int64(); err == nil {
			i := int(k)
			out.DeclarationsNotRead = &i
		}
	}
	return out, true
}

// notReadEntries are the well-formed entries of a stored attribute value
// (row FN-S2); anything else is not shown (row FN-SD).
func notReadEntries(v any) []notread.Entry {
	var out []notread.Entry
	list, _ := v.([]any)
	for _, item := range list {
		m, _ := item.(map[string]any)
		pkg, _ := m["package"].(string)
		fw, _ := m["framework"].(string)
		ar, _ := m["area"].(string)
		evidence, _ := m["evidence"].(string)
		known := false
		for _, a := range notread.Areas {
			known = known || a == ar
		}
		if pkg == "" || fw == "" || !known || evidence != "" && evidence != notread.EvidenceCode {
			continue
		}
		out = append(out, notread.Entry{Package: pkg, Framework: fw, Area: ar, Evidence: evidence})
	}
	return out
}

func appendDistinct(list []string, s string) []string {
	for _, v := range list {
		if v == s {
			return list
		}
	}
	return append(list, s)
}

// frameworksNotReadPath answers the frameworks found, not read, on their
// own (T124 row FN-S6): the architecture answer's list without the
// architecture, so an answer about routes, calls or a folder can say which
// declared frameworks it does not cover.
const frameworksNotReadPath = "/api/v0/frameworks-not-read"

// frameworksNotReadResponse is the answer of frameworksNotReadPath.
type frameworksNotReadResponse struct {
	APIVersion        int         `json:"api_version"`
	Repository        string      `json:"repository"`
	Index             *lastRun    `json:"index"`
	Scope             string      `json:"scope"`
	FrameworksNotRead archNotRead `json:"frameworks_not_read"`
}

func computeFrameworksNotRead(h *apiHandler, q url.Values) (readFunc, error) {
	scope, err := archScopeParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		cfg, err := h.opt.loadConfig()
		if err != nil {
			return nil, badRequest("reading graphvein.yaml: %v", err)
		}
		out := frameworksNotReadResponse{Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope}
		if out.FrameworksNotRead, err = readNotRead(rd, out.Index, cfg.Tests, scope); err != nil {
			return nil, err
		}
		return out, nil
	}, nil
}
