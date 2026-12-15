package clients

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// TestLinkAssumptionsDeclaredOutbound: a server-side call a declaration
// made (rows SI-D2 and clients.request_helpers) names it among its link
// assumptions, with a text naming the declaration, so every view that
// lists a link's assumptions labels it declared by you.
func TestLinkAssumptionsDeclaredOutbound(t *testing.T) {
	route := "route:svc/app.py#GET%20%2Forders"
	attrs := map[string]any{"declared_base": "https://api.example.com", "declared_request_helper": "function:svc/http.py#fetch",
		"service_identity": map[string]any{"row": outbound.RowDeclaredExample},
		"paths":            []any{map[string]any{"status": "linked", "candidates": []any{route}, "assumes": []any{outbound.AssumeDeclaredExample, outbound.AssumeDeclaredHelper}}}}
	got := LinkAssumptions(attrs, route)
	ids := map[string]string{}
	for _, a := range got {
		ids[a.ID] = a.Text
	}
	if !strings.Contains(ids[outbound.AssumeDeclaredExample], "clients.example_bases") || !strings.Contains(ids[outbound.AssumeDeclaredHelper], "clients.request_helpers") || len(got) != 2 {
		t.Errorf("declared assumptions %+v", got)
	}
	external := LinkAssumptions(map[string]any{"status": "external", "declared_base": "MAILER_URL", "service_identity": map[string]any{"row": outbound.RowDeclaredExternal}}, "")
	if len(external) != 1 || external[0].ID != outbound.AssumeDeclaredExternal || !strings.Contains(external[0].Text, "MAILER_URL") {
		t.Errorf("declared external %+v", external)
	}
}
