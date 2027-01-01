package outboundts_test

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
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundts"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// restore copies a fixture and gives its inert names their real ones
// (`_compose.yml` loses the leading underscore).
func restore(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/"+name)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "_compose.yml"), filepath.Join(root, "compose.yml")); err != nil {
		t.Fatal(err)
	}
	return root
}

// indexed indexes a restored fixture and returns its stored nodes and
// edges and the index stream.
func indexed(t *testing.T, root string) ([]contract.Node, []contract.Edge, []byte) {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-14T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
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

// projection keeps every TypeScript and JavaScript client call (server
// side or not), the external systems, and the calls' calls_route and
// calls_external edges.
func projection(nodes []contract.Node, edges []contract.Edge) map[string]any {
	var calls, systems []any
	byCall := map[string][]any{}
	for _, e := range edges {
		if e.Kind == "calls_route" || e.Kind == outbound.EdgeCallsExternal {
			byCall[e.Source] = append(byCall[e.Source], map[string]any{"kind": e.Kind, "target": e.Target, "provenance": e.Provenance, "confidence": e.Confidence})
		}
	}
	for _, n := range nodes {
		switch {
		case n.Kind == "client_call":
			calls = append(calls, map[string]any{"identity": n.Identity, "line": n.Span.StartLine, "attributes": n.Attributes, "edges": byCall[n.Identity]})
		case n.Kind == outbound.KindExternalSystem:
			systems = append(systems, n.Identity)
		}
	}
	return map[string]any{"calls": calls, "external_systems": systems}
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

func callsAt(nodes []contract.Node, file string, line int) []contract.Node {
	var out []contract.Node
	for _, n := range nodes {
		if n.Kind == "client_call" && n.File == file && n.Span.StartLine == line {
			out = append(out, n)
		}
	}
	return out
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

func route(file, name string) string {
	id, _ := contract.Identity("route", file, name)
	return id
}

func system(host string) string {
	id, _ := contract.Identity(outbound.KindExternalSystem, ".", host)
	return id
}

// expectation is one call of the fixture: its status, server-side
// evidence, identity row or reason, and targets.
type expectation struct {
	file, needle string
	status, side string
	row, reason  string
	targets      []string
}

var tagMu sync.Mutex

// TestTypeScriptFixture indexes testdata/fixtures/outbound-typescript:
// every row case gives its status, side, identity row or reason and
// targets, browser code keeps today's link, no planted secret reaches
// the stream, and the projection equals the golden.
func TestTypeScriptFixture(t *testing.T) {
	tags := map[string]bool{}
	hook := func(row string) { tagMu.Lock(); tags[row] = true; tagMu.Unlock() }
	outboundts.SetClaimTag(hook)
	clients.SetNodeClientTag(hook)
	t.Cleanup(func() { outboundts.SetClaimTag(nil); clients.SetNodeClientTag(nil) })
	root := restore(t, "outbound-typescript")
	nodes, edges, stream := indexed(t, root)
	const c = "orders/src/clients.ts"
	pkg := outbound.SideRouteFile
	lib := outbound.SideNodeLibrary
	cases := []expectation{
		{c, "users.get('/users/me')", "linked", pkg, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users/:id")}},
		{c, "globalThis.fetch(`${process.env.USERS_URL}/users`)", "linked", pkg, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users")}},
		{c, "got.get('profile'", "linked", lib, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /api/profile")}},
		{c, "got('/users'", "dynamic", lib, "", "", nil},
		{c, "ky.get('/users'", "linked", pkg, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users")}},
		{c, "ky('profile'", "linked", pkg, outbound.RowComposeHost, "", []string{route("users/src/server.js", "GET /api/profile")}},
		{c, "request('http://users:3000/health')", "linked", lib, outbound.RowComposeHost, "", []string{route("users/src/server.js", "GET /health")}},
		{c, "fetch('https://api.stripe.com/v1/charges'", "external", lib, outbound.RowExternalLiteral, "", []string{system("api.stripe.com")}},
		{c, "fetch(`${process.env.STRIPE_URL}/refunds`", "external", lib, outbound.RowExternalResolved, "", []string{system("api.stripe.com")}},
		{c, "fetch(`${process.env.SEARCH_URL}/stock`)", "linked", lib, outbound.RowEnvFile, "", []string{route("inventory/server.js", "GET /stock")}},
		{c, "fetch(`${process.env.INVENTORY_URL || 'http://inventory:4000'}/stock`", "linked", lib, outbound.RowEnvDefault, "", []string{route("inventory/server.js", "POST /stock")}},
		{c, "fetch(`${process.env.BILLING_URL}/invoices`", "unplaced", lib, outbound.RowNotPlaced, outbound.ReasonEnvValueNotFound, nil},
		{c, "fetch('http://example.com/users')", "unplaced", lib, outbound.RowNotPlaced, outbound.ReasonPlaceholderHost, nil},
		{c, "axios.get('/orders')", "unplaced", pkg, outbound.RowNotPlaced, outbound.ReasonRelativeURL, nil},
		{c, "api.get('/users')", "unplaced", pkg, outbound.RowNotPlaced, outbound.ReasonBaseNotRead, nil},
		{"legacy/index.js", "ky.get('users'", "unplaced", pkg, outbound.RowNotPlaced, outbound.ReasonBaseNotRead, nil},
		{"web/app/actions.ts", "fetch(`${process.env.USERS_URL}/users`)", "linked", outbound.SideUseServer, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users")}},
		{"orders/src/lib/reports.ts", "fetch(`${process.env.USERS_URL}/users/report`)", "linked", outbound.SideImportGraph, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users/:id")}},
		{"orders/src/cli.ts", "fetch(`${process.env.USERS_URL}/users`)", "linked", outbound.SideImportGraph, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users")}},
		{c, "globalThis.fetch(process.env.USERS_URL + '//users')", "unplaced", pkg, outbound.RowComposeEnv, "", nil},
		{c, "globalThis.fetch(`${process.env.USERS_URL}/api/../users`)", "linked", pkg, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users")}},
		{"cart/server.js", "request('http://' + inventoryHost", "linked", lib, outbound.RowEnvDefault, "", []string{route("inventory/server.js", "GET /stock")}},
		{"cart/server.js", "users.get('/users/me'", "linked", lib, outbound.RowComposeEnv, "", []string{route("users/src/server.js", "GET /users/:id")}},
		{"cart/server.js", "request({ uri: 'http://inventory:4000/stock'", "linked", lib, outbound.RowComposeHost, "", []string{route("inventory/server.js", "POST /stock")}},
		{"cart/server.js", "request('http://' + otherHost", "dynamic", lib, "", "", nil},
		{"web/app/api/proxy/route.ts", "fetch(`${process.env.ORDERS_URL}/orders`)", "linked", outbound.SideRouteFile, outbound.RowComposeEnv, "", []string{route("orders/src/server.ts", "GET /orders")}},
	}
	for _, x := range cases {
		line := lineOf(t, root, x.file, x.needle)
		found := callsAt(nodes, x.file, line)
		if len(found) != 1 {
			t.Errorf("%s:%d %s: %d calls", x.file, line, x.needle, len(found))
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
		if a["status"] != x.status || a["server_side"] != x.side || row != x.row || reason != x.reason || strings.Join(got, ",") != strings.Join(x.targets, ",") {
			data, _ := json.Marshal(a)
			t.Errorf("%s:%d %s: status %v side %v row %s reason %s targets %v, want %s %s %s %s %v\n%s", x.file, line, x.needle, a["status"], a["server_side"], row, reason, got, x.status, x.side, x.row, x.reason, x.targets, data)
		}
	}
	// The unplaced call's path matches one route: a suggested target,
	// never a link.
	for _, n := range callsAt(nodes, c, lineOf(t, root, c, "fetch(`${process.env.BILLING_URL}/invoices`")) {
		if n.Attributes["suggested_target"] != route("billing/server.js", "POST /invoices") {
			t.Errorf("suggested target %v", n.Attributes["suggested_target"])
		}
	}
	// One of two: the service under the branch assumption, and the
	// public host.
	for _, n := range callsAt(nodes, c, lineOf(t, root, c, "globalThis.fetch(flag ?")) {
		if fmt.Sprint(n.Attributes["may_call_one_of"]) != "2" {
			t.Errorf("branches: may_call_one_of %v", n.Attributes["may_call_one_of"])
		}
		if got := targets(edges, n.Identity); strings.Join(got, ",") != strings.Join([]string{system("api.github.com"), route("users/src/server.js", "GET /users")}, ",") {
			t.Errorf("branches: targets %v", got)
		}
	}
	// A module reached only through `import type`, and one a browser
	// root loads too, keep the client call rows.
	for _, x := range [][2]string{{"orders/src/lib/shapes.ts", "fetch('/users')"}, {"orders/src/lib/shared.ts", "fetch('/health')"}} {
		for _, n := range callsAt(nodes, x[0], lineOf(t, root, x[0], x[1])) {
			if n.Attributes["server_side"] != nil || n.Attributes["language"] != nil {
				t.Errorf("%s: proven server-side: %v", x[0], n.Attributes)
			}
		}
	}
	// Two origins with one path: two alternatives, each decided by its
	// own origin.
	for _, n := range callsAt(nodes, c, lineOf(t, root, c, "globalThis.fetch(flag ? 'http://users:3000/users' : 'http://inventory:4000/users')")) {
		if fmt.Sprint(n.Attributes["may_call_one_of"]) != "2" {
			t.Errorf("two origins: may_call_one_of %v", n.Attributes["may_call_one_of"])
		}
		if got := targets(edges, n.Identity); strings.Join(got, ",") != route("users/src/server.js", "GET /users") {
			t.Errorf("two origins: targets %v", got)
		}
	}
	// Browser code keeps today's link (no server-side evidence).
	for _, n := range callsAt(nodes, "web/src/api.ts", lineOf(t, root, "web/src/api.ts", "axios.get('/orders')")) {
		if n.Attributes["server_side"] != nil || n.Attributes["language"] != nil || n.Attributes["status"] != "linked" {
			t.Errorf("browser call changed: %v", n.Attributes)
		}
	}
	// Planted secrets (a credential default, a Compose value and an env
	// file value under secret-looking keys) appear nowhere in the stream.
	for _, planted := range []string{"planted-pass-9921", "planted-compose-token-4410", "plantedSecretValue0123456789"} {
		if bytes.Contains(stream, []byte(planted)) {
			t.Errorf("the index stream holds the planted value %s", planted)
		}
	}
	for _, row := range []string{"OB-TS1", "OB-TS2", "OB-TS3", "OB-TS4", "OB-TS1/join", "OB-TS1/refused", "OB-TS2/baseUrl", "OB-TS2/prefix", "OB-TS2/version",
		"OB-TS5/" + outbound.SideNodeLibrary, "OB-TS5/" + outbound.SideRouteFile, "OB-TS5/" + outbound.SideUseServer, "OB-TS5/" + outbound.SideImportGraph, "OB-TS6", "OB-TS6/baseUrl", "OB-A5", "OB-A10",
		"OB-E5/" + outbound.EnvTSProcessEnv, "OB-E5/" + outbound.EnvTSProcessEnvOr, "OB-A1", "OB-A4", "OB-A7", outbound.RowBranches} {
		if !tags[row] {
			t.Errorf("row %s not reached", row)
		}
	}
	golden.Check(t, "../../../testdata/fixtures/outbound-typescript.golden.json", projection(nodes, edges))
}

// TestTypeScriptDeclaredService: row SI-D3 in the TypeScript server-side
// pass. The fixture with a graphvein.yaml that declares the configuration
// base `config.apiUrl` the Compose service users (and BILLING_URL an
// external service, row SI-D): the call is linked to users' route under
// the declaration, labelled declared by you, and the other is external.
func TestTypeScriptDeclaredService(t *testing.T) {
	root := restore(t, "outbound-typescript")
	yaml := "version: 1\nclients:\n  external_bases:\n    - BILLING_URL\n  service_bases:\n    - base: config.apiUrl\n      service: compose:users\n"
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	nodes, edges, _ := indexed(t, root)
	const c = "orders/src/clients.ts"
	found := 0
	for _, n := range callsAt(nodes, c, lineOf(t, root, c, "api.get('/users')")) {
		found++
		paths, _ := n.Attributes["paths"].([]any)
		var p map[string]any
		if len(paths) == 1 {
			p, _ = paths[0].(map[string]any)
		}
		if n.Attributes["status"] != "linked" || p["declared_service"] != "compose:users" || p["declared_base"] != "config.apiUrl" {
			t.Errorf("declared service: %v", n.Attributes)
		}
		if got := targets(edges, n.Identity); strings.Join(got, ",") != route("users/src/server.js", "GET /users") {
			t.Errorf("declared service targets %v", got)
		}
	}
	for _, n := range callsAt(nodes, c, lineOf(t, root, c, "fetch(`${process.env.BILLING_URL}/invoices`")) {
		found++
		if n.Attributes["status"] != outbound.CallStatusExternal || n.Attributes["declared_base"] != "BILLING_URL" {
			t.Errorf("declared external: %v", n.Attributes)
		}
	}
	if found != 2 {
		t.Errorf("%d calls found", found)
	}
}

// TestRequiredDefault checks that the default export of got and ky is the
// library in every form a CommonJS file writes it (rows OB-TS1 and OB-TS2).
func TestRequiredDefault(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"package.json": `{"name":"geo","dependencies":{"got":"11.8.6","ky":"2.2.0","axios":"1.7.2"}}`,
		"member.js": `const got = require('got').default;
exports.a = () => got('https://a.geojs.io/x');
exports.b = () => got.post('https://b.geojs.io/x');
exports.c = () => require('got').default('https://c.geojs.io/x');
exports.d = () => require('ky').default.get('https://d.geojs.io/x');
`,
		"typed.ts": `const { default: got } = require('got');
export const e = () => got('https://e.geojs.io/x');
`,
		"instances.js": `const axios = require('axios').default;
const { default: named } = require('axios');
const api = axios.create({ baseURL: 'https://h.geojs.io' });
exports.f = () => axios.get('https://f.geojs.io/x');
exports.g = () => require('axios').default.post('https://g.geojs.io/x');
exports.h = () => api.get('/x');
exports.i = () => named('https://i.geojs.io/x');
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	nodes, _, _ := indexed(t, root)
	var hosts []string
	for _, n := range nodes {
		if n.Kind == "client_call" {
			paths, _ := n.Attributes["paths"].([]any)
			first, _ := paths[0].(map[string]any)
			origin, _ := first["origin"].(string)
			hosts = append(hosts, strings.TrimSuffix(strings.TrimPrefix(origin, "https://"), ".geojs.io"))
		}
	}
	sort.Strings(hosts)
	if got := strings.Join(hosts, " "); got != "a b c d e f g h i" {
		t.Errorf("hosts %q", got)
	}
}
