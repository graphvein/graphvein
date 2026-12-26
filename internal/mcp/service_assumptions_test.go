package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// TestLinkServiceAssumptions: a link a service identity row placed carries
// that row's assumption ids as service_assumptions on the caller and on the
// step, and their filled texts in the envelope's assumptions.
func TestLinkServiceAssumptions(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyFixtureTest(t, "../../testdata/fixtures/outbound-typescript", map[string]string{"_compose.yml": "compose.yml"})
		indexRepository(t, root, w, "svc")
		route, id, text := "", "", ""
		calls, err := s.Nodes(t.Context(), "svc", store.Query{Kind: "client_call"})
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range calls {
			route, id, text = identityLink(n)
			if route != "" {
				break
			}
		}
		if route == "" {
			t.Fatal("the fixture links no call through a service identity row with an assumption")
		}
		session := runSession(t, Options{Root: root, Repository: "svc", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
			{"endpoint", args("target", route)},
			{"callers", args("target", route)},
		})
		for _, c := range session.Calls {
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			quoted, _ := json.Marshal(text)
			if out := string(data); !strings.Contains(out, `"service_assumptions":["`+id+`"`) || !strings.Contains(out, string(quoted)) {
				t.Errorf("no %s (%s) in %.1500s", id, text, out)
			}
		}
	})
}

// identityLink is the first route a call links through a service identity
// row, with that row's first assumption and its text.
func identityLink(n contract.Node) (route, id, text string) {
	first := func(v any) string {
		if list := listOf(v); len(list) > 0 {
			return str(list[0])
		}
		return ""
	}
	for _, raw := range listOf(n.Attributes["paths"]) {
		p, _ := raw.(map[string]any)
		si, _ := p["service_identity"].(map[string]any)
		if si == nil {
			si, _ = n.Attributes["service_identity"].(map[string]any)
		}
		if p["status"] == "linked" && strings.HasPrefix(first(si["assumes"]), "SI-V") {
			return first(p["candidates"]), first(si["assumes"]), first(si["assumption_texts"])
		}
	}
	return "", "", ""
}
