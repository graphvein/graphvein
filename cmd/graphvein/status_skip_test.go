package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestStatusWithSkippedEntries is the regression test for graphvein
// status over a repository holding a binary, a non-UTF-8 file and (on
// Unix) a FIFO: the scanner's skip records do not make the scan
// incomplete, so status reports 0 changed files after an index and 1
// after an edit.
func TestStatusWithSkippedEntries(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(root, ".graphvein", "index.db"))
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	file := filepath.Join(root, "main.go")
	for name, data := range map[string]string{"main.go": "package main\n\nfunc main() {}\n", "logo.png": "\x89PNG\r\n\x1a\n\x00\x00", "latin1.txt": "caf\xe9\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	makeFIFO(filepath.Join(root, "pipe"))
	var out, errOut bytes.Buffer
	for _, args := range [][]string{{"index", root}, {"status", root}} {
		out.Reset()
		if code := run(args, &out, &errOut); code != 0 {
			t.Fatal(args, code, errOut.String())
		}
	}
	if !strings.Contains(out.String(), "0 files changed") {
		t.Fatal(out.String(), errOut.String())
	}
	if err := os.WriteFile(file, []byte("package main\n\nfunc main() { main() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"status", root}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "1 files changed") {
		t.Fatal(code, out.String(), errOut.String())
	}
	// A genuine walk failure still makes status fail.
	if err := os.Mkdir(filepath.Join(root, ".graphveinignore"), 0o755); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if code := run([]string{"status", root}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "freshness scan incomplete") {
		t.Fatal(code, errOut.String())
	}
}

// TestStatusOfAnOlderStore: status says what to do and leaves the store as
// it is; the next index run upgrades it.
func TestStatusOfAnOlderStore(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "index.db")
	t.Setenv("GRAPHVEIN_SQLITE_PATH", path)
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	if err := os.WriteFile(filepath.Join(root, "a.ts"), []byte("export const a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{"index", root}, &out, &errs); code != 0 {
		t.Fatalf("index: %d %s", code, errs.String())
	}
	version := func(set string) (n int) {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, q := range strings.Split(set, ";") {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.QueryRow("SELECT version FROM schema_version").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	version("ALTER TABLE index_runs DROP COLUMN credentials_masked;ALTER TABLE fact_cache DROP COLUMN credentials_masked;UPDATE schema_version SET version=6")
	out.Reset()
	if code := run([]string{"status", root}, &out, &errs); code != 0 || out.String() != "This index was made by an earlier version. Run graphvein index once.\n" {
		t.Errorf("status: %d %q %q", code, out.String(), errs.String())
	}
	if n := version("SELECT 1"); n != 6 {
		t.Errorf("status upgraded the store to %d", n)
	}
	out.Reset()
	if code := run([]string{"index", root}, &out, &errs); code != 0 {
		t.Fatalf("index: %d %s", code, errs.String())
	}
	out.Reset()
	if code := run([]string{"status", root}, &out, &errs); code != 0 || !strings.Contains(out.String(), "0 files changed") {
		t.Errorf("status after the run: %d %q", code, out.String())
	}
}

// TestStatusLeavesTheStore: status holds no index lock, so it leaves the parse
// cache that v0.4.4 kept in the index, and the cache file, to the next run.
func TestStatusLeavesTheStore(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "index.db")
	t.Setenv("GRAPHVEIN_SQLITE_PATH", path)
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	if err := os.WriteFile(filepath.Join(root, "a.ts"), []byte("export const a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := func(args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if code := run(args, &out, &errs); code != 0 {
			t.Fatalf("%v: %d %s", args, code, errs.String())
		}
		return out.String()
	}
	cli("index", root)
	query := func(q string) (n int) {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	query(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<20)
		INSERT INTO fact_cache(repository, path, content_hash, version, payload) SELECT 'r', 'f'||i, 'h', 'v', zeroblob(1<<20) FROM n RETURNING 1`)
	if err := os.Remove(sqlite.CachePath(path)); err != nil {
		t.Fatal(err)
	}
	pages := query("PRAGMA page_count")
	if out := cli("status", root); !strings.Contains(out, "0 files changed") {
		t.Errorf("status: %q", out)
	}
	if rows, now := query("SELECT count(*) FROM fact_cache"), query("PRAGMA page_count"); rows != 20 || now != pages {
		t.Errorf("status left %d rows and %d pages, want 20 and %d", rows, now, pages)
	}
	if _, err := os.Stat(sqlite.CachePath(path)); !os.IsNotExist(err) {
		t.Errorf("status made a parse cache (%v)", err)
	}
	cli("index", root)
	if rows, now := query("SELECT count(*) FROM fact_cache"), query("PRAGMA page_count"); rows != 0 || now >= pages/2 {
		t.Errorf("the run left %d rows and %d of %d pages", rows, now, pages)
	}
}
