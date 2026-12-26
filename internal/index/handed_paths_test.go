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

const handedFixture = "../../testdata/fixtures/client-handed-paths"

// handedWant is the expected outcome of one call of the client-handed-paths
// fixture, independent of the golden: the oracle's name of what it sends, its
// rows, status, route ("" for no edge) and the function it goes through.
type handedWant struct {
	name    string
	rows    []string
	status  string
	route   string
	through string
}

func handedExpected() map[string]handedWant {
	const bound = "function:web/src/bound.ts#"
	const request, fields, refused, kept, pages = "function:web/src/request.ts#", "function:web/src/fields.tsx#", "function:web/src/refused.ts#", "function:web/src/kept.ts#", "function:web/src/pages.tsx#"
	unread := func(name, through string) handedWant {
		return handedWant{name, []string{"HP-U"}, "dynamic", "", through}
	}
	linked := func(name, route, through string, rows ...string) handedWant {
		return handedWant{name, rows, "linked", route, through}
	}
	return map[string]handedWant{
		"web/src/calls.ts:8":  linked("posted", "POST /api/items", request+"send", "HP-1"),
		"web/src/calls.ts:9":  linked("put", "PUT /api/items", request+"send", "HP-1"),
		"web/src/calls.ts:10": linked("member", "GET /api/items", request+"read", "HP-1"),
		"web/src/calls.ts:11": linked("constant", "GET /api/items/:id", request+"load", "HP-1"),
		"web/src/calls.ts:14": linked("taken", "POST /api/admin/config/name", request+"send", "HP-1"),
		"web/src/calls.ts:16": linked("spreadConstant", "POST /api/admin/config/name", request+"send", "HP-1"),
		"web/src/calls.ts:17": linked("asked", "DELETE /api/items/:id", request+"ask", "HP-1"),
		"web/src/calls.ts:18": linked("askedPlainly", "GET /api/items", request+"ask", "HP-1"),
		"web/src/calls.ts:19": linked("prefixed", "GET /api/items", request+"authed", "HP-6"),
		"web/src/calls.ts:20": linked("whole", "GET /items", request+"authed", "HP-6"),
		"web/src/calls.ts:21": linked("saved", "POST /api/admin/config/title", request+"save", "HP-4"),
		"web/src/calls.ts:22": linked("submitted", "POST /api/admin/config/nsfw", request+"maybe", "HP-4", "HP-7"),
		"web/src/calls.ts:28": {"spreadLater", []string{"HP-U"}, "dynamic", "", request + "send"},
		"web/src/calls.ts:32": {"based", []string{"HP-U"}, "ambiguous", "", refused + "based"},
		"web/src/calls.ts:33": {"unknown", []string{"HP-U"}, "dynamic", "", request + "send"},

		"web/src/pages.tsx:6":  linked("Loaded", "GET /api/orders", fields+"useLoad", "HP-2"),
		"web/src/pages.tsx:7":  linked("Listed", "GET /api/items", fields+"useItems", "HP-2"),
		"web/src/pages.tsx:8":  {"Middleware", []string{"HP-U"}, "dynamic", "", fields + "useItems"},
		"web/src/pages.tsx:9":  linked("Paged", "GET /api/items", fields+"usePages", "HP-5"),
		"web/src/pages.tsx:10": linked("PagedByName", "GET /api/orders", fields+"usePagesByName", "HP-5"),
		"web/src/pages.tsx:12": linked("Fields", "POST /api/admin/config/title", fields+"Field", "HP-3", "HP-4"),
		"web/src/pages.tsx:13": linked("SpreadField", "POST /api/admin/config/name", fields+"Field", "HP-3"),
		"web/src/pages.tsx:16": linked("Given", "POST /api/orders", "function:web/src/pages.tsx#Rest", "HP-3", "HP-4"),
		"web/src/pages.tsx:17": linked("Slides", "GET /api/items", fields+"Slider", "HP-3", "HP-5"),
		"web/src/pages.tsx:18": {"Changed", []string{"HP-U"}, "dynamic", "", fields + "Field"},

		"web/src/pages.tsx:19": linked("Childless", "POST /api/items", fields+"Boxed", "HP-3"),
		"web/src/pages.tsx:20": unread("WithChildren", fields+"Boxed"),
		"web/src/pages.tsx:21": unread("WithClass", fields+"Boxed"),
		"web/src/pages.tsx:22": linked("HoistedPage", "GET /api/items", fields+"Hoisted", "HP-3", "HP-7"),
		"web/src/pages.tsx:23": unread("CommentSpread", fields+"Boxed"),
		"web/src/pages.tsx:28": unread("WrappedPage", ""),
		"web/src/pages.tsx:37": linked("KeptPage", "GET /api/items", pages+"Kept", "HP-3"),

		// What a constant pattern binds, a var, a function or a base address
		// is written.
		"web/src/bound.ts:44": unread("restWritten", bound+"restWritten"),
		"web/src/bound.ts:45": unread("restAssigned", bound+"restAssigned"),
		"web/src/bound.ts:46": unread("restMaybe", bound+"restMaybe"),
		"web/src/bound.ts:47": unread("restGiven", bound+"restGiven"),
		"web/src/bound.ts:48": unread("restNamed", bound+"restNamed"),
		"web/src/bound.ts:13": unread("restPath", ""),
		"web/src/bound.ts:50": unread("defaulted", bound+"defaulted"),
		"web/src/bound.ts:51": linked("restKept", "POST /api/items", bound+"restKept", "HP-1"),
		"web/src/bound.ts:52": linked("defaultKept", "POST /api/items", bound+"defaultKept", "HP-1"),
		"web/src/bound.ts:53": unread("hoisted", bound+"hoisted"),
		"web/src/bound.ts:27": unread("assigned", ""),
		"web/src/bound.ts:55": linked("kept", "GET /api/items", bound+"kept", "HP-1"),
		"web/src/bound.ts:56": linked("moved", "GET /v2/items", ""),
		"web/src/bound.ts:57": unread("replaced", ""),
		"web/src/bound.ts:58": linked("steady", "GET /api/items", ""),

		// Another name of the object or of an entry is written.
		"web/src/kept.ts:71": unread("aliased", kept+"aliased"),
		"web/src/kept.ts:8":  {"aliasedPath", []string{"HP-U"}, "unmatched", "", ""},
		"web/src/kept.ts:11": unread("listed", ""),
		"web/src/kept.ts:73": unread("entry", kept+"entry"),
		"web/src/kept.ts:74": unread("inside", kept+"inside"),
		"web/src/kept.ts:76": unread("given", kept+"given"),
		"web/src/kept.ts:80": unread("tuned", kept+"nested"),
		"web/src/kept.ts:86": unread("callers", request+"send"),
		// Uses that write nothing.
		"web/src/kept.ts:88":  linked("untouched", "POST /api/items", kept+"nested", "HP-1"),
		"web/src/kept.ts:89":  linked("looked", "POST /api/orders", kept+"looked", "HP-1"),
		"web/src/kept.ts:90":  linked("rested", "GET /api/orders", kept+"rest", "HP-1"),
		"web/src/kept.ts:91":  linked("restedPost", "POST /api/orders", kept+"rest", "HP-1"),
		"web/src/kept.ts:92":  linked("belowOne", "DELETE /api/items/:id", kept+"below", "HP-1", "HP-6"),
		"web/src/kept.ts:93":  linked("belowAll", "GET /api/items", kept+"below", "HP-1", "HP-6"),
		"web/src/kept.ts:94":  {"under", []string{"HP-1"}, "linked", "GET /api/admin/config/name", kept + "under"},
		"web/src/kept.ts:41":  {"item", []string{"HP-U"}, "linked", "GET /api/items/:id", ""},
		"web/src/kept.ts:96":  linked("prefixedPlain", "GET /api/items", kept+"plain", "HP-6"),
		"web/src/kept.ts:97":  linked("raw", "GET /items", kept+"plain", "HP-6"),
		"web/src/kept.ts:98":  linked("betweenApi", "GET /api/orders", kept+"between", "HP-6"),
		"web/src/kept.ts:99":  linked("betweenV2", "GET /v2/items", kept+"between", "HP-6"),
		"web/src/kept.ts:100": linked("chosen", "GET /api/orders", kept+"chosen", "HP-1"),
		"web/src/kept.ts:59":  unread("replacedMethod", ""),
		"web/src/kept.ts:64":  {"replacedMethod", []string{"HP-U"}, "unmatched", "", ""},
		// create by its own name (row KC-6).
		"web/src/kept.ts:102": linked("named", "GET /v2/items", ""),

		// Requests whose path no caller gives as written.
		"web/src/refused.ts:8":  {"replaced", []string{"HP-U"}, "unmatched", "", ""},
		"web/src/refused.ts:13": {"written", []string{"HP-U"}, "unmatched", "", ""},
		"web/src/refused.ts:17": {"several", []string{"HP-U"}, "unmatched", "", ""},
		"web/src/refused.ts:18": {"several", []string{"HP-U"}, "unmatched", "", ""},
		"web/src/refused.ts:24": {"one", []string{"HP-U"}, "linked", "GET /api/items/:id", ""},
		"web/src/refused.ts:28": {"found", []string{"HP-U"}, "linked", "GET /api/items", ""},
	}
}

// component matches a function named as a component.
var component = regexp.MustCompile(`#[A-Z][^.]*$`)

func handedRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(data), "## Paths handed to a function, a hook or a component (T159)")
	if !found {
		t.Fatal("no T159 section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| HP-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	return rows
}

// handedIndexed indexes a copy of the fixture with files added or replaced,
// twice: the second run must write nothing.
func handedIndexed(t *testing.T, files map[string]string) (store.Snapshot, map[string]int) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(handedFixture)); err != nil {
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
	clients.SetHandedPathTagHook(func(row string) { tags[row]++ })
	defer clients.SetHandedPathTagHook(nil)
	snapshot, _ := pageIndexedAt(t, root)
	return snapshot, tags
}

// TestHandedPathContract keeps clients.HandedPathRows and the table in
// docs/extract/clients.md 1:1 and checks every call of the fixture against
// its rows and the golden, the requests of the functions on the way, and that
// every row's branch reports.
func TestHandedPathContract(t *testing.T) {
	if docs := handedRows(t); !slices.Equal(docs, clients.HandedPathRows) {
		t.Errorf("docs rows %v, code rows %v", docs, clients.HandedPathRows)
	}
	snapshot, tags := handedIndexed(t, nil)
	golden.Check(t, handedFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	nodes, edges := pageCalls(snapshot)
	expected := handedExpected()
	covered := map[string]bool{}
	for key, w := range expected {
		n, ok := nodes[key]
		if !ok {
			t.Errorf("%s (%s): no call", key, w.name)
			continue
		}
		for _, row := range w.rows {
			covered[row] = true
		}
		through, _ := n.Attributes["wrapper"].(string)
		if n.Attributes["status"] != w.status || through != w.through {
			t.Errorf("%s (%s): status %v through %q, want %s through %q", key, w.name, n.Attributes["status"], through, w.status, w.through)
		}
		if element := n.Attributes["element"] == true; element != component.MatchString(through) {
			t.Errorf("%s (%s): element %v", key, w.name, element)
		}
		var got []string
		for _, e := range edges[key] {
			got = append(got, routeOf(e.Target))
		}
		if w.route == "" && len(got) > 0 || w.route != "" && !slices.Equal(got, []string{w.route}) {
			t.Errorf("%s (%s): links %v, want %q", key, w.name, got, w.route)
		}
	}
	for key := range nodes {
		if _, ok := expected[key]; !ok {
			t.Errorf("%s: a call no row expects", key)
		}
	}
	for _, row := range clients.HandedPathRows {
		if !covered[row] || tags[row] == 0 {
			t.Errorf("row %s: call %v, reported %d times", row, covered[row], tags[row])
		}
	}
	inner := 0
	for _, n := range snapshot.Nodes {
		if n.Kind == "client_call" && n.Attributes["status"] == "wrapper" {
			inner++
		}
	}
	// request.ts: send, read, load, ask, authed; refused.ts: based;
	// fields.tsx: the requests of useLoad and Hoisted, the hooks useItems,
	// usePages and usePagesByName, and the fetcher; pages.tsx: Kept; kept.ts:
	// aliased, entry, inside, given, nested, looked, rest, below, under,
	// plain, between, chosen; bound.ts: every function a path is handed to
	// but restPath and assigned.
	if inner != 35 {
		t.Errorf("%d requests of functions on the way, want 35", inner)
	}
	// The evidence of a link names every step to the request.
	var places []string
	for _, v := range edges["web/src/pages.tsx:12"][0].Evidence {
		if place := fmt.Sprintf("%s:%d", v.File, v.Span.StartLine); !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	if want := []string{"web/src/pages.tsx:12", "web/src/fields.tsx:40", "web/src/request.ts:6"}; !slices.Equal(places, want) {
		t.Errorf("evidence %v, want %v", places, want)
	}
}

// TestHandedPathRefusals adds or replaces one file of a copy of the fixture
// and names the calls whose route changes ("" for none, "none" for no call).
func TestHandedPathRefusals(t *testing.T) {
	const top = "import { useEffect } from 'react';\nimport useSWR from 'swr';\nimport { send, read } from './request';\n"
	for _, tc := range []struct {
		name  string
		text  string
		route string
	}{
		{"a component with a written path", "export function Save(props: { path: string }) {\n  props.path = '/orders';\n  void send({ path: props.path });\n  return null;\n}\nexport const Page = () => <Save path=\"/items\" />;\n", "none"},
		{"another entry of the object is written", "export function Save(props: { path: string; label?: string }) {\n  props.label = 'x';\n  void send({ path: props.path });\n  return null;\n}\nexport const Page = () => <Save path=\"/items\" />;\n", "POST /api/items"},
		{"the object is handed to code that may write it", "import { tidy } from 'tidy';\nexport function save(args: { path: string }) {\n  tidy(args);\n  return send({ path: args.path });\n}\nexport const Page = () => { void save({ path: '/items' }); return null; };\n", "none"},
		{"the object is handed to code that only reads it", "const note = (args: { path: string }) => { console.log(args.path); };\nexport function save(args: { path: string }) {\n  note(args);\n  return send({ path: args.path });\n}\nexport const Page = () => { void save({ path: '/items' }); return null; };\n", "POST /api/items"},
		{"options kept in a constant", "export const Page = () => { const options = { path: '/items', method: 'PUT' }; void send(options); return null; };\n", "PUT /api/items"},
		{"options kept in a constant that is written", "export const Page = () => { const options = { path: '/items' }; options.path = '/orders'; void send(options); return null; };\n", ""},
		{"the path behind a let", "export function Save({ path }: { path: string }) {\n  let at = path;\n  if (at === '/items') at = '/orders';\n  void send({ path: at });\n  return null;\n}\nexport const Page = () => <Save path=\"/items\" />;\n", "none"},
		{"an attribute after a spread", "export const Save = ({ path }: { path: string }) => { void send({ path }); return null; };\nexport const Page = (rest: { path: string }) => <Save {...rest} path=\"/items\" />;\n", "POST /api/items"},
		{"a spread of an unknown object after the attribute", "declare function rest(): { path: string };\nexport const Save = ({ path }: { path: string }) => { void send({ path }); return null; };\nexport const Other = () => <Save path=\"/orders\" />;\nexport const Page = () => <Save path=\"/items\" {...rest()} />;\n", ""},
		{"another component of the same name in a function", "export const Save = ({ path }: { path: string }) => { void send({ path }); return null; };\nexport const Page = () => { const Save = (_: { path: string }) => null; return <Save path=\"/items\" />; };\n", "none"},
		{"the condition is known to be false", "export const Save = ({ path, kind }: { path: string; kind: string }) => { if (kind === 'text') void send({ path }); return null; };\nexport const Page = () => <Save path=\"/items\" kind=\"number\" />;\n", "none"},
		{"the condition is known to be true", "export const Save = ({ path, kind }: { path: string; kind: string }) => { if (kind === 'text') void send({ path }); return null; };\nexport const Page = () => <Save path=\"/items\" kind=\"text\" />;\n", "POST /api/items"},
		{"a return before the request", "export const Save = ({ path, off }: { path: string; off?: boolean }) => { if (off) { return null; } void send({ path }); return null; };\nexport const Page = () => <Save path=\"/items\" off />;\n", "none"},
		{"a callback with a parameter of that name", "export const Save = ({ path }: { path: string }) => { ['/orders'].forEach((path) => void send({ path })); return null; };\nexport const Page = () => <Save path=\"/items\" />;\n", "none"},
		{"a suffix the hook's own function is given", "export const useSave = (path: string) => (suffix: string) => { const at = `${path}${suffix}`; return read({ url: at }); };\nexport const Page = () => { useSave('/api/items')('/7'); return null; };\n", "none"},
		{"a path whose start is not read", "declare function root(): string;\nexport const Other = () => { void send({ path: '/orders' }); return null; };\nexport const Page = () => { const at = root(); void send({ path: `${at}/items` }); return null; };\n", ""},
		{"a segment of a path", "export const Row = ({ id }: { id: string }) => { useEffect(() => { void read({ url: `/api/items/${id}` }); }, [id]); return null; };\nexport const Page = () => <Row id=\"7\" />;\n", "none"},
		{"text behind the path", "export const Row = ({ base }: { base: string }) => { useEffect(() => { void read({ url: `${base}/7` }); }, [base]); return null; };\nexport const Page = () => <Row base=\"/api/items\" />;\n", "GET /api/items/:id"},
		{"a base address the caller gives", "export const list = (args: { base: string }) => read({ url: `${args.base}/api/items` });\nexport const Page = () => { void list({ base: 'http://app.test' }); return null; };\n", "none"},
		{"a fetcher the caller gives", "const get = (url: string) => fetch(url);\nexport const useAny = (path: string, options: object) => useSWR(path, get, options);\nconst other = { fetcher: (_: string) => fetch('/v2/items') };\nexport const Page = () => { useAny('/api/items', other); return null; };\n", ""},
		{"an array as the key", "const get = (url: string) => fetch(url);\nexport const useAny = (path: string, id: string) => useSWR([path, id], get);\nexport const Page = () => { useAny('/api/items', '7'); return null; };\n", "none"},
		{"the same request sent again", "export async function twice(args: { url: string }) {\n  const first = await fetch(args.url);\n  return first.ok ? first : fetch(args.url);\n}\nexport const Page = () => { void twice({ url: '/api/items' }); return null; };\n", "GET /api/items"},
		{"a request in a condition on the path", "export async function some(path: string | null) {\n  if (!path) return null;\n  const at = `/api${path}`;\n  return fetch(at);\n}\nexport const Other = () => { void some('/orders'); return null; };\nexport const Page = () => { void some(null); return null; };\n", "none"},
		{"five functions on the way", "const a = (p: { path: string }) => send(p);\nconst b = (p: { path: string }) => a(p);\nconst c = (p: { path: string }) => b(p);\nconst d = (p: { path: string }) => c(p);\nexport const Page = () => { void d({ path: '/items' }); return null; };\n", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, _ := handedIndexed(t, map[string]string{"web/src/added.tsx": top + tc.text})
			nodes, edges := pageCalls(snapshot)
			lines := strings.Split(top+tc.text, "\n")
			at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "export const Page") }) + 1
			key := fmt.Sprintf("web/src/added.tsx:%d", at)
			n, found := nodes[key]
			got := ""
			if len(edges[key]) == 1 {
				got = routeOf(edges[key][0].Target)
			}
			switch {
			case tc.route == "none" && found:
				t.Errorf("a call %s (%v), want none", n.Name, n.Attributes["paths"])
			case tc.route == "" && found && n.Attributes["status"] != "dynamic":
				t.Errorf("status %v (%v), want dynamic", n.Attributes["status"], n.Attributes["paths"])
			case tc.route != "none" && (!found || got != tc.route):
				t.Errorf("call %v links %q, want %q (%v)", found, got, tc.route, n.Attributes["paths"])
			}
		})
	}
	t.Run("a component with a path of its own", func(t *testing.T) {
		// Shown without a path it sends its own, which is no caller's.
		snapshot, _ := handedIndexed(t, map[string]string{"web/src/added.tsx": "export const Save = ({ path = '/api/orders' }: { path?: string }) => { void fetch(path); return null; };\nexport const Other = () => <Save />;\nexport const Page = () => <Save path=\"/api/items\" />;\n"})
		nodes, edges := pageCalls(snapshot)
		if len(edges["web/src/added.tsx:3"]) != 1 || nodes["web/src/added.tsx:1"].Attributes["status"] != "dynamic" {
			t.Errorf("links %v, the component's request %v", edges["web/src/added.tsx:3"], nodes["web/src/added.tsx:1"].Attributes["status"])
		}
	})
	t.Run("a default path is named", func(t *testing.T) {
		snapshot, _ := handedIndexed(t, map[string]string{"web/src/added.ts": "export const load = ({ url = '/api/orders' }: { url?: string; n?: number }) => fetch(url);\nexport const one = () => load({ n: 1 });\nexport const two = () => load({ url: '/api/items' });\n"})
		nodes, edges := pageCalls(snapshot)
		if n := nodes["web/src/added.ts:2"]; n.Name != "GET '/api/orders'" || len(edges["web/src/added.ts:2"]) != 1 {
			t.Errorf("the call %q, links %v", n.Name, edges["web/src/added.ts:2"])
		}
	})
	t.Run("a path only a test gives", func(t *testing.T) {
		snapshot, _ := handedIndexed(t, map[string]string{
			"web/src/added.ts":      "export const load = (args: { url: string }) => fetch(args.url);\n",
			"web/src/added.test.ts": "import { load } from './added';\ntest('load', () => load({ url: '/api/items' }));\n",
		})
		nodes, _ := pageCalls(snapshot)
		if n, ok := nodes["web/src/added.ts:1"]; !ok || n.Attributes["status"] != "dynamic" {
			t.Errorf("the request %v, want dynamic", n.Attributes["status"])
		}
	})
	t.Run("a function on the way that nothing calls", func(t *testing.T) {
		snapshot, _ := handedIndexed(t, map[string]string{"web/src/added.ts": "import { send } from './request';\nexport const later = (args: { path: string }) => send(args);\n"})
		nodes, _ := pageCalls(snapshot)
		if n, ok := nodes["web/src/added.ts:2"]; !ok || n.Attributes["status"] != "dynamic" {
			t.Errorf("the call %v, want dynamic", n.Attributes["status"])
		}
	})
	t.Run("a component that is handed on", func(t *testing.T) {
		// Its other uses are not known: its request stays a call of its own.
		snapshot, _ := handedIndexed(t, map[string]string{"web/src/added.tsx": "export const Save = ({ path }: { path: string }) => { void fetch(path); return null; };\nexport const table = (use: (c: unknown) => void) => use(Save);\nexport const Page = () => <Save path=\"/api/items\" />;\n"})
		nodes, edges := pageCalls(snapshot)
		if len(edges["web/src/added.tsx:3"]) != 1 || nodes["web/src/added.tsx:1"].Attributes["status"] != "dynamic" {
			t.Errorf("links %v, the component's request %v", edges["web/src/added.tsx:3"], nodes["web/src/added.tsx:1"].Attributes["status"])
		}
	})
}

// TestHandedPathWork bounds the work: a function is read once for each place
// that calls it, not once for every way that leads to a request.
func TestHandedPathWork(t *testing.T) {
	// fixture is about the number of functions the fixture itself reads.
	const fixture, layers, places = 50, 3, 6
	var b strings.Builder
	b.WriteString("const f0 = (p: { path: string }) => fetch(p.path);\n")
	for i := 1; i <= layers; i++ {
		fmt.Fprintf(&b, "const f%d = (p: { path: string }) => f%d(p);\n", i, i-1)
	}
	for i := range places {
		fmt.Fprintf(&b, "export const c%d = () => f%d({ path: '/api/items' });\n", i, layers)
	}
	snapshot, tags := handedIndexed(t, map[string]string{"web/src/added.ts": b.String()})
	_, edges := pageCalls(snapshot)
	linked := 0
	for key := range edges {
		if strings.HasPrefix(key, "web/src/added.ts:") {
			linked++
		}
	}
	if linked != places {
		t.Errorf("%d calls link, want %d", linked, places)
	}
	if tags["HP-1"] > 2*(fixture+layers) {
		t.Errorf("%d functions read, want at most %d", tags["HP-1"], 2*(fixture+layers))
	}
}

// TestHandedPathWrites puts every way to write an entry of a handed object,
// and every use that writes nothing, at three places: in the function that is
// handed the object, on an entry of it, and at the caller.
func TestHandedPathWrites(t *testing.T) {
	written := map[string]string{
		"alias":        `const c = o; c.method = 'PUT';`,
		"alias2":       `const c = o; const d = c; d.method = 'PUT';`,
		"self":         `const self = { o }; self.o.method = 'PUT';`,
		"self2":        `const self = { x: { y: o } }; const { x } = self; x.y.method = 'PUT';`,
		"arr":          `[o].forEach((x: any) => { x.method = 'PUT'; });`,
		"arr2":         `const l = [o]; l[0].method = 'PUT';`,
		"letalias":     `let c = o; c.method = 'PUT';`,
		"assignalias":  `let c: any; c = o; c.method = 'PUT';`,
		"same":         `const same = (x: any) => x; same(o).method = 'PUT';`,
		"same2":        `const same = (x: any) => x; const w = same(o); w.method = 'PUT';`,
		"same3":        `const box = (x: any) => ({ x }); const w = box(o); w.x.method = 'PUT';`,
		"cond":         `const c = true ? o : {}; c.method = 'PUT';`,
		"or":           `const c = o || {}; c.method = 'PUT';`,
		"fnpat":        `const tune = ({ x }: any) => { x.method = 'PUT'; }; tune({ x: o });`,
		"closure":      `const f = () => { const c = o; c.method = 'PUT'; }; f();`,
		"computed":     `const k = 'method'; o[k] = 'PUT';`,
		"del":          `const c = o; delete c.method;`,
		"reflect":      `Reflect.set(o, 'method', 'PUT');`,
		"assign":       `Object.assign(o, { method: 'PUT' });`,
		"assignret":    `const c = Object.assign(o); c.method = 'PUT';`,
		"argsobj":      `(function (this: any, x: any) { arguments[0].method = 'PUT'; })(o);`,
		"dflt":         `const f = (x: any = o) => { x.method = 'PUT'; }; f();`,
		"forof":        `for (const c of [o]) c.method = 'PUT';`,
		"destrassign":  `[o.method] = ['PUT'];`,
		"destrassign2": `({ m: o.method } = { m: 'PUT' });`,
		"swapvar":      `var c: any = o; c.method = 'PUT';`,
		"promise":      `await Promise.resolve(o).then((c: any) => { c.method = 'PUT'; });`,
		"awaitd":       `const c = await o; c.method = 'PUT';`,
		"seq":          `const c = (0, o); c.method = 'PUT';`,
		"cast":         `const c = (o as any)!; c.method = 'PUT';`,
		"methodthis":   `o.tune = function () { this.method = 'PUT'; }; o.tune();`,
		"classf":       `class K { constructor(public v: any) {} } const k = new K(o); k.v.method = 'PUT';`,
		"map":          `const m = new Map([[1, o]]); (m.get(1) as any).method = 'PUT';`,
		"values":       `Object.values({ o }).forEach((c: any) => { c.method = 'PUT'; });`,
		"gen":          `const f = function* () { yield o; }; for (const c of f()) c.method = 'PUT';`,
		"retthen":      `const give = async () => o; (await give()).method = 'PUT';`,
	}
	kept := map[string]string{
		"spreadnested": `const c = { ...o }; c.path = '/b';`,
		"log":          `console.log(o);`,
		"readonly":     `const m = o.method; void m;`,
		"cmp":          `if (o === null) return;`,
		"keys":         `const n = Object.keys(o).length; void n;`,
		"spreadcopy":   `const c = { ...o }; c.method = 'PUT';`,
		"pat":          `const { method } = o; void method;`,
		"patrest":      `const { path, ...more } = o; more.method = 'PUT'; void path;`,
		"json":         `const t = JSON.stringify(o); void t;`,
		"strm":         `if (!o.path.startsWith('/')) return;`,
		"reader":       `const note = (x: any) => x.path.length; note(o);`,
		"typeof_":      `if (typeof o !== 'object') return;`,
		"other":        `const c = o.init; void c;`,
		"tmpl":         `const t = ` + "`" + `${o.path}` + "`" + `; void t;`,
		"shadow":       `const f = (o: any) => { o.method = 'PUT'; }; f({});`,
		"printed":      `const show = (x: any) => { console.log(x); }; show(o);`,
		"frozen":       `const c = Object.freeze(o) as any; void c;`,
	}
	files := map[string]string{}
	add := func(kind, name, use string) {
		if name == "patrest" && kind == "entry" {
			return
		}
		files["web/src/w_"+kind+"_"+name+".ts"] = map[string]string{
			"param":  "const go = async (o: any) => { " + use + " const at = '/api' + o.path; return fetch(at, o); };\nexport const run = () => go({ path: '/items', method: 'POST' });\n",
			"entry":  "const go = async (q: any) => { const o = q.init; " + use + " const at = '/api' + q.path; return fetch(at, { method: q.init.method }); };\nexport const run = () => go({ path: '/items', init: { method: 'POST', path: '/orders' } });\n",
			"caller": "const go = async (p: any) => { const at = '/api' + p.path; return fetch(at, p); };\nexport const run = async () => { const o: any = { path: '/items', method: 'POST' }; " + use + " await go(o); };\n",
		}[kind]
	}
	for _, kind := range []string{"param", "entry", "caller"} {
		for name, use := range written {
			add(kind, name, use)
		}
		for name, use := range kept {
			add(kind, name, use)
		}
	}
	snapshot, _ := handedIndexed(t, files)
	nodes, edges := pageCalls(snapshot)
	for file := range files {
		_, name, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(file, "web/src/w_"), ".ts"), "_")
		linked := len(edges[file+":2"]) == 1 && nodes[file+":2"].Attributes["method"] == "POST"
		if _, safe := kept[name]; linked != safe {
			t.Errorf("%s: linked as POST %v, want %v\n%s", file, linked, safe, files[file])
		}
	}
}

// TestHandedPathWays bounds the work where many calls lead to one request: a
// caller of such a function is not read once for every way.
func TestHandedPathWays(t *testing.T) {
	var b strings.Builder
	b.WriteString("const f0 = (p: { path: string }) => fetch(p.path);\n")
	for i := 1; i <= 3; i++ {
		fmt.Fprintf(&b, "const f%d = async (p: { path: string }) => { await f%d(p); await f%d(p); await f%d(p); return f%d(p); };\n", i, i-1, i-1, i-1, i-1)
	}
	b.WriteString("export const Page = () => f3({ path: '/api/items' });\nexport const near = () => f1({ path: '/api/items' });\n")
	snapshot, _ := handedIndexed(t, map[string]string{"web/src/added.ts": b.String()})
	_, edges := pageCalls(snapshot)
	if len(edges["web/src/added.ts:5"]) != 0 || len(edges["web/src/added.ts:6"]) != 1 {
		t.Errorf("64 ways link %v, four ways %v", edges["web/src/added.ts:5"], edges["web/src/added.ts:6"])
	}
}

// TestImportedAxiosCreate: create by its own name is axios.create where the
// package's axios exports it, from 1.16.0 on.
func TestImportedAxiosCreate(t *testing.T) {
	const code = "import { create as make } from 'axios';\nconst api = make({ baseURL: '/api' });\nexport const items = () => api.get('/items');\n"
	lock := func(version string) string {
		return "{\"lockfileVersion\":3,\"packages\":{\"node_modules/axios\":{\"version\":\"" + version + "\"}}}\n"
	}
	files := map[string]string{}
	want := map[string]bool{}
	for name, tc := range map[string]struct {
		spec, locked string
		read         bool
	}{
		"fixed":     {"1.16.0", "", true},
		"before":    {"1.15.2", "", false},
		"range":     {"^1.9.0", "", true},
		"locked":    {"^1.9.0", "1.15.2", false},
		"lockednew": {"^1.9.0", "1.21.0", true},
		"zero":      {"^0.27.2", "", false},
	} {
		dir := "apps/" + name
		files[dir+"/package.json"] = "{\"name\":\"" + name + "\",\"dependencies\":{\"axios\":\"" + tc.spec + "\"}}\n"
		if tc.locked != "" {
			files[dir+"/package-lock.json"] = lock(tc.locked)
		}
		files[dir+"/src/items.ts"], want[dir+"/src/items.ts:3"] = code, tc.read
	}
	snapshot, _ := handedIndexed(t, files)
	_, edges := pageCalls(snapshot)
	for key, read := range want {
		if (len(edges[key]) == 1) != read {
			t.Errorf("%s: links %v, want one %v", key, edges[key], read)
		}
	}
}

// TestHandedPathOracle sends every call of the fixture with axios, React and
// SWR (scripts/oracle/client_handed_paths.mjs, the modules of
// TestClientClassOracle) and compares the requests with what is read. A link
// to any other request is a wrong one.
func TestHandedPathOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_CLASS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_CLASS_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	run := t.TempDir()
	if err := os.CopyFS(run, os.DirFS(handedFixture)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(run, "node_modules")); err != nil {
		t.Skip("no symbolic link", err)
	}
	script, err := filepath.Abs("../../scripts/oracle/client_handed_paths.mjs")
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
	snapshot, _ := handedIndexed(t, nil)
	nodes, _ := pageCalls(snapshot)
	named := map[string]bool{}
	compared := 0
	for key, w := range handedExpected() {
		named[w.name] = true
		if w.route == "" {
			t.Logf("%s: no link, sends %v", w.name, sent[w.name])
			continue
		}
		compared++
		paths, _ := nodes[key].Attributes["paths"].([]any)
		entry, _ := paths[0].(map[string]any)
		read := fmt.Sprint(nodes[key].Attributes["method"]) + " " + regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(fmt.Sprint(entry["template"]), "a7")
		if !slices.Equal(sent[w.name], []string{read}) {
			t.Errorf("%s: %s sends %v, Graphvein reads %s", key, w.name, sent[w.name], read)
		}
	}
	for name, requests := range sent {
		switch {
		case named[name], name == "Numbered", name == "Rest":
			t.Logf("%s sends %v", name, requests)
		case len(requests) > 0:
			t.Errorf("%s sends %v, and Graphvein reads no call", name, requests)
		}
	}
	t.Logf("handed path oracle: %d requests compared, 0 allowed to differ", compared)
}
