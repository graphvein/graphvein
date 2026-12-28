package clients_test

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestLinkReadsFilesOnce bounds the work of one link by count: whatever the
// number of calls, wrapper objects, audits and rounds, a file is masked,
// searched by each expression and parsed at most once. The repository has
// every reader of whole files: tracked axios objects, an unbuilt workspace
// package (the second audit and load check, row AX-B1), a component, and
// loads of the wrapper modules whose files are asked about in turn, pages
// with a base address, bundler constants and interceptors read from the tree.
func TestLinkReadsFilesOnce(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "..", "testdata", "fixtures", "client-axios-shapes")
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"package.json":                   "{\"name\":\"reads\",\"private\":true,\"workspaces\":[\"packages/*\",\"api\"],\"dependencies\":{\"axios\":\"1.21.0\",\"express\":\"4.21.2\"}}\n",
		"packages/kit/package.json":      "{\"name\":\"@ws/kit\",\"main\":\"dist/index.cjs\",\"scripts\":{\"build\":\"tsdown\"},\"devDependencies\":{\"tsdown\":\"^0.22.2\"}}\n",
		"packages/kit/tsdown.config.mjs": "import { defineConfig } from 'tsdown';\nexport default defineConfig({\n  entry: ['src/index.ts'],\n  format: ['cjs'],\n});\n",
		"packages/kit/src/index.ts":      "export function setup(client: any) {\n  client.defaults.timeout = 5;\n}\n",
		"api/package.json":               "{\"name\":\"@ws/api\",\"dependencies\":{\"axios\":\"1.21.0\",\"@ws/kit\":\"*\"}}\n",
		"api/index.js":                   "const axios = require('axios');\nconst { setup } = require('@ws/kit');\nsetup(axios);\n",
		"src/first.ts":                   "import * as http from './http';\nimport axios from 'axios';\nconst one = axios.create();\nexport const a = async () => (await import('./http')).default;\nexport const b = async () => { const m = await import('./second'); return m.two(one); };\nexport const keep = [http];\n",
		"src/second.ts":                  "import * as http from './http';\nimport axios from 'axios';\nexport const two = (x: any) => x.get('/x');\nexport const c = async () => { const m = await import('./http'); m.default; };\nexport const d = () => import('./first').then((m) => two(axios.create()));\nexport const keep = [http];\n",
		"index.html":                     "<!doctype html><html><head><base href=\"/\"></head><body><script type=\"module\" src=\"/src/pages.ts\"></script></body></html>\n",
		"admin.html":                     "<!doctype html><html><head><base href=\"/admin/\"></head><body></body></html>\n",
		"vite.config.ts":                 "export default { define: { ONE: '\"/one\"', TWO: JSON.stringify('/two') } };\n",
		"src/globals.d.ts":               "declare const ONE: string;\ndeclare const TWO: string;\n",
		"src/pages.ts":                   "import axios from 'axios';\nconst four = axios.create();\nfour.interceptors.request.use((c) => { c.url = ONE + c.url; return c; });\nconst five = axios.create();\nfive.interceptors.request.use((c) => { c.baseURL = c.baseURL || TWO; return c; });\nexport const e = () => fetch('api/plain');\nexport const f = () => fetch('api/other');\nexport const g = () => fetch(ONE + '/x');\nexport const h = () => fetch(TWO + '/x');\nexport const i = () => four.get('/x');\nexport const j = () => five.get('/x');\n",
		"src/View.vue":                   "<template><p/></template>\n<script>\nimport axios from 'axios';\nexport default { mounted() { const i = axios.create(); i.get('/v'); } };\n</script>\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reads := map[[2]string]int{}
	clients.SetTextRead(func(kind, text string) { reads[[2]string{kind, text}]++ })
	t.Cleanup(func() { clients.SetTextRead(nil) })
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-11-18T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	// Two files of one content would be told apart by nothing here.
	files := map[string]string{}
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		files[string(data)] = filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator)))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for key, n := range reads {
		if key[0] == "strip" && files[key[1]] == "" {
			continue // part of a file
		}
		kinds[key[0]]++
		if n > 1 {
			t.Errorf("%s read %d times: %s %.60q", key[0], n, files[key[1]], key[1])
		}
	}
	t.Logf("texts read by kind: %v", kinds)
	for _, kind := range []string{"mask", "imports", "strip", "parse"} {
		if kinds[kind] < 5 {
			t.Errorf("only %d texts read by %s", kinds[kind], kind)
		}
	}
	if len(kinds) != 12 {
		t.Errorf("%d kinds of reading, want the four above and eight expressions", len(kinds))
	}
}

// TestLinkReadsNoUnparsedFile checks row AX-N3: no reading of whole files is
// given a file the index did not parse, and the file is the place named.
func TestLinkReadsNoUnparsedFile(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "..", "..", "testdata", "fixtures", "client-axios-shapes"))); err != nil {
		t.Fatal(err)
	}
	marker := "import axios from'axios';axios.defaults.baseURL='/v2';import('./x');"
	if err := os.WriteFile(filepath.Join(root, "src", "vendor.js"), []byte(strings.Repeat(marker, 40)), 0o644); err != nil {
		t.Fatal(err)
	}
	read := 0
	clients.SetTextRead(func(_, text string) {
		if strings.Contains(text, marker[:20]) {
			read++
		}
	})
	t.Cleanup(func() { clients.SetTextRead(nil) })
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	emit := func(limit int64) string {
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-11-18T00:00:00Z", MaxFileSize: limit, Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
			t.Fatal(err)
		}
		return stream.String()
	}
	if out := emit(2000); read != 0 || !strings.Contains(out, `"places":["src/vendor.js"]`) {
		t.Errorf("the unparsed file was read %d times; its place is named: %v", read, strings.Contains(out, `"places":["src/vendor.js"]`))
	}
	if out := emit(1 << 20); read == 0 || strings.Contains(out, `"places":["src/vendor.js"]`) {
		t.Errorf("the parsed file was read %d times", read)
	}
}
