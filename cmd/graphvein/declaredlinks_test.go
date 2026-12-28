package main

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/query"
)

// TestDeclaredLinks: an entry of graphvein.yaml is said once with the number
// of results it covers; each result has a short mark.
func TestDeclaredLinks(t *testing.T) {
	result := func(kind, identity string, attributes map[string]any, path ...contract.Edge) query.Result {
		var r query.Result
		r.Node.Kind, r.Node.Identity, r.Node.Attributes, r.Path = kind, identity, attributes, path
		return r
	}
	declared := map[string]any{"assumes": []any{"user_declared_wrapper"}, "declared_wrapper": map[string]any{"module": "web/api.ts", "function": "get", "prefix": "/api"}}
	results := []query.Result{
		result("client_call", "a", declared),
		result("client_call", "b", declared),
		result("function", "f", nil, contract.Edge{Source: "f", Target: "a"}),
		result("client_call", "c", map[string]any{}),
	}
	d := newDeclaredLinks(results)
	var b strings.Builder
	d.header(&b, len(results))
	if text := b.String(); strings.Count(text, "\n") != 1 || !strings.HasPrefix(text, "3 of 4 rest on graphvein.yaml, declared by you: ") || !strings.Contains(text, "web/api.ts") {
		t.Errorf("header %q", text)
	}
	for id, want := range map[string]string{"a": " declared by you", "b": " declared by you", "f": " declared by you", "c": ""} {
		if got := d.label(id); got != want {
			t.Errorf("%s is marked %q, want %q", id, got, want)
		}
	}
}
