package notread_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestSQLMigrations indexes the sql-files-not-read fixture: the SQL files that are
// found and not read with their tool (rows FN-Q1 to FN-QU), and the tables of
// the set that a written path of sqlx::migrate! names.
func TestSQLMigrations(t *testing.T) {
	const fixture = "../../../testdata/fixtures/sql-files-not-read"
	var ids []string
	for _, r := range tableRows(t, "Found in SQL files", "FN-Q") {
		ids = append(ids, r[0])
	}
	if !reflect.DeepEqual(ids, notread.MigrationRows) {
		t.Errorf("table %v, code %v", ids, notread.MigrationRows)
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows := map[string]bool{}
	notread.SetClaimTag(func(row string) { rows[row] = true })
	defer notread.SetClaimTag(nil)
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-12-31T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	for _, row := range notread.MigrationRows {
		if !rows[row] {
			t.Errorf("row %s is not reached", row)
		}
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	notRead, tables, read := map[string]any{}, []string{}, []string{}
	for _, n := range snapshot.Nodes {
		switch {
		case n.Kind == "file" && n.Attributes[notread.Attribute] != nil:
			notRead[n.File] = n.Attributes[notread.Attribute]
		case n.Kind == "table":
			tables = append(tables, n.Name)
		case n.Kind == "migration":
			read = append(read, n.File)
		}
	}
	slices.Sort(tables)
	slices.Sort(read)
	golden.Check(t, fixture+".golden.json", map[string]any{"not_read": notRead, "tables": tables, "migrations_read": read})
}

// TestMigrationFolders checks the folders that are left out, and those whose
// tool can't be told.
func TestMigrationFolders(t *testing.T) {
	const table = "CREATE TABLE a (id INT);"
	for file, want := range map[string]string{
		"db/migrations/001_a.sql":                notread.SQLMigrations,
		"db/data-migrations/a.sql":               notread.SQLMigrations,
		"db/changes/001_a.up.sql":                notread.SQLMigrations,
		"db/changes/001_a.sql":                   notread.SQLScripts,
		"schema.sql":                             notread.SQLScripts,
		"db/seeds/001_a.sql":                     "",
		"db/migrations/test/001_a.sql":           "",
		"examples/shop/migrations/001_a.sql":     "",
		"vendor/x/migrations/001_a.sql":          "",
		"db/001_seed.sql":                        "",
		"prisma/migrations/2026_a/migration.sql": "",
		"migrations/2026-01-01-000000_a/up.sql":  "",
		"read/migrations/001_a.sql":              "",
	} {
		_, entries := notread.LinkMigrations(map[string][]byte{file: []byte(table)}, map[string]bool{"read/migrations": true})
		got := ""
		if list := entries[file]; len(list) > 0 {
			got = list[0].Framework
		}
		if got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	// Two tools fit the names: neither is stated.
	files := map[string][]byte{"db/migrations/001_a.sql": []byte(table), "Cargo.toml": []byte("[package]\nname = \"a\"\n[dependencies]\nsqlx = \"0.8\"\n"), "package.json": []byte(`{"dependencies":{"node-pg-migrate":"8"}}`)}
	if _, entries := notread.LinkMigrations(files, nil); entries["db/migrations/001_a.sql"][0].Framework != notread.SQLMigrations {
		t.Errorf("two tools: %+v", entries)
	}
	// A query is no table, also in a comment.
	if _, entries := notread.LinkMigrations(map[string][]byte{"q/a.sql": []byte("-- CREATE TABLE a\nSELECT 1;")}, nil); len(entries) != 0 {
		t.Errorf("a query: %+v", entries)
	}
}
