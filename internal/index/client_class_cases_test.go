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

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const classCases = "../../testdata/fixtures/client-class-cases"

// classCase is the expected reading of one call of the client-class-cases
// fixture: the oracle's name of what it sends, and the route it links to, ""
// for a call that must not link.
type classCase struct{ name, route string }

func classCaseCalls() map[string]classCase {
	return map[string]classCase{
		"web/src/paths.ts:7":     {"orders", "GET /svc/orders/:id"},
		"web/src/paths.ts:10":    {"about", "GET /svc/:page"},
		"web/src/defaults.ts:14": {"orItems", "GET /v2/items"},
		"web/src/defaults.ts:15": {"nullishItems", "GET /v2/items"},
		"web/src/defaults.ts:31": {"strippedItems", "GET /v2/items"},
		"web/src/defaults.ts:32": {"firstItems", ""},
		"web/src/options.ts:14":  {"namedItems", "GET /api/items"},
		"web/src/options.ts:15":  {"replacedItems", "GET /v2/items"},
		"web/src/options.ts:16":  {"unknownItems", ""},
		"web/src/options.ts:17":  {"spreadItems", "GET /api/items"},
		"web/src/options.ts:22":  {"laterItems", "GET /v2/items"},
		"web/src/options.ts:23":  {"nestedItems", "GET /v2/items"},
		"web/src/options.ts:24":  {"perhapsItems", ""},
		"web/src/options.ts:30":  {"handedItems", "GET /v2/items"},
		"web/src/options.ts:31":  {"headed", "GET /api/items"},
		"web/src/options.ts:34":  {"signalled", "GET /api/items"},
		"web/src/options.ts:39":  {"counted", "GET /api/items"},
		"web/src/bases.ts:11":    {"severalItems", ""},
		"web/src/bases.ts:19":    {"singleItems", "GET /v2/items"},
		"web/src/bases.ts:27":    {"checkedItems", "GET /v2/items"},
		"web/src/bases.ts:38":    {"outerItems", "GET /v2/items"},
		"web/src/bases.ts:53":    {"optionedItems", ""},
		"web/src/requests.ts:10": {"redirected", ""},
		"web/src/requests.ts:16": {"countedItems", "GET /api/items"},
		"web/src/requests.ts:20": {"posted", ""},
		"web/src/requests.ts:21": {"moved", ""},
		"web/src/requests.ts:23": {"removed", "DELETE /api/items/:id"},
		"web/src/requests.ts:24": {"kept", "GET /api/items"},
		"web/src/changed.ts:11":  {"changedItems", ""},
		"web/src/changed.ts:20":  {"tweakedItems", ""},
		"web/src/replaced.ts:13": {"exactLoad", "GET /api/items"},
		"web/src/replaced.ts:18": {"unrelated", "GET /api/items"},
		"web/src/loaded.ts:3":    {"loadedItems", ""},
		"web/src/shadowed.ts:12": {"shadowedItems", ""},
		"web/src/hooks.tsx:11":   {"NoUse", "GET /api/items"},
		"web/src/hooks.tsx:14":   {"Query", ""},
		"web/src/hooks.tsx:15":   {"Member", "GET /api/items/:id"},
		"web/src/hooks.tsx:16":   {"Whole", "GET /api/items/:id"},

		"apps/documented/src/items.tsx:3": {"documented", "GET /items"},
		"apps/sending/src/items.tsx:3":    {"sending", "GET /v2/items"},
		"apps/shadowed/src/items.tsx:3":   {"shadowed", "GET /v2/items"},
		"apps/routers/pages/index.tsx:3":  {"routers/pages", "GET /v2/items"},
	}
}

// classCaseUnread are the SWR calls that must be counted as not read, by the
// oracle's name.
func classCaseUnread() map[string]string {
	return map[string]string{
		"web/src/hooks.tsx 9":                     "NamedUse",
		"web/src/hooks.tsx 10":                    "SpreadUse",
		"apps/middleware/src/items.tsx 4":         "middleware",
		"apps/early/src/items.tsx 3":              "early",
		"apps/side/src/items.tsx 3":               "side",
		"apps/renamed/src/items.tsx 8":            "renamed",
		"apps/routers/app/(site)/shop/page.tsx 4": "routers/app",
	}
}

func classCaseSnapshot(t *testing.T) store.Snapshot {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(classCases)); err != nil {
		t.Fatal(err)
	}
	snapshot, _ := pageIndexedAt(t, root)
	return snapshot
}

// TestClientClassCases checks every call of the fixture, the SWR calls that
// are counted instead, and the golden.
func TestClientClassCases(t *testing.T) {
	snapshot := classCaseSnapshot(t)
	golden.Check(t, classCases+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	nodes, edges := pageCalls(snapshot)
	expected := classCaseCalls()
	for key, want := range expected {
		if _, ok := nodes[key]; !ok {
			t.Errorf("%s: no call", key)
			continue
		}
		var got []string
		for _, e := range edges[key] {
			got = append(got, routeOf(e.Target))
		}
		if want.route == "" && len(got) > 0 || want.route != "" && !slices.Equal(got, []string{want.route}) {
			t.Errorf("%s (%s): links %v, want %q", key, want.name, got, want.route)
		}
	}
	for key := range edges {
		if _, ok := expected[key]; !ok {
			t.Errorf("%s: a link no case names", key)
		}
	}
	// `this.load(…)` of a method that a class below declares again,
	// or that a mixin replaces.
	for _, key := range []string{"web/src/replaced.ts:4", "web/src/replaced.ts:28"} {
		if n, ok := nodes[key]; ok {
			t.Errorf("%s: a call %s, want none", key, n.Name)
		}
	}
	unread := map[string]bool{}
	at := regexp.MustCompile(` at (\d+):`)
	for _, d := range snapshot.Diagnostics {
		if d.Code == "swr_call_unread" {
			unread[d.File+" "+at.FindStringSubmatch(d.Message)[1]] = true
		}
	}
	want := classCaseUnread()
	for key := range unread {
		if want[key] == "" {
			t.Errorf("%s: an SWR call is not read", key)
		}
	}
	for key, name := range want {
		if !unread[key] {
			t.Errorf("%s (%s): the SWR call is read", key, name)
		}
	}
}

// TestClientClassLayers bounds the constructions read for classes that hand
// their client on to the classes they construct: each is read a fixed number
// of times, not once for every way that leads to it.
func TestClientClassLayers(t *testing.T) {
	const layers, places = 7, 6
	var b strings.Builder
	b.WriteString("import axios, { type AxiosInstance } from 'axios';\n")
	for i := range layers {
		fmt.Fprintf(&b, "class C%d {\n  constructor(private http: AxiosInstance, private root: string, private options: object) {}\n", i)
		for j := range places {
			if i+1 < layers {
				fmt.Fprintf(&b, "  make%d() { return new C%d(this.http, this.root, this.options); }\n", j, i+1)
			}
		}
		b.WriteString("  items() { return this.http.get('/api/items'); }\n  more() { return fetch(`${this.root}/items`); }\n  other() { return axios.create(this.options).get('/items'); }\n}\n")
	}
	b.WriteString("export const first = new C0(axios.create(), '/api', { baseURL: '/api' });\n")
	root := t.TempDir()
	for name, text := range map[string]string{
		"package.json": "{\"name\":\"layers\",\"dependencies\":{\"axios\":\"1.21.0\",\"express\":\"4.21.2\"}}\n",
		"server.js":    "const express = require('express');\nconst app = express();\napp.get('/api/items', (req, res) => res.json({}));\napp.listen(3000);\n",
		"src/a.ts":     b.String(),
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := 0
	clients.SetClientClassTagHook(func(row string) {
		if row == "KC-2" {
			read++
		}
	})
	defer clients.SetClientClassTagHook(nil)
	snapshot, _ := pageIndexedAt(t, root)
	_, edges := pageCalls(snapshot)
	if len(edges) != 3*layers {
		t.Errorf("%d calls link, want %d", len(edges), 3*layers)
	}
	// Two runs (the second replays), three parameters, and a few readings
	// (the object, the class, the text, the base, the options) of each.
	if limit := 2 * 3 * 8 * layers * places; read > limit {
		t.Errorf("%d constructions read, want at most %d", read, limit)
	}
}

// TestClientClassCasesOracle sends every call of the fixture with axios,
// React and SWR (scripts/oracle/client_class_cases.mjs, the modules of
// TestClientClassOracle) and compares the requests with what is read. A link
// to any other request is a wrong one.
func TestClientClassCasesOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_CLASS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_CLASS_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	run := t.TempDir()
	if err := os.CopyFS(run, os.DirFS(classCases)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(run, "node_modules")); err != nil {
		t.Skip("no symbolic link", err)
	}
	script, err := filepath.Abs("../../scripts/oracle/client_class_cases.mjs")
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
	nodes, _ := pageCalls(classCaseSnapshot(t))
	compared := 0
	for key, c := range classCaseCalls() {
		if c.route == "" {
			t.Logf("%s: no link, sends %v", c.name, sent[c.name])
			continue
		}
		compared++
		paths, _ := nodes[key].Attributes["paths"].([]any)
		entry, _ := paths[0].(map[string]any)
		read := fmt.Sprint(nodes[key].Attributes["method"]) + " " + regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(fmt.Sprint(entry["template"]), "7")
		if !slices.Equal(sent[c.name], []string{read}) {
			t.Errorf("%s: %s sends %v, Graphvein reads %s", key, c.name, sent[c.name], read)
		}
	}
	for _, name := range classCaseUnread() {
		t.Logf("%s: not read, sends %v", name, sent[name])
	}
	if len(sent["Whole without"]) > 0 {
		t.Errorf("an empty key sends %v", sent["Whole without"])
	}
	t.Logf("client class cases oracle: %d requests compared, 0 allowed to differ", compared)
}
