package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/store/sqlstore"
	"github.com/graphvein/graphvein/internal/store/storetest"
)

// TestOlderRuns reads the runs of a store whose schema a read refuses.
func TestOlderRuns(t *testing.T) {
	backends(t, func(t *testing.T, s store.Store, db *sql.DB) {
		ctx := context.Background()
		run, _ := mustWrite(t, s, "r", baseGraph())
		if _, err := db.ExecContext(ctx, "UPDATE schema_version SET version=6"); err != nil {
			t.Fatal(err)
		}
		runs, err := sqlstore.OlderRuns(ctx, db, "r")
		if err != nil || len(runs) != 1 || runs[0].ID != run.ID || runs[0].Header.Indexer != run.Header.Indexer {
			t.Fatalf("runs %+v, want %+v (%v)", runs, run, err)
		}
	})
}

// TestReleasedStores opens the stores released versions left: the one of
// v0.4.4 is readable as it is, the one of v0.4.2 after an upgrade, and both
// keep their graph and history.
func TestReleasedStores(t *testing.T) {
	ctx := context.Background()
	for _, version := range []string{storetest.V042, storetest.V044} {
		path := filepath.Join(t.TempDir(), "index.db")
		storetest.Write(t, version, path)
		if version == storetest.V042 {
			if runs, err := sqlite.OlderRuns(ctx, path, storetest.Repository); err != nil || len(runs) != 2 {
				t.Fatalf("%s: runs %v (%v)", version, runs, err)
			}
			w, err := sqlite.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			w.Close()
		}
		s, err := sqlite.OpenRead(ctx, path)
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		routes, err := s.Nodes(ctx, storetest.Repository, store.Query{Kind: "route"})
		if err != nil || len(routes) != 2 {
			t.Fatalf("%s: routes %v (%v)", version, routes, err)
		}
		if runs, err := s.ChangeRuns(ctx, storetest.Repository); err != nil || len(runs) != 2 {
			t.Fatalf("%s: history %v (%v)", version, runs, err)
		}
		s.Close()
	}
}

// TestOldCacheLeavesTheIndex: the store of v0.4.4 kept its parse cache in the
// index. The first run removes it and gives its space back, also after a
// run that was killed between the two; the graph and the history stay.
func TestOldCacheLeavesTheIndex(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "index.db")
	storetest.Write(t, storetest.V044, path)
	raw := func(q string) (n int64) {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.QueryRowContext(ctx, q).Scan(&n); err != nil && !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(q, err)
		}
		return n
	}
	size := func() int64 {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	if raw("SELECT count(*) FROM fact_cache") == 0 {
		t.Fatal("the released store holds no parse cache")
	}
	small := size()
	for step, killed := range []bool{false, true, false} {
		if step == 2 {
			// An index larger than its old cache.
			raw("CREATE TABLE ballast AS SELECT zeroblob(40000000) AS b")
			small = size()
		}
		// As large as a cache that is worth a compaction.
		raw("INSERT OR IGNORE INTO fact_cache(repository,path,content_hash,version,payload,credentials_masked) VALUES('shop','small','h','v','{}',1)")
		raw("INSERT INTO fact_cache(repository,path,content_hash,version,payload,credentials_masked) VALUES('shop','big','h','v',hex(zeroblob(16000000)),1)")
		if killed {
			raw("DELETE FROM fact_cache WHERE rowid<>(SELECT min(rowid) FROM fact_cache)")
		}
		if size() < 30<<20 {
			t.Fatalf("the index has %d bytes", size())
		}
		w, err := sqlite.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		// Any other command that opens the index leaves the old cache.
		if !killed && raw("SELECT count(*) FROM fact_cache") == 0 {
			t.Fatal("opening the store removed the old cache")
		}
		if err := w.Tidy(ctx); err != nil {
			t.Fatal(err)
		}
		dump, err := w.Dump(ctx, storetest.Repository)
		if err != nil || len(dump.Files) != 3 || len(dump.Nodes) != 12 || len(dump.Edges) != 12 {
			t.Fatalf("the graph: %d files, %d nodes, %d edges (%v)", len(dump.Files), len(dump.Nodes), len(dump.Edges), err)
		}
		if runs, err := w.ChangeRuns(ctx, storetest.Repository); err != nil || len(runs) != 2 {
			t.Fatalf("the history: %v (%v)", runs, err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if n := raw("SELECT count(*) FROM fact_cache"); n != 0 || size() > small+small/4 {
			t.Fatalf("killed %v: %d rows and %d bytes are left, it had %d", killed, n, size(), small)
		}
	}
}

// TestCacheOfDroppedIndexes: what drops a repository or a ref snapshot drops
// its rows of the cache file too.
func TestCacheOfDroppedIndexes(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	names := []string{"r", store.RefNamespace("r", "c1"), store.RefNamespace("r", "c2"), "other"}
	kept := func() (out []string) {
		for _, name := range names {
			data, err := s.FactCache(ctx, name, "a.ts", "h", "v")
			if err != nil {
				t.Fatal(err)
			}
			if len(data) > 0 {
				out = append(out, name)
			}
		}
		return out
	}
	for i, name := range names {
		var options []store.RunOptions
		if i == 1 || i == 2 {
			options = append(options, refOptions("r", fmt.Sprintf("c%d", i), 0))
		}
		if err := s.SaveFactCache(ctx, name, "a.ts", "h", "v", []byte("facts")); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, s, name, baseGraph(), options...)
	}
	if got := kept(); len(got) != len(names) {
		t.Fatalf("before: %v", got)
	}
	if err := s.DropRefSnapshot(ctx, "r", names[1]); err != nil {
		t.Fatal(err)
	}
	if got := kept(); !slices.Equal(got, []string{"r", names[2], "other"}) {
		t.Fatalf("after dropping one ref: %v", got)
	}
	if err := s.RetireProjectMember(ctx, "app", "r"); err != nil {
		t.Fatal(err)
	}
	if got := kept(); !slices.Equal(got, []string{"other"}) {
		t.Fatalf("after retiring the repository: %v", got)
	}
}
