package projectlink_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/projectlink"
)

// TestVersionedDocsLink checks that a project link from a call in a
// versioned documentation copy (T096 D, row VD-L1) ends its assumption
// with the copy's text and its assumes with versioned_docs, at the same
// confidence as the same call outside a copy.
func TestVersionedDocsLink(t *testing.T) {
	back := member("back", routeNode("route:server.ts#GET /users", "GET", "/users", ""))
	plain := callNode("client_call:api.ts#GET /users", "GET", "/users", nil)
	copied := callNode("client_call:docs/versioned_docs/version-1.9.0/api.js#GET /users", "GET", "/users", func(a, p map[string]any) {
		a["versioned_docs"] = map[string]any{"layout": "docusaurus", "folder": "docs/versioned_docs/version-1.9.0", "version": "1.9.0"}
	})
	copied.File = "docs/versioned_docs/version-1.9.0/api.js"
	result := projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{member("front", plain, copied), back}})
	byID := map[string]int{}
	for i, l := range result.Set.Links {
		byID[l.Source.Identity] = i
	}
	pi, ok1 := byID[plain.Identity]
	ci, ok2 := byID[copied.Identity]
	if !ok1 || !ok2 {
		t.Fatalf("links %+v", result.Set.Links)
	}
	p, c := result.Set.Links[pi], result.Set.Links[ci]
	text := clients.VersionedDocsText(copied.Attributes)
	if c.Confidence != p.Confidence || c.Assumption != p.Assumption+"; "+text || !strings.HasSuffix(c.Assumption, text) {
		t.Errorf("copied link %+v, plain %+v", c, p)
	}
	if len(c.Assumes) == 0 || c.Assumes[len(c.Assumes)-1] != clients.AssumeVersionedDocs || slices.Contains(p.Assumes, clients.AssumeVersionedDocs) {
		t.Errorf("assumes: copied %v, plain %v", c.Assumes, p.Assumes)
	}
}
