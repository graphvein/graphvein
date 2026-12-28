package typescript_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const publishedFixture = "../../../testdata/fixtures/tsconfig-published"

// TestPublishedConfigs indexes the projects that extend a published
// configuration (row TS-C4) and checks which imports get a target.
func TestPublishedConfigs(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(publishedFixture)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var stream bytes.Buffer
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-17T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{"imports": {}, "unread": {}}
	for _, e := range snapshot.Edges {
		if e.Kind == "imports" {
			got["imports"] = append(got["imports"], e.Source+" -> "+e.Target+" "+e.Provenance)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if d.Code == "ts_structure_unread" {
			got["unread"] = append(got["unread"], d.File+": "+d.Message)
		}
	}
	for _, list := range got {
		slices.Sort(list)
	}
	golden.Check(t, publishedFixture+".golden.json", got)
}

// TestPublishedConfigsOracle compares the fixture with the TypeScript compiler
// reading the packages themselves. GRAPHVEIN_TS_ORACLE_CONFIGS names a folder
// whose node_modules holds them at the releases of the fixture's
// package-lock.json (scripts/oracle/ts_structure/README.md); with
// GRAPHVEIN_TS_ORACLE_CORPORA it compares those checkouts too.
func TestPublishedConfigsOracle(t *testing.T) {
	dir, packages := os.Getenv("GRAPHVEIN_TS_ORACLE_DIR"), os.Getenv("GRAPHVEIN_TS_ORACLE_CONFIGS")
	if dir == "" || packages == "" {
		t.Skip("GRAPHVEIN_TS_ORACLE_DIR or GRAPHVEIN_TS_ORACLE_CONFIGS is not set: see scripts/oracle/ts_structure/README.md")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(publishedFixture)); err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{"published": root}
	for _, p := range filepath.SplitList(os.Getenv("GRAPHVEIN_TS_ORACLE_CORPORA")) {
		roots[filepath.Base(p)] = p
	}
	for name, root := range roots {
		stats := runOracle(t, node, dir, name, root, "--packages", packages).Stats
		t.Logf("%s: %d import sites, %d edges matched", name, stats["sites_oracle"], stats["sites_matched"])
		if stats["claimed_disagreements"] != 0 || stats["sites_matched"] == 0 {
			t.Errorf("%s: %d claimed facts disagree with the compiler", name, stats["claimed_disagreements"])
		}
	}
}

// TestPublishedConfigList checks the embedded list: ranges in order that do
// not overlap, and every named file present.
func TestPublishedConfigList(t *testing.T) {
	for name, problem := range typescript.PublishedConfigProblems() {
		t.Errorf("%s: %s", name, strings.Join(problem, "; "))
	}
}
