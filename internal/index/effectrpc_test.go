package index_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// effectProjection keeps the Effect RPC records of a snapshot.
type effectProjection struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
}

func projectEffect(t *testing.T, s store.Store) effectProjection {
	t.Helper()
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	p := effectProjection{Nodes: []contract.Node{}, Edges: []contract.Edge{}, Diagnostics: []contract.Diagnostic{}}
	mine := func(identity string) bool { return strings.HasPrefix(identity, "rpc_") }
	for _, n := range snapshot.Nodes {
		if mine(n.Identity) {
			p.Nodes = append(p.Nodes, n)
		}
	}
	for _, e := range snapshot.Edges {
		if mine(e.Source) || mine(e.Target) {
			p.Edges = append(p.Edges, e)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "effect_rpc_") {
			p.Diagnostics = append(p.Diagnostics, d)
		}
	}
	return p
}

// TestEffectRPC indexes the Effect RPC fixtures (ADR 0137). An unchanged
// second index must give the same records from the cached payload.
func TestEffectRPC(t *testing.T) {
	out := map[string]effectProjection{}
	for _, project := range []string{"v4", "v3", "beta"} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(filepath.Join("../../testdata/fixtures/effect-rpc", project))); err != nil {
			t.Fatal(err)
		}
		s, o := open(t), options(t)
		first, _, _ := emit(t, root, s, o)
		out[project] = projectEffect(t, s)
		second, summary, _ := emit(t, root, s, o)
		if string(first) != string(second) {
			t.Errorf("%s: an unchanged index gives other records", project)
		}
		if summary.Dropped != 0 {
			t.Errorf("%s: dropped %d", project, summary.Dropped)
		}
	}
	golden.Check(t, "../../testdata/fixtures/effect-rpc.golden.json", out)
}
