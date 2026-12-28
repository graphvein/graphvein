package pycalls_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/pycalls"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// restore copies a fixture and gives its inert names their real ones
// (`_compose.yml` and `_Procfile` lose the leading underscore).
func restore(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/"+name)); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		base := filepath.Base(p)
		if base == "_compose.yml" || base == "_Procfile" || base == "_Dockerfile" {
			return os.Rename(p, filepath.Join(filepath.Dir(p), strings.TrimPrefix(base, "_")))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// record is one line of the index stream.
type record struct {
	Type string `json:"type"`
	contract.Node
	Source, Target, Provenance string
	Confidence                 float64
}

// indexed indexes a restored fixture and returns its stream records.
func indexed(t *testing.T, root string) (nodes []contract.Node, edges []contract.Edge, stream []byte) {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	var b bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &b, opt); err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, bytes.NewReader(b.Bytes()), s); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Nodes, snapshot.Edges, b.Bytes()
}

// projection keeps what the outbound pass writes: client_call,
// external_system and service_listener nodes, and their calls_route and
// calls_external edges.
func projection(nodes []contract.Node, edges []contract.Edge) map[string]any {
	var calls, systems, listeners []any
	byCall := map[string][]any{}
	for _, e := range edges {
		if e.Kind == "calls_route" || e.Kind == outbound.EdgeCallsExternal {
			byCall[e.Source] = append(byCall[e.Source], map[string]any{"kind": e.Kind, "target": e.Target, "provenance": e.Provenance, "confidence": e.Confidence})
		}
	}
	for _, n := range nodes {
		switch {
		case n.Kind == "client_call" && n.Attributes["language"] == "python":
			calls = append(calls, map[string]any{"identity": n.Identity, "line": n.Span.StartLine, "attributes": n.Attributes, "edges": byCall[n.Identity]})
		case n.Kind == outbound.KindExternalSystem:
			systems = append(systems, n.Identity)
		case n.Kind == identity.KindListener:
			listeners = append(listeners, map[string]any{"identity": n.Identity, "attributes": n.Attributes})
		}
	}
	return map[string]any{"calls": calls, "external_systems": systems, "listeners": listeners}
}

// callAt returns the client calls of a file line.
func callsAt(nodes []contract.Node, file string, line int) []contract.Node {
	var out []contract.Node
	for _, n := range nodes {
		if n.Kind == "client_call" && n.File == file && n.Span.StartLine == line {
			out = append(out, n)
		}
	}
	return out
}

func lineOf(t *testing.T, root, file, needle string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(string(data), needle)
	if i < 0 {
		t.Fatalf("%s has no %q", file, needle)
	}
	return strings.Count(string(data[:i]), "\n") + 1
}

func targets(edges []contract.Edge, source string) []string {
	var out []string
	for _, e := range edges {
		if e.Source == source && (e.Kind == "calls_route" || e.Kind == outbound.EdgeCallsExternal) {
			out = append(out, e.Target)
		}
	}
	sort.Strings(out)
	return out
}

// expectation is one call of a fixture with what it must give: its
// status, the row of its identity or reason, and its targets.
type expectation struct {
	file, needle string
	status       string
	row, reason  string
	targets      []string
}

func check(t *testing.T, root string, nodes []contract.Node, edges []contract.Edge, cases []expectation) {
	t.Helper()
	for _, c := range cases {
		line := lineOf(t, root, c.file, c.needle)
		found := callsAt(nodes, c.file, line)
		if c.status == "" {
			if len(found) != 0 {
				t.Errorf("%s:%d %s: want no call, got %v", c.file, line, c.needle, found[0].Attributes)
			}
			continue
		}
		if len(found) != 1 {
			t.Errorf("%s:%d %s: %d calls", c.file, line, c.needle, len(found))
			continue
		}
		a := found[0].Attributes
		si, _ := a["service_identity"].(map[string]any)
		row, reason := "", ""
		if si != nil {
			row, _ = si["row"].(string)
			reason, _ = si["reason"].(string)
		}
		got := targets(edges, found[0].Identity)
		if a["status"] != c.status || c.row != "" && row != c.row || reason != c.reason || strings.Join(got, ",") != strings.Join(c.targets, ",") {
			data, _ := json.Marshal(a)
			t.Errorf("%s:%d %s: status %v row %s reason %s targets %v, want %s %s %s %v\n%s", c.file, line, c.needle, a["status"], row, reason, got, c.status, c.row, c.reason, c.targets, data)
		}
	}
}

func route(file, name string) string {
	id, _ := contract.Identity("route", file, name)
	return id
}

func system(host string) string {
	id, _ := contract.Identity(outbound.KindExternalSystem, ".", host)
	return id
}

var tagMu sync.Mutex

// TestPythonFixture indexes testdata/fixtures/outbound-python: every row
// case gives its status, identity row or reason and targets, and the
// projection equals the golden.
func TestPythonFixture(t *testing.T) {
	tags := map[string]bool{}
	pycalls.SetClaimTag(func(row string) { tagMu.Lock(); tags[row] = true; tagMu.Unlock() })
	t.Cleanup(func() { pycalls.SetClaimTag(nil) })
	root := restore(t, "outbound-python")
	nodes, edges, stream := indexed(t, root)
	const app = "orders/app.py"
	cases := []expectation{
		{app, `requests.get("http://catalog:8000/items")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /items")}},
		{app, `requests.get(f"http://catalog:8000/items/{item_id}")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /items/{item_id}")}},
		{app, `requests.get(f"{CATALOG}/items/{item_id}")`, "linked", outbound.RowComposeEnv, "", []string{route("catalog/main.py", "GET /api/items/{item_id}")}},
		{app, `requests.post(BILLING + "/invoices")`, "linked", outbound.RowComposeEnv, "", []string{route("billing/main.py", "POST /invoices")}},
		{app, `requests.request("POST"`, "linked", outbound.RowComposeEnv, "", []string{route("catalog/main.py", "POST /api/reserve")}},
		{app, `requests.get("http://{h}:8000/api/items/{i}"`, "linked", outbound.RowComposeEnv, "", []string{route("catalog/main.py", "GET /api/items/{item_id}")}},
		{app, `requests.get("http://catalog:8000/items/%s"`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /items/{item_id}")}},
		{app, `SESSION.get("http://catalog:8000/health")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /health")}},
		{app, `s.get("http://billing:9000/health")`, "linked", outbound.RowComposeHost, "", []string{route("billing/main.py", "GET /health")}},
		{app, `self.session.post("http://billing:9000/invoices")`, "linked", outbound.RowComposeHost, "", []string{route("billing/main.py", "POST /invoices")}},
		{app, `REBOUND.get(`, "", "", "", nil},
		{app, `CLIENT.get("/stock")`, "linked", outbound.RowComposeEnv, "", []string{route("catalog/main.py", "GET /api/stock")}},
		{app, `LITERAL_CLIENT.get("stock")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /api/stock")}},
		{app, `LITERAL_CLIENT.get("http://billing:9000/health")`, "linked", outbound.RowComposeHost, "", []string{route("billing/main.py", "GET /health")}},
		{app, `await c.get("/items")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /items")}},
		{app, `await s.get("http://catalog:8000/health")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /health")}},
		{app, `await t.get("/items")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonBaseNotRead, nil},
		{app, `urllib.request.urlopen("http://catalog:8000/items")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /items")}},
		{app, `urllib.request.urlopen(urllib.request.Request(`, "linked", outbound.RowComposeHost, "", []string{route("billing/main.py", "POST /invoices")}},
		{app, `urllib.request.urlopen(req)`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "POST /api/reserve")}},
		{app, `requests.get(urljoin("http://catalog:8000/api/", "stock"))`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /api/stock")}},
		{app, `requests.get(urljoin(os.environ["CATALOG_URL"], "/health"))`, "linked", outbound.RowComposeEnv, "", []string{route("catalog/main.py", "GET /health")}},
		{app, `requests.get(base + "/items")`, "linked", outbound.RowEnvDefault, "", []string{route("catalog/main.py", "GET /items")}},
		{app, `requests.get(url)
`, "linked", "", "", []string{route("billing/main.py", "GET /health"), route("catalog/main.py", "GET /api/stock")}},
		{app, `httpx.get("http://catalog:8000/items")`, "linked", outbound.RowComposeHost, "", []string{route("catalog/main.py", "GET /items")}},
		{app, `requests.get("https://api.github.com/repos")`, "external", outbound.RowExternalLiteral, "", []string{system("api.github.com")}},
		{app, `requests.post(os.environ["PAYMENTS_URL"]`, "external", outbound.RowExternalResolved, "", []string{system("api.stripe.com")}},
		{app, `requests.get("https://api.example.com/v1/things")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonPlaceholderHost, nil},
		{app, `requests.get("http://localhost:8000/orders/1")`, "linked", outbound.RowLocalSelf, "", []string{route(app, "GET /orders/{order_id}")}},
		{app, `requests.get("http://127.0.0.1:9999/metrics")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonLocalhostInContainer, nil},
		{app, `requests.get(f"{settings.API_URL}/items")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonBaseNotRead, nil},
		{app, `requests.get("http://inventory:8000/api/reserve")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonHostNotAService, nil},
		{"tools/use.py", `requests.get(`, "", "", "", nil},
		{app, `await tc.get("/orders/1")`, "", "", "", nil},
		{app, `urllib3.PoolManager().request(`, "unplaced", outbound.RowNotPlaced, outbound.ReasonLibraryNotRead, nil},
		{"docs/examples/client.py", `requests.get(f"{BASE}/api/stock")`, "linked", outbound.RowDocumentation, "", []string{route("catalog/main.py", "GET /api/stock")}},
	}
	check(t, root, nodes, edges, cases)
	// A URL passed to a helper is unplaced (url_from_parameter), for the
	// Help kind.
	for _, n := range callsAt(nodes, app, lineOf(t, root, app, "def parameter(url):")+1) {
		if n.Attributes["status"] != "unplaced" || n.Attributes["unplaced_reason"] != outbound.ReasonURLFromParameter {
			t.Errorf("a parameter URL: %v %v", n.Attributes["status"], n.Attributes["unplaced_reason"])
		}
	}
	// The unknown host's path matches one route: a suggested target,
	// never a link.
	for _, n := range callsAt(nodes, app, lineOf(t, root, app, `requests.get("http://inventory:8000`)) {
		if n.Attributes["suggested_target"] != route("catalog/main.py", "POST /api/reserve") && n.Attributes["suggested_target"] != nil {
			t.Errorf("suggested target %v", n.Attributes["suggested_target"])
		}
	}
	// Branches: one of two, each under the branch assumption.
	for _, n := range callsAt(nodes, app, lineOf(t, root, app, "requests.get(url)\n")) {
		if fmt.Sprint(n.Attributes["may_call_one_of"]) != "2" {
			t.Errorf("branches: may_call_one_of %v", n.Attributes["may_call_one_of"])
		}
	}
	// Planted secrets (a code default with credentials, a Compose value
	// under a secret-looking key) appear nowhere in the stream.
	for _, planted := range []string{"planted-pass-9183", "planted-compose-token-7731", "q8Zr4LmT2vXw9KpN3sYc7HdE"} {
		if bytes.Contains(stream, []byte(planted)) {
			t.Errorf("the index stream holds the planted value %s", planted)
		}
	}
	if !bytes.Contains(stream, []byte(`"service_listener:orders/app.py#`)) {
		t.Error("uvicorn.run gives no listener (LP-1)")
	}
	for _, row := range []string{"OB-PY1", "OB-PY2", "OB-PY3", "OB-PY4", "OB-PY5", "OB-PY6", "OB-A1", "OB-A2", "OB-A3", "OB-A4", "OB-A5", "OB-A6", "OB-A7", "OB-A8", "OB-A9", "OB-PY9", "LP-1", outbound.RowDocumentation} {
		if !tags[row] {
			t.Errorf("row %s not reached", row)
		}
	}
	golden.Check(t, "../../../testdata/fixtures/outbound-python.golden.json", projection(nodes, edges))
}

// TestLocalFixture indexes testdata/fixtures/outbound-local, two services
// run on one machine (no containers) with uvicorn ports (SI-15).
func TestLocalFixture(t *testing.T) {
	root := restore(t, "outbound-local")
	nodes, edges, _ := indexed(t, root)
	const a = "svc_a/main.py"
	cases := []expectation{
		{a, `requests.get("http://localhost:8002/b/items")`, "linked", outbound.RowLocalListener, "", []string{route("svc_b/main.py", "GET /b/items")}},
		{a, `requests.get("http://10.0.0.7:8002/b/items")`, "linked", outbound.RowLocalListener, "", []string{route("svc_b/main.py", "GET /b/items")}},
		{a, `requests.get(f"{B_URL}/b/items")`, "linked", outbound.RowLocalListener, "", []string{route("svc_b/main.py", "GET /b/items")}},
		{a, `requests.get("http://localhost:8003/c")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonLocalPortNotUnique, nil},
		{a, `requests.get("http://printer.local:8004/status")`, "unplaced", outbound.RowNotPlaced, outbound.ReasonLocalPortNotUnique, nil},
	}
	check(t, root, nodes, edges, cases)
	golden.Check(t, "../../../testdata/fixtures/outbound-local.golden.json", projection(nodes, edges))
}

// TestDeclaredOutbound: graphvein.yaml's declarations on the fixture
// (rows SI-D, SI-D2 and clients.request_helpers): a declared external base
// expression is a call to an external system declared by you; a declared
// example origin is read by SI-7's rules (and links in the repository);
// a declared helper's own request becomes status wrapper and the URL each
// call site passes is a call at that site, in the helper's file and in a
// module importing it, while a splat site is not followed.
func TestDeclaredOutbound(t *testing.T) {
	root := restore(t, "outbound-python")
	write := func(file, text string, appendTo bool) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(file))
		flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if appendTo {
			flag = os.O_APPEND | os.O_WRONLY
		}
		f, err := os.OpenFile(full, flag, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	write("graphvein.yaml", "version: 1\nclients:\n  external_bases:\n    - settings.API_URL\n  example_bases:\n    - https://api.example.com\n  request_helpers:\n    - function:orders/app.py#parameter\n", false)
	write("orders/app.py", "\n\ndef example_linked():\n    requests.get(\"https://api.example.com/orders/1\")\n\n\ndef helper_sites(args):\n    parameter(\"http://catalog:8000/items\")\n    parameter(url=\"https://api.example.com/orders/2\")\n    parameter(*args)\n", true)
	write("orders/jobs.py", "from orders.app import parameter\n\n\ndef nightly():\n    parameter(\"http://catalog:8000/health\")\n", false)
	nodes, edges, _ := indexed(t, root)
	const app = "orders/app.py"
	one := func(file, needle string) contract.Node {
		t.Helper()
		list := callsAt(nodes, file, lineOf(t, root, file, needle))
		if len(list) != 1 {
			t.Fatalf("%s %q: %d calls", file, needle, len(list))
		}
		return list[0]
	}
	si := func(n contract.Node) map[string]any {
		m, _ := n.Attributes["service_identity"].(map[string]any)
		return m
	}
	linkedTo := func(n contract.Node, target string) bool {
		for _, e := range edges {
			if e.Source == n.Identity && e.Kind == "calls_route" && e.Target == target {
				return true
			}
		}
		return false
	}
	other := one(app, `requests.get(f"{settings.API_URL}/items")`)
	if other.Attributes["status"] != outbound.CallStatusExternal || other.Attributes["declared_base"] != "settings.API_URL" || si(other)["row"] != outbound.RowDeclaredExternal {
		t.Errorf("declared external: %v", other.Attributes)
	}
	placeholder := one(app, `requests.get("https://api.example.com/v1/things")`)
	if si(placeholder)["row"] != outbound.RowDeclaredExample || placeholder.Attributes["status"] == outbound.CallStatusUnplaced {
		t.Errorf("declared example: %v", placeholder.Attributes)
	}
	example := one(app, `requests.get("https://api.example.com/orders/1")`)
	if !linkedTo(example, route(app, "GET /orders/{order_id}")) {
		t.Errorf("declared example links in the repository: %v", example.Attributes)
	}
	innerList := callsAt(nodes, app, lineOf(t, root, app, "def parameter(url):")+1)
	if len(innerList) != 1 {
		t.Fatalf("the helper's own request: %v", innerList)
	}
	inner := innerList[0]
	if inner.Attributes["status"] != "wrapper" || inner.Attributes["declared_request_helper"] != "function:orders/app.py#parameter" || fmt.Sprint(inner.Attributes["request_helper_call_sites"]) != "3" {
		t.Errorf("declared helper's own request: %v", inner.Attributes)
	}
	site := one(app, `parameter("http://catalog:8000/items")`)
	if !linkedTo(site, route("catalog/main.py", "GET /items")) || site.Attributes["declared_request_helper"] != "function:orders/app.py#parameter" {
		t.Errorf("helper call site: %v", site.Attributes)
	}
	if paths, _ := site.Attributes["paths"].([]any); len(paths) != 1 || !strings.Contains(fmt.Sprint(paths[0].(map[string]any)["assumes"]), outbound.AssumeDeclaredHelper) {
		t.Errorf("a helper site's link names the declaration: %v", site.Attributes["paths"])
	}
	keyword := one(app, `parameter(url="https://api.example.com/orders/2")`)
	if si(keyword)["row"] != outbound.RowDeclaredExample || !linkedTo(keyword, route(app, "GET /orders/{order_id}")) {
		t.Errorf("a keyword argument, read with the example declaration: %v", keyword.Attributes)
	}
	if got := callsAt(nodes, app, lineOf(t, root, app, "parameter(*args)")); len(got) != 0 {
		t.Errorf("a splat site is not followed: %v", got)
	}
	jobs := one("orders/jobs.py", `parameter("http://catalog:8000/health")`)
	if !linkedTo(jobs, route("catalog/main.py", "GET /health")) {
		t.Errorf("a site in an importing module: %v", jobs.Attributes)
	}
	var declaredSystem bool
	for _, n := range nodes {
		if n.Kind == outbound.KindExternalSystem && n.Attributes["declared_base"] == "settings.API_URL" {
			declaredSystem = true
		}
	}
	if !declaredSystem {
		t.Error("no external_system record of the declared key")
	}
}
