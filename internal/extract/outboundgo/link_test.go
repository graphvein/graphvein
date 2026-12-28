package outboundgo

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

const fixtureDir = "../../../testdata/fixtures/outbound-go"

func runFixture(t *testing.T) *linker {
	t.Helper()
	files, sources := loadFixture(t, fixtureDir)
	return run(Input{Files: files, Modules: map[string]string{".": "example.com/outbound"}, Routes: fixtureRoutes(t, files, sources), Resolver: identity.NewResolver(identity.NewModel(nil))})
}

// TestRowsReached keeps the pass and the claim tables 1:1 on the fixture:
// every row the pass tags is a row of the tables (an OB-U tag names its
// form), and the fixture reaches every v1 OB-GO row, every OB-A row but
// OB-A2 (no Go client has a base), OB-E3, SI-E1 and SI-6.
func TestRowsReached(t *testing.T) {
	l := runFixture(t)
	known := map[string]bool{"OB-E3": true}
	for _, table := range [][]outbound.Row{outbound.URLRows, outbound.GoRows} {
		for _, r := range table {
			known[r.ID] = true
		}
	}
	for _, r := range outbound.IdentityRows {
		known[r.ID] = true
	}
	unread := map[string]bool{"request_not_stored": true, "request_reassigned": true, "request_not_sent": true, "do_receiver_unknown": true, "dot_import": true,
		"proxy_not_stored": true, "proxy_reassigned": true, "proxy_director_changed": true, "proxy_target_not_read": true, "proxy_mount_not_read": true, "proxy_strip_not_prefix": true}
	for tag := range l.rows {
		id, form, sub := strings.Cut(tag, "/")
		switch {
		case id == outbound.RowUnknown && sub && unread[form]:
		case id == "OB-GO4" && sub && (form == outbound.FormatSprintf || form == outbound.FormatGoAppend || form == outbound.FormatURLString || form == outbound.JoinNetURL):
		case known[id] && !sub:
		case id == outbound.RowProjectIdentity && sub:
		default:
			t.Errorf("tag %q names no row of the tables", tag)
		}
	}
	want := []string{"OB-GO1", "OB-GO2", "OB-GO3", "OB-GO4/fmt.Sprintf", "OB-GO4/net/url", "OB-GO4/+=", "OB-GO4/url.URL.String", "OB-GO6", "OB-A1", "OB-A3", "OB-A4", "OB-A5", "OB-A6", "OB-A7", "OB-E3", "SI-E1", "SI-6",
		"OB-U/request_not_stored", "OB-U/do_receiver_unknown", "OB-U/proxy_director_changed", "OB-U/request_not_sent"}
	for _, w := range want {
		if l.rows[w] == 0 {
			t.Errorf("the fixture reaches no %s", w)
		}
	}
	for _, r := range outbound.GoRows {
		if r.Version == outbound.VersionLater && l.rows[r.ID] > 0 {
			t.Errorf("later row %s reached", r.ID)
		}
	}
}

// TestPlantedSecrets checks the storage rule on the fixture's planted
// values: a URL with credentials, a default of a secret-looking variable
// and a default with credentials never appear in any record.
func TestPlantedSecrets(t *testing.T) {
	l := runFixture(t)
	data, err := json.Marshal(struct {
		N, E, D any
	}{l.nodes, l.edges, l.diagnostics})
	if err != nil {
		t.Fatal(err)
	}
	for _, planted := range []string{"hunter2-planted", "s3cr3t-planted", "pa55-planted"} {
		if strings.Contains(string(data), planted) {
			t.Errorf("planted value %q stored", planted)
		}
	}
	// The env defaults that pass the classifier are kept (masked).
	defaults := map[string]bool{}
	for _, n := range l.nodes {
		if d, ok := n.Attributes["base_env_default"].(string); ok {
			defaults[d] = true
		}
	}
	var got []string
	for d := range defaults {
		got = append(got, d)
	}
	sort.Strings(got)
	if strings.Join(got, " ") != "http://orders:8080 http://shipping:7000 http://{redacted}@admin:9000" {
		t.Errorf("shown defaults %v", got)
	}
}

// TestDeclaredOutboundGo: the declarations of graphvein.yaml (rows SI-D,
// SI-D2, clients.request_helpers) on the fixture's unplaced calls: a
// declared external environment base and a declared external origin of
// a request a client no row reads become calls to an external system
// declared by you; a declared example is read by SI-7's rules; a request
// passed to a declared helper is read as sent where it is built. A call
// an SI row places is never changed by a declaration of its key.
func TestDeclaredOutboundGo(t *testing.T) {
	files, sources := loadFixture(t, fixtureDir)
	in := Input{Files: files, Modules: map[string]string{".": "example.com/outbound"}, Routes: fixtureRoutes(t, files, sources), Resolver: identity.NewResolver(identity.NewModel(nil)),
		Declared: outbound.NewDeclarations([]string{"ADMIN_URL", "https://api.github.com"}, []string{"https://hooks.example.com"}, []string{"send"}).WithServices(map[string]string{"ORDERS_URL": "member:orders-api"})}
	l := run(in)
	byID := map[string]map[string]any{}
	for _, n := range l.nodes {
		if n.Kind == "client_call" {
			byID[n.Identity] = n.Attributes
		}
	}
	si := func(a map[string]any) map[string]any { m, _ := a["service_identity"].(map[string]any); return m }
	admin := byID["client_call:services/calls.go#Credentials.GET%20db%2B%22%2Fv1%2Fadmin%22"]
	if admin["status"] != outbound.CallStatusExternal || admin["external_host"] != "ADMIN_URL" || admin["declared_base"] != "ADMIN_URL" || si(admin)["row"] != outbound.RowDeclaredExternal {
		t.Errorf("declared external environment base: %v", admin)
	}
	doer := byID["client_call:services/calls.go#Client.ThroughDoer.DELETE%20%22https%3A%2F%2Fapi.github.com%2Fx%22"]
	if doer["status"] != outbound.CallStatusExternal || doer["external_host"] != "api.github.com" || si(doer)["row"] != outbound.RowDeclaredExternal {
		t.Errorf("declared external origin of an unread client: %v", doer)
	}
	hooks := byID["client_call:services/calls.go#Local.POST%20%22https%3A%2F%2Fhooks.example.com%2Fnotify%22"]
	if si(hooks)["row"] != outbound.RowDeclaredExample || hooks["declared_base"] != "https://hooks.example.com" || hooks["status"] == outbound.CallStatusUnplaced {
		t.Errorf("declared example: %v", hooks)
	}
	handoff := byID["client_call:services/calls.go#Handoff.POST%20%22https%3A%2F%2Fapi.github.com%2Fhandoff%22"]
	if handoff["status"] == outbound.CallStatusUnplaced || handoff["declared_request_helper"] != "send" || handoff["unplaced_reason"] != nil {
		t.Errorf("declared request helper: %v", handoff)
	}
	// Row SI-D3: a member declaration stays unplaced for the project pass,
	// labelled declared by you.
	orders := byID["client_call:services/calls.go#Orders.POST%20base%2BordersPath"]
	if orders["status"] != outbound.CallStatusUnplaced || orders["unplaced_reason"] != outbound.ReasonDeclaredMember || orders["declared_service"] != "member:orders-api" || si(orders)["row"] != outbound.RowDeclaredService {
		t.Errorf("declared member: %v", orders)
	}
	if texts, _ := si(orders)["assumption_texts"].([]string); len(texts) != 1 || !strings.Contains(texts[0], "clients.service_bases") || !strings.Contains(texts[0], "project member orders-api") {
		t.Errorf("declared member text: %v", si(orders))
	}
	var declared, edges int
	for _, n := range l.nodes {
		if n.Kind == outbound.KindExternalSystem && n.Attributes["declared_base"] == "ADMIN_URL" {
			declared++
		}
	}
	for _, e := range l.edges {
		if e.Kind == outbound.EdgeCallsExternal && strings.Contains(e.Target, "declared") && e.Provenance == "inferred" && e.Confidence == outbound.DeclaredConfidence {
			edges++
		}
	}
	if declared != 1 || edges != 1 {
		t.Errorf("declared external record %d, edges %d", declared, edges)
	}
	// Without declarations nothing of this changes.
	plain := runFixture(t)
	for _, n := range plain.nodes {
		if n.Attributes["declared_base"] != nil || n.Attributes["declared_request_helper"] != nil {
			t.Errorf("a declaration attribute without declarations: %s", n.Identity)
		}
	}
	if l.rows[outbound.RowDeclaredExternal] != 2 || l.rows[outbound.RowDeclaredExample] != 1 || l.rows["declared/helper"] != 1 {
		t.Errorf("rows %v", l.rows)
	}
}
