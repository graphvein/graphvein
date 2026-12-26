package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// qmDocRows returns the rows of the "Query-only changes keep the path
// (T087 QM)" table in docs/extract/clients.md and the count of QM rows in
// the whole file.
func qmDocRows(t *testing.T) ([]string, int) {
	t.Helper()
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "## Query-only changes keep the path (T087 QM)")
	if start < 0 {
		t.Fatal("no Query-only changes keep the path section")
	}
	section := text[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| QM-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	return rows, strings.Count(text, "| QM-")
}

// qmWant is the expected outcome of one client-url-incremental fixture
// call: its row, method attribute ("" for none), status, and the path of
// its one route edge ("" for none) with its confidence.
type qmWant struct {
	row, method, status, target string
	confidence                  float64
}

func qmExpected() map[string]qmWant {
	route := func(method, path string) string {
		return "route:backend.ts#" + method + "%20" + strings.ReplaceAll(strings.ReplaceAll(path, "/", "%2F"), ":", "%3A")
	}
	linked := func(row, method, path string, confidence float64) qmWant {
		return qmWant{row, method, "linked", route(method, path), confidence}
	}
	dynamic := func(row string) qmWant { return qmWant{row: row, method: "GET", status: "dynamic"} }
	// refused is a dynamic call whose input is not proven a URL string:
	// row FI-19 (T111 Revision 4) refuses its default GET.
	refused := func(row string) qmWant { return qmWant{row: row, status: "dynamic"} }
	return map[string]qmWant{
		// QM-1: appending writes keep the initializer's path; any other
		// write, a loop or closure write, a write after the call, `var`
		// and a read from a nested function refuse.
		"lets.ts:12": linked("QM-1", "GET", "/t087/items", 0.9),
		"lets.ts:19": linked("QM-1", "GET", "/t087/users", 0.9),
		"lets.ts:29": linked("QM-1", "POST", "/t087/build/:id/flow", 0.9),
		"lets.ts:34": linked("QM-1", "GET", "/t087/items", 0.9),
		// A `let` never written stays unread, as before.
		"lets.ts:38": refused("QM-D"),
		"lets.ts:43": refused("QM-D"),
		"lets.ts:48": refused("QM-D"),
		"lets.ts:53": refused("QM-D"),
		"lets.ts:60": refused("QM-D"),
		"lets.ts:66": refused("QM-D"),
		"lets.ts:71": refused("QM-D"),
		"lets.ts:76": refused("QM-D"),
		"lets.ts:83": refused("QM-D"),
		"lets.ts:88": refused("QM-D"),
		"lets.ts:94": refused("QM-D"),
		"lets.ts:99": refused("QM-D"),
		// QM-2: query-suffix helpers, the two-level chain through a
		// default import included; other return shapes, written or
		// shadowed parameters and a fall-through end refuse.
		"helpers.ts:48": linked("QM-2", "GET", "/t087/flows", 0.9),
		"helpers.ts:51": linked("QM-2", "GET", "/t087/flows", 0.9),
		"helpers.ts:56": linked("QM-2", "GET", "/t087/projects/:id", 0.9),
		"helpers.ts:59": linked("QM-2", "GET", "/t087/flows", 0.9),
		"helpers.ts:62": linked("QM-2", "GET", "/t087/items", 0.9),
		"helpers.ts:65": linked("QM-2", "GET", "/t087/items", 0.9),
		"helpers.ts:68": refused("QM-D"),
		"helpers.ts:71": refused("QM-D"),
		"helpers.ts:74": refused("QM-D"),
		"helpers.ts:77": refused("QM-D"),
		"helpers.ts:80": refused("QM-D"),
		"helpers.ts:83": refused("QM-D"),
		// QM-3 and QM-4: page-origin URL objects with query and fragment
		// statements; the axios baseURL '/backend' does not apply.
		"urls.ts:13": linked("QM-3", "GET", "/t087/memories", 0.9),
		"urls.ts:19": linked("QM-3", "GET", "/t087/memories/:id/messages", 0.9),
		"urls.ts:25": linked("QM-3", "POST", "/t087/hide", 0.9),
		// The owncast form: QM-3 reads the path, T085 FI-2 the method
		// from the local options const (joint since the S41 integration).
		"urls.ts:36": linked("QM-3", "POST", "/t087/hide", 0.9),
		"urls.ts:44": linked("QM-4", "GET", "/t087/items", 0.9),
		"urls.ts:49": linked("QM-4", "GET", "/t087/items", 0.7),
		"urls.ts:53": linked("QM-3", "GET", "/t087/items", 0.9),
		"urls.ts:57": refused("QM-D"),
		"urls.ts:61": refused("QM-D"),
		"urls.ts:65": refused("QM-D"),
		"urls.ts:69": refused("QM-D"),
		"urls.ts:73": refused("QM-D"),
		"urls.ts:78": refused("QM-D"),
		"urls.ts:83": refused("QM-D"),
		"urls.ts:89": refused("QM-D"),
		"urls.ts:95": refused("QM-D"),
		"urls.ts:99": refused("QM-D"),
		// Text before a page-origin URL: an unknown piece, as before.
		"urls.ts:105": {row: "QM-D", method: "GET", status: "unmatched"},
		// A bound `window`: the URL-object rule reads the object's
		// literal origin, as before (no page origin).
		"shadow.ts:5": linked("QM-D", "GET", "/t087/items", 0.7),
		// QM-5: the poll wrapper and its invocations, direct and through
		// a forwarding wrapper; other suffixes stay requests.
		"poll.ts:6":  {row: "QM-5", method: "GET", status: "wrapper"},
		"poll.ts:14": {row: "QM-5", method: "GET", status: "wrapper"},
		"poll.ts:19": linked("QM-5", "GET", "/t087/events/:id", 0.9),
		"poll.ts:21": linked("QM-5", "GET", "/t087/events/:id", 0.9),
		// Read by the handed path rows (HP-1): the path is the caller's.
		"poll.ts:24": {row: "QM-D", method: "GET", status: "wrapper"},
		"poll.ts:27": {row: "QM-D", method: "GET", status: "wrapper"},
		"poll.ts:30": linked("QM-D", "GET", "/t087/items/x", 0.9),
		"poll.ts:31": linked("QM-D", "GET", "/t087/items", 0.9),
		// A parameter after a literal prefix is a resource path: the
		// request stays, its invocation gives no call (as before).
		"poll.ts:34": linked("QM-D", "GET", "/t087/projects/:id", 0.9),
		// QM-4 (T093): text appended after a query or fragment statement
		// that does not start with `?` or `#` is no path.
		"extend.ts:4":  dynamic("QM-4"),
		"extend.ts:5":  dynamic("QM-4"),
		"extend.ts:6":  dynamic("QM-4"),
		"extend.ts:7":  dynamic("QM-4"),
		"extend.ts:8":  dynamic("QM-4"),
		"extend.ts:9":  linked("QM-4", "GET", "/t087/items", 0.9),
		"extend.ts:10": linked("QM-4", "GET", "/t087/items", 0.9),
		"extend.ts:11": linked("QM-3", "GET", "/t087/items/x", 0.9),
		// The executable helper reading (T093): refused for a reassigned
		// helper (a function declaration, a live export), a parameter
		// written in a default, a body that can fall through.
		"exec.ts:4":     linked("QM-D", "GET", "/t087/items/x", 0.9),
		"exec.ts:7":     refused("QM-D"),
		"exec.ts:9":     refused("QM-D"),
		"exec.ts:11":    refused("QM-D"),
		"exec.ts:13":    linked("QM-D", "GET", "/t087/items/x", 0.9),
		"exec-use.ts:4": refused("QM-D"),
	}
}

// TestQMContract keeps the code table (clients.IncrementalURLRows) and the
// `client-url-incremental` table in docs/extract/clients.md 1:1, the
// default QM-D last.
func TestQMContract(t *testing.T) {
	rows, count := qmDocRows(t)
	if !slices.Equal(rows, clients.IncrementalURLRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.IncrementalURLRows)
	}
	if count != len(clients.IncrementalURLRows) {
		t.Errorf("docs/extract/clients.md has %d QM rows, the code table %d", count, len(clients.IncrementalURLRows))
	}
	if last := clients.IncrementalURLRows[len(clients.IncrementalURLRows)-1]; last != "QM-D" {
		t.Errorf("the default branch must come last, got %s", last)
	}

	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/client-url-incremental")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	var first []byte
	tags := map[string]int{}
	clients.SetIncrementalTagHook(func(row string) { tags[row]++ })
	first, _, _ = emit(t, root, s, opt)
	clients.SetIncrementalTagHook(nil)
	for row := range tags {
		if !slices.Contains(clients.IncrementalURLRows, row) {
			t.Errorf("a branch reports %s, which is not a QM row", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, "../../testdata/fixtures/client-url-incremental.golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	expected := qmExpected()
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	covered := map[string]bool{}
	seen := map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		w, ok := expected[key]
		if !ok {
			t.Errorf("%s: call without a row (%s) %v", key, n.Identity, n.Attributes["status"])
			continue
		}
		seen[key] = true
		covered[w.row] = true
		method, _ := n.Attributes["method"].(string)
		if method != w.method || n.Attributes["status"] != w.status {
			t.Errorf("%s (%s): method %q status %v, want %q %s", key, w.row, method, n.Attributes["status"], w.method, w.status)
		}
		got, confidence := "", 0.0
		if len(edges[n.Identity]) == 1 {
			got, confidence = edges[n.Identity][0].Target, edges[n.Identity][0].Confidence
		}
		if len(edges[n.Identity]) > 1 || got != w.target || confidence != w.confidence {
			t.Errorf("%s (%s): edges %+v, want %s at %v", key, w.row, edges[n.Identity], w.target, w.confidence)
		}
	}
	for key := range expected {
		if !seen[key] {
			t.Errorf("%s: expected call missing", key)
		}
	}
	for _, row := range clients.IncrementalURLRows {
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("client-url-incremental replay differs", summary, writes)
	}
}

// qmOracleRequest is one request the Node oracle recorded.
type qmOracleRequest struct {
	Function, URL, Method string
	Lines                 []string
}

// TestQMNodeOracle runs the client-url-incremental fixture's own functions
// in Node (scripts/oracle/client_incremental.mjs) with a stub fetch and a
// stub axios (axios's own rule: an absolute URL ignores baseURL, a relative
// one is joined to it) on a page at http://page.example/app/, and checks
// that every linked call's path templates match the WHATWG URL path Node
// builds (a `{name}` segment matches any one segment), and that a linked
// call without an origin is sent to the page's own origin. Node from
// GRAPHVEIN_NODE or PATH (22.6 or later: type stripping); skipped without.
func TestQMNodeOracle(t *testing.T) {
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/client-url-incremental")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	// Prepare a copy Node can run: .ts import specifiers, and the axios
	// import replaced by the harness's stub on the same line.
	run := t.TempDir()
	files := []string{"create-query-param-string.ts", "lets.ts", "helpers.ts", "urls.ts", "shadow.ts", "poll.ts", "extend.ts", "exec.ts", "exec-use.ts"}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(data), "from './create-query-param-string'", "from './create-query-param-string.ts'")
		text = strings.ReplaceAll(text, "from './exec'", "from './exec.ts'")
		text = strings.ReplaceAll(text, "import axios from 'axios';", "const axios = globalThis.oracleAxios;")
		if err := os.WriteFile(filepath.Join(run, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	harness, err := filepath.Abs("../../scripts/oracle/client_incremental.mjs")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, "--experimental-strip-types", "--no-warnings", harness, run).Output()
	if err != nil {
		t.Fatalf("node oracle: %v", err)
	}
	byLine := map[string][]qmOracleRequest{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line, found := strings.CutPrefix(line, "ORACLE ")
		if !found {
			continue
		}
		var f qmOracleRequest
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("oracle line %q: %v", line, err)
		}
		for _, at := range f.Lines {
			byLine[at] = append(byLine[at], f)
		}
	}
	match := func(template, path string) bool {
		a, b := strings.Split(template, "/"), strings.Split(path, "/")
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] && !(strings.HasPrefix(a[i], "{") && strings.HasSuffix(a[i], "}") && b[i] != "") {
				return false
			}
		}
		return true
	}
	checked := 0
	var disagreements []string
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.Attributes["status"] == "wrapper" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		runs := byLine[key]
		if len(runs) == 0 {
			t.Errorf("%s: Node made no request", key)
			continue
		}
		checked++
		paths, _ := n.Attributes["paths"].([]any)
		for _, f := range runs {
			sent, err := parseOracleURL(f.URL)
			if err != nil {
				t.Fatal(err)
			}
			if method, _ := n.Attributes["method"].(string); n.Attributes["status"] == "linked" && method != f.Method {
				disagreements = append(disagreements, fmt.Sprintf("%s: method %s, Node %s", key, method, f.Method))
			}
			for _, p := range paths {
				entry, _ := p.(map[string]any)
				template, ok := entry["template"].(string)
				if !ok || n.Attributes["status"] != "linked" {
					continue
				}
				if !match(template, sent.path) {
					disagreements = append(disagreements, fmt.Sprintf("%s: path %s, Node %s", key, template, sent.path))
				}
				origin, _ := entry["origin"].(string)
				if origin == "" {
					origin = "http://page.example"
				}
				if sent.origin != origin {
					disagreements = append(disagreements, fmt.Sprintf("%s: origin %s, Node sends to %s", key, origin, sent.origin))
				}
			}
		}
	}
	sort.Strings(disagreements)
	for _, d := range disagreements {
		t.Error(d)
	}
	if checked < 66 {
		t.Errorf("the oracle checked %d calls, want at least 66", checked)
	}
	t.Logf("Node oracle: %d calls checked, %d disagreements", checked, len(disagreements))
}

// oracleURL is the origin and path of a URL Node printed.
type oracleURL struct{ origin, path string }

func parseOracleURL(s string) (oracleURL, error) {
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		return oracleURL{}, fmt.Errorf("not an absolute URL: %q", s)
	}
	host, path, _ := strings.Cut(rest, "/")
	path = "/" + path
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	return oracleURL{origin: scheme + "://" + host, path: path}, nil
}
