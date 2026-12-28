package changes

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
)

// TestDecisionRows: decision records and their edges (ADR 0138) are listed
// facts of row C16, not unclassified ones.
func TestDecisionRows(t *testing.T) {
	for _, kind := range []string{decision.KindRecord, decision.KindLeftOut} {
		if got := nodeRow(&contract.Node{Kind: kind}); got != "C16" {
			t.Errorf("%s: %s", kind, got)
		}
	}
	for _, kind := range []string{decision.EdgeReplaces, decision.EdgeAmends, decision.EdgeNames} {
		if got := (&classifier{}).edgeRow(&contract.Edge{Kind: kind}); got != "C16" {
			t.Errorf("%s: %s", kind, got)
		}
	}
}
