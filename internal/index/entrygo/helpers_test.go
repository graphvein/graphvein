package entrygo_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// The index helpers of internal/index's tests (index_test.go), for the
// Go entry point tests that run in this package of their own (so that no
// test package runs near go test's default time limit).

func options(t *testing.T) index.Options {
	return index.Options{Repository: "fixture", GeneratedAt: "2026-10-05T00:00:00Z", Parser: parse.Options{Workers: 4, CacheDir: filepath.Join(t.TempDir(), "wazero")}}
}

func open(t *testing.T) store.Store {
	t.Helper()
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func emit(t *testing.T, root string, s store.Store, opt index.Options) ([]byte, index.Summary, store.Writes) {
	t.Helper()
	var b bytes.Buffer
	summary, err := index.Emit(context.Background(), root, s, &b, opt)
	if err != nil {
		t.Fatal(err)
	}
	writes, err := ingest.StreamWithWrites(context.Background(), bytes.NewReader(b.Bytes()), s)
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), summary, writes
}
