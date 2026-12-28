package order_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// relinkingStore serves no cached link pass, so a re-index of an unchanged
// repository parses nothing and runs every link pass.
type relinkingStore struct{ store.Store }

func (s relinkingStore) FactCache(ctx context.Context, repository, path, hash, version string) ([]byte, error) {
	if strings.HasPrefix(path, linkCachePrefix) {
		return nil, nil
	}
	return s.Store.FactCache(ctx, repository, path, hash, version)
}

var linkCachePrefix = strings.TrimSuffix(store.LinkCachePath("x"), "x")

// TestOutputDoesNotDependOnMapOrder links testdata, every framework's
// fixtures as one repository, several times: Go walks a map in another order
// each time, so a record or diagnostic whose place comes from one moves.
// GRAPHVEIN_ORDER_RUNS is the number of repeats (default 1).
func TestOutputDoesNotDependOnMapOrder(t *testing.T) {
	repeats := 1
	if n, err := strconv.Atoi(os.Getenv("GRAPHVEIN_ORDER_RUNS")); err == nil {
		repeats = n
	}
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	opt := index.Options{Repository: "testdata", GeneratedAt: "2026-12-23T00:00:00Z", Parser: parse.Options{CacheDir: parsetest.CacheDir(t)}}
	run := func() []string {
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, filepath.Join("..", "..", "..", "testdata"), relinkingStore{db}, &stream, opt); err != nil {
			t.Fatal(err)
		}
		return strings.Split(stream.String(), "\n")
	}
	first := run()
	for range repeats {
		again := run()
		if len(again) != len(first) {
			t.Fatalf("%d lines, then %d", len(first), len(again))
		}
		moved := 0
		for i := range first {
			if first[i] != again[i] {
				if moved++; moved <= 6 {
					t.Errorf("line %d:\n%.400s\nthen\n%.400s", i+1, first[i], again[i])
				}
			}
		}
		if moved > 0 {
			t.Fatalf("%d lines differ", moved)
		}
	}
}
