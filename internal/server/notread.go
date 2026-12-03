package server

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/notread"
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
// false; that never means "none declared".
type archNotRead struct {
	Known      bool                   `json:"known"`
	Reason     *string                `json:"reason"`
	Frameworks []archNotReadFramework `json:"frameworks"`
}

// archNotReadFramework is one framework and area (row FN-S4): the
// manifests that declare it, never whether it is used (row FN-S5).
type archNotReadFramework struct {
	Framework     string   `json:"framework"`
	Area          string   `json:"area"`
	Packages      []string `json:"packages"`
	Manifests     []string `json:"manifests"`
	ManifestCount int      `json:"manifest_count"`
}

// notReadKnown is row FN-S1: whether the latest run proves the pass ran.
func notReadKnown(last *lastRun) (bool, string) {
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
	case n < firstNotReadVersion:
		return false, reasonBeforePass
	}
	return true, ""
}

// readNotRead builds frameworks_not_read from the stored diagnostics and
// the manifests' file node attributes (rows FN-S2..FN-S4). rules are the
// test rules applied under scope production (row FN-S3).
func readNotRead(rd *reader, last *lastRun, rules testscope.Rules, scope string) (archNotRead, error) {
	out := archNotRead{Frameworks: []archNotReadFramework{}}
	known, reason := notReadKnown(last)
	if !known {
		out.Reason = &reason
		return out, nil
	}
	out.Known = true
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{notread.Code}, nil)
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
	type key struct{ framework, area string }
	groups := map[key]*archNotReadFramework{}
	for file, id := range files {
		n, ok := nodes[id]
		if !ok {
			continue
		}
		for _, e := range notReadEntries(n.Attributes[notread.Attribute]) {
			k := key{e.Framework, e.Area}
			g := groups[k]
			if g == nil {
				g = &archNotReadFramework{Framework: e.Framework, Area: e.Area}
				groups[k] = g
			}
			g.Packages = appendDistinct(g.Packages, e.Package)
			g.Manifests = appendDistinct(g.Manifests, file)
		}
	}
	for _, g := range groups {
		sort.Strings(g.Packages)
		sort.Strings(g.Manifests)
		g.ManifestCount = len(g.Manifests)
		out.Frameworks = append(out.Frameworks, *g)
	}
	sort.Slice(out.Frameworks, func(i, j int) bool {
		a, b := out.Frameworks[i], out.Frameworks[j]
		if a.Area != b.Area {
			return area[a.Area] < area[b.Area]
		}
		return a.Framework < b.Framework
	})
	return out, nil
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
		known := false
		for _, a := range notread.Areas {
			known = known || a == ar
		}
		if pkg == "" || fw == "" || !known {
			continue
		}
		out = append(out, notread.Entry{Package: pkg, Framework: fw, Area: ar})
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
