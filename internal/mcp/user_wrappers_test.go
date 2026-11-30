package mcp

import (
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
)

// TestWrapperAssumptions checks that a link from a call through a
// user-declared wrapper (ADR 0097, row UD-L1) lists the assumption under
// wrapper_assumptions and adds its text, naming the declaration, to the
// envelope's assumptions.
func TestWrapperAssumptions(t *testing.T) {
	attrs := map[string]any{"declared_wrapper": map[string]any{"module": "web/api.ts", "function": "fetchData"}, "assumes": []any{clients.AssumeUserDeclaredWrapper}}
	e := &Envelope{}
	out := e.prefixAssumed(attrs, "route:r", "MC-14")
	ids, _ := out["wrapper_assumptions"].([]any)
	if len(out) != 1 || len(ids) != 1 || ids[0] != clients.AssumeUserDeclaredWrapper {
		t.Fatalf("keys %v", out)
	}
	if len(e.Assumptions) != 1 || e.Assumptions[0].ID != clients.AssumeUserDeclaredWrapper || e.Assumptions[0].Text != clients.DeclaredWrapperText(attrs) {
		t.Errorf("envelope assumptions %+v", e.Assumptions)
	}
}
