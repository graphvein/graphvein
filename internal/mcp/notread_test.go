package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestOverviewFrameworksNotRead checks the overview tool's field: the architecture
// answer's frameworks_not_read in the summary, and one unknown with its lines.
func TestOverviewFrameworksNotRead(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/frameworks-not-read")); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, root, w, "fnr")
		c := startSession(t, Options{Root: root, Repository: "fnr", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		env := callEnvelope(t, c, "overview", map[string]any{"detail": "full"})
		summary, _ := env["summary"].(map[string]any)
		fnr, _ := summary["frameworks_not_read"].(map[string]any)
		list, _ := fnr["frameworks"].([]any)
		if known, _ := fnr["known"].(bool); !known || len(list) != 19 {
			t.Fatalf("frameworks_not_read %v", fnr)
		}
		found := false
		for _, u := range env["unknowns"].([]any) {
			m, _ := u.(map[string]any)
			if m["kind"] == "frameworks_not_read" {
				found = true
				text, _ := m["text"].(string)
				if !strings.HasPrefix(text, "Found, not read: ") || !strings.Contains(text, "Hono (declared in 2 manifests)") || !strings.Contains(text, "Their routes are not listed.") {
					t.Errorf("unknown text %q", text)
				}
			}
		}
		if !found {
			t.Errorf("no frameworks_not_read unknown in %v", env["unknowns"])
		}
	})
}

// TestNotReadIsNotNone checks rows MC-28 and MC-36: a repository whose tables,
// commands and tools all belong to libraries nothing reads never reads as one
// without any, and says it once.
func TestNotReadIsNotNone(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		for name, text := range map[string]string{
			"go.mod":  "module example.com/a\n\nrequire (\n\tgithub.com/urfave/cli/v3 v3.0.0\n\txorm.io/xorm v1.3.0\n)\n",
			"main.go": "package main\n\nimport (\n\t_ \"github.com/urfave/cli/v3\"\n\t_ \"xorm.io/xorm\"\n)\n\nfunc main() {}\n",
			"run.js":  "const { program } = require(\"commander\");\nprogram.command(name()).action(run);\n",
		} {
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		indexRepository(t, root, w, "none")
		c := startSession(t, Options{Root: root, Repository: "none", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		says := func(tool string, args map[string]any) map[string]string {
			out := map[string]string{}
			for _, u := range callEnvelope(t, c, tool, args)["unknowns"].([]any) {
				m, _ := u.(map[string]any)
				kind, _ := m["kind"].(string)
				if out[kind] != "" {
					t.Errorf("%s says %s twice", tool, kind)
				}
				out[kind], _ = m["text"].(string)
			}
			return out
		}
		overview := says("overview", map[string]any{})
		if overview["schema_not_read"] != "schema: not read (xorm)" || overview["schema_none"] != "" {
			t.Errorf("overview %q", overview)
		}
		const want = "Found, not read: urfave/cli (1 file), commander (1 command in run.js). These commands are not listed."
		for _, tool := range []string{"endpoints", "unresolved"} {
			got := says(tool, map[string]any{"transport": "cli"})
			if got["frameworks_not_read"] != want || got["registrations_not_read"] != "" {
				t.Errorf("%s %q", tool, got)
			}
		}
	})
}

// TestServletsNotRead checks the notes of the overview and endpoints tools
// (rows MC-28 and MC-48) for servlets and JSP pages: found in the code, in
// files, never "declared".
func TestServletsNotRead(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/servlets")); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, root, w, "svl")
		c := startSession(t, Options{Root: root, Repository: "svl", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		const want = "Found, not read: Servlets (4 files), JSP pages (2 files). Their routes are not listed."
		for tool, args := range map[string]map[string]any{"overview": {}, "endpoints": {"transport": "http"}} {
			var texts []string
			for _, u := range callEnvelope(t, c, tool, args)["unknowns"].([]any) {
				if m, _ := u.(map[string]any); m["kind"] == "frameworks_not_read" {
					texts = append(texts, m["text"].(string))
				}
			}
			if len(texts) != 1 || texts[0] != want {
				t.Errorf("%s: %q", tool, texts)
			}
		}
	})
}

// TestNotReadInAnswers checks which kinds of libraries each answer names (row
// MC-48, FN-S11): those whose code is missing from it, in the server's words.
func TestNotReadInAnswers(t *testing.T) {
	files := map[string]string{
		"package.json":                `{"name":"all","dependencies":{"@grpc/grpc-js":"1","alchemy":"2","bullmq":"6","xmcp":"0","electron":"45","knex":"3","koa":"3","meow":"14","pg":"8","stripe":"23","superagent":"10"}}`,
		"src/routes.ts":               "import Koa from \"koa\";\nexport const app = new Koa();\nexport function start() { stop(); }\nexport function stop() {}\n",
		"src/grpc.ts":                 "import * as grpc from \"@grpc/grpc-js\";\nexport const s = new grpc.Server();\n",
		"src/tables.ts":               "import knex from \"knex\";\nexport const db = knex({});\n",
		"db/migrations/001_users.sql": "CREATE TABLE users (id BIGINT);\n",
		"src/report.ts":               "import { Pool } from \"pg\";\nexport const pool = new Pool();\n",
		"src/cli.ts":                  "import meow from \"meow\";\nexport const cli = meow(\"\");\n",
		"src/tools.ts":                "import { type ToolMetadata, createTool } from \"xmcp\";\nexport const t = createTool(\"x\");\n",
		"src/jobs.ts":                 "import { Queue } from \"bullmq\";\nexport const q = new Queue(\"mail\");\n",
		"src/main.ts":                 "import { ipcMain } from \"electron\";\nipcMain.handle(\"open:\" + process.pid, () => 1);\n",
		"src/client.ts":               "import request from \"superagent\";\nexport const get = () => request.get(\"/items\");\n",
		"src/pay.ts":                  "import Stripe from \"stripe\";\nexport const stripe = new Stripe(\"\");\n",
		"src/deploy.ts":               "import alchemy from \"alchemy\";\nexport const app = alchemy(\"x\");\n",
	}
	names := map[string]string{"http_routes": "Koa", "rpc": "gRPC", "orm": "Knex", "migrations": "SQL migrations", "queries": "pg", "cli": "meow", "mcp": "xmcp", "jobs": "BullMQ", "messages": "Electron", "requests": "superagent", "outside": "Stripe", "deploy": "Alchemy"}
	// The answers about one file leave out the migrations of another folder.
	var all, file []string
	for area := range names {
		all = append(all, area)
		if area != "migrations" {
			file = append(file, area)
		}
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		for name, text := range files {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		indexRepository(t, root, w, "all")
		c := startSession(t, Options{Root: root, Repository: "all", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		const start = "function:src/routes.ts#start"
		for _, a := range []struct {
			tool  string
			args  map[string]any
			areas []string
		}{
			{"overview", map[string]any{}, all},
			{"endpoints", map[string]any{"transport": "http"}, []string{"http_routes", "rpc", "messages"}},
			{"endpoints", map[string]any{"transport": "cli"}, []string{"cli"}},
			{"endpoints", map[string]any{"transport": "mcp"}, []string{"mcp"}},
			{"endpoint", map[string]any{"target": "GET /nothing"}, []string{"http_routes", "rpc", "cli", "mcp", "messages"}},
			{"table", map[string]any{"target": "users"}, []string{"orm", "migrations"}},
			{"callers", map[string]any{"target": start}, entryAreas},
			{"impact", map[string]any{"target": start}, entryAreas},
			{"chain", map[string]any{"target": start}, file},
			{"unresolved", map[string]any{"transport": "http"}, []string{"http_routes", "rpc", "messages", "requests"}},
			{"unknowns", map[string]any{}, all},
			{"find", map[string]any{"term": "start", "file": "src/routes.ts"}, file},
		} {
			raw, err := json.Marshal(c.call("tools/call", map[string]any{"name": a.tool, "arguments": a.args}))
			if err != nil {
				t.Fatal(err)
			}
			for area, name := range names {
				if got, want := strings.Contains(string(raw), name+" (1 file"), slices.Contains(a.areas, area); got != want {
					t.Errorf("%s %v: %s named %v, want %v", a.tool, a.args, name, got, want)
				}
			}
		}
	})
}
