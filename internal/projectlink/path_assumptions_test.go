package projectlink_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/projectlink"
)

// TestProjectLinkPathAssumptions checks that a project link to a route
// path entry resting on a path assumption (RO-V2 here; GR-V5 and RO-V1
// alike) stores the id in Assumes and ends its assumption with
// PathAssumptionNote, with the confidence of the
// row unchanged; a plain entry adds nothing.
func TestProjectLinkPathAssumptions(t *testing.T) {
	assumed := routeNode("route:server.ts#GET /z/b", "GET", "/z/b", "")
	assumed.Attributes["paths"].([]any)[0].(map[string]any)["assumptions"] = []any{"RO-V2"}
	plain := routeNode("route:server.ts#GET /plain", "GET", "/plain", "")
	for _, c := range []struct {
		template string
		assumes  []string
	}{
		{"/z/b", []string{"RO-V2"}},
		{"/plain", nil},
	} {
		t.Run(c.template, func(t *testing.T) {
			result := projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{
				member("front", callNode("call:a", "GET", c.template, nil)),
				member("api", assumed, plain),
			}})
			if len(result.Set.Links) != 1 {
				t.Fatalf("links %+v, want one", result.Set.Links)
			}
			l := result.Set.Links[0]
			if !reflect.DeepEqual(l.Assumes, c.assumes) {
				t.Fatalf("assumes %v, want %v", l.Assumes, c.assumes)
			}
			if note := projectlink.PathAssumptionNote(c.assumes); (c.assumes != nil) != strings.HasSuffix(l.Assumption, "; "+note) {
				t.Fatalf("assumption %q", l.Assumption)
			}
			if !strings.HasPrefix(l.Assumption, projectlink.DefaultAssumption) {
				t.Fatalf("assumption %q", l.Assumption)
			}
		})
	}
}

// TestProjectLinkPendingPathAssumption checks that a link to a route path
// entry resting on a path assumption without an adjudicated band (GR-V7,
// T126 review rcg-B1; GR-V8 and GR-V9, T126 review 2, V7) takes the "not
// yet checked on real code" confidence, 0.3.
func TestProjectLinkPendingPathAssumption(t *testing.T) {
	for _, id := range []string{"GR-V7", "GR-V8", "GR-V9", "GR-V10"} {
		assumed := routeNode("route:main.go#GET /x", "GET", "/x", "")
		assumed.Attributes["paths"].([]any)[0].(map[string]any)["assumptions"] = []any{id}
		result := projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{
			member("front", callNode("call:a", "GET", "/x", nil)),
			member("api", assumed),
		}})
		if len(result.Set.Links) != 1 {
			t.Fatalf("%s: links %+v, want one", id, result.Set.Links)
		}
		if l := result.Set.Links[0]; l.Confidence != 0.3 || !reflect.DeepEqual(l.Assumes, []string{id}) {
			t.Fatalf("link %+v, want %s at 0.3", l, id)
		}
	}
}

// TestProjectLinkOpenRoute checks row LF-4 of docs/extract/clients.md in
// the project pass: a route path without a literal segment takes another
// member's call only when a consumes entry names the provider, and leaves
// a call another provider's literal route takes to that route.
func TestProjectLinkOpenRoute(t *testing.T) {
	front := member("front", callNode("call:a", "GET", "/x", func(attrs, _ map[string]any) { attrs["base"] = "none" }))
	open := member("docs", routeNode("route:docs.go#ANY /", "ANY", "/{*}", ""))
	api := member("api", routeNode("route:api.go#GET /x", "GET", "/x", ""))
	link := func(members ...projectlink.Member) []string {
		var out []string
		for _, l := range projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: members}).Set.Links {
			out = append(out, l.Target.Identity)
		}
		return out
	}
	if got := link(front, open); got != nil {
		t.Errorf("undeclared: links %v, want none", got)
	}
	if got := link(front, open, api); !reflect.DeepEqual(got, []string{"route:api.go#GET /x"}) {
		t.Errorf("beside a literal route: links %v", got)
	}
	front.Consumes = []config.Consume{{Repository: "docs"}}
	if got := link(front, open); !reflect.DeepEqual(got, []string{"route:docs.go#ANY /"}) {
		t.Errorf("declared: links %v", got)
	}
}
