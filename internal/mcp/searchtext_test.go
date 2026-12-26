package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

// textSession is the golden of the text search and of the answers to
// targets that name nothing, a few nodes or a place in the code (rows
// MC-53 to MC-57), on both backends. TestSessionGoldens runs it, so its
// rows count among the rows the sessions reach.
func textSession(t *testing.T, w, s store.Store) {
	root := copyFixtureTest(t, "../../testdata/fixtures/text-search", nil)
	indexRepository(t, root, w, "text")
	one := runSession(t, Options{Root: root, Repository: "text", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
		{"search_text", args("text", "orders.created")},
		{"search_text", args("text", "ORDERS.CREATED", "case_sensitive", true)},
		{"search_text", args("text", "orders.created", "scope", "all", "limit", 3, "context", 1)},
		{"search_text", args("text", "orders.created", "scope", "all", "limit", 3, "cursor", "3")},
		{"search_text", args("text", `(insert into|update) orders\b`, "regexp", true, "path", "services/**/*.ts")},
		{"search_text", args("text", "topics", "path", "docs", "scope", "documentation")},
		{"search_text", args("text", "orders.deleted")},
		{"search_text", args("text", "orders", "path", "nowhere/")},
		{"search_text", args("text", "(orders", "regexp", true)},
		{"search_text", args("text", "x*", "regexp", true)},
		{"search_text", args("text", "orders", "scope", "tests")},
		{"find", args("term", "saveOrder")},
		{"find", args("term", "ORDERS_TOPIC")},
		{"find", args("term", "save", "file", "services/orders/")},
		{"callers", args("target", "publsh")},
		{"callers", args("target", "GET /order/{id}")},
		{"callers", args("target", "function:services/orders/src/app.ts#gone")},
		{"table", args("target", "order")},
		{"callers", args("target", "save")},
		{"callers", args("target", "run")},
		{"source", args("target", "save", "context", 0)},
		{"source", args("target", "services/orders/src/app.ts:18", "context", 0)},
		{"source", args("target", "file:services/orders/src/store.ts", "context", 0)},
		{"callers", args("target", "src/store.ts:save")},
		{"callers", args("target", "services/mailer/worker.py")},
		{"callers", args("target", "services/mailer/worker.py::Outbox::save")},
		{"callers", args("target", "services/mailer")},
		{"chain", args("target", "orders", "depth", 1)},
		{"unresolved", args("file", "services")},
	})

	project := t.TempDir()
	for _, m := range []string{"frontend", "backend"} {
		if err := os.CopyFS(filepath.Join(project, m), os.DirFS(filepath.Join(projectFixture, m))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, config.ProjectFile), []byte(strings.ReplaceAll(usersManifest, "repository: ", "repository: text-")), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := config.LoadProject(project)
	if err != nil {
		t.Fatal(err)
	}
	indexRepository(t, filepath.Join(project, "frontend"), w, "text-frontend")
	indexRepository(t, filepath.Join(project, "backend"), w, "text-backend")
	if _, _, err := projectlink.Run(t.Context(), w, p, projectlink.ManifestHash(p)); err != nil {
		t.Fatal(err)
	}
	members := runSession(t, Options{Project: &p, Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, project, []toolCall{
		{"search_text", args("text", "t022b7")},
		{"search_text", args("text", "t022b7", "repository", "text-backend", "limit", 1)},
		{"callers", args("target", "listUser")},
		{"callers", args("target", "listUsers")},
	})
	golden.Check(t, filepath.Join("testdata", "session-text.golden.json"), map[string]any{"one": one.Calls, "project": members.Calls})
}

// TestSearchTextChangedFile: after an edit the lines are the current ones,
// and only a function whose own text still stands at its place is named.
func TestSearchTextChangedFile(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyFixtureTest(t, "../../testdata/fixtures/text-search", nil)
		indexRepository(t, root, w, "text")
		c := startSession(t, Options{Root: root, Repository: "text", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: -1})
		defer c.close()
		c.initialize()
		places := func() []string {
			env := callEnvelope(t, c, "search_text", args("text", "query("))
			var out []string
			for _, g := range env["results"].([]any) {
				m := g.(map[string]any)
				in, _ := m["in"].(map[string]any)
				out = append(out, fmt.Sprint(in["id"], " ", m["file_state"]))
			}
			return out
		}
		file := filepath.Join(root, "services", "orders", "src", "store.ts")
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		const id = "function:services/orders/src/store.ts#"
		if got, want := places(), []string{id + "save <nil>", id + "settle <nil>", id + "query <nil>"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("places %v, want %v", got, want)
		}
		// A line more in settle: save stands where it stood, what follows moved.
		edited := strings.Replace(string(src), "  return query(\"UPDATE", "  // settled\n  return query(\"UPDATE", 1)
		if err := os.WriteFile(file, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
		const whole = "file:services/orders/src/store.ts#services%2Forders%2Fsrc%2Fstore.ts changed"
		if got, want := places(), []string{id + "save changed", whole}; !reflect.DeepEqual(got, want) {
			t.Errorf("places after the edit %v, want %v", got, want)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		env := callEnvelope(t, c, "search_text", args("text", "query("))
		raw, _ := json.Marshal(env["unknowns"])
		if !strings.Contains(string(raw), "files_not_read") || !strings.Contains(string(raw), "store.ts") {
			t.Errorf("a deleted file is not named: %s", raw)
		}
	})
}

// TestShortAnswers keeps the compact overview and unresolved answers short
// on a repository with many of everything (MC-57).
func TestShortAnswers(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 90 {
		dir := fmt.Sprintf("packages/component-number-%02d", i)
		write(dir+"/package.json", fmt.Sprintf(`{"name": "@example/component-number-%02d", "dependencies": {"express": "4.21.2", "some-client": "1.0.0"}}`, i))
		write(dir+"/src/index.ts", fmt.Sprintf("import express from 'express';\nimport some from 'some-client';\nconst app = express();\napp.get('/things/%d/:id', (req, res) => res.json(some));\n"+
			"export async function loadThing%d(id: string) {\n  await fetch('/missing/%d/' + id);\n  return fetch('https://host-%02d.example.com/items');\n}\n", i, i, i, i))
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		indexRepository(t, root, w, "many")
		c := startSession(t, Options{Root: root, Repository: "many", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		for _, tool := range []string{"overview", "unresolved"} {
			total, seen, cursor := -1, 0, ""
			for {
				env := callEnvelope(t, c, tool, args("cursor", cursor))
				raw, _ := json.Marshal(env)
				if len(raw) > 15000 {
					t.Errorf("%s at %q: %d characters", tool, cursor, len(raw))
				}
				page := env["page"].(map[string]any)
				n, _ := asInt(page["total"])
				if total >= 0 && n != total {
					t.Fatalf("%s: total %d, then %d", tool, total, n)
				}
				total = n
				seen += len(env["results"].([]any))
				next, _ := page["next_cursor"].(string)
				if next == "" {
					break
				}
				cursor = next
			}
			if seen != total || total < 90 {
				t.Errorf("%s: the pages hold %d of %d", tool, seen, total)
			}
		}
	})
}
