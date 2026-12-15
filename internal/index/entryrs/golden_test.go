package entryrs_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index/entryrs/rsr0"
)

// TestEntryRustGolden indexes testdata/fixtures/entry-rs-pass with the
// inferred tier table as shipped and checks its records, edges and entry
// diagnostics against entry-rs-pass.golden.json.
func TestEntryRustGolden(t *testing.T) {
	nodes, edges, diags := rsr0.Records(t, "entry-rs-pass")
	out := map[string][]string{"nodes": {}, "edges": {}, "diagnostics": {}}
	for _, n := range nodes {
		attrs, _ := json.Marshal(n.Attributes)
		out["nodes"] = append(out["nodes"], fmt.Sprintf("%s %d:%d %s", n.Identity, n.Span.StartLine, n.Span.EndLine, attrs))
	}
	for _, e := range edges {
		out["edges"] = append(out["edges"], fmt.Sprintf("%s %s -> %s %s %v", e.Kind, e.Source, e.Target, e.Provenance, e.Confidence))
	}
	for _, d := range diags {
		out["diagnostics"] = append(out["diagnostics"], fmt.Sprintf("%s %s %s", d.File, d.Code, d.Message))
	}
	var kinds int
	for _, n := range nodes {
		if n.Kind == entry.KindCommand || n.Kind == entry.KindTool {
			kinds++
		}
	}
	if kinds == 0 {
		t.Fatal("the fixture claims nothing")
	}
	golden.Check(t, filepath.Join(rsr0.RepoRoot(t), "testdata/fixtures/entry-rs-pass.golden.json"), out)
}
