package mcp

import (
	"reflect"
	"testing"
)

// TestCompactMiddlewareItem checks that a middleware's item names the
// middleware, both places, its condition and what it assumes in the compact
// shape (row MC-12).
func TestCompactMiddlewareItem(t *testing.T) {
	got := shapeItem(newEnvelope("endpoint"), "header", map[string]any{
		"name": "x-api-key", "presence": "unknown", "access": "read_by_dependency", "schema": nil,
		"provenance": map[string]any{"kind": "read_in_middleware", "file": "auth.js", "line": 9, "assumes": []any{"SH-V1"}, "confidence": 0.3, "condition": "conditional registration", "chain": []any{map[string]any{"function": "requireKey", "file": "app.js", "line": 3}}},
	})
	want := map[string]any{"name": "x-api-key", "presence": "unknown", "access": "read_by_dependency", "type": "not read", "kind": "read_in_middleware", "middleware": "requireKey (app.js:3)", "at": "auth.js:9", "assumes": []any{"SH-V1"}, "confidence": 0.3, "condition": "conditional registration"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}
