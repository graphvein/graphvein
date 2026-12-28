package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
)

// deleteFlow is the answer-scope fixture's DELETE /flows/:id: one
// production caller (web/src/flows.js) and two documentation examples.
const deleteFlow = "route:api/server.js#DELETE%20%2Fflows%2F%3Aid"

// TestDocumentationScopeAPI checks rows DS-A1 (T124) on the answer-scope
// fixture: production scope leaves the documentation calls out of the
// counts, callers and never-called counts and states what it left out;
// documentation scope lists those calls with the production endpoints;
// all keeps every call. The goldens are the API page's inputs.
func TestDocumentationScopeAPI(t *testing.T) {
	cases := []apiCase{
		{"api-endpoints-documentation", "scope", "/api/v0/api/endpoints?transport=http"},
		{"api-endpoints-documentation-scope", "scope", "/api/v0/api/endpoints?transport=http&scope=documentation"},
		{"api-endpoint-documentation", "scope", "/api/v0/api/endpoint?id=" + url.QueryEscape(deleteFlow)},
		{"api-endpoint-documentation-all", "scope", "/api/v0/api/endpoint?scope=all&id=" + url.QueryEscape(deleteFlow)},
		{"api-endpoint-documentation-with", "scope", "/api/v0/api/endpoint?scope=with_documentation&id=" + url.QueryEscape(deleteFlow)},
		{"api-endpoints-documentation-with", "scope", "/api/v0/api/endpoints?transport=http&scope=with_documentation"},
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := upFixtureRoot(t, "answer-scope")
		indexRepository(t, root, w, "scope")
		opt := testOptions(root, s)
		opt.Repository = "scope"
		for _, tc := range cases {
			rec := get(t, opt, http.MethodGet, tc.path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", tc.path, rec.Code, rec.Body.String())
			}
			v := normalizeAPI(t, rec.Body.Bytes())
			golden.CheckRoot(t, filepath.Join("testdata", tc.name+".golden.json"), v, root)
		}
		var production struct {
			Transports []struct {
				NeverCalled int `json:"never_called"`
				Calls       struct {
					Total int `json:"total"`
				} `json:"calls"`
				DocumentationLeftOut *struct {
					Calls                     int    `json:"calls"`
					CalledOnlyByDocumentation int    `json:"called_only_by_documentation"`
					How                       string `json:"how"`
				} `json:"documentation_left_out"`
			} `json:"transports"`
		}
		rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoints?transport=http", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &production); err != nil {
			t.Fatal(err)
		}
		tr := production.Transports[0]
		if tr.DocumentationLeftOut == nil || tr.DocumentationLeftOut.Calls != 6 || tr.DocumentationLeftOut.CalledOnlyByDocumentation != 2 || tr.DocumentationLeftOut.How != "scope=with_documentation" {
			t.Errorf("documentation_left_out %+v", tr.DocumentationLeftOut)
		}
		// Production calls: web (2), docs/server, doc/tools and docs/worker
		// (row DS-P: Compose, a route, an image build).
		if tr.Calls.Total != 5 || tr.NeverCalled != 4 {
			t.Errorf("production calls %d, never called %d", tr.Calls.Total, tr.NeverCalled)
		}
		if rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoints?transport=http&scope=docs", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("scope docs: %d", rec.Code)
		}
	})
}

// TestStatusRunCommit checks the MC-1 fix (T124): the last run's commit is
// the commit the run recorded from the checkout's HEAD (kept with the
// run's change journal entry) when the snapshot header names none.
func TestStatusRunCommit(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := upFixtureRoot(t, "answer-scope")
		ctx := context.Background()
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, root, w, &stream, index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}); err != nil {
			t.Fatal(err)
		}
		const commit = "0123456789abcdef0123456789abcdef01234567"
		dirty := false
		if err := ingest.Stream(ctx, &stream, store.WithRunOptions(w, store.RunOptions{Commit: commit, Dirty: &dirty})); err != nil {
			t.Fatal(err)
		}
		rec := get(t, testOptions(root, s), http.MethodGet, "/api/v0/status", nil)
		var body struct {
			Index struct {
				LastRun struct {
					Commit string `json:"commit"`
				} `json:"last_run"`
			} `json:"index"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Index.LastRun.Commit != commit {
			t.Errorf("last_run.commit %q, want %q (%s)", body.Index.LastRun.Commit, commit, rec.Body.String())
		}
	})
}
