package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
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

const envBaseFixture = "../../testdata/fixtures/client-env-base-forms"

// envBaseWant is the expected outcome of one fixture call of the
// client-env-base-forms fixture: its row, status, edge target ("" for
// none) and base_expression, and whether its base removes a trailing
// slash (rows EB-3 and EB-4 over EB-3), independent of the golden.
type envBaseWant struct {
	row, status, target, expression string
	confidence                      float64
	trims                           bool
}

func envBaseExpected() map[string]envBaseWant {
	const get, jobs = "route:backend.ts#GET%20%2Fapi%2Feb", "route:backend.ts#POST%20%2Fapi%2Feb%2Fjobs"
	linked := func(row, target, expression string, trims bool) envBaseWant {
		return envBaseWant{row: row, status: "linked", target: target, expression: expression, confidence: clients.OpenBaseBand(), trims: trims}
	}
	dynamic := func(row string) envBaseWant { return envBaseWant{row: row, status: "dynamic"} }
	return map[string]envBaseWant{
		"chains.ts:2": linked("EB-2", get, `process.env.EB_A??process.env.EB_B??""`, false),
		"chains.ts:3": linked("EB-2", get, `process.env.EB_A||process.env.EB_B||"http://localhost:8080"`, false),
		"chains.ts:4": linked("EB-2", get, `process.env.EB_A??(process.env.EB_B??"")`, false),
		"chains.ts:5": linked("EB-3", get, `(process.env.EB_A??process.env.EB_B??"").replace(/\/$/,"")`, true),
		"chains.ts:6": linked("EB-3", get, `(process.env.EB_A??"").replace(/\/+$/g,"")`, true),
		"chains.ts:7": linked("EB-2", get, `import.meta.env.EB_A??process.env.EB_B??"https://[::1]:3000"`, false),
		"chains.ts:8": linked("EB-3", get, `(process.env.EB_A||process.env.EB_B||"").replace(/\/$/,"")`, true),
		// Refusals: an external, a path (T086 Revision 1), a trailing-slash
		// or a relative fallback; mixed operators; a non-member operand; no
		// literal fallback; other replace patterns, flags, replacements and
		// methods; a bare member's replace, optional or not.
		"chains.ts:10": dynamic("EB-D"),
		"chains.ts:11": dynamic("EB-D"),
		"chains.ts:12": dynamic("EB-D"),
		"chains.ts:13": dynamic("EB-D"),
		"chains.ts:14": dynamic("EB-D"),
		"chains.ts:15": dynamic("EB-D"),
		"chains.ts:16": dynamic("EB-D"),
		"chains.ts:17": dynamic("EB-D"),
		"chains.ts:18": dynamic("EB-D"),
		"chains.ts:19": dynamic("EB-D"),
		"chains.ts:20": dynamic("EB-D"),
		"chains.ts:21": dynamic("EB-D"),
		"chains.ts:22": dynamic("EB-D"),
		"chains.ts:23": dynamic("EB-D"),
		"chains.ts:24": dynamic("EB-D"),
		"chains.ts:25": dynamic("EB-D"),
		// A module const of an EB-3 form (the existing module-const rule).
		"locals.ts:3":  linked("EB-3", get, "MODULE_BASE", true),
		"locals.ts:6":  linked("EB-4", jobs, "base", true),
		"locals.ts:7":  linked("EB-4", get, "base", true),
		"locals.ts:11": linked("EB-4", get, "base", false),
		"locals.ts:15": linked("EB-4", get, "base", true),
		// let, a shadowing parameter, a path fallback, a use before the
		// declaration.
		"locals.ts:21": dynamic("EB-D"),
		"locals.ts:24": dynamic("EB-D"),
		"locals.ts:30": dynamic("EB-D"),
		"locals.ts:33": dynamic("EB-D"),
		// The dropped EB-1 form and a leading base before a port.
		"authority.ts:2": dynamic("EB-R1"),
		"authority.ts:3": dynamic("EB-R1"),
		"authority.ts:4": dynamic("EB-D"),
	}
}

// TestEBContract keeps the code table (clients.EnvBaseRows) and the table
// in docs/extract/clients.md ("Client env-base forms (T086)") 1:1, the
// default EB-D last, and checks every call of the client-env-base-forms
// fixture against its row (independent of the golden), the golden, that
// every row's branch reports, and the warm replay.
func TestEBContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "## Client env-base forms (T086)")
	if start < 0 {
		t.Fatal("no Client env-base forms section")
	}
	section := text[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| EB-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(rows, clients.EnvBaseRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.EnvBaseRows)
	}
	if n := strings.Count(text, "| EB-"); n != len(clients.EnvBaseRows) {
		t.Errorf("docs/extract/clients.md has %d EB rows, the code table %d", n, len(clients.EnvBaseRows))
	}
	if last := clients.EnvBaseRows[len(clients.EnvBaseRows)-1]; last != "EB-D" {
		t.Errorf("the default branch must come last, got %s", last)
	}

	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(envBaseFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	tags := map[string]int{}
	clients.SetEnvBaseTagHook(func(row string) { tags[row]++ })
	first, _, _ := emit(t, root, s, opt)
	clients.SetEnvBaseTagHook(nil)
	for row := range tags {
		if !slices.Contains(clients.EnvBaseRows, row) {
			t.Errorf("a branch reports %s, which is not an env-base row", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, envBaseFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	expected := envBaseExpected()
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
		if n.Attributes["status"] != w.status {
			t.Errorf("%s (%s): status %v, want %s", key, w.row, n.Attributes["status"], w.status)
		}
		if w.status == "linked" && (n.Attributes["base"] != "unresolved" || n.Attributes["base_expression"] != w.expression) {
			t.Errorf("%s (%s): base %v %q, want unresolved %q", key, w.row, n.Attributes["base"], n.Attributes["base_expression"], w.expression)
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
	for _, row := range clients.EnvBaseRows {
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("env-base replay differs", summary, writes)
	}
}

// envBaseFetch is one fetch the env-base Node oracle recorded.
type envBaseFetch struct {
	Reading map[string]*string
	URL     string
	Lines   []string
}

// TestEBNodeOracle runs the client-env-base-forms fixture's own functions
// in Node (scripts/oracle/env_base_forms.mjs) under every combination of
// its environment variables unset, empty, set to an origin and set to an
// origin with a trailing slash (docs/extract/clients.md, "Client env-base
// forms (T086)"). Every linked call's path must be its template under
// every reading and its request must stay on the page origin or a
// loopback host; the one stated assumption is the unresolved-base rule's
// base without a trailing slash, so a reading whose variable ends in a
// slash may double the slash only for a base without EB-3's removal
// (counted and logged). Node from GRAPHVEIN_NODE or PATH (22.6 or later:
// type stripping); skipped without.
func TestEBNodeOracle(t *testing.T) {
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(envBaseFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	run := t.TempDir()
	for _, name := range []string{"chains.ts", "locals.ts", "authority.ts"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(data), "import.meta.env", "process.env")
		if err := os.WriteFile(filepath.Join(run, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	harness, err := filepath.Abs("../../scripts/oracle/env_base_forms.mjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "--experimental-strip-types", "--no-warnings", harness, run)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "EB_A=") || strings.HasPrefix(v, "EB_B=") })
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node oracle: %v", err)
	}
	byLine := map[string][]envBaseFetch{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line, found := strings.CutPrefix(line, "ORACLE ")
		if !found {
			continue
		}
		var f envBaseFetch
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("oracle line %q: %v", line, err)
		}
		for _, at := range f.Lines {
			byLine[at] = append(byLine[at], f)
		}
	}
	expected := envBaseExpected()
	checked, readings, assumed, refusedDiffer := 0, 0, 0, 0
	var disagreements []string
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		runs := byLine[key]
		if len(runs) == 0 {
			continue
		}
		paths, _ := n.Attributes["paths"].([]any)
		if n.Attributes["status"] != "linked" {
			// A refused call: count the readings whose path differs from
			// the call's literal suffix (why no tier holds), for the log.
			for _, f := range runs {
				if sent, err := url.Parse(f.URL); err != nil || sent.Path != "/api/eb" {
					refusedDiffer++
				}
			}
			continue
		}
		checked++
		for _, f := range runs {
			readings++
			sent, err := url.Parse(f.URL)
			if err != nil {
				disagreements = append(disagreements, fmt.Sprintf("%s: Node URL %q", key, f.URL))
				continue
			}
			slashed := false
			for _, v := range f.Reading {
				slashed = slashed || v != nil && strings.HasSuffix(*v, "/")
			}
			for _, p := range paths {
				entry, _ := p.(map[string]any)
				template, _ := entry["template"].(string)
				switch {
				case sent.Path == template:
				case slashed && !expected[key].trims && sent.Path == "/"+template:
					// The unresolved-base rule's assumption: a base
					// without a trailing slash.
					assumed++
				default:
					disagreements = append(disagreements, fmt.Sprintf("%s: path %s, Node %s with %v", key, template, sent.Path, envBaseReading(f.Reading)))
				}
			}
			local := sent.Host == "page.example" || sent.Hostname() == "localhost" || sent.Hostname() == "127.0.0.1" || sent.Hostname() == "::1"
			if !local {
				disagreements = append(disagreements, fmt.Sprintf("%s: environment base links, Node sends to %s with %v", key, sent.Host, envBaseReading(f.Reading)))
			}
		}
	}
	sort.Strings(disagreements)
	for _, d := range disagreements {
		t.Error(d)
	}
	if checked < 12 || readings < 12*16 {
		t.Errorf("the oracle checked %d linked calls in %d readings, want at least 12 in 192", checked, readings)
	}
	t.Logf("env-base Node oracle: %d linked calls, %d readings, %d disagreements; %d readings under the no-trailing-slash assumption; %d refused-call readings whose path differs from /api/eb", checked, readings, len(disagreements), assumed, refusedDiffer)
}

func envBaseReading(reading map[string]*string) string {
	var parts []string
	for _, name := range []string{"EB_A", "EB_B"} {
		if v := reading[name]; v == nil {
			parts = append(parts, name+" unset")
		} else {
			parts = append(parts, fmt.Sprintf("%s=%q", name, *v))
		}
	}
	return strings.Join(parts, ", ")
}
