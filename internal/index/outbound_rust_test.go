package index_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestOutboundRustGoldenAndReplay indexes the outbound-rust fixture (rows
// OB-RS1..OB-RS6 of docs/contract/claims/outbound-http.md): the Rust
// client_call and external_system records, their calls_route,
// calls_external and contains edges and the outbound diagnostics match the
// golden, the planted values reach no record, and a warm run replays them
// without parsing or writing.
func TestOutboundRustGoldenAndReplay(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/outbound-rust")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root+"/_compose.yml", root+"/compose.yml"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(root + "/README.md"); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	data, first, _ := emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	type projection struct {
		Nodes       []contract.Node
		Edges       []contract.Edge
		Diagnostics []contract.Diagnostic
	}
	var p projection
	calls := map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Kind == "external_system" || n.Kind == "client_call" && n.Attributes["language"] == "rust" {
			p.Nodes = append(p.Nodes, n)
			calls[n.Identity] = true
		}
	}
	for _, e := range snapshot.Edges {
		if calls[e.Source] || calls[e.Target] {
			p.Edges = append(p.Edges, e)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "outbound_") {
			p.Diagnostics = append(p.Diagnostics, d)
		}
	}
	golden.Check(t, "../../testdata/fixtures/outbound-rust.golden.json", p)
	for _, planted := range []string{"hunter2-planted", "s3cr3t-planted"} {
		if strings.Contains(string(data), planted) {
			t.Errorf("planted value %q in the index output", planted)
		}
	}
	warmData, warm, writes := emit(t, root, s, opt)
	if string(data) != string(warmData) || warm.Parsed != 0 || warm.Reused != first.Parsed || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("outbound replay differs", warm, writes)
	}
}
