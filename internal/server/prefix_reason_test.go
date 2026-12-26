package server

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestStoredPrefixReason checks that a route that stores why the start of
// its path is not known (Spring MVC, ADR 0118) is shown with that reason,
// and any other route with the words of its reason code.
func TestStoredPrefixReason(t *testing.T) {
	entry := []any{map[string]any{"template": "/moved", "prefix": "unresolved", "prefix_reason": "route_prefix_unresolved", "hop": nil}}
	const own = "the app sets its path prefix in code (setContextPath)"
	for reason, want := range map[string]string{own: "prefix unknown: " + own, "": prefixReasonText("route_prefix_unresolved")} {
		attrs := map[string]any{"paths": []any{}, "unresolved_prefix_paths": entry}
		if reason != "" {
			attrs["prefix_unknown_reason"] = reason
		}
		got := routePrefix(contract.Node{Kind: "route", Attributes: attrs}, scopeProduction)
		if got == nil || got.ReasonText != want {
			t.Errorf("reason %q: %+v, want %q", reason, got, want)
		}
	}
}
