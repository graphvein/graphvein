package outboundts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestDeclaredValueFixture indexes testdata/fixtures/outbound-declared
// (row SI-D4): a declared base value with a host places a server-side
// call of every language by that host and port, and links it only to the
// routes of the service listening there; a path value, a port no program
// uses and a public host give no path-only link; browser code keeps the
// released origin-as-path rule.
func TestDeclaredValueFixture(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/outbound-declared")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"graphvein.yaml", "Procfile"} {
		if err := os.Rename(filepath.Join(root, "_"+name), filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	nodes, edges, _ := indexed(t, root)
	var calls []any
	byCall := map[string][]any{}
	for _, e := range edges {
		if e.Kind == "calls_route" || e.Kind == outbound.EdgeCallsExternal {
			byCall[e.Source] = append(byCall[e.Source], map[string]any{"kind": e.Kind, "target": e.Target, "provenance": e.Provenance, "confidence": e.Confidence})
		}
	}
	var systems []string
	for _, n := range nodes {
		switch n.Kind {
		case "client_call":
			calls = append(calls, map[string]any{"identity": n.Identity, "line": n.Span.StartLine, "attributes": n.Attributes, "edges": byCall[n.Identity]})
		case outbound.KindExternalSystem:
			systems = append(systems, n.Identity)
		}
	}
	golden.Check(t, "../../../testdata/fixtures/outbound-declared.golden.json", map[string]any{"calls": calls, "external_systems": systems})

	eventsPost := route("eventbus/main.py", "POST /events")
	eventsGet := route("eventbus/main.py", "GET /events")
	cases := []struct {
		file, needle, status, row string
		targets                   []string
	}{
		{"posts/index.js", "EVENTS_API", "linked", outbound.RowDeclaredValue, []string{eventsPost}},
		{"moderation/index.js", "EVENTS_API", "linked", outbound.RowDeclaredValue, []string{eventsPost}},
		{"query/main.py", "EVENTS_API", "linked", outbound.RowDeclaredValue, []string{eventsGet}},
		{"notify/main.go", "EVENTS_API", "linked", outbound.RowDeclaredValue, []string{eventsPost}},
		{"audit/src/main.rs", "EVENTS_API", "linked", outbound.RowDeclaredValue, []string{eventsPost}},
		{"posts/index.js", "QUERY_URL", outbound.CallStatusUnplaced, outbound.RowNotPlaced, nil},
		{"moderation/index.js", "AUDIT_API", outbound.CallStatusUnplaced, outbound.RowNotPlaced, nil},
		{"moderation/index.js", "PAY_API", outbound.CallStatusExternal, outbound.RowDeclaredValue, []string{system("api.paysvc.net")}},
		{"client/src/App.js", "REACT_APP_API", "linked", "", []string{route("posts/index.js", "GET /posts")}},
	}
	for _, c := range cases {
		found := callsAt(nodes, c.file, lineOf(t, root, c.file, c.needle))
		if len(found) != 1 {
			t.Fatalf("%s %s: %d calls", c.file, c.needle, len(found))
		}
		n := found[0]
		a := n.Attributes
		si, _ := a["service_identity"].(map[string]any)
		row := ""
		if si != nil {
			row, _ = si["row"].(string)
		}
		if a["status"] != c.status || row != c.row {
			t.Errorf("%s %s: status %v row %q, want %s %q", c.file, c.needle, a["status"], row, c.status, c.row)
		}
		if got := targets(edges, n.Identity); strings.Join(got, ",") != strings.Join(c.targets, ",") {
			t.Errorf("%s %s: targets %v, want %v", c.file, c.needle, got, c.targets)
		}
		if c.row == outbound.RowDeclaredValue || c.file == "posts/index.js" && c.needle == "QUERY_URL" {
			if _, ok := a["declared_env_base"]; !ok {
				t.Errorf("%s %s: no declared_env_base", c.file, c.needle)
			}
		}
		if _, ok := a["env_base_unapplied"]; ok {
			t.Errorf("%s %s: the transient attribute is stored", c.file, c.needle)
		}
		if c.row == outbound.RowDeclaredValue {
			assumes, _ := si["assumes"].([]any)
			if len(assumes) == 0 || assumes[0] != outbound.AssumeDeclaredValue {
				t.Errorf("%s %s: assumes %v, want %s first", c.file, c.needle, assumes, outbound.AssumeDeclaredValue)
			}
		}
	}
	// No server-side call reaches a route by its path alone: every link
	// of a call with a language names a placement.
	for _, n := range nodes {
		if n.Kind != "client_call" || n.Attributes["language"] == nil {
			continue
		}
		if len(targets(edges, n.Identity)) > 0 {
			si, _ := n.Attributes["service_identity"].(map[string]any)
			if si == nil || si["row"] != outbound.RowDeclaredValue {
				t.Errorf("%s: linked without the declared placement: %v", n.Identity, si)
			}
		}
	}
	_ = contract.Node{}
}
