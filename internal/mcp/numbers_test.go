package mcp

import (
	"encoding/json"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestIntegerArgumentForms checks that a tool takes a whole number however
// the client writes it: some clients send 2.0 or 2e0 for 2. go-sdk v1.9.0
// passed these through its schema check and then failed to decode them, so
// the call was refused (fixed in v1.9.1). A fraction stays refused.
func TestIntegerArgumentForms(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := apiFixtureRoot(t)
		indexRepository(t, root, w, "api")
		c := startSession(t, Options{Root: root, Repository: "api", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		for _, number := range []string{"2", "2.0", "2e0"} {
			env := callEnvelope(t, c, "endpoints", map[string]any{"limit": json.RawMessage(number)})
			results, _ := env["results"].([]any)
			if len(results) != 2 {
				t.Errorf("limit %s: %d results, want 2", number, len(results))
			}
		}
		res := c.call("tools/call", map[string]any{"name": "endpoints", "arguments": map[string]any{"limit": json.RawMessage("2.5")}})
		if refused, _ := res["isError"].(bool); !refused {
			t.Errorf("limit 2.5 was accepted: %v", res)
		}
	})
}
