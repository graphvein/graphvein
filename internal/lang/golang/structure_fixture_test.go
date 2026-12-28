package golang_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/lang/golang"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const (
	structureFixture = "../../../testdata/fixtures/go-structure"
	callsFixture     = "../../../testdata/fixtures/go-calls"
	modulesFixture   = "../../../testdata/fixtures/go-modules"
)

// TestGoStructureFixture indexes the Go structure fixture, with the cases
// the repository cannot store written into the copy, through the indexer and checks the stored graph against
// testdata/fixtures/go-structure.golden.json, then a warm replay that
// parses nothing and emits the same stream (the payload's Build, Rejected
// and Unread fields survive the fact cache).
func TestGoStructureFixture(t *testing.T) {
	checkFixture(t, structureFixture, func(root string) { golang.WriteStructureExtraFiles(t, root) })
}

// TestGoCallsFixture is the same for the call rows' fixture.
func TestGoCallsFixture(t *testing.T) {
	checkFixture(t, callsFixture, func(string) {})
}

// TestGoModulesFixture is the same for calls between modules.
func TestGoModulesFixture(t *testing.T) {
	checkFixture(t, modulesFixture, func(string) {})
}

func checkFixture(t *testing.T, fixture string, extra func(root string)) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	extra(root)
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-16T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	var first []byte
	for run := 0; run < 2; run++ {
		var stream bytes.Buffer
		summary, err := index.Emit(ctx, root, s, &stream, opt)
		if err != nil {
			t.Fatal(err)
		}
		data := append([]byte(nil), stream.Bytes()...)
		if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
			t.Fatal(err)
		}
		if run == 1 && (!bytes.Equal(first, data) || summary.Parsed != 0) {
			t.Fatalf("replay parsed %d files or changed the stream", summary.Parsed)
		}
		first = data
		if run == 0 {
			snapshot, err := s.Dump(ctx, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			golden.Check(t, fixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
		}
	}
}
