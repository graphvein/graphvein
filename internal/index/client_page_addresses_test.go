package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const pageFixture = "../../testdata/fixtures/client-page-addresses"

// pageWant is the expected outcome of one call of the client-page-addresses
// fixture: its rows, status, route path ("" for no edge), confidence and
// assumption ids, independent of the golden. name is the call's export, for
// the oracle ("" when the oracle does not run it).
type pageWant struct {
	name       string
	rows       []string
	status     string
	route      string
	confidence float64
	assumes    []string
}

func pageExpected() map[string]pageWant {
	linked := func(name, route string, rows ...string) pageWant {
		return pageWant{name: name, rows: rows, status: "linked", route: route, confidence: 0.9}
	}
	page := func(name, route string, rows ...string) pageWant {
		return pageWant{name: name, rows: append(rows, "PB-1"), status: "linked", route: route, confidence: clients.PageBaseBand(), assumes: []string{clients.AssumePageBase}}
	}
	other := func(name, status string, rows ...string) pageWant {
		return pageWant{name: name, rows: rows, status: status}
	}
	return map[string]pageWant{
		"web/src/pages.js:3": page("relative", "/shop/api/items"),
		"web/src/pages.js:4": page("dotted", "/shop/api/items"),
		"web/src/pages.js:5": page("climbing", "/api/items"),
		"web/src/pages.js:6": page("relativeParam", "/shop/api/items/:id"),
		"web/src/pages.js:7": other("self", "unmatched", "PB-U"),
		"web/src/pages.js:8": linked("defined", "/api/items", "BV-1"),
		"web/src/pages.js:9": linked("definedEmpty", "/api/items", "BV-1"),
		// A constant whose value is not read stays an unresolved base (row
		// BC-1).
		"web/src/pages.js:10":       {name: "definedTwice", rows: []string{"BV-U"}, status: "linked", route: "/api/docker/:id/info", confidence: 0.6},
		"web/src/pages.js:11":       {name: "definedByVariable", rows: []string{"BV-U"}, status: "linked", route: "/api/docker/:id/info", confidence: 0.6},
		"web/src/pages.js:12":       linked("joined", "/api/items/:id", "SJ-1"),
		"web/src/pages.js:13":       linked("joinedTwo", "/api/items/:id/parts/:part", "SJ-1"),
		"web/src/pages.js:14":       other("joinedUnread", "dynamic", "SJ-U"),
		"web/src/image.worker.js:1": other("", "dynamic", "PB-U"),
		"two/app.js:1":              other("", "unmatched", "PB-U"),
		"bare/app.js:1":             {rows: []string{"PB-2"}, status: "linked", route: "/api/items/:id/parts/:part", confidence: clients.PageRootBand(), assumes: []string{clients.AssumePageRoot}},
		"bare/app.js:2":             {rows: []string{"PB-2"}, status: "linked", route: "/api/docker/:id/info", confidence: clients.PageRootBand(), assumes: []string{clients.AssumePageRoot}},
		"old/src/index.js:1":        linked("legacy", "/api/items", "BV-1"),

		"web/src/http.js:10": linked("addsQuery", "/api/items", "IW-1"),
		"web/src/http.js:17": linked("defaultBase", "/api/items", "IW-2"),
		"web/src/http.js:18": linked("ownBase", "/v2/items", "IW-2"),
		"web/src/http.js:22": linked("notMatched", "/api/items", "IW-3"),
		"web/src/http.js:23": other("matched", "dynamic", "IW-U"),
		"web/src/http.js:32": linked("prefix", "/api/items", "IW-4"),
		"web/src/http.js:33": linked("noPrefix", "/v2/items", "IW-3"),
		"web/src/http.js:43": {name: "mocked", rows: []string{"IW-5"}, status: "linked", route: "/api/items", confidence: clients.BuildGuardBand(), assumes: []string{clients.AssumeBuildGuard}},
		"web/src/http.js:58": linked("promised", "/api/items", "IW-6"),
		"web/src/http.js:65": other("rewritten", "dynamic", "IW-U"),

		// Registered by functions that may not run: an empty text changes
		// nothing, and an interceptor that only throws sends nothing.
		"web/src/http.js:74": linked("emptyPrefix", "/api/items", "IW-4"),
		"web/src/http.js:82": linked("onlyThrows", "/api/items", "IW-1"),

		"ng/src/app/items.service.ts:14": page("all", "/api/items", "CF-2", "BV-1"),
		"ng/src/app/items.service.ts:15": page("one", "/api/items/:id", "CF-2"),
		"ng/src/app/items.service.ts:16": linked("own", "/api/items", "CF-1"),
		"ng/src/app/items.service.ts:24": other("ordered", "dynamic", "CF-U"),
		"ng/src/app/items.service.ts:32": linked("set", "/api/items", "CF-3"),
		"ng/src/app/items.service.ts:45": linked("path", "/api/items", "CF-1"),
		"ng/src/app/items.service.ts:52": other("open", "dynamic", "CF-U"),
		"ng/src/app/items.service.ts:63": other("written", "dynamic", "CF-U"),
		"ng/src/app/items.service.ts:70": other("replaced", "dynamic", "CF-U"),
	}
}

// pageRows reads the rows of the claim table of the section "Page
// addresses, build constants, class fields and interceptor writes (T137)" of
// docs/extract/clients.md.
func pageRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(data), "## Page addresses, build constants, class fields and interceptor writes (T137)")
	if !found {
		t.Fatal("no T137 section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if regexp.MustCompile(`^\| (BV|PB|SJ|CF|IW)-`).MatchString(line) {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	return rows
}

func pageIndexed(t *testing.T, files map[string]string) (store.Snapshot, map[string]int) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(pageFixture)); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return pageIndexedAt(t, root)
}

// pageIndexedAt indexes a directory twice: the second run must write
// nothing.
func pageIndexedAt(t *testing.T, root string) (store.Snapshot, map[string]int) {
	t.Helper()
	s, opt := open(t), options(t)
	tags := map[string]int{}
	clients.SetPageAddressTagHook(func(row string) { tags[row]++ })
	defer clients.SetPageAddressTagHook(nil)
	first, _, _ := emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Error("replay differs", summary, writes)
	}
	return snapshot, tags
}

// pageCalls maps the calls of a snapshot, by file:line, to their node and
// calls_route edges.
func pageCalls(snapshot store.Snapshot) (map[string]contract.Node, map[string][]contract.Edge) {
	nodes, edges := map[string]contract.Node{}, map[string][]contract.Edge{}
	at := map[string]string{}
	for _, n := range snapshot.Nodes {
		if n.Kind == "client_call" && n.Attributes["status"] != "wrapper" {
			key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
			nodes[key], at[n.Identity] = n, key
		}
	}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[at[e.Source]] = append(edges[at[e.Source]], e)
		}
	}
	return nodes, edges
}

// TestPageAddressContract keeps clients.PageAddressRows and the table in
// docs/extract/clients.md 1:1, checks every call of the fixture against its
// rows (independent of the golden), the golden, that every row's branch
// reports, the shown texts and the warm replay.
func TestPageAddressContract(t *testing.T) {
	if docs := pageRows(t); !slices.Equal(docs, clients.PageAddressRows) {
		t.Errorf("docs rows %v, code rows %v", docs, clients.PageAddressRows)
	}
	snapshot, tags := pageIndexed(t, nil)
	golden.Check(t, pageFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	nodes, edges := pageCalls(snapshot)
	expected := pageExpected()
	covered := map[string]bool{}
	for key, w := range expected {
		n, ok := nodes[key]
		if !ok {
			t.Errorf("%s: no call", key)
			continue
		}
		for _, row := range w.rows {
			covered[row] = true
		}
		var assumes []string
		for _, a := range clients.LinkAssumptions(n.Attributes, "") {
			assumes = append(assumes, a.ID)
		}
		if n.Attributes["status"] != w.status || w.status == "linked" && !slices.Equal(assumes, w.assumes) {
			t.Errorf("%s %v: status %v, assumes %v, want %s, %v", key, w.rows, n.Attributes["status"], assumes, w.status, w.assumes)
		}
		list := edges[key]
		if w.route == "" {
			if len(list) > 0 {
				t.Errorf("%s %v: edges %v", key, w.rows, list)
			}
			continue
		}
		target := "route:server.js#GET%20" + strings.NewReplacer("/", "%2F", ":", "%3A").Replace(w.route)
		if len(list) != 1 || list[0].Target != target || list[0].Confidence != w.confidence {
			t.Errorf("%s %v: edges %+v, want %s at %v", key, w.rows, list, target, w.confidence)
		}
	}
	for key := range nodes {
		if _, ok := expected[key]; !ok {
			t.Errorf("%s: call without a row", key)
		}
	}
	for _, row := range clients.PageAddressRows {
		if !covered[row] || tags[row] == 0 {
			t.Errorf("row %s: call %v, reported %d times", row, covered[row], tags[row])
		}
	}
	for row := range tags {
		if !slices.Contains(clients.PageAddressRows, row) {
			t.Errorf("a branch reports %s, which is no row", row)
		}
	}
	for key, want := range map[string]string{
		"web/src/pages.js:6": "neither the build nor the server changes the base address /shop/ set in web/index.html:5, so api/items/{id} means /shop/api/items/{id}",
		"web/src/http.js:43": "the production build does not set VITE_USE_MOCK to true",
	} {
		var texts []string
		for _, a := range clients.LinkAssumptions(nodes[key].Attributes, edges[key][0].Target) {
			texts = append(texts, a.Text)
		}
		if !slices.Equal(texts, []string{want}) {
			t.Errorf("%s: texts %q, want %q", key, texts, want)
		}
	}
}

// TestPageAddressRefusals adds one file to a copy of the fixture and names
// the calls that lose what the fixture gives them.
func TestPageAddressRefusals(t *testing.T) {
	page := "<!doctype html><html><head><base href=\"%s\"></head><body><script type=\"module\" src=\"/src/main.js\"></script></body></html>\n"
	noBase := map[string]string{"web/src/pages.js:3": "unresolved"}
	for _, tc := range []struct {
		name  string
		files map[string]string
		// routes are the routes calls link to afterwards ("" for none).
		routes map[string]string
	}{
		{"a script writes the base", map[string]string{"web/src/setup.js": "document.querySelector('base').href = '/x/';\n"}, noBase},
		{"a script adds a base", map[string]string{"web/src/setup.js": "const b = document.createElement('base');\nb.href = '/x/';\n"}, noBase},
		{"the server replaces the base", map[string]string{"serve.py": "import re\n\ndef page(html, prefix):\n    return re.sub(r'(<base\\s+href=\")[^\"]*', prefix, html)\n"}, noBase},
		{"a build option gives another base", map[string]string{"build.sh": "ng build --base-href=/y/\n"}, noBase},
		{"a build option repeats another project's base", map[string]string{"build.sh": "ng build --base-href /\n"}, noBase},
		{"a second page with another base", map[string]string{"web/admin.html": fmt.Sprintf(page, "/admin/")}, noBase},
		{"a base a template fills", map[string]string{"web/index.html": fmt.Sprintf(page, "{{ .Base }}")}, noBase},
		{"a base on another host", map[string]string{"web/index.html": fmt.Sprintf(page, "https://cdn.example/x/")}, noBase},
		{"no base", map[string]string{"web/index.html": "<html><body><script type=\"module\" src=\"/src/main.js\"></script></body></html>\n"}, noBase},
		{"a comment and a page without scripts do not count", map[string]string{"web/404.html": "<html><body>Not found</body></html>\n"}, map[string]string{"web/src/pages.js:3": "/shop/api/items"}},
		{"a server writes the element without its bracket", map[string]string{"serve.go": "package main\n\nfunc page(html, prefix string) string {\n\treturn strings.Replace(html, `base href=\"/shop/\"`, `base href=\"`+prefix+`\"`, 1)\n}\n"}, noBase},
		{"a shell script writes the element", map[string]string{"entry.sh": "sed -i \"s#base href=\\\"/shop/\\\"#base href=\\\"$PREFIX\\\"#\" index.html\n"}, noBase},
		{"a proxy writes the element", map[string]string{"nginx.conf": "location / { sub_filter 'base href=\"/shop/\"' 'base href=\"/x/\"'; }\n"}, noBase},
		{"a document that speaks of the element", map[string]string{"README.md": "Set `base href=\"/x/\"` to move the page.\n"}, map[string]string{"web/src/pages.js:3": "/shop/api/items"}},
		{"a build option as a list item", map[string]string{"Dockerfile": "RUN [\"ng\", \"build\", \"--base-href\", \"/x/\"]\n"}, noBase},
		{"a build option in a script", map[string]string{"build.js": "require('child_process').execSync('ng build --base-href /x/');\n"}, noBase},
		{"a build option in a Python script", map[string]string{"build.py": "subprocess.run(['ng', 'build', '--baseHref', '/x/'])\n"}, noBase},
		{"the base of an Nx project", map[string]string{"apps/x/project.json": "{\"root\":\"apps/x\",\"targets\":{\"build\":{\"options\":{\"baseHref\":\"/x/\"}}}}\n"}, noBase},
		{"a build for several languages", map[string]string{"loc/angular.json": "{\"projects\":{\"x\":{\"root\":\"\",\"architect\":{\"build\":{\"options\":{\"localize\":true}}}}}}\n"}, noBase},
		{"a configuration for one language", map[string]string{"loc/angular.json": "{\"projects\":{\"x\":{\"root\":\"\",\"architect\":{\"build\":{\"configurations\":{\"fr\":{\"localize\":[\"fr\"]}}}}}}}\n"}, noBase},
		{"languages of a workspace", map[string]string{"loc/angular.json": "{\"projects\":{\"x\":{\"root\":\"\",\"i18n\":{\"locales\":{\"fr\":\"fr.xlf\"}},\"architect\":{\"build\":{}}}}}\n"}, noBase},
		{"a build that is not for languages", map[string]string{"loc/angular.json": "{\"projects\":{\"x\":{\"root\":\"\",\"architect\":{\"build\":{\"options\":{\"localize\":false}}}}}}\n"}, map[string]string{"web/src/pages.js:3": "/shop/api/items"}},
		{"a worker in a directory of workers", map[string]string{"web/src/workers/sync.js": "export const sync = () => fetch('api/items');\n"}, map[string]string{"web/src/workers/sync.js:1": "unresolved"}},
		{"a module started as a worker", map[string]string{"web/src/sync.js": "export const sync = () => fetch('api/items');\n", "web/src/start.js": "new Worker(new URL('./sync.js', import.meta.url), { type: 'module' });\n"}, map[string]string{"web/src/sync.js:1": "unresolved"}},
		{"a module started as a shared worker", map[string]string{"web/src/sync.js": "export const sync = () => fetch('api/items');\n", "web/src/start.js": "new SharedWorker('./sync.js');\n"}, map[string]string{"web/src/sync.js:1": "unresolved"}},
		{"a module registered as a service worker", map[string]string{"web/public/offline.js": "export const sync = () => fetch('api/items');\n", "web/src/start.js": "navigator.serviceWorker.register('/offline.js');\n"}, map[string]string{"web/public/offline.js:1": "unresolved"}},
		{"a module no worker starts", map[string]string{"web/src/sync.js": "export const sync = () => fetch('api/items');\n", "web/src/start.js": "new Worker(new URL('./other.js', import.meta.url));\n"}, map[string]string{"web/src/sync.js:1": "/shop/api/items"}},
		{"a definition on the command line", map[string]string{"web/package.json": "{\"name\":\"web\",\"scripts\":{\"build\":\"vite build --define API_PREFIX='\\\"/z\\\"'\"},\"dependencies\":{\"axios\":\"1.21.0\"}}\n"}, map[string]string{"web/src/pages.js:8": "unresolved"}},
		{"a later spread in the definitions", map[string]string{"web/vite.config.js": "import more from './more.js';\nexport default { define: { API_PREFIX: '\"/api\"', ...more } };\n"}, map[string]string{"web/src/pages.js:8": "unresolved"}},
		{"a definition in another package only", map[string]string{"old/webpack.config.cjs": "module.exports = {};\n", "web/vite.other.config.js": "export default { define: { LEGACY_API: '\"/api\"' } };\n"}, map[string]string{"old/src/index.js:1": "unresolved"}},
		{"the same name in a linter's globals", map[string]string{"web/eslint.config.js": "export default [{ languageOptions: { globals: { API_PREFIX: 'readonly' } } }];\n"}, map[string]string{"web/src/pages.js:8": "/api/items"}},
		{"the production build turns the mock on", map[string]string{"web/.env.production": "VITE_USE_MOCK=true\n"}, map[string]string{"web/src/http.js:43": ""}},
		{"a guard for the production build itself", map[string]string{"web/src/mock.js": "import axios from 'axios';\nconst api = axios.create();\nif (process.env.NODE_ENV === 'production') {\n  api.defaults.adapter = async () => ({ data: [] });\n}\nexport const guarded = () => api.get('/api/items');\n"}, map[string]string{"web/src/mock.js:6": ""}},
		{"a guard for the production mode", map[string]string{"web/src/mock.js": "import axios from 'axios';\nconst api = axios.create();\nif (import.meta.env.MODE === 'production') {\n  api.defaults.adapter = async () => ({ data: [] });\n}\nexport const guarded = () => api.get('/api/items');\n"}, map[string]string{"web/src/mock.js:6": ""}},
		{"a guard for another mode", map[string]string{"web/src/mock.js": "import axios from 'axios';\nconst api = axios.create();\nif (import.meta.env.MODE === 'mock') {\n  api.defaults.adapter = async () => ({ data: [] });\n}\nexport const guarded = () => api.get('/api/items');\n"}, map[string]string{"web/src/mock.js:6": "/api/items"}},
		{"the build script turns the mock on", map[string]string{"web/package.json": "{\"name\":\"web\",\"scripts\":{\"build\":\"VITE_USE_MOCK=true vite build\"},\"dependencies\":{\"axios\":\"1.21.0\"}}\n"}, map[string]string{"web/src/http.js:43": ""}},
		{"a compose file turns the mock on", map[string]string{"compose.yml": "services:\n  web:\n    build:\n      args:\n        VITE_USE_MOCK: \"true\"\n"}, map[string]string{"web/src/http.js:43": ""}},
		{"a workflow builds a demonstration with the mock", map[string]string{".github/workflows/demo.yml": "jobs:\n  demo:\n    steps:\n      - run: VITE_USE_MOCK=true pnpm build\n"}, map[string]string{"web/src/http.js:43": "/api/items"}},
		{"a Dockerfile turns the mock off", map[string]string{"Dockerfile": "ENV VITE_USE_MOCK=false\n"}, map[string]string{"web/src/http.js:43": "/api/items"}},
		{"a class expression below", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/more.ts": "import { Base } from './base';\nexport default class extends Base {\n  protected root = '/v2/items';\n}\n"}, map[string]string{"web/src/base.ts:4": "", "web/src/base.ts:5": "/api/items"}},
		{"a named class expression below", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/more.ts": "import { Base } from './base';\nexport const C = class extends Base {\n  open = '/v2/items';\n};\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": ""}},
		{"a class below a mixin", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/more.ts": "import { Base } from './base';\nconst Mix = (B: any) => class extends B {};\nexport class C extends Mix(Base) {\n  protected root = '/v2/items';\n}\n"}, map[string]string{"web/src/base.ts:4": "", "web/src/base.ts:5": "/api/items"}},
		{"a class expression that keeps the fields", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/more.ts": "import { Base } from './base';\nexport const C = class extends Base {\n  other = 1;\n};\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": "/api/items"}},
		{"a Vue component writes a field", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/View.vue": "<script setup>\nconst s = useService();\ns.open = '/v2/items';\n</script>\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": ""}},
		{"a Vue template binds a field", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/View.vue": "<template><input v-model.trim=\"s.open\"></template>\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": ""}},
		{"a Svelte component binds a field", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/View.svelte": "<input bind:value={s.open}>\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": ""}},
		{"a Vue component reads the fields", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/View.vue": "<template><p :title=\"s.open\">{{ s.root === 1 }}</p></template>\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": "/api/items"}},
		{"a member written by its name", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/more.ts": "import { Base } from './base';\nexport const set = (s: Base) => {\n  s['open'] = '/v2/items';\n};\n"}, map[string]string{"web/src/base.ts:4": "/api/items", "web/src/base.ts:5": ""}},
		{"a protected field written through a name of this", map[string]string{"web/src/base.ts": "export class Base {\n  protected root = '/api/items';\n  open = '/api/items';\n  list() { return fetch(this.root); }\n  all() { return fetch(this.open); }\n}\n", "web/src/more.ts": "import { Base } from './base';\nexport class C extends Base {\n  set() {\n    const self = this;\n    self.root = '/v2/items';\n  }\n}\n"}, map[string]string{"web/src/base.ts:4": "", "web/src/base.ts:5": "/api/items"}},
		{"a read before the constructor sets the field", map[string]string{"web/src/set.ts": "export class S {\n  private url: string;\n  constructor() {\n    fetch(this.url);\n    this.url = '/api/items';\n  }\n  list() { return fetch(this.url); }\n}\n"}, map[string]string{"web/src/set.ts:4": "", "web/src/set.ts:7": "/api/items"}},
		{"a read after the constructor set the field", map[string]string{"web/src/set.ts": "export class S {\n  private url: string;\n  constructor() {\n    this.url = '/api/items';\n    fetch(this.url);\n  }\n  list() { return fetch(this.url); }\n}\n"}, map[string]string{"web/src/set.ts:5": "/api/items", "web/src/set.ts:7": "/api/items"}},
		{"a read in the value of another field's statement", map[string]string{"web/src/set.ts": "export class S {\n  private url: string;\n  constructor() {\n    const x = this.url || '/v2/items';\n    fetch(x);\n    this.url = '/api/items';\n  }\n  list() { return fetch(this.url); }\n}\n"}, map[string]string{"web/src/set.ts:8": "/api/items"}},
		{"a template writes a protected or public field", map[string]string{"ng/src/app/set.component.html": "<input [(ngModel)]=\"resourceUrl\"><button (click)=\"url = 'x'; ownUrl = 'y'\">x</button>\n", "ng/src/app/items.service.ts": "import { HttpClient } from '@angular/common/http';\nimport { Input, inject } from '@angular/core';\nexport class A {\n  private readonly http = inject(HttpClient);\n  protected resourceUrl = '/api/items';\n  url = '/api/items';\n  private ownUrl = '/api/items';\n  @Input() given = '/api/items';\n  free = '/api/items';\n  a() { return this.http.get(this.resourceUrl); }\n  b() { return this.http.get(this.url); }\n  c() { return this.http.get(this.ownUrl); }\n  d() { return this.http.get(this.given); }\n  e() { return this.http.get(this.free); }\n}\n"}, map[string]string{"ng/src/app/items.service.ts:10": "", "ng/src/app/items.service.ts:11": "", "ng/src/app/items.service.ts:12": "/api/items", "ng/src/app/items.service.ts:13": "", "ng/src/app/items.service.ts:14": "/api/items"}},
		{"a class below writes its field", map[string]string{"ng/src/app/more.ts": "import { ItemsService } from 'app/items.service';\nexport class More extends ItemsService {\n  resourceUrl = '/v2/items';\n}\n"}, map[string]string{"ng/src/app/items.service.ts:14": "", "ng/src/app/items.service.ts:16": "/api/items"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, _ := pageIndexed(t, tc.files)
			nodes, edges := pageCalls(snapshot)
			for key, route := range tc.routes {
				if route == "unresolved" {
					if nodes[key].Attributes["base"] != "unresolved" {
						t.Errorf("%s: base %v, want unresolved", key, nodes[key].Attributes["base"])
					}
					continue
				}
				got := ""
				if len(edges[key]) == 1 {
					got = strings.NewReplacer("%2F", "/", "%3A", ":").Replace(strings.TrimPrefix(edges[key][0].Target, "route:server.js#GET%20"))
				}
				if got != route {
					t.Errorf("%s: links %q, want %q (%v)", key, got, route, nodes[key].Attributes["paths"])
				}
			}
		})
	}
}

// TestPageAddressOracle builds the fixture's frontends with the bundlers
// they name (Vite 7.1.12 and webpack 5.102.1; esbuild for the Angular
// sources, with the `define` of angular.json, as the Angular builder runs
// it), runs every call of the bundle in Node with axios 1.21.0, and resolves
// what is sent with Node's URL against the base address of the page. Every
// template Graphvein reads must be that path. GRAPHVEIN_PAGE_ORACLE names a
// directory holding node_modules with these packages, installed without
// scripts; without it the test skips.
func TestPageAddressOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_PAGE_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_PAGE_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	run := t.TempDir()
	if err := os.CopyFS(run, os.DirFS(pageFixture)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(run, "node_modules")); err != nil {
		t.Skip("no symbolic link", err)
	}
	script, err := filepath.Abs("../../scripts/oracle/client_page_addresses.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, script, run)
	command.Stderr = os.Stderr
	out, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	var sent map[string]string
	if err := json.Unmarshal(out, &sent); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	snapshot, _ := pageIndexed(t, nil)
	nodes, _ := pageCalls(snapshot)
	compared, unread := 0, 0
	for key, w := range pageExpected() {
		if w.name == "" {
			continue
		}
		got, ok := sent[w.name]
		if !ok {
			t.Errorf("%s: %s sent nothing", key, w.name)
			continue
		}
		n := nodes[key]
		paths, _ := n.Attributes["paths"].([]any)
		entry, _ := paths[0].(map[string]any)
		template, _ := entry["template"].(string)
		if template == "" || n.Attributes["base"] == "unresolved" {
			unread++
			t.Logf("%s: %s not read, sends %s", key, w.name, got)
			continue
		}
		compared++
		if want := fmt.Sprint(n.Attributes["method"]) + " " + regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(template, "ID-1"); got != want {
			t.Errorf("%s: %s sends %s, Graphvein reads %s", key, w.name, got, want)
		}
	}
	t.Logf("page address oracle: %d addresses compared, 0 allowed to differ, %d not read", compared, unread)
}
