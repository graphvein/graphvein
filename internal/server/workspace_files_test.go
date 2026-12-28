package server

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/workspace"
)

// TestWorkspaceCacheOfViewsThatReadFiles checks ADR 0087 Revision 6: the
// answers of Security and of what could not be read are kept, and made again
// when the index, graphvein.yaml or a file they link to changes. An answer
// never differs from one of a server that kept none.
func TestWorkspaceCacheOfViewsThatReadFiles(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		files := map[string]string{
			"package.json":  `{"name":"kept","dependencies":{"express":"4.21.2","axios":"1.7.9"}}`,
			"tsconfig.json": `{"extends":"@outside/config","compilerOptions":{}}`,
			"server.ts": `import express from 'express';
import axios from 'axios';
import { late } from '@/late';
const app = express();
const password = 'aK3vRz81LmQw7TxP';
app.get('/open', async (req, res) => { res.json(await axios.get(req.query.to as string)); });
app.get('/other', late);
app.listen(3000);
`}
		put := func(name, text string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for name, text := range files {
			put(name, text)
		}
		indexRepository(t, root, write, "kept")
		f := newWSFixture(t, sharedOpen(read), nil)
		a := f.register(workspace.KindRepository, "kept", root)
		paths := []string{securityPath, accessPath, unreadPath, unreadCausesPath}
		ask := func(f *wsFixture, id, path string) (body, state string) {
			t.Helper()
			rec := f.do(http.MethodGet, path+"?ws="+url.QueryEscape(id), "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
			}
			return rec.Body.String(), rec.Header().Get(cacheHeader)
		}
		// all asks each path and compares it with a new server's answer.
		all := func(when string, want map[string]string) {
			t.Helper()
			g := newWSFixture(t, sharedOpen(read), nil)
			b := g.register(workspace.KindRepository, "kept", root)
			for _, p := range paths {
				body, state := ask(f, a.ID, p)
				if fresh, _ := ask(g, b.ID, p); fresh != body {
					t.Errorf("%s: %s differs from a new server's answer", when, p)
				}
				w := want[p]
				if w == "" {
					w = want["*"]
				}
				if state != w {
					t.Errorf("%s: %s is a %s, want %s", when, p, state, w)
				}
			}
		}
		all("first", map[string]string{"*": "miss"})
		all("again", map[string]string{"*": "hit"})
		// The files the kept answers rest on.
		f.ws.mu.Lock()
		cache := f.ws.open[a.ID].handler.cache
		f.ws.mu.Unlock()
		noted := map[string][]string{}
		for key, e := range cache.entries {
			path, _, _ := strings.Cut(key, "?")
			for at := range e.files.seen {
				noted[path] = append(noted[path], at.file)
			}
		}
		for _, p := range []string{securityPath, unreadPath, unreadCausesPath} {
			if !slices.Contains(noted[p], "server.ts") {
				t.Errorf("%s noted %v, want server.ts among them", p, noted[p])
			}
		}
		if !slices.Contains(noted[unreadCausesPath], "tsconfig.json") {
			t.Errorf("%s noted %v, want tsconfig.json among them", unreadCausesPath, noted[unreadCausesPath])
		}
		if len(noted[accessPath]) > 0 {
			t.Errorf("%s read %v", accessPath, noted[accessPath])
		}
		changed := map[string]string{"*": "miss", accessPath: "hit"}
		put("server.ts", "// a line above\n"+files["server.ts"])
		all("a file changed", changed)
		all("a file changed, again", map[string]string{"*": "hit"})
		if err := os.Remove(filepath.Join(root, "server.ts")); err != nil {
			t.Fatal(err)
		}
		all("a file is gone", changed)
		put("server.ts", files["server.ts"])
		all("a file is back", changed)
		put("tsconfig.json", `{"compilerOptions":{}}`)
		all("a configuration changed", map[string]string{"*": "hit", unreadPath: "miss", unreadCausesPath: "miss"})
		put("tsconfig.json", files["tsconfig.json"])
		put(config.File, "version: 1\nide:\n  editor: zed\n")
		all("graphvein.yaml changed", map[string]string{"*": "miss"})
		all("graphvein.yaml changed, again", map[string]string{"*": "hit"})
		indexRepository(t, root, write, "kept")
		all("a new index", map[string]string{"*": "miss"})
	})
}
