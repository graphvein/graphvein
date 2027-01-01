// Package storetest writes stores as released versions of Graphvein left
// them, for the tests of an upgrade. Each is the SQL text of the SQLite file
// that the released program made from the folder Shop writes, indexed twice:
// before and after addOrder was added to server.js, so it has a history.
package storetest

import (
	"database/sql"
	"embed"
	"os"
	"path/filepath"
	"testing"

	// The store packages use the same driver.
	_ "modernc.org/sqlite"
)

// Versions with a store: V042 has the last schema that a read refuses (6),
// V044 schema 7 with the parse cache inside index.db.
const (
	V042 = "v0.4.2"
	V044 = "v0.4.4"
)

// Repository is the repository identifier of the stores.
const Repository = "shop"

//go:embed *.sql
var dumps embed.FS

// Shop writes the indexed folder as it was at the last run.
func Shop(t testing.TB, dir string) {
	t.Helper()
	for name, text := range map[string]string{
		"package.json": "{\"name\":\"shop\",\"dependencies\":{\"express\":\"4.21.0\"}}\n",
		"server.js": `import express from "express";

const app = express();

function listOrders(req, res) {
  res.json([]);
}

function addOrder(req, res) {
  res.status(201).end();
}

app.get("/api/orders", listOrders);
app.post("/api/orders", addOrder);
app.listen(3000);
`,
		"web/orders.ts": `export async function loadOrders() {
  const res = await fetch("/api/orders");
  return res.json();
}
`,
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Write writes the store of version to the new SQLite file path.
func Write(t testing.TB, version, path string) {
	t.Helper()
	dump, err := dumps.ReadFile(version + ".sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(dump)); err != nil {
		t.Fatalf("writing the store of %s: %v", version, err)
	}
	// The released program left its store in WAL mode.
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatal(err)
	}
}
