package index_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/query"
)

// TestEdgeBands keeps the confidence of the edges of rows MA-3, WS-3 and
// WS-4 at the evidence band of their adjudicated count.
func TestEdgeBands(t *testing.T) {
	for _, b := range typescript.EdgeBands() {
		confidence, _, ok := entry.InferredFamily{Family: b.Row, Set: b.Row, Adjudicated: b.Adjudicated}.Band()
		if !ok || confidence != b.Confidence {
			t.Errorf("%s: confidence %v, the band of %d claims gives %v", b.Row, b.Confidence, b.Adjudicated, confidence)
		}
	}
}

// TestEdgeAssumptionsShown checks that callers and impact name what an
// inferred imports or calls edge rests on: the file node of the importing
// file carries it (attribute edge_assumptions).
func TestEdgeAssumptionsShown(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/commonjs-require")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "app", "lib", "_vendor"), filepath.Join(root, "app", "lib", "vendor")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	text := "the module-alias registration of app/cli.js or app/server.js runs before this module is loaded"
	for command, want := range map[string]string{"callers": "function:app/controllers/balance.js#balanceController", "impact": "file:app/controllers/balance.js#app%2Fcontrollers%2Fbalance.js"} {
		target := "function:app/models/balance.js#findBalance"
		if command == "impact" {
			target = "file:app/models/index.js#app%2Fmodels%2Findex.js"
		}
		out, err := query.Execute(context.Background(), s, query.Options{Command: command, Term: target, Root: root, Repository: "fixture", Depth: 1})
		if err != nil || out.Error != "" {
			t.Fatal(err, out.Error)
		}
		found := false
		for _, r := range out.Results {
			if r.Node.Identity != want {
				continue
			}
			found = true
			if len(r.EntryAssumptions) != 1 || r.EntryAssumptions[0].ID != "MA-3" || r.EntryAssumptions[0].Text != text || r.Provenance != "inferred" {
				t.Errorf("%s: %s %+v", command, r.Provenance, r.EntryAssumptions)
			}
		}
		if !found {
			t.Errorf("%s: %s is not among the results", command, want)
		}
	}
}
