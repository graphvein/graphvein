package index_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
)

// TestPermissionTable indexes procedures whose permissions stand in one object
// (ADR 0154) and reads their login checks with and without the declaration.
func TestPermissionTable(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/permission-table")); err != nil {
		t.Fatal(err)
	}
	s, o := open(t), options(t)
	if _, summary, _ := emit(t, root, s, o); summary.Dropped != 0 {
		t.Fatalf("dropped %d", summary.Dropped)
	}
	read := func(yaml string) (states map[string]string, unused []string) {
		t.Helper()
		var marks config.Access
		if yaml != "" {
			cfg, err := config.Parse("graphvein.yaml", []byte(yaml))
			if err != nil {
				t.Fatal(err)
			}
			marks = cfg.Access
		}
		report, err := access.Read(context.Background(), s, "fixture", access.Options{Access: marks})
		if err != nil {
			t.Fatal(err)
		}
		states = map[string]string{}
		for _, r := range report.Rows {
			key := r.Path
			if r.Kind == "route" {
				key = r.Name()
			}
			states[key] = string(r.State)
			if d := r.Declared; d != nil {
				states[key] += fmt.Sprintf(" %s %s %s:%d", d.Function, d.Needs, d.File, d.Line)
			}
		}
		for _, u := range report.Unused {
			unused = append(unused, u.Text)
		}
		return states, unused
	}
	if states, _ := read(""); states["notes.save"] != "not_known" || len(states) != 22 {
		t.Errorf("without a declaration: %v", states)
	}
	table := "version: 1\naccess:\n  tables:\n    - table: REQUIRED_SCOPES\n      file: src/scopes.ts\n      open: ['\"public\"']\n"
	states, unused := read(table)
	want := map[string]string{
		"notes.list":  `declared REQUIRED_SCOPES "notes:read" src/scopes.ts:3`,
		"notes.save":  `declared REQUIRED_SCOPES "notes:write" src/scopes.ts:7`,
		"notes.drop":  `declared REQUIRED_SCOPES "notes:write" src/scopes.ts:8`,
		"server.ping": "not_known", "server.open": "not_known",
	}
	for path, w := range want {
		if states[path] != w {
			t.Errorf("%s: %q, want %q", path, states[path], w)
		}
	}
	if len(unused) != 0 {
		t.Errorf("unused %q", unused)
	}
	routes, unused := read("version: 1\naccess:\n  tables:\n    - table: ROUTE_ROLES\n      file: src/web.ts\n")
	for key, w := range map[string]string{"GET /reports": `declared ROUTE_ROLES "reader" src/web.ts:5`, "DELETE /reports/{id}": `declared ROUTE_ROLES "admin" src/web.ts:7`} {
		if routes[key] != w {
			t.Errorf("%s: %q, want %q", key, routes[key], w)
		}
	}
	if len(unused) != 0 || strings.HasPrefix(routes["GET /health"], "declared") {
		t.Errorf("unused %q, health %q", unused, routes["GET /health"])
	}
	forms, unused := read("version: 1\naccess:\n  tables:\n    - table: FORMS\n      file: src/web.ts\n")
	for _, name := range []string{"list", "null", "void", "text", "not", "nobody", "none", "number"} {
		if strings.HasPrefix(forms["GET /f/"+name], "declared") {
			t.Errorf("/f/%s needs nothing: %q", name, forms["GET /f/"+name])
		}
	}
	for name, needs := range map[string]string{"some": `["reader","writer"]`, "admin": "ADMIN", "owner": "Roles.owner", "call": `roleOf("x")`, "{id}": `"param"`} {
		if !strings.HasPrefix(strings.ReplaceAll(forms["GET /f/"+name], " ", ""), "declaredFORMS"+needs+"src/web.ts:") {
			t.Errorf("/f/%s: %q", name, forms["GET /f/"+name])
		}
	}
	if len(unused) != 1 || unused[0] != "1 entry in FORMS (src/web.ts) names no procedure or route that Graphvein lists: GET /f/gone." {
		t.Errorf("unused %q", unused)
	}
	spread, unused := read("version: 1\naccess:\n  tables:\n    - table: SPREAD\n      file: src/web.ts\n")
	if strings.HasPrefix(spread["GET /reports"], "declared") || strings.HasPrefix(spread["POST /reports"], "declared") || !strings.HasPrefix(spread["GET /health"], "declared") {
		t.Errorf("spread %v", spread)
	}
	if len(unused) != 1 || unused[0] != "2 entries in SPREAD (src/web.ts) are not used: a later part of the object, which Graphvein can't read, may replace them." {
		t.Errorf("unused %q", unused)
	}
	if _, unused := read(strings.Replace(table, "src/scopes.ts", "src/nofile.ts", 1)); len(unused) != 1 || unused[0] != "The index has no file src/nofile.ts." {
		t.Errorf("a missing file: %q", unused)
	}
	if _, unused := read(strings.Replace(table, "REQUIRED_SCOPES", "LABELS", 1)); len(unused) != 1 || unused[0] != "Graphvein found no table LABELS in src/scopes.ts whose keys are procedures or routes." {
		t.Errorf("a table of two entries: %q", unused)
	}
}
