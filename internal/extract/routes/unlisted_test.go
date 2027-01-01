package routes_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestUnlistedRoutesContract keeps the rows equal to the table and checks each
// on the fixture.
func TestUnlistedRoutesContract(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/extract/routes.md")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, line := range strings.Split(string(doc), "\n") {
		if strings.HasPrefix(line, "| UR-") {
			ids = append(ids, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if len(ids) != len(routes.UnlistedRows) {
		t.Fatalf("table rows %v, code rows %v", ids, routes.UnlistedRows)
	}
	for i, r := range routes.UnlistedRows {
		if ids[i] != r.ID {
			t.Errorf("row %d: table %s, code %s", i, ids[i], r.ID)
		}
	}
	ctx := context.Background()
	const dir = "../../../testdata/fixtures/routes-not-listed"
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var mu sync.Mutex
	tags := map[string]bool{}
	routes.SetUnlistedTag(func(row string) {
		mu.Lock()
		tags[row] = true
		mu.Unlock()
	})
	t.Cleanup(func() { routes.SetUnlistedTag(nil) })
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-12-30T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	for _, r := range routes.UnlistedRows {
		if !tags[r.ID] {
			t.Errorf("row %s is not reached", r.ID)
		}
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	out := struct {
		Sites       map[string]any
		Diagnostics []contract.Diagnostic
	}{Sites: map[string]any{}}
	for _, n := range snapshot.Nodes {
		if v, ok := n.Attributes[routes.UnlistedAttribute]; ok {
			out.Sites[n.File] = v
			if u, ok := routes.ReadUnlisted(v); !ok || len(u.Sites) == 0 {
				t.Errorf("%s: %v is not read back", n.File, v)
			}
		}
	}
	for _, d := range snapshot.Diagnostics {
		if d.Code == routes.CodeUnlisted || d.Code == routes.CodeFewRoutes {
			out.Diagnostics = append(out.Diagnostics, d)
		}
	}
	golden.Check(t, dir+".golden.json", out)
}
