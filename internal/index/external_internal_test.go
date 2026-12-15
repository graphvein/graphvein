package index

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// TestDedupeExternalSystems checks that two passes naming one host give
// one external_system record (row CE9).
func TestDedupeExternalSystems(t *testing.T) {
	a, b := outbound.ExternalSystemNode("api.github.com"), outbound.ExternalSystemNode("API.github.com")
	other := contract.Node{Kind: "route", Identity: "route:x#GET%20%2F"}
	got := dedupeExternalSystems([]contract.Node{a, other, b, outbound.ExternalSystemNode("pypi.org")})
	if len(got) != 3 || got[0].Identity != a.Identity || got[1].Identity != other.Identity || got[2].Name != "pypi.org" {
		t.Errorf("deduplicated: %+v", got)
	}
}
