package server

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestUnplacedInGhost checks that an unplaced server-side call (ADR 0107)
// counts in CE1's not-linked ghost and an external one does not.
func TestUnplacedInGhost(t *testing.T) {
	for status, want := range map[string]bool{"unplaced": true, "external": false, "linked": false, "dynamic": true} {
		n := contract.Node{Kind: "client_call", Attributes: map[string]any{"status": status}}
		if got := unlinkedStatus(n); got != want {
			t.Errorf("status %s: in the ghost %v, want %v", status, got, want)
		}
	}
}
