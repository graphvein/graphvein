package projectlink_test

import (
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/projectlink"
)

// TestAddressAssumptionsLink checks that a project link carries what the
// call's own address rests on (rows PB-1 and IW-5 of
// docs/extract/clients.md): the text, the id and the confidence.
func TestAddressAssumptionsLink(t *testing.T) {
	back := member("back", routeNode("route:server.ts#GET /users", "GET", "/users", ""))
	page := callNode("client_call:page.ts#GET users", "GET", "/users", func(a, p map[string]any) {
		p["page_base"] = map[string]any{"file": "index.html:4", "href": "/", "address": "users", "path": "/users"}
	})
	mocked := callNode("client_call:mock.ts#GET /users", "GET", "/users", func(a, p map[string]any) {
		a["build_guards"] = []map[string]any{{"name": "VITE_USE_MOCK", "value": "true", "place": "http.ts:9"}}
	})
	result := projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{member("front", page, mocked), back}})
	want := map[string][3]any{
		page.Identity:   {clients.AssumePageBase, "neither the build nor the server changes the base address / set in index.html:4, so users means /users", clients.PageBaseBand()},
		mocked.Identity: {clients.AssumeBuildGuard, "the production build does not set VITE_USE_MOCK to true", clients.BuildGuardBand()},
	}
	if len(result.Set.Links) != len(want) {
		t.Fatalf("links %+v", result.Set.Links)
	}
	for _, l := range result.Set.Links {
		w := want[l.Source.Identity]
		if !slices.Contains(l.Assumes, w[0].(string)) || len(l.Assumption) < len(w[1].(string)) || l.Assumption[len(l.Assumption)-len(w[1].(string)):] != w[1] || l.Confidence != w[2] {
			t.Errorf("link %+v, want %v", l, w)
		}
	}
}

// TestAddressBasesLink checks rows AB-1 to AB-3 of docs/extract/clients.md
// between repositories: what a link leaves out, and what is said of a call
// that matches a route only without its base.
func TestAddressBasesLink(t *testing.T) {
	back := member("back", routeNode("route:server.ts#GET /users", "GET", "/users", ""), routeNode("route:server.ts#GET /two", "GET", "/two", ""))
	base := func(id, path string, put map[string]any) contract.Node {
		return callNode("client_call:"+id, "GET", path, func(a, p map[string]any) {
			a["base"], a["base_expression"] = "unresolved", "U + '/v9'"
			for k, v := range put {
				p[k] = v
			}
		})
	}
	open := base("open.ts#GET /users", "/users", map[string]any{"base_setting": "API_URL"})
	written := base("written.ts#GET /users", "/users", map[string]any{"base_setting": "API_URL", "base_path": "/v1", "base_path_file": ".env.example"})
	closed := base("closed.ts#GET /two", "/two", map[string]any{"base_not_dropped": true})
	result := projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{member("front", open, written, closed), back}})
	bands := map[string]float64{open.Identity: clients.OpenBaseBand(), written.Identity: clients.OpenPathBand()}
	want := map[string]string{
		open.Identity:    projectlink.DefaultAssumption + "; API_URL holds no path",
		written.Identity: projectlink.DefaultAssumption + "; API_URL ends in /v1, as in .env.example",
	}
	if len(result.Set.Links) != len(want) {
		t.Fatalf("links %+v", result.Set.Links)
	}
	for _, l := range result.Set.Links {
		if l.Assumption != want[l.Source.Identity] || l.Confidence != bands[l.Source.Identity] {
			t.Errorf("link %q at %v, want %q", l.Assumption, l.Confidence, want[l.Source.Identity])
		}
	}
	reason := ""
	for _, o := range result.Outcomes {
		if o.Source.Identity == closed.Identity {
			reason = o.Reason
		}
	}
	if want := "This call matches route:server.ts#GET /two in back only without its base address U + '/v9', which may hold a path. If the server receives it without that path, add this code's folder with the value \"\" under clients.base_paths in this repository's graphvein.yaml."; reason != want {
		t.Errorf("reason %q", reason)
	}
}
