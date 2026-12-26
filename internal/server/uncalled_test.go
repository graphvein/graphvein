package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// TestUncalledViews checks the verdicts of routes without a linked caller
// (ADR 0114) on the uncalled-routes fixture: jQuery requests through an
// nginx gateway, one to a public host, a request helper exported through an
// object, a call whose end is not known and one without a known address. The goldens are the API page's inputs.
func TestUncalledViews(t *testing.T) {
	historyRoute := "/api/v0/api/endpoint?id=" + url.QueryEscape("route:user/server.js#GET%20%2Fhistory%2F%3Aid")
	backends(t, func(t *testing.T, w, s store.Store) {
		root := upFixtureRoot(t, "uncalled-routes")
		indexRepository(t, root, w, "shop")
		opt := testOptions(root, s)
		opt.Repository = "shop"
		read := func(path string) []byte {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			return rec.Body.Bytes()
		}
		for name, path := range map[string]string{"api-endpoints-uncalled": "/api/v0/api/endpoints?transport=http", "api-endpoint-uncalled": historyRoute} {
			golden.CheckRoot(t, filepath.Join("testdata", name+".golden.json"), normalizeAPI(t, read(path)), root)
		}
		type list struct {
			Transports []struct {
				Uncalled  *uncalled.Summary `json:"uncalled"`
				Endpoints []struct {
					Name     string          `json:"name"`
					ID       string          `json:"id"`
					Uncalled *uncalled.Brief `json:"uncalled"`
				} `json:"endpoints"`
			} `json:"transports"`
		}
		var production, tests list
		if err := json.Unmarshal(read("/api/v0/api/endpoints?transport=http"), &production); err != nil {
			t.Fatal(err)
		}
		want := map[string]uncalled.Brief{
			"GET /uniqueid": {Verdict: uncalled.PossibleCallers, PossibleCount: 1}, "GET /history/:id": {Verdict: uncalled.PossibleCallers, PossibleCount: 1},
			"POST /login": {Verdict: uncalled.PossibleCallers, PossibleCount: 1}, "DELETE /sessions/:id": {Verdict: uncalled.AddressNotKnown},
			"GET /files/:folder/:name": {Verdict: uncalled.PossibleCallers, PossibleCount: 1},
			// Its helper is read through the object that holds it.
			"DELETE /devices/:id": {Verdict: uncalled.PossibleCallers, PossibleCount: 1},
			"PUT /settings":       {Verdict: uncalled.ClientsNotRead}, "PATCH /profile": {Verdict: uncalled.AddressNotKnown}, "GET /health": {Verdict: uncalled.NoCaller},
		}
		rows := production.Transports[0].Endpoints
		if len(rows) != len(want) {
			t.Fatalf("%d rows, want %d", len(rows), len(want))
		}
		for _, r := range rows {
			if r.Uncalled == nil || *r.Uncalled != want[r.Name] {
				t.Errorf("%s: %+v, want %+v", r.Name, r.Uncalled, want[r.Name])
			}
			// The list and the detail give one answer.
			var detail struct {
				Uncalled *uncalled.Result `json:"uncalled"`
			}
			if err := json.Unmarshal(read("/api/v0/api/endpoint?id="+url.QueryEscape(r.ID)), &detail); err != nil {
				t.Fatal(err)
			}
			if detail.Uncalled == nil || r.Uncalled == nil || detail.Uncalled.Brief() != *r.Uncalled {
				t.Errorf("%s: detail %+v, row %+v", r.Name, detail.Uncalled, r.Uncalled)
			}
		}
		if err := json.Unmarshal(read("/api/v0/api/endpoints?transport=http&scope=documentation"), &tests); err != nil {
			t.Fatal(err)
		}
		if tests.Transports[0].Uncalled != nil {
			t.Errorf("documentation scope has verdicts: %+v", tests.Transports[0].Uncalled)
		}
	})
}

// TestUncalledRoot checks that the source root filter chooses the callers a
// view lists and never the evidence: a call of another root may still reach
// the route, and a route linked from another root says so.
func TestUncalledRoot(t *testing.T) {
	files := map[string]string{
		"server/package.json": `{"name":"server","dependencies":{"express":"4.19.2"}}`,
		"server/app.js":       "const express = require(\"express\");\nconst app = express();\napp.get(\"/users/list\", (q, r) => r.json([]));\napp.get(\"/orders\", (q, r) => r.json([]));\napp.listen(3000);\n",
		"web/package.json":    `{"name":"web"}`,
		"web/a.js":            "function load() {\n  $.get(\"/users/list\");\n  fetch(\"/orders\");\n}\n",
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		for name, text := range files {
			p := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexRepository(t, root, w, "roots")
		opt := testOptions(root, s)
		opt.Repository = "roots"
		read := func(path string, v any) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
				t.Fatal(err)
			}
		}
		for query, want := range map[string]map[string]uncalled.Brief{
			"": {"GET /users/list": {Verdict: uncalled.PossibleCallers, PossibleCount: 1}},
			"&root=server": {
				"GET /users/list": {Verdict: uncalled.PossibleCallers, PossibleCount: 1},
				"GET /orders":     {Verdict: uncalled.OtherRoot},
			},
		} {
			var list struct {
				Transports []struct {
					Endpoints []struct {
						Name     string          `json:"name"`
						ID       string          `json:"id"`
						Uncalled *uncalled.Brief `json:"uncalled"`
					} `json:"endpoints"`
				} `json:"transports"`
			}
			read("/api/v0/api/endpoints?transport=http"+query, &list)
			got := map[string]uncalled.Brief{}
			for _, r := range list.Transports[0].Endpoints {
				var detail struct {
					Uncalled *uncalled.Result `json:"uncalled"`
				}
				read("/api/v0/api/endpoint?id="+url.QueryEscape(r.ID)+query, &detail)
				if (r.Uncalled == nil) != (detail.Uncalled == nil) || r.Uncalled != nil && detail.Uncalled.Brief() != *r.Uncalled {
					t.Errorf("%q %s: detail %+v, row %+v", query, r.Name, detail.Uncalled, r.Uncalled)
				}
				if r.Uncalled != nil {
					got[r.Name] = *r.Uncalled
				}
				if r.Name == "GET /orders" && detail.Uncalled != nil && detail.Uncalled.Text != "No linked caller in this source root. 1 caller is linked in another source root of this repository." {
					t.Errorf("text %q", detail.Uncalled.Text)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%q: %+v, want %+v", query, got, want)
			}
		}
	})
}
