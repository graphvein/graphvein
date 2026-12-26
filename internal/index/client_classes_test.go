package index_test

import (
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

const classFixture = "../../testdata/fixtures/client-classes"

// classWant is the expected outcome of one call of the client-classes
// fixture, independent of the golden: its rows, status, route ("" for no
// edge), confidence and assumption ids. names are the oracle's names of the
// requests the call sends.
type classWant struct {
	names      []string
	rows       []string
	status     string
	route      string
	confidence float64
	assumes    []string
}

func classExpected() map[string]classWant {
	linked := func(route string, names []string, rows ...string) classWant {
		return classWant{names: names, rows: rows, status: "linked", route: route, confidence: 0.9}
	}
	// lost is a link of an axios object that leaves the tracking.
	lost := func(route string, names []string, rows ...string) classWant {
		return classWant{names: names, rows: rows, status: "linked", route: route, confidence: clients.UnreadRewriteBand(), assumes: []string{clients.AssumeUnreadRewrite}}
	}
	n := func(names ...string) []string { return names }
	return map[string]classWant{
		"web/src/field.ts:9":      linked("GET /api/items", n("list"), "KC-1"),
		"web/src/field.ts:10":     linked("GET /api/items/:id", n("one"), "KC-1"),
		"web/src/field.ts:16":     lost("GET /api/items", n("givenAll"), "KC-1", "KC-2"),
		"web/src/field.ts:17":     lost("DELETE /api/items/:id", n("givenRemove"), "KC-1", "KC-2"),
		"web/src/methods.ts:15":   {rows: []string{"KC-U"}, status: "dynamic"},
		"web/src/methods.ts:19":   lost("GET /api/items", n("items"), "KC-4", "KC-6"),
		"web/src/methods.ts:20":   lost("POST /api/items", n("add"), "KC-4", "KC-6"),
		"web/src/methods.ts:21":   lost("GET /api/items/:id", n("tagged")),
		"web/src/methods.ts:31":   {status: "unmatched"},
		"web/src/methods.ts:36":   lost("GET /api/items/:id", n("held"), "KC-4"),
		"web/src/methods.ts:44":   lost("GET /api/items", n("spread"), "KC-7"),
		"web/src/inherited.ts:14": linked("GET /api/items", n("inheritedList"), "KC-3", "KC-2", "KC-8"),
		"web/src/inherited.ts:15": linked("GET /api/items/:id", n("inheritedOne"), "KC-3"),
		"web/src/inherited.ts:16": linked("DELETE /api/items/:id", n("inheritedRemove"), "KC-3"),
		"web/src/inherited.ts:17": linked("POST /api/items", n("inheritedAdd"), "KC-3"),
		"web/src/inherited.ts:18": linked("GET /api/items", n("parent"), "KC-3"),
		"web/src/inherited.ts:22": {rows: []string{"KC-3"}, status: "unmatched"},
		"web/src/inherited.ts:33": {names: n("settings"), rows: []string{"KC-5"}, status: "linked", route: "GET /api/items", confidence: 0.8, assumes: []string{clients.AssumeOpenBase}},
		"web/src/inherited.ts:43": {rows: []string{"KC-U"}, status: "ambiguous"},
		"web/src/fetcher.ts:2":    {rows: []string{"SK-2"}, status: "dynamic"},
		"web/src/hooks.tsx:13":    linked("GET /api/items", n("Constant"), "SK-1", "SK-2"),
		"web/src/hooks.tsx:14":    linked("GET /api/items/:id", n("Builder"), "SK-1", "SK-2"),
		"web/src/hooks.tsx:15":    linked("GET /api/items/:id", n("Guarded"), "SK-1", "SK-2"),
		"web/src/hooks.tsx:18":    linked("GET /api/items/:id", n("Conditional"), "SK-1", "SK-2"),
		"web/src/hooks.tsx:20":    linked("GET /api/items", n("Merged"), "SK-2", "SK-7"),
		"web/src/hooks.tsx:23":    linked("GET /api/items", n("Inside"), "SK-2"),
		"web/src/hooks.tsx:26":    linked("GET /api/items", n("Block"), "SK-3"),
		"web/src/hooks.tsx:31":    lost("GET /api/items", n("Through"), "SK-3"),
		"web/src/hooks.tsx:32":    lost("GET /api/items", n("Member"), "SK-4"),
		"web/src/hooks.tsx:33":    linked("GET /api/items", n("Closed"), "SK-6"),
		"web/src/hooks.tsx:34":    linked("GET /v2/items", n("Provided"), "SK-5"),
		"web/src/hooks.tsx:35":    linked("GET /api/items/:id", n("ProvidedMaybe"), "SK-5"),
		"web/src/hooks.tsx:43":    {rows: []string{"SK-U"}, status: "dynamic"},
		"web/src/hooks.tsx:47":    {rows: []string{"SK-U"}, status: "linked", route: "GET /v2/items", confidence: 0.9},
		"web/src/Screen.tsx:24":   linked("GET /api/items", n("Unknown")),
		"web/src/hooks.tsx:55":    linked("GET /api/items", n("ConfiguredGet"), "SK-2"),
		"web/src/hooks.tsx:57":    linked("GET /api/items", n("ClosedByName"), "SK-6"),
	}
}

func classRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(data), "## Client classes and SWR fetchers (T151)")
	if !found {
		t.Fatal("no T151 section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if regexp.MustCompile(`^\| (KC|SK)-`).MatchString(line) {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	return rows
}

// classIndexed indexes a copy of the fixture with files added or replaced,
// twice: the second run must write nothing.
func classIndexed(t *testing.T, files map[string]string) (store.Snapshot, map[string]int) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(classFixture)); err != nil {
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
	tags := map[string]int{}
	clients.SetClientClassTagHook(func(row string) { tags[row]++ })
	defer clients.SetClientClassTagHook(nil)
	snapshot, _ := pageIndexedAt(t, root)
	return snapshot, tags
}

func routeOf(target string) string {
	_, name, _ := strings.Cut(target, "#")
	return strings.NewReplacer("%20", " ", "%2F", "/", "%3A", ":").Replace(name)
}

// TestClientClassContract keeps clients.ClientClassRows and the table in
// docs/extract/clients.md 1:1 and checks every call of the fixture against
// its rows, the golden, the SWR calls that are not read, and that every
// row's branch reports.
func TestClientClassContract(t *testing.T) {
	if docs := classRows(t); !slices.Equal(docs, clients.ClientClassRows) {
		t.Errorf("docs rows %v, code rows %v", docs, clients.ClientClassRows)
	}
	snapshot, tags := classIndexed(t, nil)
	golden.Check(t, classFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	nodes, edges := pageCalls(snapshot)
	expected := classExpected()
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
		if len(list) != 1 || routeOf(list[0].Target) != w.route || list[0].Confidence != w.confidence {
			t.Errorf("%s %v: edges %+v, want %s at %v", key, w.rows, list, w.route, w.confidence)
		}
	}
	for key := range nodes {
		if _, ok := expected[key]; !ok {
			t.Errorf("%s: call without a row", key)
		}
	}
	for _, row := range clients.ClientClassRows {
		if !covered[row] || tags[row] == 0 {
			t.Errorf("row %s: call %v, reported %d times", row, covered[row], tags[row])
		}
	}
	for row := range tags {
		if !slices.Contains(clients.ClientClassRows, row) {
			t.Errorf("a branch reports %s, which is no row", row)
		}
	}
	for key, want := range map[string]string{
		"web/src/inherited.ts:33": "VITE_ITEMS_URL holds no path, so /api/items is the whole address",
		"web/src/field.ts:16":     "the code at web/src/field.ts:22, which Graphvein could not follow, does not change the address of requests made with the axios instance created at web/src/field.ts:21",
	} {
		var texts []string
		for _, a := range clients.LinkAssumptions(nodes[key].Attributes, edges[key][0].Target) {
			texts = append(texts, a.Text)
		}
		if !slices.Equal(texts, []string{want}) {
			t.Errorf("%s: texts %q, want %q", key, texts, want)
		}
	}
	unread := 0
	for _, d := range snapshot.Diagnostics {
		if d.Code == "swr_call_unread" {
			unread++
		}
	}
	// The list, POST (2), changed and second requests, the middleware, the configuration with a spread, and the call above
	// the provider.
	if unread != 8 {
		t.Errorf("%d SWR calls not read, want 8", unread)
	}
}

// TestClientClassRefusals adds or replaces one file of a copy of the fixture
// and names the calls whose route changes ("" for none).
func TestClientClassRefusals(t *testing.T) {
	const provided = "web/src/hooks.tsx:34"
	app := func(body string) map[string]string {
		return map[string]string{"web/src/App.tsx": "import axios from 'axios';\nimport { StrictMode } from 'react';\nimport { SWRConfig } from 'swr';\nimport { Screen } from './Screen';\nconst fetcher = (url: string) => axios.get(url).then((r) => r.data);\nconst busy = false;\nconst Other = () => <p>other</p>;\n" + body}
	}
	for _, tc := range []struct {
		name   string
		files  map[string]string
		routes map[string]string
	}{
		{"another file writes the method", map[string]string{"web/src/patch.ts": "import { http } from './methods';\nhttp.get = (url: string) => Promise.resolve(url) as never;\n"}, map[string]string{"web/src/methods.ts:19": "none", "web/src/methods.ts:20": "POST /api/items"}},
		{"another file writes the field", map[string]string{"web/src/patch.ts": "import axios from 'axios';\nimport { http } from './methods';\nhttp.instance = axios.create({ baseURL: '/v2' });\n"}, map[string]string{"web/src/methods.ts:19": "none"}},
		{"an unrelated class writes a field of that name", map[string]string{"web/src/more.ts": "export class Paint {\n  instance: string;\n  constructor() { this.instance = 'x'; }\n  set(x: string) { this.instance = x; }\n}\n"}, map[string]string{"web/src/methods.ts:19": "GET /api/items"}},
		{"a class below writes the field", map[string]string{"web/src/more.ts": "import axios from 'axios';\nimport { Direct } from './field';\nexport class More extends Direct {\n  swap() { (this as any).own = axios.create(); }\n}\n"}, map[string]string{"web/src/field.ts:9": "GET /api/items"}},
		{"a second construction with another value", map[string]string{"web/src/more.ts": "import { ItemService } from './inherited';\nexport const more = new ItemService('/v2');\n"}, map[string]string{"web/src/inherited.ts:14": ""}},
		{"a second construction with the same value", map[string]string{"web/src/more.ts": "import { ItemService } from './inherited';\nexport const more = new ItemService('/api');\n"}, map[string]string{"web/src/inherited.ts:14": "GET /api/items"}},
		{"a construction in a test", map[string]string{"web/src/more.test.ts": "import { ItemService } from './inherited';\nexport const more = new ItemService('/v2');\n"}, map[string]string{"web/src/inherited.ts:14": "GET /api/items"}},
		{"a component file constructs the class", map[string]string{"web/src/View.vue": "<script setup>\nimport { ItemService } from './inherited';\nconst s = new ItemService('/v2');\n</script>\n"}, map[string]string{"web/src/inherited.ts:14": ""}},
		{"the class is handed to other code", map[string]string{"web/src/more.ts": "import { ItemService } from './inherited';\nexport const make = (f: (c: unknown) => void) => f(ItemService);\n"}, map[string]string{"web/src/inherited.ts:14": ""}},
		{"a class below with a constructor of its own", map[string]string{"web/src/more.ts": "import { ItemService } from './inherited';\nexport class More extends ItemService {\n  constructor(at: string) { super('/v2'); void at; }\n}\nexport const more = new More('/api');\n"}, map[string]string{"web/src/inherited.ts:14": ""}},
		{"a class below declares the method", map[string]string{"web/src/more.ts": "import { ItemService } from './inherited';\nexport class More extends ItemService {\n  read(path: string) { return Promise.resolve(path) as never; }\n}\n"}, map[string]string{"web/src/inherited.ts:14": "none"}},

		{"a provider with a name for its fetcher", app("export function App() {\n  return <SWRConfig value={{ fetcher }}><Screen id=\"7\" /></SWRConfig>;\n}\n"), map[string]string{provided: "GET /v2/items"}},
		{"a provider around markup", app("export const App = () => (\n  <SWRConfig value={{ fetcher }}><main><h1>Items</h1><Screen id=\"7\" /></main></SWRConfig>\n);\n"), map[string]string{provided: "GET /v2/items"}},
		{"the global fetch as the fetcher", app("export const App = () => <SWRConfig value={{ fetcher: fetch }}><Screen id=\"7\" /></SWRConfig>;\n"), map[string]string{provided: "GET /v2/items"}},
		{"a component beside the provider", app("export function App() {\n  return <div><SWRConfig value={{ fetcher }}><Screen id=\"7\" /></SWRConfig><Other /></div>;\n}\n"), map[string]string{provided: ""}},
		{"another return without the provider", app("export function App() {\n  if (busy) return <Other />;\n  return <SWRConfig value={{ fetcher }}><Screen id=\"7\" /></SWRConfig>;\n}\n"), map[string]string{provided: ""}},
		{"a provider under a condition", app("export function App() {\n  return busy ? <Other /> : <SWRConfig value={{ fetcher }}><Screen id=\"7\" /></SWRConfig>;\n}\n"), map[string]string{provided: ""}},
		{"a spread after the fetcher", app("const more = {};\nexport const App = () => <SWRConfig value={{ fetcher, ...more }}><Screen id=\"7\" /></SWRConfig>;\n"), map[string]string{provided: ""}},
		{"a provider whose value is a function", app("export const App = () => <SWRConfig value={() => ({ fetcher })}><Screen id=\"7\" /></SWRConfig>;\n"), map[string]string{provided: ""}},
		{"a provider with a middleware", app("export const App = () => <SWRConfig value={{ fetcher, use: [] }}><Screen id=\"7\" /></SWRConfig>;\n"), map[string]string{provided: ""}},
		{"a second provider with a fetcher", map[string]string{"web/src/Panel.tsx": "import { SWRConfig } from 'swr';\nexport const Panel = ({ children }: any) => <SWRConfig value={{ fetcher: (u: string) => fetch('/v2' + u) }}>{children}</SWRConfig>;\n"}, map[string]string{provided: ""}},
		{"a second provider without a fetcher", map[string]string{"web/src/Panel.tsx": "import { SWRConfig } from 'swr';\nexport const Panel = ({ children }: any) => <SWRConfig value={{ dedupingInterval: 5 }}>{children}</SWRConfig>;\n"}, map[string]string{provided: "GET /v2/items"}},
		{"a provider in a helper of tests", map[string]string{"web/src/render.tsx": "import { render } from '@testing-library/react';\nimport { SWRConfig } from 'swr';\nexport const show = (ui: any) => render(<SWRConfig value={{ fetcher: fetch }}>{ui}</SWRConfig>);\n"}, map[string]string{provided: "GET /v2/items"}},
		{"a second render call", map[string]string{"web/src/embed.tsx": "import { createRoot } from 'react-dom/client';\nimport { Screen } from './Screen';\ncreateRoot(document.body).render(<Screen id=\"1\" />);\n"}, map[string]string{provided: ""}},
		{"a provider in the component a Next.js root shows", map[string]string{
			"next/package.json":         "{\"name\":\"next-app\",\"dependencies\":{\"next\":\"16.2.10\",\"swr\":\"2.5.1\"}}\n",
			"next/app/layout.tsx":       "import { Providers } from './providers';\nexport default function Layout({ children }: any) {\n  return (\n    <html>\n      <body>\n        <Providers>{children}</Providers>\n      </body>\n    </html>\n  );\n}\n",
			"next/app/providers.tsx":    "'use client';\nimport { SWRConfig } from 'swr';\nexport function Providers({ children }: any) {\n  return <SWRConfig value={{ fetcher: (url: string) => fetch(url).then((r) => r.json()) }}>{children}</SWRConfig>;\n}\n",
			"next/app/page.tsx":         "'use client';\nimport useSWR from 'swr';\nexport default function Page() { return useSWR('/v2/items').data; }\n",
			"next/app/more/layout.tsx":  "export default function Nested({ children }: any) { return children; }\n",
			"next/app/side/Outside.tsx": "import useSWR from 'swr';\nexport const Outside = () => useSWR(['/v2/items']).data;\n",
		}, map[string]string{"next/app/page.tsx:3": "GET /v2/items", provided: "GET /v2/items"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, _ := classIndexed(t, tc.files)
			nodes, edges := pageCalls(snapshot)
			for key, want := range tc.routes {
				n, found := nodes[key]
				got := ""
				if len(edges[key]) == 1 {
					got = routeOf(edges[key][0].Target)
				}
				if want == "none" {
					if found {
						t.Errorf("%s: a call (%v), want none", key, n.Attributes["paths"])
					}
				} else if got != want {
					t.Errorf("%s: links %q, want %q (%v)", key, got, want, n.Attributes["paths"])
				}
			}
		})
	}
}

// TestClientClassOracle runs the fixture with axios, React and SWR in jsdom
// (scripts/oracle/client_classes.mjs) and compares every request with the
// method and address Graphvein reads. GRAPHVEIN_CLASS_ORACLE is a directory
// with a node_modules that holds axios, react, react-dom, swr, jsdom and
// esbuild (installed without scripts).
func TestClientClassOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_CLASS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_CLASS_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	run := t.TempDir()
	if err := os.CopyFS(run, os.DirFS(classFixture)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(run, "node_modules")); err != nil {
		t.Skip("no symbolic link", err)
	}
	script, err := filepath.Abs("../../scripts/oracle/client_classes.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, script, run)
	command.Stderr = os.Stderr
	out, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	var sent map[string][]string
	if err := json.Unmarshal(out, &sent); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	snapshot, _ := classIndexed(t, nil)
	nodes, _ := pageCalls(snapshot)
	read := func(n contract.Node) string {
		paths, _ := n.Attributes["paths"].([]any)
		entry, _ := paths[0].(map[string]any)
		return fmt.Sprint(n.Attributes["method"]) + " " + regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(fmt.Sprint(entry["template"]), "7")
	}
	compared := map[string]bool{}
	for key, w := range classExpected() {
		for _, name := range w.names {
			compared[name] = true
			if want := []string{read(nodes[key])}; !slices.Equal(sent[name], want) {
				t.Errorf("%s: %s sends %v, Graphvein reads %v", key, name, sent[name], want)
			}
		}
	}
	for name, requests := range sent {
		if strings.HasSuffix(name, " without an id") || name == "App" {
			// An empty key, and the call above the provider.
			if len(requests) > 0 {
				t.Errorf("%s sends %v, want nothing", name, requests)
			}
			continue
		}
		if !compared[name] {
			t.Logf("%s: not read, sends %v", name, requests)
		}
	}
	t.Logf("client class oracle: %d requests compared, 0 allowed to differ, %d names run", len(compared), len(sent))
}
