package outboundlink

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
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

// TestJoinBase checks the base URL's path joined to a call's path.
func TestJoinBase(t *testing.T) {
	for _, c := range [][3]string{{"", "/x", "/x"}, {"/api", "/x", "/api/x"}, {"/api/", "/x", "/api/x"}, {"/api", "/", "/api/"}} {
		if got := JoinBase(c[0], c[1]); got != c[2] {
			t.Errorf("JoinBase(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
