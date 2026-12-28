package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestWritesOfUnreadDatabases checks row LC-25 for every tool of the Schema
// view and for plain SQL: "no table" is said only where Graphvein reads how the
// code of the route's language uses its database.
func TestWritesOfUnreadDatabases(t *testing.T) {
	const (
		express = "const express = require('express');\nconst app = express();\nfunction add(req, res) { res.json({}); }\napp.post('/a', add);\napp.listen(1);\n"
		gin     = "package main\n\nimport \"github.com/gin-gonic/gin\"\n\nfunc add(c *gin.Context) { c.JSON(200, nil) }\n\nfunc main() {\n\tr := gin.Default()\n\tr.POST(\"/a\", add)\n\tr.Run()\n}\n"
		fastapi = "from fastapi import FastAPI\n\napp = FastAPI()\n\n\n@app.post(\"/a\")\ndef add():\n    return {}\n"
		axum    = "use axum::{routing::post, Router};\n\nasync fn add() -> &'static str { \"\" }\n\npub fn router() -> Router { Router::new().route(\"/a\", post(add)) }\n"
	)
	for _, c := range []struct {
		name, fixture string
		files         map[string]string
		// unread is the sentence; "" where every write is read.
		unread string
	}{
		{"GORM", "gorm-models", map[string]string{"web/main.go": gin, "web/go.mod": "module web\n\ngo 1.22\n"}, "Graphvein doesn't read which tables the code uses through GORM."},
		{"TypeORM", "typeorm-models", map[string]string{"web/app.js": express}, "Graphvein doesn't read which tables the code uses through TypeORM."},
		{"Sequelize", "sequelize-models", map[string]string{"web/app.js": express}, "Graphvein doesn't read which tables the code uses through Sequelize."},
		{"Diesel", "diesel-models", map[string]string{"web/src/main.rs": axum, "web/Cargo.toml": "[package]\nname = \"web\"\nversion = \"0.1.0\"\n\n[dependencies]\naxum = \"0.8\"\n"}, "Graphvein doesn't read which tables the code uses through Diesel."},
		{"plain SQL in Go", "", map[string]string{"main.go": gin, "go.mod": "module x\n\ngo 1.22\n", "db/migrations/0001_a.sql": "CREATE TABLE a (id int);\n"}, "Graphvein doesn't read which tables Go code uses."},
		{"plain SQL through pg", "", map[string]string{"package.json": `{"name":"x","dependencies":{"express":"5","pg":"8"}}`, "app.js": express, "db.js": "const { Pool } = require('pg');\nmodule.exports = new Pool();\n", "migrations/0001_a.sql": "CREATE TABLE a (id int);\n"}, "Graphvein doesn't read which tables the code uses through pg."},
		{"no database seen", "", map[string]string{"package.json": `{"name":"x","dependencies":{"express":"5"}}`, "app.js": express}, "Graphvein found no table access that it can read in this project's TypeScript code."},
		{"Prisma", "table-access-prisma", map[string]string{"web/app.js": express}, ""},
		{"Prisma beside MongoDB", "table-access-prisma", map[string]string{"web/app.js": express, "web/package.json": `{"name":"web","dependencies":{"mongodb":"6"}}`, "web/log.js": "const { MongoClient } = require('mongodb');\nmodule.exports = MongoClient;\n"}, "Graphvein doesn't read which tables the code uses through MongoDB."},
		{"a test may use any library", "table-access-prisma", map[string]string{"web/app.js": express, "web/package.json": `{"name":"web","dependencies":{"pg":"8"}}`, "web/app.test.js": "const { Client } = require('pg');\nnew Client();\n"}, ""},
		{"Drizzle with its driver", "table-access-drizzle", map[string]string{"web/app.js": express, "web/package.json": `{"name":"web","dependencies":{"pg":"8","drizzle-orm":"0.45.2"}}`, "web/db.js": "import { drizzle } from 'drizzle-orm/node-postgres';\nimport { Pool } from 'pg';\nexport const db = drizzle(new Pool());\n"}, ""},
		{"SQLAlchemy", "table-access-sqlalchemy", map[string]string{"web/main.py": fastapi}, ""},
		{"SQLModel", "table-access-sqlmodel", map[string]string{"web/main.py": fastapi}, ""},
		{"sqlx", "table-access-sqlx", map[string]string{"web/src/main.rs": axum, "web/Cargo.toml": "[package]\nname = \"web\"\nversion = \"0.1.0\"\n\n[dependencies]\naxum = \"0.8\"\n"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			read, write := sqliteStores(t)
			root := t.TempDir()
			if c.fixture != "" {
				root = fixtureCopy(t, "../../testdata/fixtures/"+c.fixture)
			}
			writeFiles(t, root, c.files)
			indexRoot(t, root, write)
			opt := testOptions(root, read)
			rec := get(t, opt, http.MethodGet, accessPath, nil)
			var body struct {
				Rows []struct {
					Method, Path string
					Tables       []any  `json:"tables_written"`
					Complete     bool   `json:"tables_read_complete"`
					Unread       string `json:"tables_unread"`
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, r := range body.Rows {
				if r.Method != "POST" || r.Path != "/a" {
					continue
				}
				found = true
				if len(r.Tables) != 0 || r.Unread != c.unread || r.Complete != (c.unread == "") {
					t.Errorf("tables %v, complete %v, %q, want %q", r.Tables, r.Complete, r.Unread, c.unread)
				}
			}
			if !found {
				t.Fatalf("no route: %s", rec.Body)
			}
			want := "not known"
			if c.unread == "" {
				want = "yes"
			}
			for _, r := range exportedBook(t, opt, `{"workbook":"security","format":"json"}`)["login_checks"] {
				if r["path"] == "/a" && r["all_writes_read"] != want {
					t.Errorf("the export says %q, want %q", r["all_writes_read"], want)
				}
			}
		})
	}
}
