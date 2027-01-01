package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/migrations"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/store/sqlstore"
)

// secretGraph is a graph as an earlier version stored it: calls whose names
// hold a password (%s in user information and in the query), a route, a
// column default and a diagnostic.
func secretGraph(password string, line int) graph {
	at := func(n contract.Node, line int) contract.Node {
		n.Span = &contract.Span{StartLine: line, EndLine: line, EndColumn: 1}
		return n
	}
	call := func(name string, line int) contract.Node {
		id, err := contract.Identity("client_call", "a.ts", name)
		if err != nil {
			panic(err)
		}
		return at(contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: id, Name: name, QualifiedName: name, File: "a.ts", ContentHash: contract.ContentHash([]byte(name)),
			Attributes: map[string]any{"url_expression": name, "line": line}}, line)
	}
	route := gnode("a.ts", "handler", nil)
	column := gnode("a.ts", "users.password", map[string]any{"default": "'" + password + "'"})
	first := call("GET 'https://u:"+password+"@h.example/x?page=1'", line)
	second := call("GET 'https://u:z"+password+"@h.example/x?page=1'", line+1)
	third := call("GET '/x?token="+password+"'", line+2)
	return graph{
		files: []contract.File{gfile("a.ts", "a")},
		nodes: []contract.Node{route, column, first, second, third},
		edges: []contract.Edge{gedge("calls_route", first, route, "a.ts"), gedge("calls_route", second, route, "a.ts"), gedge("calls_route", third, route, "a.ts")},
		diags: []contract.Diagnostic{{Type: "diagnostic", File: "a.ts", Severity: "warning", Code: "x", Message: "cannot read https://u:" + password + "@h.example"}},
	}
}

// TestMaskStoredSecrets writes stores as version 6 left them and migrates
// them: no row holds the value any more, the journal, the pin and the
// project tables follow the new identities, and a comparison shows the
// changes it showed.
func TestMaskStoredSecrets(t *testing.T) {
	backends(t, func(t *testing.T, s store.Store, db *sql.DB) {
		ctx := context.Background()
		dialect := "sqlite"
		if strings.HasSuffix(t.Name(), "/postgres") {
			dialect = "postgres"
		}
		password := "planted" + "password"
		run, _ := mustWrite(t, s, "front", secretGraph(password, 1))
		runs, err := s.ChangeRuns(ctx, "front")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pin(ctx, "front", runs[0].Seq, "release", 0); err != nil {
			t.Fatal(err)
		}
		// Every call moves by a line, and one is gone.
		g := secretGraph(password, 5)
		g.nodes, g.edges = g.nodes[:4], g.edges[:2]
		mustWrite(t, s, "front", g)
		mustWrite(t, s, store.RefNamespace("front", "c1"), secretGraph(password, 1), refOptions("front", "c1", 0))
		if err := s.SaveFactCache(ctx, "front", "a.ts", "h", "v", []byte(password)); err != nil {
			t.Fatal(err)
		}
		link := g.nodes[2].Identity
		if _, err := db.ExecContext(ctx, "INSERT INTO projects(project,payload) VALUES('app','{}')"); err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			"INSERT INTO project_members(project,repository,ordinal,payload) VALUES('app','front',0,'{}')",
			fmt.Sprintf("INSERT INTO project_links(project,kind,source_repository,source_identity,target_repository,target_identity,payload) VALUES('app','calls_route','front','%s','front','x','{\"source\":\"%s\"}')", link, link),
			fmt.Sprintf("INSERT INTO project_outcomes(project,ordinal,source_repository,source_identity,status,payload) VALUES('app',0,'front','%s','linked','{\"origin\":\"https://u:%s@h.example\"}')", link, password),
		} {
			if _, err := db.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		count := func(s store.Store) string {
			var out []string
			for _, base := range []store.ChangeBase{{Pin: "release"}, {Run: run.ID}, {Ref: store.RefNamespace("front", "c1")}} {
				set, err := s.ChangeSet(ctx, "front", base)
				if err != nil {
					t.Fatal(err)
				}
				added, removed, changed := 0, 0, 0
				for _, c := range set.Changes {
					switch {
					case c.Before == nil:
						added++
					case c.After == nil:
						removed++
					default:
						changed++
					}
				}
				out = append(out, fmt.Sprint(added, removed, changed))
			}
			return strings.Join(out, "; ")
		}
		before := count(s)
		held := 0
		for _, rows := range tableRows(t, db, dialect) {
			held += strings.Count(strings.Join(rows, "\n"), password)
		}
		if held < 20 {
			t.Fatalf("the store holds the value %d times", held)
		}
		dropMaskedColumns(t, db)
		if _, err := db.ExecContext(ctx, "UPDATE schema_version SET version=6"); err != nil {
			t.Fatal(err)
		}
		migrated, err := sqlstore.Open(ctx, db, dialect)
		if err != nil {
			t.Fatal(err)
		}
		for table, rows := range tableRows(t, db, dialect) {
			for _, row := range rows {
				if strings.Contains(row, password) {
					t.Errorf("%s still holds the value: %s", table, row)
				}
			}
		}
		if after := count(migrated); after != before {
			t.Errorf("the comparisons show %s after the migration, %s before", after, before)
		}
		dump, err := migrated.Dump(ctx, "front")
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, n := range dump.Nodes {
			names[n.QualifiedName] = true
			if _, _, q, err := contract.ParseIdentity(n.Identity); err != nil || q != n.QualifiedName {
				t.Errorf("identity %s, qualified name %s", n.Identity, n.QualifiedName)
			}
		}
		if !names["GET 'https://h.example/x?page=1'"] || !names["GET 'https://h.example/x?page=1'@2"] || len(dump.Nodes) != 4 || len(dump.Edges) != 2 {
			t.Errorf("nodes %v, %d edges", names, len(dump.Edges))
		}
		var source string
		if err := db.QueryRowContext(ctx, "SELECT source_identity FROM project_links").Scan(&source); err != nil || strings.Contains(source, password) || !strings.Contains(source, "h.example") {
			t.Errorf("project link source %q (%v)", source, err)
		}
	})
}

// TestSQLiteFileHoldsNoTrace: SQLite keeps deleted text in free pages, so
// the first writer of a migrated store rebuilds the file once.
func TestSQLiteFileHoldsNoTrace(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "index.db")
	password := "planted" + "password"
	s, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, s, "r", secretGraph(password, 1))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	version := func(set string) (n int) {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if set != "" {
			if _, err := db.ExecContext(ctx, set); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if version("") != 1 {
		t.Error("a new store is not marked clean")
	}
	// That version kept its parse cache in the index.
	for i := 0; i < 50; i++ {
		version(fmt.Sprintf("INSERT INTO fact_cache(repository,path,content_hash,version,payload) VALUES('r','%d','h','v','%s')", i, strings.Repeat(password, 200)))
	}
	version("PRAGMA user_version=0")
	version("ALTER TABLE index_runs DROP COLUMN credentials_masked")
	version("ALTER TABLE fact_cache DROP COLUMN credentials_masked")
	version("UPDATE schema_version SET version=6")
	s, err = sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(data, []byte(password)); n > 0 {
			t.Errorf("%s holds the value %d times", f.Name(), n)
		}
	}
	if version("") != 1 {
		t.Error("the rebuilt store is not marked clean")
	}
	if migrations.Version < 7 {
		t.Error("schema version")
	}
}

// TestOlderWriterIsRefused: a program of v0.4.2 that was indexing while a
// newer one upgraded the shared database has its writes refused, so nothing
// it still holds in plain text enters the database. The statements are that
// version's own (internal/store/sqlstore at v0.4.2).
func TestOlderWriterIsRefused(t *testing.T) {
	backends(t, func(t *testing.T, s store.Store, db *sql.DB) {
		if !strings.HasSuffix(t.Name(), "/postgres") {
			t.Skip("SQLite: the index lock keeps two programs from writing one store")
		}
		ctx := context.Background()
		mustWrite(t, s, "r", baseGraph())
		const plain = "plantedbytheoldprogram"
		for name, write := range map[string]func(*sql.Tx) error{
			"fact cache": func(tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, "INSERT INTO fact_cache(repository,path,content_hash,version,payload) VALUES($1,$2,$3,$4,$5) ON CONFLICT(repository,path) DO UPDATE SET content_hash=excluded.content_hash,version=excluded.version,payload=excluded.payload", "r", "a.ts", "h", "extractors-70/max=2097152+staged", plain)
				return err
			},
			"run": func(tx *sql.Tx) error {
				if _, err := tx.ExecContext(ctx, "INSERT INTO nodes(repository,identity,file,kind,level,content_hash,payload,name,qualified_name) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(repository,identity) DO UPDATE SET file=excluded.file,kind=excluded.kind,level=excluded.level,content_hash=excluded.content_hash,payload=excluded.payload,name=excluded.name,qualified_name=excluded.qualified_name", "r", "x:a.ts#"+plain, "a.ts", "x", 4, "h", "{}", plain, plain); err != nil {
					return err
				}
				_, err := tx.ExecContext(ctx, "INSERT INTO index_runs(id,repository,payload,settings) VALUES($1,$2,$3,$4)", "old", "r", "{}", nil)
				return err
			},
		} {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = write(tx)
			if err == nil {
				err = tx.Commit()
			} else {
				tx.Rollback()
			}
			if err == nil || !strings.Contains(err.Error(), "credentials_masked") {
				t.Errorf("%s: the old program's write gave %v", name, err)
			}
			t.Logf("%s: %v", name, err)
		}
		for table, rows := range tableRows(t, db, "postgres") {
			if strings.Contains(strings.Join(rows, " "), plain) {
				t.Errorf("%s holds what the old program wrote", table)
			}
		}
	})
}
