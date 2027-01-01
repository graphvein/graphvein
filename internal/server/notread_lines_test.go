package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/store"
)

// everyArea holds one library of each area that is found and not read.
var everyArea = map[string]string{
	"package.json": `{"name":"all","dependencies":{"@grpc/grpc-js":"1","@trpc/server":"11","alchemy":"2","bullmq":"6","xmcp":"0","electron":"45","express":"5","knex":"3","koa":"3","meow":"14","pg":"8","stripe":"23","superagent":"10"}}`,
	"src/routes.ts": `import Koa from "koa";
export const app = new Koa();
`,
	"src/grpc.ts":                 "import * as grpc from \"@grpc/grpc-js\";\nexport const s = new grpc.Server();\n",
	"src/tables.ts":               "import knex from \"knex\";\nexport const db = knex({});\n",
	"db/migrations/001_users.sql": "CREATE TABLE users (id BIGINT);\n",
	"src/more.ts":                 "import knex from \"knex\";\nexport const db = knex({});\n",
	"src/report.ts":               "import { Pool } from \"pg\";\nexport const pool = new Pool();\n",
	"src/cli.ts":                  "import meow from \"meow\";\nexport const cli = meow(\"\");\n",
	"src/tools.ts":                "import { type ToolMetadata, createTool } from \"xmcp\";\nexport const t = createTool(\"x\");\n",
	"src/jobs.ts":                 "import { Queue } from \"bullmq\";\nexport const q = new Queue(\"mail\");\n",
	"src/main.ts":                 "import { ipcMain } from \"electron\";\nipcMain.handle(\"open:\" + process.pid, () => 1);\n",
	"src/client.ts":               "import request from \"superagent\";\nexport const get = () => request.get(\"/items\");\n",
	"src/payments.ts":             "import Stripe from \"stripe\";\nexport const stripe = new Stripe(\"\");\n",
	"src/deploy.ts":               "import alchemy from \"alchemy\";\nexport const app = alchemy(\"x\");\n",
}

func notReadBody[T any](t *testing.T, opt Options, path string) T {
	t.Helper()
	rec := get(t, opt, http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestNotReadEverywhere checks that every area has its words and its pages and
// that "Couldn't read", the architecture, the view of its own and the exported
// files say every area (rows FN-S11, CR-61 and XL-3).
func TestNotReadEverywhere(t *testing.T) {
	for _, area := range notread.Areas {
		a, ok := notReadAreas[area]
		if !ok || a.title == "" || !strings.HasSuffix(a.one, ".") || !strings.HasSuffix(a.many, ".") {
			t.Errorf("area %s has no words: %+v", area, a)
		}
	}
	for area := range notReadAreas {
		if !slices.Contains(notread.Areas, area) {
			t.Errorf("words for %s, which is no area", area)
		}
	}
	for _, workbook := range ExportWorkbooks {
		if _, ok := notReadSheets[workbook]; !ok {
			t.Errorf("notReadSheets does not say which areas the workbook %s depends on", workbook)
		}
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, everyArea)
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		type lines struct {
			FrameworksNotRead archNotRead `json:"frameworks_not_read"`
		}
		view := notReadBody[lines](t, opt, frameworksNotReadPath).FrameworksNotRead
		var ids []string
		for _, l := range view.Lines {
			ids = append(ids, l.ID)
		}
		if !slices.Equal(ids, notread.Areas) {
			t.Fatalf("lines for %v, want every area %v", ids, notread.Areas)
		}
		arch := notReadBody[lines](t, opt, "/api/v0/architecture").FrameworksNotRead
		page := notReadBody[unreadCausesResponse](t, opt, unreadCausesPath)
		at := slices.IndexFunc(page.Causes, func(c pageCause) bool { return c.ID == causeLibraries })
		if at != 0 {
			t.Fatalf("the libraries are cause %d of %+v", at, page.Causes)
		}
		cause := page.Causes[0]
		if cause.Also || cause.Count != libraryCount(view.Frameworks) || !strings.Contains(page.Lead, " gap") {
			t.Errorf("count %d of %d, lead %q", cause.Count, libraryCount(view.Frameworks), page.Lead)
		}
		if n := page.Counts[countLibrariesNotRead]; n == nil || *n != libraryCount(view.Frameworks) {
			t.Errorf("count %v, want %d", n, libraryCount(view.Frameworks))
		}
		for i, l := range view.Lines {
			if arch.Lines[i].sentence() != l.sentence() {
				t.Errorf("the architecture says %q, the view %q", arch.Lines[i].sentence(), l.sentence())
			}
			shown := cause.First.Groups[0].Items[i]
			if !strings.HasPrefix(shown.Text, l.Title+": ") || shown.Detail != l.Means {
				t.Errorf("%s: Couldn't read says %+v", l.ID, shown)
			}
			if len(cause.All.Groups[i].Items) == 0 || cause.All.Groups[i].Items[0].File == "" {
				t.Errorf("%s: no file in %+v", l.ID, cause.All.Groups[i])
			}
		}
		for workbook, areas := range notReadSheets {
			about := exportedBook(t, opt, `{"workbook":"`+workbook+`","format":"json"}`)["about"]
			for _, l := range view.Lines {
				want := ""
				if slices.Contains(areas, l.ID) {
					want = l.sentence()
				}
				if got := aboutText(about, "What was not read", l.Title); got != want {
					t.Errorf("%s, %s: %q, want %q", workbook, l.ID, got, want)
				}
			}
		}
	})
}

// TestNotReadNeverNone checks that no list of what the project has is "none"
// while a library or router behind it was found and not read (row FN-S13).
func TestNotReadNeverNone(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, everyArea)
		writeFiles(t, root, map[string]string{"cli/package.json": `{"name":"c","dependencies":{"commander":"12"}}`,
			"cli/run.js": "const { program } = require(\"commander\");\nfor (const name of names()) program.command(name).action(run);\n"})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		type answer struct {
			Transports []struct {
				Transport string       `json:"transport"`
				Count     *int         `json:"endpoint_count"`
				NotRead   *notReadHere `json:"not_read"`
			} `json:"transports"`
		}
		got := map[string]string{}
		for _, tr := range notReadBody[answer](t, opt, "/api/v0/api/endpoints").Transports {
			if tr.NotRead != nil {
				got[tr.Transport] = strings.Join(tr.NotRead.Names, " ") + "|" + tr.NotRead.Text + "|" + tr.NotRead.Cause
			}
		}
		for transport, want := range map[string]string{
			"http": "Koa superagent|Found, not read: Koa (1 file). Its routes are not listed. Found, not read: superagent (1 file). Its requests are not listed, so some routes may look unused.|libraries_not_read",
			"rpc":  "gRPC|Found, not read: gRPC (1 file). Its procedures are not listed.|libraries_not_read",
			"cli":  "meow commander|Found, not read: meow (1 file), commander (1 command in cli/run.js). These commands are not listed.|libraries_not_read",
			"mcp":  "xmcp|Found, not read: xmcp (1 file). Its tools are not listed.|libraries_not_read",
		} {
			if got[transport] != want {
				t.Errorf("%s: %q, want %q", transport, got[transport], want)
			}
		}
		for query, want := range map[string]int{"?root=cli&transport=http": 0, "?root=cli&transport=cli": 1} {
			if tr := notReadBody[answer](t, opt, "/api/v0/api/endpoints"+query).Transports[0]; (tr.NotRead != nil) != (want > 0) {
				t.Errorf("%s: %+v", query, tr.NotRead)
			}
		}
		if n := notReadBody[schemaSummaryResponse](t, opt, "/api/v0/schema/summary").NotRead; n == nil || !slices.Equal(n.Names, []string{"Knex", "SQL migrations", "pg"}) {
			t.Errorf("the schema says %+v", n)
		}
		security := notReadBody[securityResponse](t, opt, "/api/v0/security")
		texts := map[string]string{}
		for _, k := range security.Kinds {
			texts[k.Kind] = k.Text
		}
		if texts["login_checks"] != "Found, not read: Koa (1 file). Its routes are not listed." || texts["uncalled_routes"] != "routes not read" ||
			texts["outside_systems"] != "none seen outside tests, examples and documentation in 16 files · requests in 1 file not read · 1 SDK not read" {
			t.Errorf("security says %q", texts)
		}
	})
}

// TestNotReadLines checks the sentences of row FN-S10 and how the parameters
// of the view narrow them.
func TestNotReadLines(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"api/package.json":      `{"dependencies":{"knex":"3","bookshelf":"1","mongoose":"9","fastify":"5"}}`,
			"api/a.ts":              "import knex from \"knex\";\nimport \"bookshelf\";\n",
			"api/lib/b.ts":          "import knex from \"knex\";\n",
			"api/test/c.test.ts":    "import knex from \"knex\";\nimport fastify from \"fastify\";\n",
			"web/package.json":      `{"dependencies":{"hono":"4"}}`,
			"web/server.ts":         "import { Hono } from \"hono\";\nexport const app = new Hono();\n",
			"tools/requirements.in": "",
		})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		says := func(query string) string {
			var out []string
			for _, l := range notReadBody[frameworksNotReadResponse](t, opt, frameworksNotReadPath+query).FrameworksNotRead.Lines {
				out = append(out, l.sentence())
			}
			return strings.Join(out, " ")
		}
		const (
			hono   = "Found, not read: Hono (1 file). Its routes are not listed."
			tables = "Found, not read: Knex (2 files), Bookshelf (1 file), Mongoose (declared in 1 manifest). Their tables and queries are not shown."
		)
		for query, want := range map[string]string{
			"": hono + " " + tables, // Fastify is imported by a test alone
			"?scope=all": "Found, not read: Fastify (1 file), Hono (1 file). Their routes are not listed. " +
				"Found, not read: Knex (3 files), Bookshelf (1 file), Mongoose (declared in 1 manifest). Their tables and queries are not shown.",
			"?areas=orm,jobs":               tables,
			"?folder=web":                   hono,
			"?folder=api/lib":               tables,
			"?file=api/lib/b.ts":            tables,
			"?file=web/server.ts&areas=orm": "",
			"?file=tools/x.py":              "",
		} {
			if got := says(query); got != want {
				t.Errorf("%q:\n%s\nwant\n%s", query, got, want)
			}
		}
		for _, bad := range []string{"?areas=tables", "?folder=a&file=b"} {
			if rec := get(t, opt, http.MethodGet, frameworksNotReadPath+bad, nil); rec.Code != http.StatusBadRequest {
				t.Errorf("%s: %d", bad, rec.Code)
			}
		}
	})
}

// TestRoutesNotListed checks the line, the cause and the counts of routes that
// go through the project's own router (rows FN-S12 and CR-62).
func TestRoutesNotListed(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := fixtureCopy(t, "../../testdata/fixtures/routes-not-listed")
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		says := func(query string) string {
			lines := notReadBody[frameworksNotReadResponse](t, opt, frameworksNotReadPath+query).FrameworksNotRead.Lines
			if len(lines) == 0 || lines[0].ID != lineOwnRouters {
				return ""
			}
			return lines[0].sentence()
		}
		for query, want := range map[string]string{
			"":              "11 calls in 4 files register routes through goapi/web/router.go (5), express/api/setup.js (2), express/helpers.js (2) and 1 more file. They are not listed.",
			"?folder=goapi": "goapi/web/router.go registers routes for 5 calls in 1 file. They are not listed.",
			"?areas=orm":    "",
		} {
			if got := says(query); got != want {
				t.Errorf("%q: %q, want %q", query, got, want)
			}
		}
		page := notReadBody[unreadCausesResponse](t, opt, unreadCausesPath)
		at := slices.IndexFunc(page.Causes, func(c pageCause) bool { return c.ID == causeOwnRouters })
		if at < 0 {
			t.Fatalf("no cause %s: %+v", causeOwnRouters, page.Causes)
		}
		c := page.Causes[at]
		if c.Count != 11 || c.Title != "11 calls register routes that aren't listed" || c.First.Groups[0].Items[0].Right != "5 calls in 1 file" || c.All.Groups[0].Title != "5 calls through goapi/web/router.go" {
			t.Errorf("cause %+v", c)
		}
		if n := page.Counts[countRoutesNotListed]; n == nil || *n != 11 {
			t.Errorf("count %v", n)
		}
		at = slices.IndexFunc(page.Causes, func(c pageCause) bool { return c.ID == causeRoutesMissing })
		if at < 0 || !slices.ContainsFunc(page.Causes[at].First.Groups, func(g causeGroup) bool {
			return slices.ContainsFunc(g.Items, func(i causeItem) bool {
				return i.File == "few/app.js" && i.Text == "Express server created here, no routes found in its package"
			})
		}) {
			t.Errorf("the server without a route is not named: %+v", page.Causes) // CR-63
		}
	})
}

// TestNotReadMigrations checks what the pages say where SQL files that create
// tables are all there is: with their folder, on Schema and on "Couldn't read".
func TestNotReadMigrations(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"go.mod":                             "module example.com/shop\n\ngo 1.24\n\nrequire github.com/pressly/goose/v3 v3.24.0\n",
			"main.go":                            "package main\n\nfunc main() {}\n",
			"db/migrations/001_users.sql":        "-- +goose Up\nCREATE TABLE users (id BIGINT);\n",
			"db/migrations/002_names.sql":        "-- +goose Up\nALTER TABLE users ADD COLUMN name TEXT;\n",
			"db/test/migrations/001_only.up.sql": "CREATE TABLE only (id BIGINT);\n",
		})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		const text = "Found, not read: goose (2 files in db/migrations). The tables they create are not shown."
		schema := notReadBody[schemaSummaryResponse](t, opt, "/api/v0/schema/summary")
		if schema.Found != foundNone || schema.NotRead == nil || schema.NotRead.Text != text {
			t.Errorf("schema: %s, %+v", schema.Found, schema.NotRead)
		}
		page := notReadBody[unreadCausesResponse](t, opt, unreadCausesPath)
		at := slices.IndexFunc(page.Causes, func(c pageCause) bool { return c.ID == causeLibraries })
		if at < 0 {
			t.Fatalf("no cause: %+v", page.Causes)
		}
		c := page.Causes[at]
		if c.Title != "2 SQL files aren't read" || c.Meaning != "The tables they create are missing." || c.About != "Graphvein reads the SQL migrations of sqlx and Supabase. It has no reader for these files." {
			t.Errorf("cause: %q, %q, %q", c.Title, c.Meaning, c.About)
		}
		if got := c.First.Groups[0].Items[0]; got.Text != "Migrations: goose" || got.Right != "2 files" {
			t.Errorf("first item: %+v", got)
		}
		if got := c.All.Groups[0]; got.Title != "goose, 2 files" || got.Items[0].File != "db/migrations/001_users.sql" {
			t.Errorf("all: %+v", got)
		}
	})
}

// TestGeneratedClients checks rows FN-S14 and CR-65: a client that a generator
// writes and that isn't in the repository is said on the API page and on
// "Couldn't read".
func TestGeneratedClients(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"web/package.json":    `{"name":"web"}`,
			"web/orval.config.ts": "import { defineConfig } from \"orval\";\nconst out = \"./src/api/generated\";\nexport default defineConfig({ shop: { input: \"./openapi.json\", output: { target: \"./src/api/generated\", override: { x: out } } } });\n",
			"api/main.go":         "package main\n\nfunc main() {}\n",
		})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		type answer struct {
			FrameworksNotRead archNotRead `json:"frameworks_not_read"`
		}
		n := notReadBody[answer](t, opt, frameworksNotReadPath).FrameworksNotRead
		at := slices.IndexFunc(n.Lines, func(l notReadLine) bool { return l.ID == lineGenerated })
		if at < 0 || n.Lines[at].sentence() != "The client that orval generates in web/src/api/generated isn't in the repository. Its calls are missing." || !slices.Equal(n.Lines[at].Pages, []string{pageAPI}) {
			t.Fatalf("lines %+v", n.Lines)
		}
		page := notReadBody[unreadCausesResponse](t, opt, unreadCausesPath)
		i := slices.IndexFunc(page.Causes, func(c pageCause) bool { return c.ID == causeGenerated })
		if i < 0 {
			t.Fatalf("causes %+v", page.Causes)
		}
		c := page.Causes[i]
		if c.Title != "1 generated client isn't in the repository" || c.First.Groups[0].Items[0].File != "web/orval.config.ts" || c.First.Groups[0].Items[0].Code != "web/src/api/generated" {
			t.Errorf("cause %+v", c)
		}
	})
}
