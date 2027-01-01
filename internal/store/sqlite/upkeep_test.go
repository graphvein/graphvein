package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestUpkeepIsAnnounced: the run that gives back the space of an older
// version's parse cache says so before it begins, and no other run does.
func TestUpkeepIsAnnounced(t *testing.T) {
	p := filepath.Join(t.TempDir(), "index.db")
	s := openStore(t, p)
	commitFile(t, s, "a.go")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO fact_cache (repository, path, content_hash, version, payload) VALUES ('r', 'a.go', 'h', 'v', 'old')"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for run, want := range []int{1, 0} {
		s := openStore(t, p)
		told := 0
		if err := s.Tidy(store.WithUpkeep(context.Background(), func() { told++ })); err != nil {
			t.Fatal(err)
		}
		if told != want {
			t.Errorf("run %d: told %d times, want %d", run+1, told, want)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
