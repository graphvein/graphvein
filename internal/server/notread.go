package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/notread"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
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
	{"FN-S10", "TestNotReadLines"},
	{"FN-S11", "TestNotReadEverywhere"},
	{"FN-S12", "TestRoutesNotListed"},
	{"FN-S13", "TestNotReadNeverNone"},
	{"FN-S14", "TestGeneratedClients"},
	{"FN-SD", "TestNotReadServerItems"},
}

// firstNotReadVersion is the first aggregate extractor version whose run
// proves the not-read pass ran over every area (row FN-S1): extractors-73
// added queries, jobs and the areas after them and looks at the imports, so an
// older run's empty list of jobs would read as "none found".
const firstNotReadVersion = 73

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
	// Lines say the same in words, one line per area (row FN-S10): what every
	// page, answer and file shows.
	Lines []notReadLine `json:"lines"`
	// RoutesNotListed are the registrations that go through a router, app or
	// function of the project's own, the most first (row FN-S12).
	RoutesNotListed []archUnlisted `json:"routes_not_listed,omitempty"`
	// GeneratedClients are the clients that a generator's configuration writes
	// and that aren't in the repository (row FN-S14).
	GeneratedClients []archGenerated `json:"generated_clients,omitempty"`
	// registrations are the commands and tools that are registered with a
	// library Graphvein reads and that no record holds (row EF-129).
	registrations []registration
}

// archGenerated is one client that Tool writes to Folder, by the
// configuration File.
type archGenerated struct {
	Tool   string `json:"tool"`
	Folder string `json:"folder"`
	File   string `json:"file"`
}

// notReadHere is what one list leaves out (row FN-S13): the names of what was
// found and not read, its lines in one text, and the cause of "Couldn't read"
// that has the files.
type notReadHere struct {
	Names []string `json:"names"`
	Text  string   `json:"text"`
	Cause string   `json:"cause"`
}

// of is what the areas' lines say, nil when there are none.
func (n archNotRead) of(areas ...string) *notReadHere {
	var out *notReadHere
	for _, l := range n.Lines {
		switch {
		case !slices.Contains(areas, l.ID):
		case out == nil:
			out = &notReadHere{Names: slices.Clone(l.Names), Text: l.sentence(), Cause: l.Cause}
		default:
			out.Names, out.Text = append(out.Names, l.Names...), out.Text+" "+l.sentence()
		}
	}
	return out
}

// archUnlisted is one file whose own router or function registers routes that
// no reader lists: Calls register them in Files files.
type archUnlisted struct {
	File  string `json:"file"`
	Calls int    `json:"calls"`
	Files int    `json:"files"`
	sites routepaths.Unlisted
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
// manifests that declare it and the files that import it.
type archNotReadFramework struct {
	Framework     string   `json:"framework"`
	Area          string   `json:"area"`
	Packages      []string `json:"packages"`
	Manifests     []string `json:"manifests"`
	ManifestCount int      `json:"manifest_count"`
	// Evidence is "code" for what the files themselves show (servlets, JSP
	// pages; row FN-S9); no manifest is named then. Files are the first files
	// that show or import it, FileCount their number and Folders the folders
	// that hold them.
	Evidence  string   `json:"evidence,omitempty"`
	Files     []string `json:"files,omitempty"`
	FileCount int      `json:"file_count,omitempty"`
	Folders   []string `json:"folders,omitempty"`
	// all are the files without the bound of Files.
	all []string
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
	out := archNotRead{Frameworks: []archNotReadFramework{}, ReadInPart: []archReadInPart{}, Lines: []notReadLine{}, RoutesNotListed: []archUnlisted{}}
	known, reason := notReadKnown(last)
	if !known {
		out.Reason = &reason
		return out, nil
	}
	out.Known = true
	var err error
	if out.registrations, err = registrationsIn(rd, scope, rules); err != nil {
		return out, err
	}
	generated, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{clients.CodeGeneratedMissing}, nil)
	if err != nil {
		return out, fmt.Errorf("reading %s diagnostics: %w", clients.CodeGeneratedMissing, err)
	}
	for _, d := range generated {
		if g, ok := clients.ReadGeneratedMissing(d.Message); ok && (scope != scopeProduction || testscope.Classify(d.File, rules) != testscope.Test) {
			out.GeneratedClients = append(out.GeneratedClients, archGenerated{g.Tool, g.Folder, d.File})
		}
	}
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{notread.Code, notread.PartialCode, routepaths.CodeUnlisted}, nil)
	if err != nil {
		return out, fmt.Errorf("reading framework_not_read diagnostics: %w", err)
	}
	files := map[string]string{}
	// leftOut are the test files that scope production leaves out.
	leftOut := map[string]bool{}
	var ids []string
	for _, d := range diags {
		if d.File == "" || files[d.File] != "" {
			continue
		}
		if scope == scopeProduction && testscope.Classify(d.File, rules) == testscope.Test {
			leftOut[d.File] = true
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
	inScope := func(file string) bool {
		return scope != scopeProduction || testscope.Classify(file, rules) != testscope.Test
	}
	for file, id := range files {
		if u, ok := routepaths.ReadUnlisted(nodes[id].Attributes[routepaths.UnlistedAttribute]); ok {
			out.RoutesNotListed = append(out.RoutesNotListed, archUnlisted{File: file, sites: u})
		}
	}
	out.RoutesNotListed = countUnlisted(out.RoutesNotListed, inScope)
	area := map[string]int{}
	for i, a := range notread.Areas {
		area[a] = i
	}
	type key struct{ framework, area, evidence string }
	groups := map[key]*archNotReadFramework{}
	testsOnly := map[key]bool{}
	for file, id := range files {
		n, ok := nodes[id]
		if !ok {
			continue
		}
		for _, e := range notReadEntries(n.Attributes[notread.Attribute]) {
			k := key{e.Framework, e.Area, e.Evidence}
			if e.Evidence == notread.EvidenceImport {
				k.evidence = ""
			}
			if leftOut[file] {
				testsOnly[k] = testsOnly[k] || e.Evidence == notread.EvidenceImport
				continue
			}
			g := groups[k]
			if g == nil {
				g = &archNotReadFramework{Framework: e.Framework, Area: e.Area, Manifests: []string{}, Evidence: k.evidence}
				groups[k] = g
			}
			g.Packages = appendDistinct(g.Packages, e.Package)
			switch e.Evidence {
			case notread.EvidenceCode, notread.EvidenceImport:
				if n := len(g.Files); n == 0 || g.Files[n-1] != file {
					g.Files = append(g.Files, file)
				}
				if e.Manifest != "" {
					g.Manifests = appendDistinct(g.Manifests, e.Manifest)
				}
			default:
				g.Manifests = appendDistinct(g.Manifests, file)
			}
		}
	}
	for file, id := range files {
		if n, ok := nodes[id]; ok && !leftOut[file] {
			if p, ok := readInPart(file, n.Attributes[notread.PartialAttribute]); ok {
				out.ReadInPart = append(out.ReadInPart, p)
			}
		}
	}
	sort.Slice(out.ReadInPart, func(i, j int) bool { return out.ReadInPart[i].Manifest < out.ReadInPart[j].Manifest })
	out.Complete = len(out.ReadInPart) == 0
	for k, g := range groups {
		if len(g.Files) == 0 && testsOnly[k] {
			// Declared, and imported by test files alone.
			continue
		}
		if k.area == notread.AreaMigrations && k.evidence == "" && groups[key{k.framework, k.area, notread.EvidenceCode}] != nil {
			// The migrations of the tool are found: one item says both.
			continue
		}
		sort.Strings(g.Packages)
		sort.Strings(g.Manifests)
		g.ManifestCount = len(g.Manifests)
		sort.Strings(g.Files)
		g.setFiles(g.Files)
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
	out.Lines = out.lines()
	return out, nil
}

func (g *archNotReadFramework) setFiles(files []string) {
	g.all, g.Files, g.FileCount, g.Folders = files, files, len(files), nil
	folders := map[string]bool{}
	for _, f := range files {
		folders[path.Dir(f)] = true
	}
	if len(folders) > 0 {
		g.Folders = sortedKeys(folders)
	}
	if len(files) > maxNotReadFiles {
		g.Files = files[:maxNotReadFiles]
	}
}

// narrow keeps the areas (nil for all) and what the folders keep accepts
// declare or hold. A file below a manifest that is kept belongs to it.
func (n archNotRead) narrow(areas []string, keep func(dir string) bool) archNotRead {
	list := n.Frameworks
	n.Frameworks = []archNotReadFramework{}
	for _, f := range list {
		if len(areas) > 0 && !slices.Contains(areas, f.Area) {
			continue
		}
		manifests := []string{}
		for _, m := range f.Manifests {
			if keep(path.Dir(m)) {
				manifests = append(manifests, m)
			}
		}
		var files []string
		for _, file := range f.all {
			if keep(path.Dir(file)) || slices.ContainsFunc(manifests, func(m string) bool { return path.Dir(m) == "." || strings.HasPrefix(file, path.Dir(m)+"/") }) {
				files = append(files, file)
			}
		}
		if len(manifests)+len(files) == 0 {
			continue
		}
		f.Manifests, f.ManifestCount = manifests, len(manifests)
		f.setFiles(files)
		n.Frameworks = append(n.Frameworks, f)
	}
	parts := n.ReadInPart
	n.ReadInPart = []archReadInPart{}
	for _, p := range parts {
		if keep(path.Dir(p.Manifest)) {
			n.ReadInPart = append(n.ReadInPart, p)
		}
	}
	unlisted := n.RoutesNotListed
	n.RoutesNotListed = []archUnlisted{}
	if len(areas) == 0 || slices.Contains(areas, notread.AreaHTTPRoutes) {
		for _, u := range unlisted {
			near := keep(path.Dir(u.File))
			for file := range u.sites.Sites {
				near = near || keep(path.Dir(file))
			}
			if near {
				n.RoutesNotListed = append(n.RoutesNotListed, u)
			}
		}
	}
	n.GeneratedClients = slices.DeleteFunc(slices.Clone(n.GeneratedClients), func(g archGenerated) bool {
		return !keep(path.Dir(g.File)) || len(areas) > 0 && !slices.Contains(areas, notread.AreaRequests)
	})
	n.registrations = slices.DeleteFunc(slices.Clone(n.registrations), func(r registration) bool {
		return !keep(path.Dir(r.file)) || len(areas) > 0 && !slices.Contains(areas, r.area)
	})
	n.Lines = n.lines()
	return n
}

// inService keeps what the files of one service show, and the manifests among
// them.
func (n archNotRead) inService(in func(file string) bool) archNotRead {
	list := n.Frameworks
	n.Frameworks = []archNotReadFramework{}
	for _, f := range list {
		f.Manifests = slices.DeleteFunc(slices.Clone(f.Manifests), func(m string) bool { return !in(m) })
		f.ManifestCount = len(f.Manifests)
		f.setFiles(slices.DeleteFunc(slices.Clone(f.all), func(file string) bool { return !in(file) }))
		if f.ManifestCount+f.FileCount > 0 {
			n.Frameworks = append(n.Frameworks, f)
		}
	}
	n.RoutesNotListed = countUnlisted(n.RoutesNotListed, in)
	n.GeneratedClients = slices.DeleteFunc(slices.Clone(n.GeneratedClients), func(g archGenerated) bool { return !in(g.File) })
	n.registrations = slices.DeleteFunc(slices.Clone(n.registrations), func(r registration) bool { return !in(r.file) })
	n.Lines = n.lines()
	return n
}

// atOrAbove accepts the folders at or above a file's, related those above or
// below a folder as well ("" is the whole repository).
func atOrAbove(file string) func(string) bool {
	folder := path.Dir(file)
	return func(dir string) bool { return dir == "." || dir == folder || strings.HasPrefix(folder, dir+"/") }
}

func related(folder string) func(string) bool {
	folder = strings.TrimSuffix(folder, "/")
	return func(dir string) bool {
		return folder == "" || folder == "." || dir == "." || folder == dir || strings.HasPrefix(folder, dir+"/") || strings.HasPrefix(dir, folder+"/")
	}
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
		if pkg == "" || fw == "" || !known || evidence != "" && evidence != notread.EvidenceCode && evidence != notread.EvidenceImport {
			continue
		}
		manifest, _ := m["manifest"].(string)
		out = append(out, notread.Entry{Package: pkg, Framework: fw, Area: ar, Evidence: evidence, Manifest: manifest})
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
// declared frameworks it does not cover. The parameters narrow it: areas (a
// list with commas), folder (what lies at, above or below it) or file (what its
// package declares and imports).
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
	keep := func(string) bool { return true }
	folder, _, err := param(q, "folder")
	if err != nil {
		return nil, err
	}
	file, _, err := param(q, "file")
	if err != nil {
		return nil, err
	}
	switch {
	case folder != "" && file != "":
		return nil, badRequest("folder and file exclude each other")
	case folder != "":
		keep = related(folder)
	case file != "":
		keep = atOrAbove(file)
	}
	list, _, err := param(q, "areas")
	if err != nil {
		return nil, err
	}
	var areas []string
	if list != "" {
		areas = strings.Split(list, ",")
		for _, a := range areas {
			if !slices.Contains(notread.Areas, a) {
				return nil, badRequest("areas must name areas of %s, not %q", strings.Join(notread.Areas, ", "), a)
			}
		}
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		cfg, err := h.opt.loadConfig()
		if err != nil {
			return nil, badRequest("reading graphvein.yaml: %v", err)
		}
		if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
			return nil, err
		}
		out := frameworksNotReadResponse{Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope}
		if out.FrameworksNotRead, err = readNotRead(rd, out.Index, cfg.Tests, scope); err != nil {
			return nil, err
		}
		out.FrameworksNotRead = out.FrameworksNotRead.narrow(areas, keep)
		return out, nil
	}, nil
}
