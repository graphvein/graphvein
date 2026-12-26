package index_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/golden"
)

// basePathFixture copies the fixture, restoring the name of its environment
// file.
func basePathFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/base-path-setting")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root+"/web/_env.example", root+"/web/.env.example"); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestBasePathSetting indexes the base-path-setting fixture (T150): Go routes
// behind a value the code does not fix (rows UP-1, UP-2, UP-12 and UP-23 of
// docs/contract/claims/unknown-prefix-paths.md) and the calls of two pages
// (row UP-24). Every call is stated here with its outcome, beside the golden.
func TestBasePathSetting(t *testing.T) {
	root := basePathFixture(t)
	tags := map[string]int{}
	clients.SetUnknownPrefixTagHook(func(row string) { tags[row]++ })
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	clients.SetUnknownPrefixTagHook(nil)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if tags["UP-24"] == 0 {
		t.Error("the fixture does not reach row UP-24")
	}
	named := []string{clients.AssumeUnknownPrefix, clients.AssumeSameSetting, "GR-V11"}
	type want struct {
		status, target string
		confidence     float64
		assumes        []string
	}
	expected := map[string]want{
		"web/src/api.ts:8":          {"linked", "GET …/cart/items/{id}", 0.3, named},
		"web/src/api.ts:9":          {"linked", "POST …/cart/items", 0.3, named},
		"web/src/api.ts:10":         {"linked", "GET /customers/{id}", 0.3, named},
		"web/src/api.ts:11":         {"linked", "GET /reports/:year", 0.3, named},
		"web/src/api.ts:12":         {"linked", "GET /tickets/open", 0.3, named},
		"web/src/api.ts:14":         {"linked", "GET /stock/levels", 0.3, []string{clients.AssumeUnknownPrefix, "GR-V11"}},
		"web/src/api.ts:16":         {"linked", "GET /reports/daily", 0.6, []string{clients.AssumeUnknownPrefix, clients.AssumeSamePrefix}},
		"web/src/api.ts:18":         {status: "unmatched"},
		"web/src/api.ts:20":         {status: "unmatched"},
		"web/src/api.ts:22":         {status: "unmatched"},
		"web/src/api.ts:24":         {status: "unmatched"},
		"web/src/outside.ts:12":     {status: "unmatched"},
		"web/src/outside.ts:14":     {status: "unmatched"},
		"web/src/outside.ts:16":     {status: "unmatched"},
		"web/src/outside.ts:17":     {status: "unmatched"},
		"web/src/outside.ts:19":     {status: "unmatched"},
		"web/src/outside.ts:20":     {status: "unmatched"},
		"docs-site/src/status.ts:8": {status: "unmatched"},
		"docs-site/src/status.ts:9": {status: "unmatched"},
	}
	names := map[string]string{}
	var projected []any
	for _, n := range snapshot.Nodes {
		if n.Kind == "route" {
			names[n.Identity] = n.QualifiedName
			projected = append(projected, n)
		}
	}
	links := map[string]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			links[e.Source] = e
			projected = append(projected, e)
		}
	}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		projected = append(projected, n)
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		w, ok := expected[key]
		delete(expected, key)
		e := links[n.Identity]
		var ids []string
		for _, a := range clients.LinkAssumptions(n.Attributes, e.Target) {
			ids = append(ids, a.ID)
			if a.ID == clients.AssumeSameSetting && !strings.Contains(a.Text, "_PATH` in front of this call and `") {
				t.Errorf("%s: text %q", key, a.Text)
			}
		}
		if w.status != "linked" {
			ids = nil
		}
		if !ok || n.Attributes["status"] != w.status || names[e.Target] != w.target || e.Confidence != w.confidence || !slices.Equal(ids, w.assumes) {
			t.Errorf("%s: %v to %q at %v assuming %v, want %+v", key, n.Attributes["status"], names[e.Target], e.Confidence, ids, w)
		}
	}
	for key := range expected {
		t.Errorf("%s: no call", key)
	}
	for _, n := range snapshot.Nodes {
		for _, p := range routes.PrefixUnknownPaths(n.Attributes) {
			if n.QualifiedName == "GET …/orders/recent" && (p.Path != "…/orders/recent" || p.Text != "the code puts `cfg.BaseURL` in front of this path, and Graphvein can't read its value") {
				t.Errorf("%s is shown as %q: %s", n.QualifiedName, p.Path, p.Text)
			}
		}
	}
	golden.Check(t, "../../testdata/fixtures/base-path-setting.golden.json", projected)
}

// TestBasePathSettingDeclared answers Help's question for a value (row HR-19):
// the routes behind it get full paths, the known path written behind the value
// included, and the calls that name them link to them.
func TestBasePathSettingDeclared(t *testing.T) {
	root := basePathFixture(t)
	read := func() []contract.Node {
		t.Helper()
		s, opt := open(t), options(t)
		emit(t, root, s, opt)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		return snapshot.Nodes
	}
	yaml := "version: 1\nroutes:\n  prefixes:\n"
	seen := map[string]bool{}
	for _, n := range read() {
		if n.Kind != "route" || !strings.HasPrefix(n.File, "api/") && n.QualifiedName != "GET /n/below" && n.QualifiedName != "GET /n/beside" {
			continue
		}
		mounts, _ := n.Attributes[routes.MountAttribute].([]any)
		for _, m := range mounts {
			hop := m.(map[string]any)
			if key := hop["key"].(string); hop["setting"] == "cfg.BaseURL" && !seen[key] {
				seen[key] = true
				yaml += fmt.Sprintf("    - hop: %q\n      value: /shop\n      registration: %s\n", key, hop["registration"])
			}
		}
	}
	if len(seen) != 4 {
		t.Errorf("%d questions for the value in Chi, Gin, Echo and Twice, want one each: %v", len(seen), seen)
	}
	if err := os.WriteFile(root+"/graphvein.yaml", []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"GET …/invoices/all": "/shop/invoices/all", "POST …/invoices/new": "/shop/invoices/new", "GET /customers/{id}": "/shop/v1/customers/{id}",
		"GET /customers/{id}@2": "/shop/v2/customers/{id}", "GET /list/{folder}": "/shop/files/list/{folder}",
		"GET /reports/:year": "/shop/v1/reports/{year}", "GET …/reports/export": "/shop/reports/export",
		"GET /n/below": "/shop/x/n/below", "GET /n/beside": "/shop/v1/n/beside",
		"GET …/labels/print": "/shop/labels/print", "POST /labels/:id": "/shop/v1/labels/{id}",
	}
	for _, n := range read() {
		if want[n.QualifiedName] == "" || n.Kind != "route" {
			continue
		}
		paths, _ := n.Attributes["paths"].([]any)
		if len(paths) != 1 || paths[0].(map[string]any)["template"] != want[n.QualifiedName] {
			t.Errorf("%s: paths %v, want %s", n.QualifiedName, paths, want[n.QualifiedName])
		}
		for _, a := range routes.PathAssumptions(n.Attributes) {
			if slices.Contains(a.Assumptions, "GR-V11") || !slices.Contains(a.Assumptions, routes.AssumeDeclaredPrefix) {
				t.Errorf("%s assumes %v", n.QualifiedName, a.Assumptions)
			}
		}
		delete(want, n.QualifiedName)
	}
	for name := range want {
		t.Errorf("no route %s", name)
	}
}

// TestBasePathRelinkedTwice links a call three times: its page has no place
// (row LF-4), and then another call below its base speaks against the value
// (row UP-24). The withdrawn link leaves nothing on the call.
func TestBasePathRelinkedTwice(t *testing.T) {
	const server = `package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

type config struct{ Base string }

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	cfg := config{Base: os.Getenv("BASE")}
	r := chi.NewRouter()
	r.Get(cfg.Base+"/api/users/list", h)
	r.Get("/api/KIND/list", h)
	http.ListenAndServe(":8080", r)
}
`
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":            "module example.com/two\n\ngo 1.24\n",
		"cmd/one/main.go":   strings.ReplaceAll(server, "KIND", "orders"),
		"cmd/other/main.go": strings.ReplaceAll(server, "KIND", "bills"),
		"web/package.json":  `{"name": "web", "dependencies": {"axios": "1.7.0"}}`,
		"web/src/api.ts": `import axios from "axios";

const http = axios.create({ baseURL: import.meta.env.VITE_BASE });

export async function load() {
  await axios.get("/api/orders/list");
  await http.get("/api/users/list");
  UNKNOWN
}
`,
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := filepath.Join(root, "web/src/api.ts")
	text, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		line, status string
	}{{"", "linked"}, {`await http.get("/not/a/route");`, "unmatched"}} {
		if err := os.WriteFile(page, []byte(strings.Replace(string(text), "UNKNOWN", c.line, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		s, opt := open(t), options(t)
		emit(t, root, s, opt)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, n := range snapshot.Nodes {
			if n.Kind != "client_call" || !strings.Contains(n.QualifiedName, "users") {
				continue
			}
			found = true
			paths, _ := n.Attributes["paths"].([]any)
			if len(paths) != 1 || n.Attributes["status"] != c.status {
				t.Fatalf("%q: status %v, paths %v", c.line, n.Attributes["status"], paths)
			}
			p := paths[0].(map[string]any)
			for _, k := range []string{"candidates", "assumes", "match", "route_prefix", "route_prefix_setting"} {
				list, isList := p[k].([]any)
				if held := p[k] != nil && (!isList || len(list) > 0); held && c.status == "unmatched" {
					t.Errorf("the unmatched call holds %s %v", k, p[k])
				}
			}
		}
		if !found {
			t.Fatal("no call")
		}
	}
}
