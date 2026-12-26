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

// clientPrecisionTags collects the rows the client precision branches
// report (clients.SetClientPrecisionTagHook) while fn runs, and fails the
// test for a tag that is no row of clients.ClientPrecisionRows.
func clientPrecisionTags(t *testing.T, fn func()) map[string]int {
	t.Helper()
	tags := map[string]int{}
	clients.SetClientPrecisionTagHook(func(row string) { tags[row]++ })
	defer clients.SetClientPrecisionTagHook(nil)
	fn()
	for row := range tags {
		if !slices.Contains(clients.ClientPrecisionRows, row) {
			t.Errorf("a branch reports %s, which is not a client precision row", row)
		}
	}
	return tags
}

// clientPrecisionWant is the expected outcome of one fixture call: its
// row, method attribute ("" for none), status and edge target ("" for
// none), independent of the golden.
type clientPrecisionWant struct {
	row, method, status, target string
	confidence                  float64
}

func clientPrecisionExpected() map[string]clientPrecisionWant {
	const items, anyRoute, env = "route:backend.ts#%s%%20%%2Ft081-items", "route:backend.ts#ANY%20%2Ft081-any", "route:backend.ts#GET%20%2Ft081-env"
	route := func(method string) string { return fmt.Sprintf(items, method) }
	const urlA = "route:backend.ts#GET%20%2Ft081-url%2Fa"
	linked := func(row, method, target string, confidence float64) clientPrecisionWant {
		return clientPrecisionWant{row, method, "linked", target, confidence}
	}
	// A dynamic call with no method ("") has an input not proven a URL
	// string: row FI-19 (T111 Revision 4) refuses its default GET.
	dynamic := func(row, method string) clientPrecisionWant {
		return clientPrecisionWant{row: row, method: method, status: "dynamic"}
	}
	return map[string]clientPrecisionWant{
		// CP-1: an object only spread and read keeps its method; any
		// other reference (a write, an alias, a member call, an
		// Object.assign or other call argument, a later closure, an
		// importer's write of an exported object) makes it unknown.
		"spread.ts:5":  linked("CP-U", "POST", route("POST"), 0.9),
		"spread.ts:6":  dynamic("CP-1", ""),
		"spread.ts:10": dynamic("CP-1", ""),
		"spread.ts:16": dynamic("CP-1", ""),
		"spread.ts:21": dynamic("CP-1", ""),
		"spread.ts:26": dynamic("CP-1", ""),
		"spread.ts:31": dynamic("CP-1", ""),
		"spread.ts:35": dynamic("CP-1", ""),
		// A later own method replaces the unknown spread; since T096 the
		// spread may still supply a member that makes the Request
		// constructor throw (row FI-6 of "Fetch init members"): dynamic.
		"spread.ts:42": dynamic("CP-U", ""),
		// The init argument of a direct fetch is no escape; since T085 the
		// local const init itself is read (row FI-2 of "Fetch init
		// identifier"), so the direct call links too.
		"spread.ts:46": linked("CP-U", "PUT", route("PUT"), 0.9),
		"spread.ts:47": linked("CP-U", "PUT", route("PUT"), 0.9),
		"spread.ts:49": linked("CP-U", "PUT", route("PUT"), 0.9),
		"spread.ts:53": dynamic("CP-1", ""),
		"spread.ts:55": {row: "CP-U", status: "wrapper"},
		"spread.ts:59": dynamic("CP-1", ""),
		// CP-2 and CP-3: the six methods are upper-cased, others kept as
		// written and never matched; forbidden or invalid methods throw.
		"methods.ts:3":  linked("CP-U", "POST", route("POST"), 0.9),
		"methods.ts:4":  linked("CP-U", "DELETE", route("DELETE"), 0.9),
		"methods.ts:5":  {row: "CP-3", method: "patch", status: "unmatched"},
		"methods.ts:6":  {row: "CP-3", method: "Patch", status: "unmatched"},
		"methods.ts:7":  {row: "CP-3", method: "patch", status: "unmatched"},
		"methods.ts:8":  linked("CP-U", "PATCH", route("PATCH"), 0.9),
		"methods.ts:9":  linked("CP-U", "PROPFIND", anyRoute, 0.9),
		"methods.ts:10": dynamic("CP-2", ""),
		"methods.ts:11": dynamic("CP-2", ""),
		"methods.ts:12": dynamic("CP-2", ""),
		"methods.ts:13": dynamic("CP-2", ""),
		"methods.ts:14": {row: "CP-3", method: "null", status: "unmatched"},
		// Axios upper-cases every method itself.
		"methods.ts:15": linked("CP-U", "PATCH", route("PATCH"), 0.9),
		// CP-3 (T093): Node's llhttp answers an upper-case method outside
		// its list with 400 before Express runs, its ANY routes included.
		"methods.ts:17": {row: "CP-3", method: "FROB", status: "unmatched"},
		"methods.ts:18": linked("CP-U", "QUERY", anyRoute, 0.9),
		"methods.ts:19": {row: "CP-3", method: "DESCRIBE", status: "unmatched"},
		"methods.ts:20": {row: "CP-3", method: "PRI", status: "unmatched"},
		"methods.ts:21": linked("CP-U", "M-SEARCH", anyRoute, 0.9),
		// CP-7 (T093): a parameter, for head or catch pattern name
		// shadows the module binding of the name; its value is unknown.
		"patterns.ts:4":  dynamic("CP-7", ""),
		"patterns.ts:5":  dynamic("CP-7", ""),
		"patterns.ts:6":  dynamic("CP-7", ""),
		"patterns.ts:7":  dynamic("CP-7", ""),
		"patterns.ts:8":  dynamic("CP-7", ""),
		"patterns.ts:9":  dynamic("CP-7", ""),
		"patterns.ts:10": dynamic("CP-7", ""),
		"patterns.ts:11": dynamic("CP-7", ""),
		"patterns.ts:12": dynamic("CP-7", ""),
		"patterns.ts:13": dynamic("CP-7", ""),
		"patterns.ts:14": dynamic("CP-7", ""),
		"patterns.ts:16": dynamic("CP-7", ""),
		"patterns.ts:18": dynamic("CP-7", "POST"),
		// The module bindings themselves are still read.
		"patterns.ts:19": linked("CP-U", "PUT", route("PUT"), 0.9),
		"patterns.js:4":  dynamic("CP-7", ""),
		"patterns.js:6":  dynamic("CP-7", ""),
		"patterns.js:7":  dynamic("CP-7", ""),
		"patterns.js:9":  dynamic("CP-7", ""),
		"patterns.js:10": linked("CP-U", "PUT", route("PUT"), 0.9),
		// CP-8 (T093): importer.ts writes URLS.a, and NS.a through a
		// namespace import (which may write any export of ns.ts).
		"spread.ts:63": dynamic("CP-8", ""),
		"ns.ts:4":      dynamic("CP-8", ""),
		"ns.ts:6":      dynamic("CP-8", ""),
		// CP-5: "" or a loopback origin stays an environment base.
		"env.ts:4": linked("CP-U", "GET", env, clients.OpenBaseBand()),
		// A path fallback (T086 Revision 1): with the variable unset
		// Node sends /base/t081-env, so no tier proves the path.
		"env.ts:5":  dynamic("CP-5", "GET"),
		"env.ts:6":  linked("CP-U", "GET", env, clients.OpenBaseBand()),
		"env.ts:7":  linked("CP-U", "GET", env, clients.OpenBaseBand()),
		"env.ts:8":  linked("CP-U", "GET", env, clients.OpenBaseBand()),
		"env.ts:9":  linked("CP-U", "GET", env, clients.OpenBaseBand()),
		"env.ts:10": dynamic("CP-5", "GET"),
		"env.ts:11": dynamic("CP-5", "GET"),
		"env.ts:12": dynamic("CP-5", "GET"),
		"env.ts:13": dynamic("CP-5", "GET"),
		"env.ts:14": dynamic("CP-5", "GET"),
		// CP-4: URL-object proofs read every reference of the block.
		"urls.ts:4":  linked("CP-U", "GET", urlA, 0.7),
		"urls.ts:9":  dynamic("CP-4", ""),
		"urls.ts:16": dynamic("CP-4", ""),
		"urls.ts:24": dynamic("CP-4", ""),
		"urls.ts:28": dynamic("CP-4", ""),
		"urls.ts:33": dynamic("CP-4", ""),
		"urls.ts:36": linked("CP-U", "GET", urlA, 0.7),
		// A second use stays dynamic (an earlier reference; unchanged).
		"urls.ts:37": dynamic("CP-U", ""),
		// A parameter of the same name in another function is another binding.
		"urls.ts:41": linked("CP-U", "GET", urlA, 0.7),
		"urls.ts:49": linked("CP-U", "GET", urlA, 0.7),
		"urls.ts:53": dynamic("CP-4", ""),
		// CP-6: a const without an initializer is ambient; its value is
		// defined elsewhere, so it is unknown, never undefined (GET).
		"ambient.ts:11": dynamic("CP-6", ""),
		"ambient.ts:12": dynamic("CP-6", ""),
		// declare let/var: mutable, already unknown.
		"ambient.ts:13": dynamic("CP-U", ""),
		"ambient.ts:14": dynamic("CP-U", ""),
		// An `export declare const` of a .d.ts file, imported.
		"ambient.ts:15": dynamic("CP-6", ""),
		// declare module and declare global members: no binding.
		"ambient.ts:16": dynamic("CP-U", ""),
		"ambient.ts:17": dynamic("CP-U", ""),
		// An ambient spread source may hold any method.
		"ambient.ts:18": dynamic("CP-6", ""),
		"ambient.ts:19": dynamic("CP-6", ""),
		// A later own method replaces whatever the spread held; since
		// T096 the spread may still supply a throwing init member (row
		// FI-6 of "Fetch init members"): dynamic.
		"ambient.ts:20": dynamic("CP-U", ""),
		// An ambient base is a leading dynamic piece (no "/undefined").
		"ambient.ts:21": dynamic("CP-6", "GET"),
		"ambient.ts:22": dynamic("CP-6", "GET"),
		"ambient.ts:23": dynamic("CP-6", "GET"),
		// Through a local const, and as a T085 FI-2 init member.
		"ambient.ts:27": dynamic("CP-6", ""),
		"ambient.ts:29": dynamic("CP-6", ""),
		"ambient.ts:31": dynamic("CP-6", "GET"),
		// CP-9 (T094): a nested object an alias of a member (or of a
		// spread copy) may write is unknown below its path.
		"escape.ts:10": dynamic("CP-9", ""),
		"escape.ts:16": dynamic("CP-9", ""),
		"escape.ts:22": dynamic("CP-9", ""),
		"escape.ts:28": dynamic("CP-9", ""),
		// `const { inner } = O` stores O itself: already row CP-1.
		"escape.ts:34": dynamic("CP-1", ""),
		"escape.ts:40": dynamic("CP-9", ""),
		"escape.ts:46": dynamic("CP-9", ""),
		"escape.ts:53": dynamic("CP-9", ""),
		// A primitive alias, a member alias only read, an alias only
		// passed to fetch: no alias can write what fetch reads. At :60
		// the headers alias `h` is also passed to console.log, a call row
		// CP-1 does not admit, so row FI-13 refuses it as the headers
		// value (T111 Revision 1); :103 is the same function without the
		// headers member.
		"escape.ts:60":  dynamic("CP-1", ""),
		"escape.ts:103": linked("CP-U", "POST", route("POST"), 0.9),
		"escape.ts:66":  linked("CP-U", "PUT", route("PUT"), 0.9),
		// CP-11 (T094): the URL evaluator reads the in-file escapes.
		"escape.ts:72": dynamic("CP-11", ""),
		"escape.ts:77": dynamic("CP-11", ""),
		"escape.ts:82": dynamic("CP-11", ""),
		"escape.ts:86": dynamic("CP-11", ""),
		// An object with a method is no evaluated value (unchanged).
		"escape.ts:89": dynamic("CP-U", ""),
		"escape.ts:93": dynamic("CP-9", ""),
		// Export forms are no leak: importers' writes are row CP-8.
		"escape.ts:95":  linked("CP-U", "GET", route("GET"), 0.9),
		"escape.ts:98":  linked("CP-U", "GET", route("GET"), 0.9),
		"escape.ts:100": dynamic("CP-11", ""),
		"escape.ts:101": dynamic("CP-11", ""),
		"escape.ts:102": linked("CP-U", "GET", route("GET"), 0.9),
		// CP-10 (T094): eval, the Function constructor and with make
		// every binding of their file unknown.
		"evaluated.ts:6":    dynamic("CP-10", ""),
		"evaluated.ts:8":    dynamic("CP-10", ""),
		"evaluated.ts:9":    dynamic("CP-10", ""),
		"constructed.ts:6":  dynamic("CP-10", ""),
		"constructed.ts:10": dynamic("CP-10", ""),
		"sloppy.cjs:6":      dynamic("CP-10", ""),
		"sloppy.cjs:7":      dynamic("CP-10", ""),
		"sloppy.cjs:8":      dynamic("CP-10", ""),
		// CP-10 (T094 revision 1): a timer argument not proven a function.
		"timers.ts:6":         dynamic("CP-10", ""),
		"timers-unknown.ts:5": dynamic("CP-10", ""),
		"timers-safe.ts:9":    linked("CP-U", "POST", route("POST"), 0.9),
		"timers-safe.ts:13":   linked("CP-U", "POST", route("POST"), 0.9),
		"timers-written.ts:6": dynamic("CP-10", ""),
		// CP-12 (T121): a URL piece that is a parameter of its function,
		// whose callers pass literals another route takes (`search`) or
		// that hold `/` (`user/search`, `a/b`): not linked to the
		// parameter route. A literal the parameter route takes keeps it.
		"params.ts:5":  {row: "CP-12", method: "GET", status: "ambiguous"},
		"params.ts:14": {row: "CP-12", method: "GET", status: "ambiguous"},
		"params.ts:22": linked("CP-U", "GET", "route:backend.ts#GET%20%2Ft121%2Ffiles%2F%3Aid%2Fmeta", 0.9),
		"params.ts:26": {row: "CP-12", method: "GET", status: "unmatched"},
		// CP-8 (T094 revision 1): escape-importer.ts passes PASSED and
		// shared.VIA_NS to a call, aliases and writes ALIASED.inner, and
		// passes the object PLAIN.inner to console.log; the string PLAIN.u
		// passed or member-called is read as before.
		"shared.ts:9":  dynamic("CP-8", ""),
		"shared.ts:10": dynamic("CP-8", ""),
		"shared.ts:11": linked("CP-U", "GET", route("GET"), 0.9),
		"shared.ts:12": dynamic("CP-8", ""),
		"shared.ts:13": dynamic("CP-U", ""),
		"shared.ts:14": dynamic("CP-8", ""),
		"shared.ts:15": linked("CP-U", "GET", route("GET"), 0.9),
		// A primitive the importer passes to a call is read as before.
		"shared.ts:17": linked("CP-U", "GET", route("GET"), 0.9),
	}
}

// TestClientPrecisionContract keeps the code table
// (clients.ClientPrecisionRows) and the table in docs/extract/clients.md
// ("Client precision corrections (T081)") 1:1, the default CP-U last, and
// checks every call of the client-precision-u0 fixture against its row
// (independent of the golden), the golden of its nodes, edges and
// diagnostics, that every row's branch reports, and the warm replay.
func TestClientPrecisionContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "## Client precision corrections (T081)")
	if start < 0 {
		t.Fatal("no Client precision corrections section")
	}
	section := text[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| CP-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(rows, clients.ClientPrecisionRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.ClientPrecisionRows)
	}
	if n := strings.Count(text, "| CP-"); n != len(clients.ClientPrecisionRows) {
		t.Errorf("docs/extract/clients.md has %d CP rows, the code table %d", n, len(clients.ClientPrecisionRows))
	}
	if last := clients.ClientPrecisionRows[len(clients.ClientPrecisionRows)-1]; last != "CP-U" {
		t.Errorf("the default branch must come last, got %s", last)
	}

	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/client-precision-u0")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	var first []byte
	tags := clientPrecisionTags(t, func() { first, _, _ = emit(t, root, s, opt) })
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, "../../testdata/fixtures/client-precision-u0.golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	expected := clientPrecisionExpected()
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
	for _, row := range clients.ClientPrecisionRows {
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("client precision replay differs", summary, writes)
	}
}

// oracleFetch is one fetch the Node oracle recorded.
type oracleFetch struct {
	Function, Method, URL string
	Lines                 []string
}

// TestClientPrecisionNodeOracle runs the fixture's own functions in Node
// (scripts/oracle/client_precision.mjs) with a stub fetch that records
// Node's `new Request(url, init).method` and the WHATWG URL of each call
// (docs/extract/clients.md, "Client precision corrections (T081)"). Every
// method the index claims must be the one Node sends, every forbidden or
// invalid method must be unknown, every linked call's path and origin must
// be the URL Node builds, and an environment base linked without an origin
// must be same-origin or loopback when the variable is unset. Node from
// GRAPHVEIN_NODE or PATH (22.6 or later: type stripping); skipped without.
func TestClientPrecisionNodeOracle(t *testing.T) {
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/client-precision-u0")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	// Prepare a copy Node can run: .ts import specifiers, import.meta.env
	// read as process.env, the axios call (no fetch) removed.
	run := t.TempDir()
	for _, name := range []string{"importer.ts", "spread.ts", "methods.ts", "env.ts", "urls.ts", "ns.ts", "patterns.ts", "table.ts", "escape.ts", "evaluated.ts", "constructed.ts", "sloppy.cjs", "escape-importer.ts", "shared.ts", "timers.ts", "timers-safe.ts", "timers-unknown.ts", "timers-written.ts", "params.ts", "params-base.ts"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(data), "from './spread'", "from './spread.ts'")
		text = strings.ReplaceAll(text, "from './ns'", "from './ns.ts'")
		text = strings.ReplaceAll(text, "from './table'", "from './table.ts'")
		text = strings.ReplaceAll(text, "from './shared'", "from './shared.ts'")
		text = strings.ReplaceAll(text, "from './params-base'", "from './params-base.ts'")
		text = strings.ReplaceAll(text, "import.meta.env", "process.env")
		var lines []string
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "axios") {
				line = "" // keep line numbers
			}
			lines = append(lines, line)
		}
		if err := os.WriteFile(filepath.Join(run, name), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	harness, err := filepath.Abs("../../scripts/oracle/client_precision.mjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "--experimental-strip-types", "--no-warnings", harness, run)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "API_URL=") || strings.HasPrefix(v, "VITE_API=") })
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node oracle: %v", err)
	}
	byLine := map[string][]oracleFetch{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line, found := strings.CutPrefix(line, "ORACLE ")
		if !found {
			continue
		}
		var f oracleFetch
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("oracle line %q: %v", line, err)
		}
		for _, at := range f.Lines {
			byLine[at] = append(byLine[at], f)
		}
	}
	checked, checkedValues := 0, 0
	var disagreements, prefixed []string
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.Attributes["library"] != "fetch" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		runs := byLine[key]
		if len(runs) == 0 {
			continue
		}
		checked++
		method, claimed := n.Attributes["method"].(string)
		// Row CP-12: each literal value's request is the path Node sends
		// from one of its call sites.
		for _, p := range pathEntries(n) {
			values, _ := p["parameter_values"].([]any)
			for _, v := range values {
				entry, _ := v.(map[string]any)
				template, _ := entry["template"].(string)
				sentFrom := false
				for _, f := range runs {
					if sent, err := url.Parse(f.URL); err == nil && sent.Path == template {
						sentFrom = true
					}
				}
				checkedValues++
				if !sentFrom {
					disagreements = append(disagreements, fmt.Sprintf("%s: value %v sends %s, Node sent no such path", key, entry["value"], template))
				}
			}
		}
		for _, f := range runs {
			if f.Method == "throws" && claimed {
				disagreements = append(disagreements, fmt.Sprintf("%s: claims %s, Node throws", key, method))
			}
			if claimed && f.Method != "throws" && f.Method != method && n.Attributes["status"] != "wrapper" {
				disagreements = append(disagreements, fmt.Sprintf("%s: claims %s, Node sends %s", key, method, f.Method))
			}
			if n.Attributes["status"] != "linked" {
				continue
			}
			sent, err := url.Parse(f.URL)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range pathEntries(n) {
				template, _ := entry["template"].(string)
				origin, _ := entry["origin"].(string)
				switch {
				case n.Attributes["base"] != "unresolved" && !templateMatches(template, sent.Path):
					disagreements = append(disagreements, fmt.Sprintf("%s: path %s, Node %s", key, template, sent.Path))
				case n.Attributes["base"] == "unresolved" && !strings.HasSuffix(sent.Path, template):
					// An unresolved base is an unknown prefix: the path
					// Node builds must end with the template.
					disagreements = append(disagreements, fmt.Sprintf("%s: path %s, Node %s", key, template, sent.Path))
				case n.Attributes["base"] == "unresolved" && sent.Path != template:
					// With the variable unset a fallback that adds a path
					// prefix the exact tier does not see: T081's one known
					// case (env.ts:5), refused since T086 Revision 1.
					prefixed = append(prefixed, fmt.Sprintf("%s: exact %s, Node %s with the variable unset", key, template, sent.Path))
				}
				local := sent.Host == "page.example" || sent.Hostname() == "localhost" || sent.Hostname() == "127.0.0.1" || sent.Hostname() == "::1"
				switch {
				case origin != "" && origin != sent.Scheme+"://"+sent.Host && n.Attributes["origin_resolution"] != "unresolved":
					disagreements = append(disagreements, fmt.Sprintf("%s: origin %s, Node %s", key, origin, sent.Scheme+"://"+sent.Host))
				case origin == "" && n.Attributes["base"] == "unresolved" && !local:
					disagreements = append(disagreements, fmt.Sprintf("%s: environment base links, Node sends to %s", key, sent.Host))
				}
			}
		}
	}
	sort.Strings(disagreements)
	for _, d := range disagreements {
		t.Error(d)
	}
	if checkedValues < 5 {
		t.Errorf("the oracle checked %d CP-12 values, want 5", checkedValues)
	}
	if checked < 107 {
		t.Errorf("the oracle checked %d fetch calls, want at least 107", checked)
	}
	t.Logf("Node oracle: %d fetch calls checked, %d CP-12 values, %d disagreements", checked, checkedValues, len(disagreements))
	for _, p := range prefixed {
		t.Errorf("path fallback of an environment base links: %s", p)
	}
}

// pathEntries returns a stored client call's path entries.
func pathEntries(n contract.Node) []map[string]any {
	var out []map[string]any
	paths, _ := n.Attributes["paths"].([]any)
	for _, p := range paths {
		if entry, ok := p.(map[string]any); ok {
			out = append(out, entry)
		}
	}
	return out
}

// templateMatches reports whether a linked template describes a path Node
// sent: equal segment for segment, a `{name}` parameter standing for one
// non-empty segment (row CP-12's linked parameter routes).
func templateMatches(template, path string) bool {
	if template == path {
		return true
	}
	t, p := strings.Split(template, "/"), strings.Split(path, "/")
	if len(t) != len(p) {
		return false
	}
	for i := range t {
		if strings.HasPrefix(t[i], "{") && strings.HasSuffix(t[i], "}") && p[i] != "" {
			continue
		}
		if t[i] != p[i] {
			return false
		}
	}
	return true
}
