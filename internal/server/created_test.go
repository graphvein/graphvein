package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/traverse"
)

// TestCreatedClass is rows WK-1 and NX-4 in the views: the tables, the chain,
// the flow and the outside systems of a route that creates a class.
func TestCreatedClass(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		ctx := context.Background()
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/ts-created")); err != nil {
			t.Fatal(err)
		}
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, root, w, &stream, index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: filepath.Join(t.TempDir(), "cache")}}); err != nil {
			t.Fatal(err)
		}
		if err := ingest.Stream(ctx, &stream, w); err != nil {
			t.Fatal(err)
		}
		report, err := access.Read(ctx, s, "fixture", access.Options{Tables: true})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]struct {
			tables   string
			complete bool
		}{
			"/plain": {"Log", true}, "/missing": {"", true},
			// A field with a call, a class that inherits its constructor
			// from the repository and one that inherits it from a library.
			"/radarr": {"Log", false}, "/twice": {"Log", false}, "/sub": {"", false}, "/away": {"", false},
		}
		for _, r := range report.Rows {
			var tables []string
			for _, table := range r.Tables {
				tables = append(tables, table.Name)
			}
			if w := want[r.Path]; strings.Join(tables, ",") != w.tables || r.TablesComplete != w.complete {
				t.Errorf("%s writes %v, all read %v; want %+v", r.Path, tables, r.TablesComplete, w)
			}
		}
		if len(report.Rows) != len(want) {
			t.Errorf("%d routes", len(report.Rows))
		}

		opt := testOptions(root, s)
		opt.Repository = "fixture"
		ask := func(path string, out any) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		const (
			route  = "route:src/server.ts#GET%20%2Fradarr"
			class  = "class:src/classes.ts#Radarr"
			movie  = "function:src/tables.ts#writeMovie"
			create = "method:src/classes.ts#Radarr.constructor"
		)
		var down, up struct {
			Downstream chainSide `json:"down"`
			Upstream   chainSide `json:"up"`
		}
		members := func(s chainSide) (ids []string) {
			for _, step := range s.Steps {
				for _, m := range step.Members {
					ids = append(ids, m.ID)
				}
			}
			return ids
		}
		ends := func(s chainSide) bool {
			return slices.ContainsFunc(s.Ends, func(e chainEnd) bool { return e.Member == class && e.Text == traverse.FieldsEndText })
		}
		ask(chainPath(route), &down)
		if got := members(down.Downstream); !slices.Contains(got, create) || slices.Contains(got, movie) || !ends(down.Downstream) {
			t.Errorf("chain of the route: %v, ends %+v", got, down.Downstream.Ends)
		}
		ask(chainPath(movie), &up)
		if got := members(up.Upstream); !slices.Contains(got, class) || slices.Contains(got, "function:src/server.ts#radarr") || !ends(up.Upstream) {
			t.Errorf("chain of writeMovie: %v, ends %+v", got, up.Upstream.Ends)
		}
		var flow struct {
			Nodes []struct {
				Node struct {
					Identity string `json:"identity"`
				} `json:"node"`
			} `json:"nodes"`
		}
		ask("/api/v0/api/flow?id="+url.QueryEscape(route), &flow)
		var shown []string
		for _, n := range flow.Nodes {
			shown = append(shown, n.Node.Identity)
		}
		if !slices.Contains(shown, create) || slices.Contains(shown, movie) {
			t.Errorf("flow of the route: %v", shown)
		}
		// The request in `report` is made by a field of the class only.
		calls, err := s.Nodes(ctx, "fixture", store.Query{Kind: "client_call"})
		if err != nil || len(calls) != 1 {
			t.Fatalf("client calls %v, %v", calls, err)
		}
		led, err := access.RoutesTo(ctx, s, "fixture", []string{calls[0].Identity})
		if err != nil || len(led[calls[0].Identity]) != 0 {
			t.Errorf("routes that lead to the request: %+v, %v", led, err)
		}
		if rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+url.QueryEscape(route), nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "report.example.com") {
			t.Errorf("outside systems of the route: status %d", rec.Code)
		}
	})
}

// TestInProcessPlaces is row CE4: a call in a function written in the
// registration of a route has an edge from the function around it and one
// from the route, and is one place of the link between the two parts.
func TestInProcessPlaces(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		ctx := context.Background()
		root := t.TempDir()
		for name, text := range map[string]string{
			"package.json":              `{ "name": "all", "private": true, "workspaces": ["packages/*"] }`,
			"packages/api/package.json": `{ "name": "api", "dependencies": { "express": "4.21.2", "lib": "workspace:*" } }`,
			"packages/lib/package.json": `{ "name": "lib", "main": "./index.ts" }`,
			"packages/lib/index.ts":     "export function helper(): void {}\n",
			"packages/api/server.ts": "import express from \"express\";\nimport { helper } from \"lib\";\nconst app = express();\n" +
				"export function register(): void {\n  app.get(\"/x\", () => {\n    helper();\n    helper();\n  });\n}\nregister();\napp.listen(1);\n",
		} {
			file := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, root, w, &stream, index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: filepath.Join(t.TempDir(), "cache")}}); err != nil {
			t.Fatal(err)
		}
		if err := ingest.Stream(ctx, &stream, w); err != nil {
			t.Fatal(err)
		}
		edges, err := s.Edges(ctx, "fixture", []string{"function:packages/lib/index.ts#helper"}, []string{"calls"}, store.Incoming)
		if err != nil || len(edges) != 2 {
			t.Fatalf("calls of helper: %+v, %v", edges, err)
		}
		opt := testOptions(root, s)
		opt.Repository = "fixture"
		rec := get(t, opt, http.MethodGet, "/api/v0/architecture", nil)
		var out struct {
			Links []archLink `json:"links"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("status %d, %v", rec.Code, err)
		}
		if len(out.Links) != 1 || out.Links[0].Count != 3 || out.Links[0].ByKind["calls"] != 2 || out.Links[0].ByKind["imports"] != 1 {
			t.Errorf("links %+v", out.Links)
		}
	})
}
