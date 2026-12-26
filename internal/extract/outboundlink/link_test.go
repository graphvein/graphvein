package outboundlink

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// TestLiteralRoute checks that a root or catch-all route is never a
// suggested target.
func TestLiteralRoute(t *testing.T) {
	route := func(templates ...string) contract.Node {
		var paths []any
		for _, p := range templates {
			paths = append(paths, map[string]any{"template": p})
		}
		return contract.Node{Kind: "route", Attributes: map[string]any{"paths": paths}}
	}
	for _, c := range []struct {
		n    contract.Node
		want bool
	}{
		{route("/"), false}, {route("/{id}"), false}, {route("/{rest...}"), false}, {route("/invoices"), true}, {route("/", "/v1/{id}"), true},
	} {
		if got := LiteralRoute(c.n); got != c.want {
			t.Errorf("%v: %v, want %v", c.n.Attributes, got, c.want)
		}
	}
}

// TestEndpointPath checks the path an endpoint receives: the base's path
// and the call's as the client joins them, or a gateway's forwarded path.
func TestEndpointPath(t *testing.T) {
	for _, c := range []struct {
		id         outbound.Identity
		join, want string
	}{
		{outbound.Identity{}, outbound.JoinText, "/x"},
		{outbound.Identity{BasePath: "/api"}, outbound.JoinText, "/api/x"},
		{outbound.Identity{BasePath: "/api/"}, outbound.JoinText, "/api//x"},
		{outbound.Identity{BasePath: "/api/"}, outbound.JoinAxios, "/api/x"},
		{outbound.Identity{BasePath: "/api/"}, outbound.JoinURL, "/x"},
		{outbound.Identity{GatewayPath: "/v1/x"}, outbound.JoinText, "/v1/x"},
	} {
		if got := EndpointPath(c.id, "/x", c.join); got != c.want {
			t.Errorf("%+v joined by %q: %q, want %q", c.id, c.join, got, c.want)
		}
	}
}

// TestDeclaredAddressLink: the endpoint of a declared service is all its
// folders without the excluded ones, and a branch keeps its assumption
// beside the address (row SI-D5).
func TestDeclaredAddressLink(t *testing.T) {
	route := func(file, path string) contract.Node {
		id, _ := contract.Identity("route", file, "GET "+path)
		return contract.Node{Identity: id, Kind: "route", File: file, Attributes: map[string]any{"method": "GET", "paths": []any{map[string]any{"template": path, "conditional": false, "resolution": "resolved"}}}}
	}
	l := New([]contract.Node{route("a/x.go", "/a"), route("a/sub/x.go", "/sub"), route("b/x.go", "/b"), route("c/x.go", "/c")})
	id := outbound.Identity{Row: outbound.RowDeclaredAddress, Placed: true, Service: "s", Endpoint: "a", More: []string{"b"}, Exclude: []string{"a/sub"}, Address: "s:1",
		Confidence: 0.3, Assumes: []string{outbound.AssumeDeclaredAddress}}
	for path, want := range map[string]string{"/a": "linked", "/b": "linked", "/sub": "unmatched", "/c": "unmatched"} {
		if r := l.Link(id, "GET", path, false, false); r.Status != want {
			t.Errorf("%s: %+v, want %s", path, r, want)
		}
	}
	if b := WithBranch(id, "x.go", 3); len(b.Assumes) != 2 || b.Assumes[1] != AssumeBranch || b.Confidence != 0.3 {
		t.Errorf("a branch: %+v", b)
	}
	attr := IdentityAttribute(id)
	if attr["address"] != "s:1" || len(attr["endpoints"].([]string)) != 2 || attr["address_path"] != nil {
		t.Errorf("attribute: %v", attr)
	}
}
