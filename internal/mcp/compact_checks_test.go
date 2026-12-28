package mcp

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestCompactChecks: a further check that repeats the check's own call is left
// out where also_asks_for says it; another one stays.
func TestCompactChecks(t *testing.T) {
	line := func(n string) json.Number { return json.Number(n) }
	own := map[string]any{"text": "auth(Permission.A)", "file": "a.ts", "line": line("4")}
	owner := map[string]any{"text": "isOwner(x)", "file": "a.ts", "line": line("8")}
	check := func(asks any, further ...any) map[string]any {
		c := map[string]any{"name": "auth(Permission.A)", "file": "a.ts", "line": line("4"), "further_checks": further}
		if asks != nil {
			c["also_asks_for"] = asks
		}
		return c
	}
	got := compactChecks([]any{check("Permission.A", own), check("Permission.A", own, owner), check(nil, owner)})
	if _, ok := got[0].(map[string]any)["further_checks"]; ok {
		t.Errorf("the call stands twice: %v", got[0])
	}
	if f := got[1].(map[string]any)["further_checks"]; !reflect.DeepEqual(f, []any{owner}) {
		t.Errorf("another further check: %v", f)
	}
	if !reflect.DeepEqual(got[2], check(nil, owner)) {
		t.Errorf("a check without its own: %v", got[2])
	}
}
