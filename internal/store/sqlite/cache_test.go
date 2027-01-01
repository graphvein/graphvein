package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

func openStore(t *testing.T, p string) store.Store {
	t.Helper()
	s, err := Open(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// commitFile stores a run of repository r whose only file is name.
func commitFile(t *testing.T, s store.Store, name string) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.BeginRun(ctx, contract.Header{Type: "header", ContractVersion: contract.Version, Indexer: contract.Indexer{Name: "graphvein", Version: "1"}, Repository: "r", GeneratedAt: "2026-11-03T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.UpsertFile(ctx, contract.File{Type: "file", Path: name, Language: "go", Precision: "precise", ContentHash: contract.ContentHash([]byte(name))}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func cached(t *testing.T, s store.Store, path, hash string) string {
	t.Helper()
	data, err := s.FactCache(context.Background(), "r", path, hash, "v")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func save(t *testing.T, s store.Store, path, hash, text string) {
	t.Helper()
	if err := s.SaveFactCache(context.Background(), "r", path, hash, "v", []byte(text)); err != nil {
		t.Fatal(err)
	}
}

// indexRows counts the parse cache's rows in the index itself.
func indexRows(t *testing.T, p string) (n int) {
	t.Helper()
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow("SELECT count(*) FROM fact_cache").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestCacheFile: the parse cache is kept in its own file, which a commit
// prunes and which leaves no files of a running process behind.
func TestCacheFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "index.db")
	s := openStore(t, p)
	save(t, s, "a.go", "h", "facts of a")
	save(t, s, "gone.go", "h", "facts of a file that is gone")
	save(t, s, store.LinkCachePath("pass"), "k", "a pass")
	save(t, s, store.EntryCachePath("gone.go"), "h", "a payload")
	commitFile(t, s, "a.go")
	for path, want := range map[string]string{"a.go": "facts of a", "gone.go": "", store.EntryCachePath("gone.go"): ""} {
		if got := cached(t, s, path, "h"); got != want {
			t.Errorf("%s after a commit: %q, want %q", path, got, want)
		}
	}
	if got := cached(t, s, store.LinkCachePath("pass"), "k"); got != "a pass" {
		t.Errorf("the output of a pass after a commit: %q", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if n := indexRows(t, p); n != 0 {
		t.Errorf("%d rows in the index", n)
	}
	names, _ := filepath.Glob(p + "*")
	if len(names) != 2 {
		t.Errorf("files after the run: %v, want the index and its cache", names)
	}
	if info, err := os.Stat(CachePath(p)); err != nil || Size(p) <= info.Size() {
		t.Errorf("size %d, cache %v (%v)", Size(p), info, err)
	}
}

// TestReaderKeepsNoCacheOpen: a read store reads the cache but never holds
// the file, and goes on without it.
func TestReaderKeepsNoCacheOpen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "index.db")
	s := openStore(t, p)
	save(t, s, "a.go", "h", "facts")
	commitFile(t, s, "a.go")
	r, err := OpenRead(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got := cached(t, r, "a.go", "h"); got != "facts" {
		t.Fatalf("while the writer is open: %q", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := RemoveCache(p); err != nil {
		t.Fatalf("the reader keeps the cache from being deleted: %v", err)
	}
	if got := cached(t, r, "a.go", "h"); got != "" {
		t.Fatalf("without a cache: %q", got)
	}
	if _, err := os.Stat(CachePath(p)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the reader made a cache: %v", err)
	}
	for name, content := range map[string][]byte{"no database": bytes.Repeat([]byte("x"), 5000), "empty": nil} {
		if err := os.WriteFile(CachePath(p), content, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := cached(t, r, "a.go", "h"); got != "" {
			t.Fatalf("%s: %q", name, got)
		}
	}
	if files, err := r.FileHashes(context.Background(), "r"); err != nil || len(files) != 1 {
		t.Fatalf("the index beside a broken cache: %v (%v)", files, err)
	}
}

// TestUnusableCacheIsReplaced: a writer starts with an empty cache when the
// file is no database, was cut off or has another format, and with a new one
// when it was deleted.
func TestUnusableCacheIsReplaced(t *testing.T) {
	ctx := context.Background()
	for name, spoil := range map[string]func(t *testing.T, p string){
		"deleted":     func(t *testing.T, p string) { os.Remove(p) },
		"no database": func(t *testing.T, p string) { os.WriteFile(p, bytes.Repeat([]byte("x"), 5000), 0o600) },
		"cut off":     func(t *testing.T, p string) { os.Truncate(p, 50) },
		"another format": func(t *testing.T, p string) {
			db, err := sql.Open("sqlite", p)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.ExecContext(ctx, "PRAGMA user_version=99"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		p := filepath.Join(t.TempDir(), "index.db")
		s := openStore(t, p)
		save(t, s, "a.go", "h", "facts")
		commitFile(t, s, "a.go")
		s.Close()
		spoil(t, CachePath(p))
		s = openStore(t, p)
		if got := cached(t, s, "a.go", "h"); got != "" {
			t.Errorf("%s: %q", name, got)
		}
		save(t, s, "a.go", "h", "facts again")
		if got := cached(t, s, "a.go", "h"); got != "facts again" {
			t.Errorf("%s: saved again: %q", name, got)
		}
		if files, err := s.FileHashes(ctx, "r"); err != nil || len(files) != 1 {
			t.Errorf("%s: the index: %v (%v)", name, files, err)
		}
		s.Close()
	}
}

// TestDamagedCacheIsRemoved: damage that only shows while a run reads the
// cache fails that read with ErrCacheDamaged and removes the file, so that the
// next store starts with an empty one.
func TestDamagedCacheIsRemoved(t *testing.T) {
	p := filepath.Join(t.TempDir(), "index.db")
	s := openStore(t, p)
	for i := range 200 {
		save(t, s, "f"+string(rune('a'+i%26))+string(rune('a'+i/26)), "h", string(bytes.Repeat([]byte("facts "), 400)))
	}
	s.Close()
	f, err := os.OpenFile(CachePath(p), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := f.Stat()
	// Everything but the first two pages: the header and the table list stay.
	if _, err := f.WriteAt(bytes.Repeat([]byte{0xff}, int(info.Size())-2*cachePageSize), 2*cachePageSize); err != nil {
		t.Fatal(err)
	}
	f.Close()
	s = openStore(t, p)
	var failed error
	for i := range 200 {
		if _, err := s.FactCache(context.Background(), "r", "f"+string(rune('a'+i%26))+string(rune('a'+i/26)), "h", "v"); err != nil {
			failed = err
			break
		}
	}
	if !errors.Is(failed, store.ErrCacheDamaged) {
		t.Fatalf("reading a damaged cache: %v", failed)
	}
	if _, err := os.Stat(CachePath(p)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the damaged cache is still there: %v", err)
	}
	s.Close()
	s = openStore(t, p)
	defer s.Close()
	save(t, s, "a.go", "h", "facts")
}

// TestMoveCache takes the cache along to another folder.
func TestMoveCache(t *testing.T) {
	from, to := filepath.Join(t.TempDir(), "index.db"), filepath.Join(t.TempDir(), "index.db")
	if err := MoveCache(from, to); err != nil {
		t.Fatalf("without a cache: %v", err)
	}
	s := openStore(t, from)
	save(t, s, "a.go", "h", "facts")
	s.Close()
	if err := MoveCache(from, to); err != nil {
		t.Fatal(err)
	}
	s = openStore(t, to)
	defer s.Close()
	if got := cached(t, s, "a.go", "h"); got != "facts" {
		t.Fatalf("after the move: %q", got)
	}
	if left, _ := filepath.Glob(CachePath(from) + "*"); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

// TestCacheCreatedTogether: processes that find no cache file at the same time
// share the one that the first of them creates.
func TestCacheCreatedTogether(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "index.db")
	for round := range 40 {
		if err := RemoveCache(p); err != nil {
			t.Fatal(err)
		}
		const openers = 6
		start, failed := make(chan struct{}), make(chan error, openers)
		for range openers {
			go func() {
				<-start
				c, err := openWriterCache(ctx, p)
				if err == nil {
					err = c.Close()
				}
				failed <- err
			}()
		}
		close(start)
		for range openers {
			if err := <-failed; err != nil {
				t.Errorf("round %d: %v", round, err)
			}
		}
		if t.Failed() {
			return
		}
	}
}

// TestDamagedCacheThatStays: on Windows a file that another process has open
// can't be removed. The store then works with an empty cache of its own, also
// when the damage shows only while the cache is read.
func TestDamagedCacheThatStays(t *testing.T) {
	ctx := context.Background()
	deep := func(t *testing.T, file string) {
		f, err := os.OpenFile(file, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		info, _ := f.Stat()
		if _, err := f.WriteAt(bytes.Repeat([]byte{0xff}, int(info.Size())-2*cachePageSize), 2*cachePageSize); err != nil {
			t.Fatal(err)
		}
	}
	for name, spoil := range map[string]func(*testing.T, string){
		"no database": func(t *testing.T, file string) { os.WriteFile(file, bytes.Repeat([]byte("x"), 5000), 0o600) },
		"deep":        deep,
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "index.db")
			s := openStore(t, p)
			save(t, s, "a.go", "h", string(bytes.Repeat([]byte("facts "), 20000)))
			commitFile(t, s, "a.go")
			s.Close()
			spoil(t, CachePath(p))
			removeFile = func(string) error { return errors.New("used by another process") }
			defer func() { removeFile = os.Remove }()

			s = openStore(t, p)
			if _, err := s.FactCache(ctx, "r", "a.go", "h", "v"); name == "deep" {
				if !errors.Is(err, store.ErrCacheDamaged) {
					t.Fatalf("reading the damaged cache: %v", err)
				}
				// The run starts once more.
				s.Close()
				s = openStore(t, p)
			}
			if got := cached(t, s, "a.go", "h"); got != "" {
				t.Fatalf("%d bytes from an empty cache", len(got))
			}
			save(t, s, "a.go", "h", "facts")
			if got := cached(t, s, "a.go", "h"); got != "facts" {
				t.Fatalf("saved in this run: %q", got)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if left, _ := filepath.Glob(CachePath(p) + spareSuffix + "*"); len(left) != 0 {
				t.Fatalf("left behind: %v", left)
			}

			removeFile = os.Remove
			os.WriteFile(CachePath(p)+spareSuffix, []byte("of a killed run"), 0o600)
			s = openStore(t, p)
			if err := s.Tidy(ctx); err != nil || fileExists(CachePath(p)+spareSuffix) {
				t.Fatalf("the file of a killed run stays (%v)", err)
			}
			save(t, s, "a.go", "h", "facts again")
			s.Close()
			s = openStore(t, p)
			defer s.Close()
			if got := cached(t, s, "a.go", "h"); got != "facts again" {
				t.Fatalf("once it could be removed: %q", got)
			}
		})
	}
}
