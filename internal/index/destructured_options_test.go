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

// destructuredFixture is the fixture of the destructured options wrapper
// rows (docs/extract/clients.md, "Destructured options wrappers (T125
// DO)").
const destructuredFixture = "../../testdata/fixtures/client-destructured-options"

// destructuredExpected is the expected outcome of every fixture call: its
// row, method ("" for none), status and edge target ("" for none),
// independent of the golden. Every link is exact at 0.9.
func destructuredExpected() map[string]clientPrecisionWant {
	route := func(method string) string { return "route:backend.ts#" + method + "%20%2Ft125-do-items" }
	linked := func(row, method string) clientPrecisionWant {
		return clientPrecisionWant{row, method, "linked", route(method), 0.9}
	}
	dynamic := func(row string) clientPrecisionWant {
		return clientPrecisionWant{row: row, status: "dynamic"}
	}
	wrapper := func(row string) clientPrecisionWant {
		return clientPrecisionWant{row: row, status: "wrapper"}
	}
	return map[string]clientPrecisionWant{
		// The wrappers' own requests (rows DO-1 to DO-4 admit them).
		"api.ts:29": wrapper("DO-2"),
		"api.ts:46": wrapper("DO-1"),
		// A nested function with a const options object is no wrapper by
		// these rows; its callers' paths are read by row HP-1.
		"api.ts:39":     wrapper("DO-D"),
		"callers.ts:12": linked("DO-D", "GET"),
		"callers.ts:13": linked("DO-D", "POST"),
		// DO-1: no options (the default GET), POST with a body and the
		// computed CSRF header (DO-4) and the headers object (DO-3), a
		// shorthand data, DELETE with auth false, the CP-2 casing, an
		// undefined method (the default), the `??` fallback without a
		// default (GET) and with PATCH.
		"callers.ts:6":  linked("DO-1", "GET"),
		"callers.ts:7":  linked("DO-4", "POST"),
		"callers.ts:8":  linked("DO-3", "PUT"),
		"callers.ts:9":  linked("DO-2", "DELETE"),
		"callers.ts:10": linked("DO-1", "DELETE"),
		"callers.ts:11": linked("DO-1", "GET"),
		"callers.ts:14": linked("DO-1", "GET"),
		"callers.ts:15": linked("DO-1", "PATCH"),
		// A GET with a body (row FI-5: the Request constructor throws), a
		// null method (sent as written: no route serves it), an unknown
		// and a const options argument (unknown).
		"callers.ts:16": dynamic("DO-2"),
		"callers.ts:17": {"DO-1", "null", "unmatched", "", 0},
		"callers.ts:18": dynamic("DO-1"),
		"callers.ts:19": dynamic("DO-1"),
		// DO-D: a bare pattern source, a renamed element, a method write,
		// an else branch, a loop, an escape, a closure write, a write
		// after the fetch, and a computed key of a module let (DO-4 refuses
		// the whole init): no wrapper by these rows. The callers' paths are
		// read by row HP-1, their method where no write of it is possible.
		"refused.ts:9":  wrapper("DO-D"),
		"refused.ts:14": wrapper("DO-D"),
		"refused.ts:20": wrapper("DO-D"),
		"refused.ts:30": wrapper("DO-D"),
		"refused.ts:38": wrapper("DO-D"),
		"refused.ts:44": wrapper("DO-D"),
		"refused.ts:51": wrapper("DO-D"),
		"refused.ts:56": wrapper("DO-D"),
		"refused.ts:66": wrapper("DO-4"),
		"refused.ts:78": linked("DO-D", "POST"),
		"refused.ts:79": linked("DO-D", "POST"),
		"refused.ts:80": dynamic("DO-D"),
		"refused.ts:81": linked("DO-D", "POST"),
		"refused.ts:82": linked("DO-D", "PUT"),
		"refused.ts:83": linked("DO-D", "PUT"),
		"refused.ts:84": linked("DO-D", "PATCH"),
		"refused.ts:85": linked("DO-D", "PATCH"),
		"refused.ts:86": linked("DO-4", "DELETE"),
		// A headers object stored twice (DO-3 refuses it; row FI-13
		// then refuses the unknown headers).
		"refused.ts:75": wrapper("DO-3"),
		"refused.ts:87": dynamic("DO-3"),
	}
}

// TestDOContract checks the destructured options rows: the docs table
// and clients.DestructuredOptionsRows are 1:1, every row's branch
// reports, every fixture call has its expected outcome, the golden and
// the warm replay.
func TestDOContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	var rows []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| DO-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(rows, clients.DestructuredOptionsRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.DestructuredOptionsRows)
	}
	if last := clients.DestructuredOptionsRows[len(clients.DestructuredOptionsRows)-1]; last != "DO-D" {
		t.Errorf("the default branch must come last, got %s", last)
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(destructuredFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	tags := map[string]int{}
	clients.SetDestructuredTagHook(func(row string) { tags[row]++ })
	first, _, _ := emit(t, root, s, opt)
	clients.SetDestructuredTagHook(nil)
	for row := range tags {
		if !slices.Contains(clients.DestructuredOptionsRows, row) {
			t.Errorf("a branch reports %s, which is not a destructured options row", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, destructuredFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	expected := destructuredExpected()
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	covered, seen := map[string]bool{}, map[string]bool{}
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
	for _, row := range clients.DestructuredOptionsRows {
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("destructured options replay differs", summary, writes)
	}
}

// TestDONodeOracle runs the fixture's own functions in Node with the
// fetch init oracle harness (scripts/oracle/fetch_init_identifier.mjs:
// a stub fetch recording Node's `new Request(url, init).method`, or
// "throws") and checks that every method the index claims for a call is
// the one Node sends from it. Node from GRAPHVEIN_NODE or PATH (22.6 or
// later: type stripping); skipped without.
func TestDONodeOracle(t *testing.T) {
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(destructuredFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	files := []string{"api.ts", "callers.ts", "refused.ts"}
	run := t.TempDir()
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(data), "from './api'", "from './api.ts'")
		if err := os.WriteFile(filepath.Join(run, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	harness, err := filepath.Abs("../../scripts/oracle/fetch_init_identifier.mjs")
	if err != nil {
		t.Fatal(err)
	}
	// Each reading of the admin variable the fixture's fetchData reads.
	readings := [][]string{nil, {"T125_ADMIN_USERNAME=admin"}}
	byLine := map[string][]string{}
	for _, extra := range readings {
		cmd := exec.Command(node, append([]string{"--experimental-strip-types", "--no-warnings", harness, run}, files...)...)
		cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "T125_") }), extra...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("node oracle: %v", err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			line, found := strings.CutPrefix(line, "ORACLE ")
			if !found {
				continue
			}
			var f struct {
				Method string
				Lines  []string
			}
			if err := json.Unmarshal([]byte(line), &f); err != nil {
				t.Fatalf("oracle line %q: %v", line, err)
			}
			for _, at := range f.Lines {
				byLine[at] = append(byLine[at], f.Method)
			}
		}
	}
	checked, claims := 0, 0
	var disagreements []string
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.Attributes["library"] != "fetch" || n.Attributes["status"] == "wrapper" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		runs := byLine[key]
		method, claimed := n.Attributes["method"].(string)
		if len(runs) == 0 {
			if claimed {
				t.Errorf("%s: claims %s, but Node sent no request from it", key, method)
			}
			continue
		}
		checked++
		if claimed {
			claims++
		}
		for _, sent := range runs {
			if claimed && sent != method {
				disagreements = append(disagreements, fmt.Sprintf("%s: claims %s, Node %s", key, method, sent))
			}
		}
	}
	sort.Strings(disagreements)
	for _, d := range disagreements {
		t.Error(d)
	}
	if checked < 20 || claims < 9 {
		t.Errorf("the oracle checked %d fetch calls (%d claimed methods), want at least 20 (9)", checked, claims)
	}
	t.Logf("Node oracle: %d fetch calls checked, %d claimed methods, %d disagreements", checked, claims, len(disagreements))
}
