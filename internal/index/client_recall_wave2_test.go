package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const wave2Fixture = "../../testdata/fixtures/client-recall-wave2"

// wave2Want is the expected outcome of one call of the client-recall-wave2
// fixture: the rows it exercises, status, edge target ("" for none),
// confidence and whether it rests on BU-V1, independent of the golden.
type wave2Want struct {
	rows       []string
	status     string
	target     string
	confidence float64
	document   bool
	// targets lists the edge targets of a call with several linked
	// alternatives (row UB-3's undecided condition); target is then "".
	targets []string
}

func wave2Expected() map[string]wave2Want {
	route := func(method, path string) string {
		return "route:server.js#" + method + "%20" + strings.ReplaceAll(strings.ReplaceAll(path, "/", "%2F"), ":", "%3A")
	}
	linked := func(target string, confidence float64, document bool, rows ...string) wave2Want {
		return wave2Want{rows: rows, status: "linked", target: target, confidence: confidence, document: document}
	}
	dynamic := func(rows ...string) wave2Want { return wave2Want{rows: rows, status: "dynamic"} }
	band := clients.DocumentBaseBand()
	return map[string]wave2Want{
		"src/data-service.ts:12": linked(route("GET", "/api/user"), band, true, "WO-1", "BU-1"),
		"src/data-service.ts:13": linked(route("GET", "/api/agents/:id"), band, true, "WO-1", "BU-1"),
		"src/data-service.ts:14": linked(route("POST", "/api/files/trash/:id/restore"), band, true, "WO-1", "BU-1", "UB-1"),
		"src/data-service.ts:15": linked(route("GET", "/api/plain"), 0.9, false, "WO-1"),
		"src/data-service.ts:16": dynamic("WO-1", "BU-R1"),
		"src/data-service.ts:17": dynamic("WO-1", "BU-R1"),
		"src/data-service.ts:18": dynamic("WO-1", "UB-R1"),
		"src/data-service.ts:19": linked(route("GET", "/api/deep/a/b/c/d/e"), 0.9, false, "WO-1", "UB-1"),
		"src/data-service.ts:20": dynamic("WO-1", "BU-U"),
		"src/data-service.ts:21": dynamic("WO-1", "BU-U"),
		// Lines 22 to 24 and 26 (rows WO-R1, WO-D) give no call node; line
		// 25's object is handed on by an importer (row AX-U1).
		"src/data-service.ts:25": linked(route("GET", "/api/plain"), clients.UnreadRewriteBand(), false, "WO-1", "AX-U1"),
		// A test-scope importer's spy does not refuse WO-1 (row WO-R2).
		"tests/spy.test.ts:5": linked(route("GET", "/api/plain"), 0.9, false, "WO-1"),
		// An axios instance extended through Object.assign; lines 4 (row
		// AX-O-R1) and 5 (AX-O-D) give no call node.
		"src/assigned-service.ts:3": linked(route("GET", "/svc/items"), 0.9, false, "AX-O-1"),
		// Builder members of a plain object literal (rows UB-2, UB-R2):
		// importers only call its arrow members, so the table stays
		// readable (line 4) and each member is a builder; line 8 passes a
		// parameter its caller fills with 'search' (row CP-12 through the
		// builder); line 12's object has a method (existing rules).
		"src/table-service.ts:4":  linked(route("GET", "/api/items"), 0.9, false, "UB-2"),
		"src/table-service.ts:5":  linked(route("GET", "/api/items/:id"), 0.9, false, "UB-2"),
		"src/table-service.ts:6":  linked(route("GET", "/api/items/:id/history"), 0.9, false, "UB-2"),
		"src/table-service.ts:7":  linked(route("DELETE", "/api/entities/:type/:id"), 0.9, false, "UB-2"),
		"src/table-service.ts:8":  {rows: []string{"UB-2"}, status: "ambiguous"},
		"src/table-service.ts:9":  dynamic("UB-R2"),
		"src/table-service.ts:10": dynamic("UB-R2"),
		"src/table-service.ts:11": dynamic("UB-R2"),
		"src/table-service.ts:12": dynamic(),
		// Destructured builders with conditional appends (rows UB-3,
		// UB-R3): line 7's undecided condition only tests the value its
		// branch appends, so that branch is claimed alone; line 8's only
		// adds a query; line 14 passes a parameter
		// its caller fills with 'templates' (row CP-12 through the object
		// argument).
		"src/agent-service.ts:4":  linked(route("GET", "/api/agents/categories"), 0.9, false, "UB-3"),
		"src/agent-service.ts:5":  linked(route("POST", "/api/agents"), 0.9, false, "UB-3"),
		"src/agent-service.ts:6":  linked(route("GET", "/api/agents/:id/versions"), 0.9, false, "UB-3"),
		"src/agent-service.ts:7":  linked(route("GET", "/api/agents/:id"), 0.9, false, "UB-3"),
		"src/agent-service.ts:8":  linked(route("GET", "/api/agents"), 0.9, false, "UB-3"),
		"src/agent-service.ts:9":  linked(route("POST", "/api/agents/:id/revert"), 0.9, false, "UB-3", "UB-1"),
		"src/agent-service.ts:10": linked(route("GET", "/api/picked/:type/:id"), 0.9, false, "UB-3"),
		"src/agent-service.ts:11": dynamic(),
		"src/agent-service.ts:12": dynamic("UB-R3"),
		"src/agent-service.ts:13": dynamic("UB-R3"),
		"src/agent-service.ts:14": {rows: []string{"UB-3"}, status: "ambiguous"},
		// A literal empty or omitted value decides the condition; the
		// truth of a passed value claims only the branch that appends it
		// as a whole segment; any other undecided condition gives both.
		"src/agent-service.ts:16": linked(route("GET", "/api/agents"), 0.9, false, "UB-3"),
		"src/agent-service.ts:17": linked(route("GET", "/api/agents"), 0.9, false, "UB-3"),
		"src/agent-service.ts:18": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents/:id"), route("GET", "/api/agents/categories")}, confidence: 0.9},
		"src/agent-service.ts:19": {rows: []string{"UB-3"}, status: "unmatched", target: route("GET", "/api/agents"), confidence: 0.9},
		"src/agent-service.ts:20": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents"), route("GET", "/api/agents/:id")}, confidence: 0.9},
		// A caller whose own text says the value may be empty keeps both
		// (lines 21 to 25); callers that only omit the argument or pass
		// undefined take the branch of an empty value (row CP-12).
		"src/agent-service.ts:21": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents"), route("GET", "/api/agents/:id")}, confidence: 0.9},
		"src/agent-service.ts:22": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents"), route("GET", "/api/agents/:id")}, confidence: 0.9},
		"src/agent-service.ts:23": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents"), route("GET", "/api/agents/:id")}, confidence: 0.9},
		"src/agent-service.ts:24": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents"), route("GET", "/api/agents/:id")}, confidence: 0.9},
		"src/agent-service.ts:25": {rows: []string{"UB-3"}, status: "linked", targets: []string{route("GET", "/api/agents"), route("GET", "/api/agents/:id")}, confidence: 0.9},
		"src/agent-service.ts:26": {rows: []string{"UB-3"}, status: "ambiguous"},
		"src/agent-service.ts:28": {rows: []string{"UB-3"}, status: "ambiguous"},
		// A test for a `?` chooses the query's separator (row UB-4): no
		// alternative puts the query into the path, where `/search&page=2`
		// would match `/api/items/:id`.
		"src/paged-service.ts:5":  linked(route("GET", "/api/items/search"), 0.9, false, "UB-4"),
		"src/paged-service.ts:6":  linked(route("GET", "/api/items"), 0.9, false, "UB-4"),
		"src/paged-service.ts:7":  linked(route("GET", "/api/items/:id"), 0.9, false, "UB-4"),
		"src/paged-service.ts:8":  linked(route("GET", "/api/items/search"), 0.9, false, "UB-4"),
		"src/paged-service.ts:9":  linked(route("GET", "/api/items/:id/history"), 0.9, false, "UB-4"),
		"src/paged-service.ts:11": linked(route("GET", "/api/items/search"), 0.9, false, "UB-4"),
	}
}

// wave2Rows reads the rows of the claim table of the section "Wrapper
// objects, URL builders and document bases (T125)" of
// docs/extract/clients.md.
func wave2Rows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "## Wrapper objects, URL builders and document bases (T125)")
	if start < 0 {
		t.Fatal("no T125 section")
	}
	section := text[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		for _, prefix := range []string{"| WO-", "| UB-", "| BU-", "| AX-O-", "| AX-G", "| AX-T", "| AX-B", "| AX-N", "| AX-U"} {
			if strings.HasPrefix(line, prefix) {
				rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
			}
		}
	}
	return rows
}

// TestClientRecallWave2Contract keeps the code tables (WrapperObjectRows,
// URLBuilderRows, DocumentBaseRows) and the table in docs/extract/clients.md
// 1:1, checks every call of the client-recall-wave2 fixture against its
// rows (independent of the golden), the golden, that every row's branch
// reports, the shown text of BU-V1 and the warm replay.
func TestClientRecallWave2Contract(t *testing.T) {
	code := append(append(append(append(append([]string(nil), clients.WrapperObjectRows...), clients.URLBuilderRows...), clients.DocumentBaseRows...), clients.AssignedInstanceRows...), clients.AxiosGlobalRows...)
	if docs := wave2Rows(t); !slices.Equal(docs, code) {
		t.Errorf("docs rows %v, code rows %v", docs, code)
	}
	if clients.AssumptionText(clients.AssumeDocumentBase) != clients.DocumentBaseAssumption || clients.DocumentBaseBand() != 0.3 {
		t.Errorf("BU-V1 text %q, band %v", clients.AssumptionText(clients.AssumeDocumentBase), clients.DocumentBaseBand())
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(wave2Fixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	tags := map[string]int{}
	hook := func(row string) { tags[row]++ }
	clients.SetWrapperObjectTagHook(hook)
	clients.SetURLBuilderTagHook(hook)
	clients.SetDocumentBaseTagHook(hook)
	first, _, _ := emit(t, root, s, opt)
	clients.SetWrapperObjectTagHook(nil)
	clients.SetURLBuilderTagHook(nil)
	clients.SetDocumentBaseTagHook(nil)
	for row := range tags {
		if !slices.Contains(code, row) {
			t.Errorf("a branch reports %s, which is not a T125 row", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, wave2Fixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	expected := wave2Expected()
	covered, seen := map[string]bool{}, map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.Attributes["status"] == "wrapper" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		w, ok := expected[key]
		if !ok {
			t.Errorf("%s: call without a row (%s) %v", key, n.Identity, n.Attributes["status"])
			continue
		}
		seen[key] = true
		for _, row := range w.rows {
			covered[row] = true
		}
		if n.Attributes["status"] != w.status {
			t.Errorf("%s %v: status %v, want %s", key, w.rows, n.Attributes["status"], w.status)
		}
		assumes, _ := n.Attributes["assumes"].([]any)
		document := slices.Contains(assumes, any(clients.AssumeDocumentBase))
		if document != w.document {
			t.Errorf("%s %v: assumes %v, want BU-V1 %v", key, w.rows, assumes, w.document)
		}
		if w.document && (n.Attributes["base"] != "unresolved" || n.Attributes["base_expression"] != "BASE_URL") {
			t.Errorf("%s %v: base %v %v", key, w.rows, n.Attributes["base"], n.Attributes["base_expression"])
		}
		if w.targets != nil {
			var got []string
			for _, e := range edges[n.Identity] {
				got = append(got, e.Target)
				if e.Confidence != w.confidence {
					t.Errorf("%s %v: edge %s at %v, want %v", key, w.rows, e.Target, e.Confidence, w.confidence)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, w.targets) {
				t.Errorf("%s %v: edges %v, want %v", key, w.rows, got, w.targets)
			}
			continue
		}
		got, confidence := "", 0.0
		if len(edges[n.Identity]) == 1 {
			got, confidence = edges[n.Identity][0].Target, edges[n.Identity][0].Confidence
		}
		if len(edges[n.Identity]) > 1 || got != w.target || confidence != w.confidence {
			t.Errorf("%s %v: edges %+v, want %s at %v", key, w.rows, edges[n.Identity], w.target, w.confidence)
		}
	}
	for key := range expected {
		if !seen[key] {
			t.Errorf("%s: expected call missing", key)
		}
	}
	// Rows without a call node: WO-R1 (lines 22, 23, 24), WO-D
	// (26); rows WO-R3 and WO-R4 are refused repository-wide (below).
	for _, n := range snapshot.Nodes {
		if n.Kind == "client_call" && (n.File == "src/data-service.ts" && n.Span.StartLine >= 22 && n.Span.StartLine != 25 || n.File == "src/assigned-service.ts" && n.Span.StartLine >= 4) {
			t.Errorf("refused wrapper object call has a node: %s", n.Identity)
		}
	}
	for _, row := range []string{"WO-R1", "WO-D", "AX-O-R1", "AX-O-D"} {
		covered[row] = true
	}
	for _, row := range code {
		if row == "WO-R2" || row == "WO-R3" || row == "WO-R4" || row == "AX-O-R2" || strings.HasPrefix(row, "AX-G") || strings.HasPrefix(row, "AX-T") || strings.HasPrefix(row, "AX-B") || strings.HasPrefix(row, "AX-N") {
			// Refused repository-wide (below), or covered by the
			// client-axios-shapes fixture (TestClientAxiosShapes and its
			// siblings).
			continue
		}
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("wave2 replay differs", summary, writes)
	}
}

// TestClientRecallWave2GlobalRewrites adds, to a copy of the fixture, one
// production file that rewrites the URL of axios's requests: no wrapper
// object call is then read (rows WO-R3, WO-R4; an instance inherits only
// the defaults, row AX-O-R2), and a header-only interceptor of the same file
// shape, or one the scan does not find (row AX-U1), is still admitted.
func TestClientRecallWave2GlobalRewrites(t *testing.T) {
	for _, tc := range []struct {
		row, source string
		refused     bool
	}{
		{"WO-R3", "import axios from 'axios';\naxios.interceptors.request.use((config) => {\n  [config.url] = ['/v2' + config.url];\n  return config;\n});\n", true},
		{"WO-R3", "import axios from 'axios';\naxios.interceptors.request.use((config) => ({ ...config, baseURL: '/v2' }));\n", true},
		{"AX-U1", "import axios from 'axios';\nimport { rewrite } from './rewrite-helper';\naxios.interceptors.request.use(rewrite);\n", false},
		{"WO-R4", "import axios from 'axios';\naxios.defaults.baseURL = '/v2';\n", true},
		{"", "import axios from 'axios';\naxios.interceptors.request.use((config) => {\n  const url = new URL(config.url ?? '', window.location.href);\n  if (!url.pathname.includes('/api/')) return config;\n  config.headers.set('x-trace', '1');\n  return config;\n});\n", false},
	} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(wave2Fixture)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "src", "global.ts"), []byte(tc.source), 0o600); err != nil {
			t.Fatal(err)
		}
		s, opt := open(t), options(t)
		tags := map[string]int{}
		clients.SetWrapperObjectTagHook(func(row string) { tags[row]++ })
		emit(t, root, s, opt)
		clients.SetWrapperObjectTagHook(nil)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		nodes := 0
		for _, n := range snapshot.Nodes {
			if n.Kind == "client_call" && n.File == "src/data-service.ts" {
				nodes++
			}
		}
		if tc.refused && (nodes != 0 || tags[tc.row] == 0 || tags["WO-1"] != 0 || (tags["AX-O-R2"] != 0) != (tc.row == "WO-R4") || (tags["AX-O-1"] == 0) != (tc.row == "WO-R4")) {
			t.Errorf("%s: %d wrapper object calls, tags %v", tc.row, nodes, tags)
		}
		if !tc.refused && (nodes != 11 || tags["AX-U1"] > 1 != (tc.row == "AX-U1")) {
			t.Errorf("header-only or unread interceptor refused: %d calls, tags %v", nodes, tags)
		}
	}
}

// TestClientRecallWave2AxiosOracle runs the fixture's own request module
// and data service in Node with a real axios (rows WO-1, UB-1, BU-1):
// axios's adapter records the URL it would send (axios.getUri of the final
// config, after the fixture's interceptor), for the page without a <base>,
// with <base href="/"> and with <base href="/chat/">. Every linked call's
// template, with each parameter filled with the argument the driver passes,
// must be the recorded path, after the reading's base path ("" or "/chat")
// for a call that rests on BU-V1.
// GRAPHVEIN_AXIOS_ORACLE names a directory holding node_modules/axios (the
// locked version, installed without scripts); without it the test skips.
func TestClientRecallWave2AxiosOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_AXIOS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_AXIOS_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(wave2Fixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	run := t.TempDir()
	entries, err := os.ReadDir(filepath.Join(root, "src"))
	if err != nil {
		t.Fatal(err)
	}
	importPath := regexp.MustCompile(`from '(\./[^']+)'`)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, "src", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		text := importPath.ReplaceAllString(string(data), "from '$1.ts'")
		if err := os.WriteFile(filepath.Join(run, e.Name()), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(run, "node_modules")); err != nil {
		t.Fatal(err)
	}
	// Each reading runs in its own process: the module reads <base> once.
	driver := `
const href = process.argv[2] === "none" ? null : process.argv[2];
process.browser = true;
globalThis.document = { querySelector: (s) => s === "base" && href !== null ? { getAttribute: (a) => a === "href" ? href : null } : null };
const axios = (await import("axios")).default;
const sent = [];
axios.defaults.adapter = async (config) => { sent.push(axios.getUri(config)); return { data: {}, status: 200, statusText: "OK", headers: {}, config }; };
const out = {};
for (const file of ["data-service.ts", "assigned-service.ts", "table-service.ts", "agent-service.ts", "paged-service.ts"]) {
  const service = await import("./" + file);
  for (const name of Object.keys(service).sort()) {
    sent.length = 0;
    const own = { getChained: { id: process.argv[3] }, getDefaultedProperty: { picked: process.argv[3] } };
    try { await service[name](own[name] ?? process.argv[3]); } catch (e) { out[name] = "error: " + e.message; continue; }
    out[name] = sent.slice();
  }
}
console.log(JSON.stringify(out));
`
	if err := os.WriteFile(filepath.Join(run, "driver.mjs"), []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	exports := map[string]string{}
	for _, file := range []string{"src/data-service.ts", "src/assigned-service.ts", "src/table-service.ts", "src/agent-service.ts", "src/paged-service.ts"} {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if m := regexp.MustCompile(`^export const (\w+) =`).FindStringSubmatch(line); m != nil {
				exports[fmt.Sprintf("%s:%d", file, i+1)] = m[1]
			}
		}
	}
	readings := map[string]string{"none": "", "/": "", "/chat/": "/chat"}
	// Each export runs with the argument "ID-1", with "" and with "all"
	// (the text named compares with): a call with
	// several conditional alternatives (row UB-3) must send one of them
	// in every run and each of them in some run. The query axios appends
	// is no part of a template.
	arguments := []string{"ID-1", "", "all"}
	compared, disagreements := 0, 0
	for reading, prefix := range readings {
		reached := map[string]bool{}
		for _, argument := range arguments {
			cmd := exec.Command(node, "driver.mjs", reading, argument)
			cmd.Dir = run
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("node %s: %v\n%s", reading, err, output)
			}
			var sent map[string]any
			if err := json.Unmarshal(output, &sent); err != nil {
				t.Fatalf("node %s output: %v\n%s", reading, err, output)
			}
			for _, n := range snapshot.Nodes {
				if n.Kind != "client_call" || n.Span == nil || n.Attributes["status"] != "linked" {
					continue
				}
				name := exports[fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)]
				if name == "" {
					continue
				}
				urls, _ := sent[name].([]any)
				if len(urls) != 1 {
					t.Errorf("%s %s: sent %v", reading, name, sent[name])
					continue
				}
				url, _ := urls[0].(string)
				url, _, _ = strings.Cut(url, "?")
				base := ""
				if assumes, _ := n.Attributes["assumes"].([]any); slices.Contains(assumes, any(clients.AssumeDocumentBase)) {
					// Only a document base carries the reading's path.
					base = prefix
				}
				paths, _ := n.Attributes["paths"].([]any)
				var filled []string
				for _, p := range paths {
					template, _ := p.(map[string]any)["template"].(string)
					f := base + regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(template, argument)
					filled = append(filled, f)
					if f == url {
						reached[n.Identity+" "+template] = true
					}
				}
				if argument == "" && len(paths) == 1 && paths[0].(map[string]any)["conditional"] == true {
					// Row UB-3's one claimed branch of a passed value's
					// truth: the request of an empty value is not claimed.
					continue
				}
				compared++
				if !slices.Contains(filled, url) {
					disagreements++
					t.Errorf("%s %s(%q): axios sent %v, the templates give %v", reading, name, argument, url, filled)
				}
			}
		}
		for _, n := range snapshot.Nodes {
			if n.Kind != "client_call" || n.Span == nil || n.Attributes["status"] != "linked" || exports[fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)] == "" {
				continue
			}
			paths, _ := n.Attributes["paths"].([]any)
			for _, p := range paths {
				template, _ := p.(map[string]any)["template"].(string)
				if !reached[n.Identity+" "+template] {
					disagreements++
					t.Errorf("%s %s: alternative %s never sent", reading, n.Identity, template)
				}
			}
		}
	}
	t.Logf("axios oracle: %d linked calls compared over %d readings and %d arguments, %d disagreements", compared, len(readings), len(arguments), disagreements)
}
