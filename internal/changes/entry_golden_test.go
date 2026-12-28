package changes_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/entry/entrytest"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
)

// indexEntryRevision indexes root as repository "fixture" and adds the
// entry point fixture's synthetic records of revision rev (T104 EF).
func indexEntryRevision(t *testing.T, ctx context.Context, s store.Store, root, cache string, rev int) {
	t.Helper()
	var stream bytes.Buffer
	opt := index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: cache}}
	if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithFixtureRecords(&stream, rev)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, s); err != nil {
		t.Fatal(err)
	}
}

// TestEntryImpactGolden (T104 EF, rows C19..C22 and relations I17..I20 of
// docs/contract/claims/change-impact.md) compares two revisions of the
// entry point fixture: the second changes the bodies of runServe and
// search and the synthetic commands and tools (FixtureRecords revision
// 2). A changed handler reaches its command or tool (I17, I18), a changed
// command its parent (I19), and every reached command or tool says its
// callers are not modelled (I20).
func TestEntryImpactGolden(t *testing.T) {
	// The synthetic records stand for a merged family's, so the CLI and
	// MCP groups are compared here; in this release they are not
	// extracted (the other change-impact goldens list them under
	// not_extracted).
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root := filepath.Join(t.TempDir(), "repo")
		cache := parsetest.CacheDir(t)
		copyTree(t, "../../testdata/fixtures/entry-manifests", root)
		indexEntryRevision(t, ctx, s, root, cache, 1)
		d1 := dump(t, ctx, s, "fixture")
		for file, edit := range map[string][2]string{
			"go/main.go":            {"func runServe() {}", "func runServe() {\n\tnewRoot()\n}"},
			"py/entry_py/server.py": {"return [query]", "return [query, query]"},
		} {
			path := filepath.Join(root, filepath.FromSlash(file))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), edit[0]) {
				t.Fatalf("%s has no %q", file, edit[0])
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit[0], edit[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexEntryRevision(t, ctx, s, root, cache, 2)
		d2 := dump(t, ctx, s, "fixture")
		c := compare(t, ctx, s, "previous", root)
		checkRaw(t, "entry-points", c, d1, d2)
		r := report(t, ctx, s, c,
			"function:go/main.go#runServe",
			"function:py/entry_py/server.py#search",
			"cli_command:go/main.go#newRoot.CLI%20serve",
		)
		golden.Check(t, goldenPath("entry-points"), normalise(t, r))
	})
}
