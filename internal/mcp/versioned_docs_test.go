package mcp

import (
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
)

// TestVersionedDocsAssumptions checks that a link from a call in a
// versioned documentation copy (T096 D, row VD-L1) lists the assumption
// under versioned_docs_assumptions and adds its text, naming the copy, to
// the envelope's assumptions.
func TestVersionedDocsAssumptions(t *testing.T) {
	attrs := map[string]any{"versioned_docs": map[string]any{"layout": "docusaurus", "folder": "docs/versioned_docs/version-1.9.0", "version": "1.9.0"}}
	e := &Envelope{}
	out := e.prefixAssumed(attrs, "route:r", "MC-14")
	ids, _ := out["versioned_docs_assumptions"].([]any)
	if len(out) != 1 || len(ids) != 1 || ids[0] != clients.AssumeVersionedDocs {
		t.Fatalf("keys %v", out)
	}
	if len(e.Assumptions) != 1 || e.Assumptions[0].ID != clients.AssumeVersionedDocs || e.Assumptions[0].Text != clients.VersionedDocsText(attrs) {
		t.Errorf("envelope assumptions %+v", e.Assumptions)
	}
}
