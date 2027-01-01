package changes

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestPossibleRouteStatus checks that the report gives a call the group of the
// other views (row PR-2), and only a client call.
func TestPossibleRouteStatus(t *testing.T) {
	attrs := map[string]any{"status": "unmatched", "paths": []any{map[string]any{"status": "unmatched", "possible_routes": []any{map[string]any{"id": "route:a", "name": "GET /a"}}}}}
	for kind, want := range map[string]any{"client_call": "possible_route", "rpc_call": "unmatched"} {
		if got := (&classifier{}).value(&contract.Node{Kind: kind, Attributes: attrs}, "status"); got != want {
			t.Errorf("%s: %v, want %v", kind, got, want)
		}
	}
	if got := (&classifier{}).value(&contract.Node{Kind: "client_call"}, "status"); got != nil {
		t.Errorf("a call without a status: %v", got)
	}
}
