package notread_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestNotReadImportsFixture indexes the fixture of the import rows and checks
// that each row is reached.
func TestNotReadImportsFixture(t *testing.T) {
	ctx := context.Background()
	const dir = fixtures + "/not-read-imports"
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var mu sync.Mutex
	tags := map[string]bool{}
	notread.SetClaimTag(func(row string) {
		mu.Lock()
		tags[row] = true
		mu.Unlock()
	})
	t.Cleanup(func() { notread.SetClaimTag(nil) })
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-12-30T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, dir+".golden.json", project(snapshot))
	for _, row := range []string{"FN-I1", "FN-I2", "FN-I3", "FN-I4", "FN-I7", "FN-E6"} {
		if !tags[row] {
			t.Errorf("row %s is not reached", row)
		}
	}
}

// packagesIn are the packages LinkImports finds in one script beside a
// manifest that declares names.
func packagesIn(script string, names ...string) []string {
	_, entries := notread.LinkImports(notread.ImportInput{Sources: map[string][]byte{
		"package.json": []byte(`{"dependencies":{` + quotedKeys(names) + `}}`), "a.ts": []byte(script)}})
	var out []string
	for _, e := range entries["a.ts"] {
		out = append(out, e.Package+" "+e.Area)
	}
	return out
}

// TestNotReadModelFiles checks row FN-I6: a file that only defines tables is no
// file with queries; its manifest then names the library.
func TestNotReadModelFiles(t *testing.T) {
	for script, want := range map[string]string{
		`import { Entity, Column } from "typeorm"; @Entity() class A { @Column() a: string }`:                                          "models",
		`import { MigrationInterface, QueryRunner } from "typeorm"; up(q: QueryRunner) { return q.query("x") }`:                        "models",
		"import { Entity } from \"typeorm\";\n// getRepository(A)":                                                                     "models",
		`import { getRepository } from "typeorm"; getRepository(A).find()`:                                                             "file",
		`import { InjectRepository } from "@nestjs/typeorm"; class S { constructor(@InjectRepository(A) a) {} }`:                       "file",
		`import { Repository } from "typeorm"; class S { a: Repository<A> }`:                                                           "file",
		`import { DataSource } from "typeorm"; ds.createQueryBuilder().select()`:                                                       "file",
		`const { DataTypes, Model } = require("sequelize"); class U extends Model {}; U.init({ a: DataTypes.INTEGER }, { sequelize })`: "models",
		`const { Sequelize } = require("sequelize"); crypto.createHash("md5").update(x); Object.create(null)`:                          "models",
		`const { Op } = require("sequelize"); U.findAll({ where: { a: { [Op.gt]: 1 } } })`:                                             "file",
		`const { Op } = require("sequelize"); U.create({ a: 1 })`:                                                                      "file",
	} {
		_, entries := notread.LinkImports(notread.ImportInput{Sources: map[string][]byte{
			"package.json": []byte(`{"dependencies":{"typeorm":"0","@nestjs/typeorm":"1","sequelize":"6"}}`), "a.ts": []byte(script)}})
		got := ""
		if len(entries["a.ts"]) > 0 {
			got += "file"
		}
		if len(entries["package.json"]) > 0 {
			got += "models"
		}
		if got != want {
			t.Errorf("%s: %q, want %q (%v)", script, got, want, entries)
		}
	}
}

func TestNotReadScriptImports(t *testing.T) {
	for script, want := range map[string]string{
		`import k from "knex"`: "knex orm",
		`import "knex"`:        "knex orm",
		`export * from 'knex'`: "knex orm",
		"import {\n  type Knex,\n  knex,\n} from\n  'knex'":                          "knex orm",
		`const k = require ( "knex" )`:                                               "knex orm",
		`const k = await import("knex")`:                                             "knex orm",
		`import x from "knex/lib/x"`:                                                 "knex orm",
		`import type { Knex } from "knex"`:                                           "", // FN-I5
		`import { type Knex, type Q } from "knex"`:                                   "",
		`import type, { a } from "knex"`:                                             "knex orm",
		`import { type } from "knex"`:                                                "knex orm",
		`// import k from "knex"`:                                                    "",
		` * import k from "knex"`:                                                    "",
		`const s = "from"; const t = "knex"`:                                         "",
		`load("knex")`:                                                               "",
		`jest.require("knex")`:                                                       "",
		`import k from "./knex"`:                                                     "",
		`import k from "knexer"`:                                                     "",
		`import { app } from "electron"`:                                             "",
		`import { ipcMain } from "electron"`:                                         "electron messages",
		"import { app } from 'electron' // no ipcMain":                               "",
		`import { SqlClient } from "effect/unstable/sql"`:                            "effect orm",
		`import { HttpRouter } from "effect/unstable/http"`:                          "",
		`import * as R from "effect/unstable/sql/Migrator"`:                          "effect orm",
		`import * as R from "effect/unstable/httpapi"`:                               "",
		`import { FetchHttpClient } from "effect/http"`:                              "",
		`import { Tool } from "effect/ai"`:                                           "",
		`import { SqlClient } from "effect/sql"`:                                     "effect orm",
		`import { Schema } from "effect"`:                                            "",
		`import x from "effect/rpc"`:                                                 "",
		`import { Pool } from "pg"; import { drizzle } from "drizzle-orm"`:           "",
		`import { Pool } from "pg"`:                                                  "pg queries",
		`import { DatabaseSync } from "node:sqlite"`:                                 "node:sqlite queries",
		`import { S3 } from "@aws-sdk/client-s3"; import { P } from "@aws-sdk/util"`: "@aws-sdk/* outside",
	} {
		if got := strings.Join(packagesIn(script, "knex", "knexer", "electron", "effect", "pg", "drizzle-orm", "@aws-sdk/client-s3", "@aws-sdk/util"), ", "); got != want {
			t.Errorf("%s: %q, want %q", script, got, want)
		}
	}
	if got := packagesIn(`import k from "knex"`, "pg"); got != nil {
		t.Errorf("an undeclared package gives %v", got) // FN-I2
	}
}

// TestNotReadReader checks that a reader takes a row off by naming the package,
// a module or an export.
func TestNotReadReader(t *testing.T) {
	was := notread.Read["npm"]
	t.Cleanup(func() { notread.Read["npm"] = was })
	const script = `import { SqlClient, Migrator } from "effect/sql"; import { Command } from "effect/cli"; import { ipcMain } from "electron"; import { getRepository } from "typeorm"; getRepository(A)`
	declared := []string{"effect", "electron", "typeorm"}
	for _, c := range []struct {
		read []string
		want []string
	}{
		{nil, []string{"effect orm", "electron messages", "typeorm queries"}},
		{[]string{"effect/sql#SqlClient"}, []string{"effect orm", "electron messages", "typeorm queries"}},
		{[]string{"effect/sql#SqlClient", "effect/sql#Migrator"}, []string{"electron messages", "typeorm queries"}},
		{[]string{"effect/sql", "effect/cli"}, []string{"electron messages", "typeorm queries"}},
		{[]string{"electron"}, []string{"effect orm", "typeorm queries"}},
		{[]string{"typeorm#queries"}, []string{"effect orm", "electron messages"}},
	} {
		notread.Read["npm"] = append(append([]string{}, was...), c.read...)
		if got := packagesIn(script, declared...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("read %v: %v, want %v", c.read, got, c.want)
		}
	}
}
