package index_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestOutboundGatewayGolden indexes the outbound-gateway fixture (rows
// SI-G1 to SI-G4 of docs/contract/claims/outbound-http.md): nginx,
// Traefik and Envoy gateways in front of two Go services. The Go and
// Python calls through a gateway, the gateway_routes records and the
// calls_route links match the golden; every link through a gateway is
// inferred and names SI-V9; the planted secret of the Envoy template
// appears in no record; a warm run replays the output.
func TestOutboundGatewayGolden(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/outbound-gateway")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_compose.yml": "compose.yml", "_env": ".env", "mesh/_Dockerfile": "mesh/Dockerfile", "k8s/_app.yaml_": "k8s/app.yaml"} {
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
	}
	s, opt := open(t), options(t)
	data, first, _ := emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	type projection struct {
		Nodes []contract.Node
		Edges []contract.Edge
	}
	var p projection
	calls := map[string]bool{}
	for _, n := range snapshot.Nodes {
		lang, _ := n.Attributes["language"].(string)
		if n.Kind == "gateway_routes" || n.Kind == "client_call" && (lang == "go" || lang == "python") {
			p.Nodes = append(p.Nodes, n)
			calls[n.Identity] = true
		}
	}
	links, checked := 0, 0
	for _, n := range p.Nodes {
		if text, _ := json.Marshal(n.Attributes); n.Kind == "client_call" && strings.Contains(string(text), "SI-V22") {
			checked++
		}
	}
	if checked != 2 {
		t.Errorf("%d calls name the login check, want 2", checked)
	}
	for _, e := range snapshot.Edges {
		if calls[e.Source] && e.Kind == "calls_route" {
			p.Edges = append(p.Edges, e)
			links++
			if e.Provenance != "inferred" || e.Confidence > 0.3 {
				t.Errorf("a link through a gateway is not inferred at its band: %+v", e)
			}
		}
	}
	if links == 0 {
		t.Error("no call links through a gateway")
	}
	golden.Check(t, "../../testdata/fixtures/outbound-gateway.golden.json", p)
	if strings.Contains(string(data), "planted-gw-secret-9931") {
		t.Error("the planted template value is in the index output")
	}
	warmData, warm, writes := emit(t, root, s, opt)
	if string(data) != string(warmData) || warm.Parsed != 0 || warm.Reused != first.Parsed || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("gateway replay differs", warm, writes)
	}
}
