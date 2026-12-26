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

// TestLinkAssumptionsServiceIdentity: a server-side call a service identity
// row placed names that row's assumptions with their filled texts, those of
// the entry that links the route before the call's own.
func TestLinkAssumptionsServiceIdentity(t *testing.T) {
	route := "route:svc/app.py#GET%20%2Forders"
	identity := func(text string) map[string]any {
		return map[string]any{"row": "SI-2", "assumes": []any{"SI-V1", outbound.AssumeDeclaredService}, "assumption_texts": []any{text, "declared"}}
	}
	entry := map[string]any{"status": "linked", "candidates": []any{route}, "service_identity": identity("the entry's")}
	attrs := map[string]any{"service_identity": identity("the call's"), "paths": []any{entry}}
	want := func(name string, got []LinkAssumption, text string) {
		t.Helper()
		if len(got) != 1 || got[0].ID != "SI-V1" || got[0].Text != text {
			t.Errorf("%s: %+v", name, got)
		}
	}
	want("entry", LinkAssumptions(attrs, route), "the entry's")
	delete(entry, "service_identity")
	want("call", LinkAssumptions(attrs, route), "the call's")
	want("no route", LinkAssumptions(attrs, ""), "the call's")
	if got := LinkAssumptions(map[string]any{"service_identity": map[string]any{"row": "SI-1"}}, route); len(got) != 0 {
		t.Errorf("a proven identity states no assumption: %+v", got)
	}
}
