package effectrpc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

const fixtures = "../../../testdata/fixtures/effect-rpc"

// input reads the files of a repository into what Link gets.
func input(t *testing.T, files map[string]string) Input {
	t.Helper()
	var names []string
	var jobs []parse.Job
	in := Input{TypeScript: map[string]facts.Facts{}, Sources: map[string][]byte{}}
	for name, source := range files {
		in.Sources[name] = []byte(source)
		if strings.HasSuffix(name, ".ts") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		jobs = append(jobs, parse.Job{Language: "typescript", Source: in.Sources[name]})
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: filepath.Join(t.TempDir(), "cache")})
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		if results[i].Err != nil || results[i].SyntaxError {
			t.Fatalf("%s: %v, syntax error %v", name, results[i].Err, results[i].SyntaxError)
		}
		in.TypeScript[name] = typescript.Extract(name, in.Sources[name], results[i].Root)
	}
	in.Modules = typescript.NewModuleResolver(in.TypeScript, in.Sources)
	return in
}

func fixture(t *testing.T, project string) Input {
	t.Helper()
	files := map[string]string{}
	root := filepath.Join(fixtures, project)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return input(t, files)
}

// oracle is what scripts/oracle/effect-rpc writes about a fixture project.
type oracle struct {
	Groups map[string][]string
	Layers map[string][]struct{ Path, Handler string }
	Sends  map[string]struct {
		Sent    []string
		Failure string
	}
}

func attr(n contract.Node, name string) string {
	s, _ := n.Attributes[name].(string)
	return s
}

// TestOracle compares the claims about every fixture project with what the
// library itself does with it.
func TestOracle(t *testing.T) {
	compared := map[string]int{}
	for _, project := range []string{"v4", "v3", "beta"} {
		data, err := os.ReadFile(filepath.Join(fixtures, "oracle", project+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var want oracle
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
		in := fixture(t, project)
		nodes, edges, _ := Link(in)
		targets, inferred := map[string]string{}, map[string]bool{}
		for _, e := range edges {
			if e.Kind == "calls_procedure" {
				targets[e.Source], inferred[e.Source] = e.Target, e.Provenance == "inferred"
			}
		}

		// Groups: the evaluator's reading of every exported group.
		l := linked(in)
		for id, paths := range want.Groups {
			file, name, _ := strings.Cut(id, "#")
			v := l.resolve("src/"+file, 0, name)
			if v.kind != groupValue {
				if project == "v3" && file == "index.ts" {
					continue // A re-export: the module resolver follows it.
				}
				t.Errorf("%s %s: not read as a group", project, id)
				continue
			}
			var got []string
			for _, e := range v.group.entries {
				got = append(got, e.path)
			}
			sort.Strings(got)
			if v.group.open {
				for _, p := range got {
					if !slices.Contains(paths, p) {
						t.Errorf("%s %s: %s is not in the group %v", project, id, p, paths)
					}
				}
			} else if !reflect.DeepEqual(got, paths) {
				t.Errorf("%s %s: got %v, want %v", project, id, got, paths)
			}
			compared["groups"]++
		}

		// Handlers: the paths each layer implements.
		oneOfSeveral := map[string]bool{}
		for _, n := range nodes {
			if texts, _ := n.Attributes["assumption_texts"].([]string); n.Kind == "rpc_procedure" && len(texts) == 1 && strings.HasPrefix(texts[0], "The groups ") {
				path := attr(n, "path")
				for _, paths := range want.Layers {
					for _, p := range paths {
						oneOfSeveral[path] = oneOfSeveral[path] || p.Path == path
					}
				}
				if !oneOfSeveral[path] {
					t.Errorf("%s: no layer handles %s", project, path)
				}
			}
		}
		for id, paths := range want.Layers {
			file, name, _ := strings.Cut(id, "#")
			var got, expected []string
			for _, p := range paths {
				expected = append(expected, p.Path)
			}
			for _, p := range l.emitted {
				for _, h := range p.handlers {
					if h.layer != name || h.layerFile != "src/"+file {
						continue
					}
					if !slices.Contains(expected, h.tag) && oneOfSeveral[h.tag] {
						continue // The claim is that one of the groups has it.
					}
					got = append(got, h.tag)
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("%s %s: handlers got %v, want %v", project, id, got, expected)
			}
			compared["handler layers"]++
		}

		// Calls: a function sends each procedure a fact names, and a call
		// that is no fact names no procedure the function does not send.
		sends := map[string][]contract.Node{}
		for _, n := range nodes {
			if n.Kind == "rpc_call" {
				_, _, q, _ := contract.ParseIdentity(n.Identity)
				owner, _, _ := strings.Cut(q, ".RPC ")
				sends[strings.TrimPrefix(n.File, "src/")+"#"+owner] = append(sends[strings.TrimPrefix(n.File, "src/")+"#"+owner], n)
			}
		}
		for id, w := range want.Sends {
			if strings.Contains(id, ".test.ts") {
				continue // RpcTest answers in process.
			}
			compared["functions"]++
			for _, n := range sends[id] {
				if targets[n.Identity] == "" {
					if attr(n, "status") == "unmatched" && w.Failure == "" {
						t.Errorf("%s %s: %s is unmatched, but the library answers", project, id, n.Name)
					}
					continue
				}
				compared["linked calls"]++
				if !slices.Contains(w.Sent, attr(n, "path")) {
					t.Errorf("%s %s: %s is claimed (inferred %v), the function sends %v", project, id, attr(n, "path"), inferred[n.Identity], w.Sent)
				}
			}
			for _, path := range w.Sent {
				found := slices.ContainsFunc(sends[id], func(n contract.Node) bool { return attr(n, "path") == path && targets[n.Identity] != "" })
				if !found && !slices.Contains(unread, id) {
					t.Errorf("%s %s: sends %s without a claim", project, id, path)
				}
				if found && slices.Contains(unread, id) {
					t.Errorf("%s %s: listed as unread, but %s is claimed", project, id, path)
				}
			}
		}
	}
	t.Log(compared)
}

// unread are the fixture functions whose calls no row reads: the call stands
// in another function (callThroughProperty), or a refusal covers it.
var unread = []string{"client.ts#callUnread", "client.ts#callThroughProperty", "helpers.ts#callSpreadUnread", "helpers.ts#callUnreadText", "lists.ts#callUnsure"}

// TestEffectRPCContract keeps the code's rows, the claim table and the public
// table 1:1, and checks that a fixture reaches every row.
func TestEffectRPCContract(t *testing.T) {
	rows := func(path string) (ids, lines []string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if strings.HasPrefix(line, "| ER-") {
				ids, lines = append(ids, strings.TrimSpace(strings.Split(line, "|")[1])), append(lines, line)
			}
		}
		return ids, lines
	}
	var code []string
	for _, r := range Contract {
		code = append(code, r.ID)
	}
	claimIDs, claims := rows("../../../docs/contract/claims/effect-rpc.md")
	_, public := rows("../../../docs/extract/effect-rpc.md")
	if !reflect.DeepEqual(claimIDs, code) {
		t.Errorf("claim table rows %v, code %v", claimIDs, code)
	}
	if !reflect.DeepEqual(claims, public) {
		t.Error("the claim table and docs/extract/effect-rpc.md differ")
	}
	reached := map[string]bool{}
	SetTagHook(func(row string) {
		if !slices.Contains(code, row) {
			t.Errorf("row %s is not in the contract", row)
		}
		reached[row] = true
	})
	defer SetTagHook(nil)
	for _, project := range []string{"v4", "v3", "beta"} {
		Link(fixture(t, project))
	}
	Link(input(t, map[string]string{"groups.ts": testGroups, "tags.ts": testTags, ".repos/effect/groups.ts": testGroups, "copy/package.json": `{"name":"@effect/rpc"}`, "copy/src/groups.ts": testGroups}))
	for _, id := range code {
		if !reached[id] {
			t.Errorf("no fixture reaches row %s", id)
		}
	}
}

const (
	testGroups = `import { Rpc, RpcGroup } from "effect/rpc";
import { TAGS } from "./tags";
export const A = RpcGroup.make(Rpc.make(TAGS.save), Rpc.make("Load"));
export const B = RpcGroup.make(Rpc.make("Load"), Rpc.make("Drop"));
`
	testTags = `export const TAGS = { save: "Save", twice: "Twice" } as const;
`
	testHead = `import { Context, Effect, Layer } from "effect";
import { Rpc, RpcClient, RpcGroup } from "effect/rpc";
import { A, B } from "./groups";
import { TAGS } from "./tags";
`
)

// TestHandlers checks what handles each procedure: each source is one
// repository beside two groups; want lists "path <- handler", with the number
// of handlers when there is no single one, and "path -> function" for what a
// handler calls.
func TestHandlers(t *testing.T) {
	const head = `import { Effect, Layer } from "effect";
import { Rpc, RpcClient, RpcGroup, RpcServer } from "effect/rpc";
import { A, B } from "./groups";
import { TAGS } from "./tags";
export function one() {} export function two() {}
`
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"one group behind two prefixes", map[string]string{"main.ts": `const Crud = RpcGroup.make(Rpc.make("List"));
export const Users = Crud.prefix("users."); export const Posts = Crud.prefix("posts.");
export const u = Users.toLayer({ "users.List": one }); export const p = Posts.toLayer({ "posts.List": two });
export const s = [RpcServer.layer(Users), RpcServer.layer(Posts), u, p];`}, []string{"Drop <- 0", "posts.List <- two", "users.List <- one"}},
		{"a function that makes a group", map[string]string{"main.ts": `const crud = () => RpcGroup.make(Rpc.make("List"));
export const Users = crud().prefix("users."); export const Posts = crud().prefix("posts.");
export const u = Users.toLayer({ "users.List": one }); export const s = [RpcServer.layer(Posts), u];`}, []string{"Drop <- 0", "posts.List <- 0", "users.List <- one"}},
		{"a layer used through a namespace", map[string]string{
			"live.ts": head + `export const Live = B.toLayer({ Drop: one });`, "fake.ts": head + `export const Fake = B.toLayer({ Drop: two });`,
			"main.ts": `import * as Handlers from "./live"; import { Fake } from "./fake"; export const s = [Handlers.Live, Fake];`}, []string{"Drop <- 2"}},
		{"a layer used through a barrel", map[string]string{
			"live.ts": head + `export const Live = B.toLayer({ Drop: one });`, "fake.ts": head + `export const Fake = B.toLayer({ Drop: two });`,
			"index.ts": `export * from "./live";`, "main.ts": `import { Live } from "./index"; import { Fake } from "./fake"; export const s = [Live, Fake];`}, []string{"Drop <- 2"}},
		{"a layer that no code names", map[string]string{
			"live.ts": head + `export const Live = B.toLayer({ Drop: one });`, "fake.ts": head + `export const Fake = B.toLayer({ Drop: two });`,
			"main.ts": `import { Live } from "./live"; export const s = [Live];`}, []string{"Drop <- one"}},
		{"a spread that is not read", map[string]string{"main.ts": `export const s = B.toLayer({ Drop: one, ...overrides(config) });`}, []string{"Drop <- 0"}},
		{"an entry after a spread that is not read", map[string]string{"main.ts": `export const s = B.toLayer({ ...overrides(config), Drop: one });`}, []string{"Drop <- one"}},
		{"a computed key that is not read", map[string]string{"main.ts": `export const s = B.toLayer({ Drop: one, [name()]: two });`}, []string{"Drop <- 0"}},
		{"an object changed later", map[string]string{"main.ts": `const all = { Drop: one }; all.Drop = two; export const s = B.toLayer(all);`}, []string{"Drop <- 0"}},
		{"another layer that is not read", map[string]string{"main.ts": `const a = B.toLayer({ Drop: one }); const b = B.toLayer(make()); export const s = [a, b];`}, []string{"Drop <- 2"}},
		{"a function that makes the handler", map[string]string{"main.ts": `function guarded(denied) { return (input) => { denied(); return one(input); }; }
export const s = B.toLayer({ Drop: guarded(() => two()) });`}, []string{"Drop -> one", "Drop <- in place"}},
		{"a client made with a renamed import", map[string]string{"main.ts": `import { make as makeClient } from "effect/rpc/RpcClient";
export const f = Effect.gen(function* () { const c = yield* makeClient(B); yield* c.Drop(); });`}, []string{"Drop <- 0 rooted"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"package.json": `{"dependencies":{"effect":"4.2.1"}}`, "groups.ts": testGroups, "tags.ts": testTags}
			for name, source := range c.files {
				if name == "main.ts" && len(c.files) == 1 {
					source = head + source
				}
				files[name] = source
			}
			nodes, edges, _ := Link(input(t, files))
			last := func(identity string) string {
				_, _, q, _ := contract.ParseIdentity(identity)
				return q
			}
			var got []string
			paths := map[string]string{}
			for _, n := range nodes {
				path := attr(n, "path")
				if n.Kind != "rpc_procedure" || path != "Drop" && !strings.HasSuffix(path, "List") {
					continue
				}
				paths[n.Identity] = path
				by := "0"
				if h := attr(n, "handler"); h != "" {
					by = last(h)
				} else if n.Attributes["handler_inline"] == true {
					by = "in place"
				} else if count, ok := n.Attributes["handler_count"].(int); ok {
					by = strconv.Itoa(count)
				}
				if strings.HasPrefix(c.name, "a client") && attr(n, "status") == "rooted" {
					by += " rooted"
				}
				got = append(got, path+" <- "+by)
			}
			for _, e := range edges {
				if e.Kind == "calls" && paths[e.Source] != "" {
					got = append(got, paths[e.Source]+" -> "+last(e.Target))
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestGroupNames checks the name of a group in the assumption of a link: the
// constant or class that holds the group, not the function that builds it.
func TestGroupNames(t *testing.T) {
	const use = `export const f = Effect.gen(function* () { const c = yield* RpcClient.make(Open); yield* c.Drop(); });`
	for _, c := range []struct{ name, source, want string }{
		{"a constant", `export const Open = RpcGroup.make(...extra);`, "Open in main.ts"},
		{"a class", `export class Open extends RpcGroup.make(...extra) {}`, "Open in main.ts"},
		{"a function", `const collect = (tree) => RpcGroup.make(...values(tree)); export const Open = collect(all).middleware(Auth);`, "Open in main.ts"},
		{"a function and a class", `function collect(tree) { const group = RpcGroup.make(...values(tree)); return group; } export class Open extends collect(all) {}`, "Open in main.ts"},
		{"two functions", `const collect = () => RpcGroup.make(...extra); const again = () => collect(); export const Open = again();`, "Open in main.ts"},
		{"a function that returns a named group", `const Named = RpcGroup.make(...extra); const get = () => Named; export const Open = get();`, "Named in main.ts"},
		{"a constant named group", `const group = RpcGroup.make(...extra); const Open = group;`, "on line 5 in main.ts"},
		{"no name", `const groups = { open: RpcGroup.make(...extra) }; const Open = groups.open;`, "on line 5 in main.ts"},
	} {
		t.Run(c.name, func(t *testing.T) {
			nodes, _, _ := Link(input(t, map[string]string{"package.json": `{"dependencies":{"effect":"4.2.1"}}`, "groups.ts": testGroups, "tags.ts": testTags, "main.ts": testHead + c.source + "\n" + use}))
			var got []string
			for _, n := range nodes {
				if list, ok := n.Attributes["assumption_texts"].([]string); ok && n.Kind == "rpc_call" {
					got = append(got, list...)
				}
			}
			if want := "The group " + c.want + " is built when the code runs. The link assumes that it contains Drop, the only procedure with this name in the repository."; !reflect.DeepEqual(got, []string{want}) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// TestFilteredGroups checks which group the assumption of a handler names when
// one handlers object is registered through several groups filtered from one
// list; want has the text up to "is built" or "are built" for each procedure.
func TestFilteredGroups(t *testing.T) {
	const procedures = `import { Rpc } from "effect/rpc";
export const list = [Rpc.make("a.one"), Rpc.make("b.two"), Rpc.make("c.three")];
`
	const handlers = `
const handlers = { "a.one": () => 1, "b.two": () => 2, "c.three": () => 3 };
export const layers = [One.toLayer(handlers), Two.toLayer(handlers)];`
	const one, two, both = "group One in main.ts", "group Two in main.ts", "groups One and Two in main.ts"
	split := []string{"a.one: " + one, "b.two: " + two, "c.three: " + two}
	for _, c := range []struct {
		name, source string
		want         []string
	}{
		{"prefixes of a list", `const PREFIXES = ["a"] as const;
const isOne = (rpc: X): rpc is Y => PREFIXES.some((prefix) => rpc._tag.startsWith(` + "`${prefix}.`" + `));
const isTwo = (rpc) => !isOne(rpc);
const One = RpcGroup.make(...list.filter(isOne)); const Two = RpcGroup.make(...list.filter(isTwo));`, split},
		{"a filter of a filtered list", `const DONE = new Set<string>(["c.three"]); const rest = list.filter((rpc) => !DONE.has(rpc._tag));
const One = RpcGroup.make(...rest.filter((rpc) => rpc._tag === "a.one")); const Two = RpcGroup.make(...list.filter(({ _tag }) => _tag !== "a.one"));`, split},
		{"names in a list with a spread", `const FIRST = ["a.one"]; const NAMES = [...FIRST, "x.y"]; const One = RpcGroup.make(...list.filter((rpc) => NAMES.includes(rpc._tag)));
const Two = RpcGroup.make(...list.filter((rpc) => { return !NAMES.includes(rpc._tag) && (rpc._tag as string) !== other; }));`, []string{"a.one: " + one, "b.two: " + two, "c.three: " + two}},
		{"or", `const One = RpcGroup.make(...list.filter((r) => r._tag.startsWith("a.") || r._tag === "z")); const Two = RpcGroup.make(...list.filter((r) => r._tag.startsWith("b.") || r._tag.endsWith("three")));`, split},
		{"a condition that is not read", `const One = RpcGroup.make(...list.filter((rpc) => allowed(rpc))); const Two = RpcGroup.make(...list.filter((rpc) => !allowed(rpc)));`,
			[]string{"a.one: " + both, "b.two: " + both, "c.three: " + both}},
		{"a list that is changed", `const NAMES = ["a.one"]; NAMES.push(more); const One = RpcGroup.make(...list.filter((rpc) => NAMES.includes(rpc._tag))); const Two = RpcGroup.make(...list.filter((rpc) => rpc._tag !== "a.one"));`,
			[]string{"a.one: " + one, "b.two: " + both, "c.three: " + both}},
		{"a filtered list that is changed", `const some = list.filter((rpc) => rpc._tag === "a.one"); some.push(...more); const One = RpcGroup.make(...some); const Two = RpcGroup.make(...list.filter((rpc) => rpc._tag !== "a.one"));`,
			[]string{"a.one: " + one, "b.two: " + both, "c.three: " + both}},
		{"another part that is not read", `const One = RpcGroup.make(...list.filter((rpc) => rpc._tag === "a.one"), ...more); const Two = RpcGroup.make(...list.filter((rpc) => rpc._tag !== "a.one"));`,
			[]string{"a.one: " + one, "b.two: " + both, "c.three: " + both}},
		{"several returns", `const One = RpcGroup.make(...list.filter((rpc) => { if (all) return true; return rpc._tag === "a.one"; })); const Two = RpcGroup.make(...list.filter((rpc) => rpc._tag !== "a.one"));`,
			[]string{"a.one: " + one, "b.two: " + both, "c.three: " + both}},
		{"a property that is not the tag", `const One = RpcGroup.make(...list.filter((rpc) => rpc.key === "a.one")); const Two = RpcGroup.make(...list.filter((rpc) => rpc._tag !== "a.one"));`,
			[]string{"a.one: " + one, "b.two: " + both, "c.three: " + both}},
	} {
		t.Run(c.name, func(t *testing.T) {
			nodes, _, _ := Link(input(t, map[string]string{"package.json": `{"dependencies":{"effect":"4.2.1"}}`, "list.ts": procedures,
				"main.ts": "import { RpcGroup } from \"effect/rpc\";\nimport { list } from \"./list\";\n" + c.source + handlers}))
			var got []string
			for _, n := range nodes {
				if n.Kind == "rpc_procedure" {
					texts, _ := n.Attributes["assumption_texts"].([]string)
					text := strings.Join(texts, " ")
					text, _, _ = strings.Cut(strings.TrimPrefix(text, "The "), " is built")
					text, _, _ = strings.Cut(text, " are built")
					got = append(got, attr(n, "path")+": "+text)
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestConfidence keeps the bands of the inferred links and the table of
// docs/extract/effect-rpc.md the same, and follows the rule of ADR 0103.
func TestConfidence(t *testing.T) {
	g, h := holder{"One", "a.ts"}, holder{"Two", "a.ts"}
	cases := []struct {
		row  string
		on   []assumption
		want float64
	}{
		{"`effect_rpc_tag`, one group built when the code runs", []assumption{assumeOpenGroup("x", g)}, 0.6},
		{"`effect_rpc_tag`, a client that was not found", []assumption{assumeHelper("x", "f")}, 0.6},
		{"`effect_rpc_tag`, one of several groups", []assumption{assumeOpenGroup("x", g, h)}, 0.3},
		{"`effect_rpc_type_group`", []assumption{assumeType(&group{name: "One", file: "a.ts"})}, 0.3},
		{"`effect_rpc_condition`", []assumption{assumeCondition("x", "f")}, 0.3},
		{"`effect_rpc_group_part`", []assumption{assumePart("x", "One", "a.ts")}, 0.3},
		{"`effect_rpc_service`", []assumption{assumeService("S", "a.ts:1", "b.ts:2")}, 0.3},
	}
	data, err := os.ReadFile("../../../docs/extract/effect-rpc.md")
	if err != nil {
		t.Fatal(err)
	}
	docs := strings.ReplaceAll(string(data), "\r\n", "\n")
	for _, c := range cases {
		if got := confidence(c.on); got != c.want {
			t.Errorf("%s: confidence %v, want %v", c.row, got, c.want)
		}
		j, held := evidence[c.on[0].basis()], "-"
		if j.claims > 0 {
			held = strconv.Itoa(j.correct)
		}
		if row := "| " + c.row + " | " + strconv.Itoa(j.claims) + " | " + held + " | " + strconv.Itoa(j.things) + " | " + strconv.FormatFloat(c.want, 'g', -1, 64) + " |\n"; !strings.Contains(docs, row) {
			t.Errorf("docs/extract/effect-rpc.md has no row %q", row)
		}
	}
	if got := confidence([]assumption{assumeOpenGroup("x", g), assumeHelper("x", "f")}); got != 0.3 {
		t.Errorf("two assumptions: confidence %v, want 0.3", got)
	}
}

// TestCopies: a copy of another repository gives no records, and its
// definitions make no tag ambiguous.
func TestCopies(t *testing.T) {
	main := testHead + `const run = (session, tag) => session.client[tag]();
export const f = () => run(x, TAGS.save);`
	nodes, edges, _ := Link(input(t, map[string]string{"groups.ts": testGroups, "tags.ts": testTags, "main.ts": main,
		".repos/other/groups.ts": testGroups, ".repos/other/tags.ts": testTags, ".repos/other/main.ts": main,
		"copy/package.json": `{"name":"effect"}`, "copy/src/groups.ts": testGroups, "copy/src/tags.ts": testTags}))
	linked := 0
	for _, n := range nodes {
		if n.File != "groups.ts" && n.File != "main.ts" {
			t.Errorf("a record of a copy: %s", n.Identity)
		}
	}
	for _, e := range edges {
		if e.Kind == "calls_procedure" {
			linked++
		}
	}
	if linked != 1 {
		t.Errorf("%d links, want 1", linked)
	}
}

// TestForms checks single forms: each source is one file beside two groups;
// want lists its calls as "path status target", an inferred link with "?".
func TestForms(t *testing.T) {
	for _, c := range []struct {
		name, source string
		want         []string
	}{
		{"a client that may be replaced", `export const f = Effect.gen(function* () { let c = yield* RpcClient.make(A); c = other; yield* c.Load(); });`, nil},
		{"the same name in two groups", `export const f = Effect.gen(function* () { const c = yield* RpcClient.make(B); yield* c.Load(); });`, []string{"Load linked B.PROCEDURE Load"}},
		{"a module of another package", `import { RpcClient as Other } from "@other/rpc";
export const f = Effect.gen(function* () { const c = yield* Other.make(A); yield* c.Load(); });`, nil},
		{"a callback that gets two clients", `const both = (run) => Effect.gen(function* () { const a = yield* RpcClient.make(A); const b = yield* RpcClient.make(B); run(a); run(b); });
export const f = () => both((c) => c.Load());`, nil},
		{"a step that changes the value", `export const f = Effect.gen(function* () { const c = yield* RpcClient.make(A).pipe(Effect.map((x) => wrap(x))); yield* c.Load(); });`, nil},
		{"a service that is an object", `class Api extends Context.Service<Api, unknown>()("Api") {}
export const live = Layer.effect(Api, Effect.gen(function* () { const rpc = yield* RpcClient.make(A); return Api.of({ rpc, request: (tag, payload) => rpc[tag](payload) }); }));
export const f = Effect.gen(function* () { const api = yield* Api; yield* api.rpc.Load(); yield* api.request(TAGS.save); });`,
			[]string{"Load linked A.PROCEDURE Load", "Save linked A.PROCEDURE Save"}},
		{"two services with one name of member", `class One extends Context.Service<One, unknown>()("One") {}
class Two extends Context.Service<Two, unknown>()("Two") {}
export const one = Layer.effect(One, RpcClient.make(A)); export const two = Layer.effect(Two, RpcClient.make(B));
export const f = Effect.gen(function* () { const c = yield* Two; yield* c.Load(); });`, []string{"Load linked B.PROCEDURE Load"}},
		{"implementations that disagree", `class Api extends Context.Service<Api, unknown>()("Api") {}
export const one = Layer.effect(Api, RpcClient.make(A)); export const two = Layer.effect(Api, RpcClient.make(B));
export const f = Effect.gen(function* () { const c = yield* Api; yield* c.Load(); });`, nil},
		{"a written parameter", `const send = Effect.fn("send")(function* (tag) { const c = yield* RpcClient.make(A); tag = "Load"; yield* c[tag](); });
export const f = () => send(TAGS.save);`, []string{" dynamic"}},
		{"a table of functions", `const table = { Save: () => 1 };
const run = (tag) => table[tag]();
const lookup = (tables, tag) => tables[tag]();
export const f = () => [run(TAGS.save), lookup(x, TAGS.save)];`, nil},
		{"a client that is not read", `const run = (session, tag) => session.client[tag]();
export const f = () => run(x, TAGS.save);
export const g = () => run(x, "Save");`, []string{"Save linked A.PROCEDURE Save ?"}},
		{"a name defined twice", `export const C = RpcGroup.make(...[Rpc.make(TAGS.twice)]); export const D = RpcGroup.make(Rpc.make(TAGS.twice));
const run = (session, tag) => session.client[tag]();
export const f = () => run(x, TAGS.twice);
export const g = Effect.gen(function* () { const c = yield* RpcClient.make(C); yield* c.Twice(); });`, []string{"Twice server_unproven"}},
		{"an option that replaces the request", `const send = (tag) => Effect.gen(function* () { const c = yield* RpcClient.make(A); yield* c[tag](); });
const command = (o) => o.execute?.() ?? send(o.tag);
export const f = () => command({ tag: TAGS.save });
export const g = () => command({ tag: TAGS.save, execute: () => 1 });
export const h = (more) => command({ tag: TAGS.save, ...more });`, []string{"Save linked A.PROCEDURE Save"}},
		{"an option that replaces the request beside a spread", `const send = (tag) => Effect.gen(function* () { const c = yield* RpcClient.make(A); yield* c[tag](); });
const family = (o) => make({ label: o.label, execute: (input) => o.execute?.(input) ?? send(o.tag) });
export const f = (more) => family({ ...(more === undefined ? {} : { onAnswer: more }), tag: TAGS.save, execute: () => send("Load") });
export const g = (more) => family({ tag: TAGS.save, execute: () => 1, ...(more ? { onAnswer: more } : {}) });
export const h = (more) => family({ ...(more ? { onAnswer: more } : {}), tag: TAGS.save });
export const i = () => family({ tag: TAGS.save, execute(input) { return 1; } });
export const j = (execute) => family({ tag: TAGS.save, execute });
export const k = () => family({ tag: TAGS.save, "execute": () => 1 });`, []string{"Load linked A.PROCEDURE Load", "Save linked A.PROCEDURE Save"}},
		{"four functions on the way", `const f0 = (tag) => Effect.gen(function* () { const c = yield* RpcClient.make(A); yield* c[tag](); });
const f1 = (tag) => f0(tag); const f2 = (o) => f1(o.tag); const f3 = (o) => f2(o); const f4 = (t) => f3({ tag: t });
export const f = () => f4(TAGS.save);`, []string{"Save linked A.PROCEDURE Save"}},
		{"an earlier return", `const send = (tag) => Effect.gen(function* () { const c = yield* RpcClient.make(A); if (skip) return 1; return yield* c[tag](); });
export const f = () => send(TAGS.save);`, []string{"Save linked A.PROCEDURE Save ?"}},
		{"an effect kept for later", `export const f = Effect.gen(function* () { const once = yield* Effect.cached(RpcClient.make(A)); const c = yield* once; yield* c.Load(); });
export const g = Effect.gen(function* () { const c = yield* RpcClient.make(A).pipe(Effect.cached); yield* c.Load(); });`, []string{"Load linked A.PROCEDURE Load"}},
		{"another implementation of a service", `class Api extends Context.Service<Api, unknown>()("Api") {}
export const live = Layer.effect(Api, RpcClient.make(A)); export const memory = Layer.succeed(Api, inMemory);
export const f = Effect.gen(function* () { const c = yield* Api; yield* c.Load(); });`, []string{"Load linked A.PROCEDURE Load ?"}},
		{"another implementation of a service that is an object", `class Api extends Context.Service<Api, unknown>()("Api") {}
export const live = Layer.effect(Api, Effect.gen(function* () { const rpc = yield* RpcClient.make(A); return { rpc, request: (tag) => rpc[tag]() }; }));
export const memory = Layer.sync(Api, () => ({ request: fake }));
export const f = Effect.gen(function* () { const api = yield* Api; yield* api.rpc.Load(); yield* api.request(TAGS.save); });`, []string{"Load linked A.PROCEDURE Load ?", "Save linked A.PROCEDURE Save ?"}},
		{"a method handed on under another name", `class Api extends Context.Service<Api, unknown>()("Api") {}
export const live = Layer.effect(Api, Effect.gen(function* () { const rpc = yield* RpcClient.make(A); return { fetchAll: rpc.Load }; }));
export const f = Effect.gen(function* () { const api = yield* Api; yield* api.fetchAll(); });`, []string{"Load linked A.PROCEDURE Load"}},
		{"typeof a name of the function", `const group = A;
export function f(group: unknown, c: RpcClient.FromGroup<typeof group, never>) { return c.Load(); }
export function g(c: RpcClient.FromGroup<typeof group, never>) { return c.Load(); }`, []string{"Load linked A.PROCEDURE Load ?"}},
		{"a declared type beside the value", `const make = RpcClient.make(A);
export const f = Effect.gen(function* () { const c: RpcClient.FromGroup<typeof A, never> = yield* make; yield* c.Load(); });`, []string{"Load linked A.PROCEDURE Load"}},
		{"a declared type of another value", `export const f = Effect.gen(function* () { const c: RpcClient.FromGroup<typeof A, never> = yield* somewhere(); yield* c.Load(); });`, []string{"Load linked A.PROCEDURE Load ?"}},
		{"a property of a declared type", `interface Session { readonly client: RpcClient.FromGroup<typeof A, never>; }
export const f = (s: Session) => s.client.Load();`, []string{"Load linked A.PROCEDURE Load ?"}},
		{"a property of a declared type beside the value", `interface Session { readonly client: RpcClient.FromGroup<typeof A, never>; }
export const f = Effect.gen(function* () { const client = yield* RpcClient.make(A); const s: Session = { client }; yield* s.client.Load(); });`, []string{"Load linked A.PROCEDURE Load"}},
		{"a callback whose parameter has a declared type", `type Client = Effect.Success<ReturnType<typeof make>>; const make = () => RpcClient.make(A);
function known(run: (client: Client) => unknown) { return make().pipe(Effect.flatMap(run)); }
function typed(run: (client: Client) => unknown) { return elsewhere(run); }
export const f = () => known((c) => c.Load());
export const g = () => typed((c) => c.Save());`, []string{"Load linked A.PROCEDURE Load", "Save linked A.PROCEDURE Save ?"}},
		{"a service that only its type describes", `class Api extends Context.Service<Api, RpcClient.FromGroup<typeof A, never>>()("Api") {}
export const f = Effect.gen(function* () { const c = yield* Api; yield* c.Load(); });`, []string{"Load linked A.PROCEDURE Load ?"}},
		{"a function of a client with a declared type", `interface Session { readonly client: RpcClient.FromGroup<typeof A, never>; }
const run = (s: Session, tag) => s.client[tag]();
export const f = (s: Session) => run(s, TAGS.save);`, []string{"Save linked A.PROCEDURE Save ?"}},

		{"a type name of the function", `type Client = RpcClient.FromGroup<typeof A, never>;
export function f() { type Client = Other; const c: Client = other; return c.Load(); }`, nil},
		{"a procedure before and after an unread part", `export const Open = RpcGroup.make(Rpc.make("Load"), ...extra, Rpc.make("Late"));
export const f = Effect.gen(function* () { const c = yield* RpcClient.make(Open); yield* c.Load(); yield* c.Late(); });`, []string{"Late linked Open.PROCEDURE Late", "Load linked Open.PROCEDURE Load ?"}},
		{"a prefix of the procedure in an open group", `export const Other = RpcGroup.make(Rpc.make("a.List"));
export const Open = RpcGroup.make(Rpc.make("List").prefix("a."), ...extra);
export const f = Effect.gen(function* () { const c = yield* RpcClient.make(Open); yield* c["a.List"](); });`, []string{"a.List linked Open.PROCEDURE a.List ?"}},
		{"a tag taken out and put back", `export const Open = RpcGroup.make(...extra).omit("Drop");
export const Back = Open.add(Rpc.make("Drop"));
export const f = Effect.gen(function* () { const c = yield* RpcClient.make(Open); yield* c.Drop(); const b = yield* RpcClient.make(Back); yield* b.Drop(); });`,
			[]string{"Drop linked Back.PROCEDURE Drop", "Drop server_unproven"}},
		{"a request class in a group", `export const Open = RpcGroup.make(Rpc.fromTaggedRequest(Drop));
export const f = Effect.gen(function* () { const c = yield* RpcClient.make(Open); yield* c.Drop(); });`, []string{"Drop server_unproven"}},
		{"a shadowed name", `const c = 1;
export const f = Effect.gen(function* () { const c = yield* RpcClient.make(A); yield* c.Load(); { const c = other; c.Load(); } });`, []string{"Load linked A.PROCEDURE Load"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			nodes, edges, _ := Link(input(t, map[string]string{"package.json": `{"dependencies":{"effect":"4.2.1"}}`, "groups.ts": testGroups, "tags.ts": testTags, "main.ts": testHead + c.source}))
			links := map[string]string{}
			for _, e := range edges {
				if e.Kind == "calls_procedure" {
					_, _, q, _ := contract.ParseIdentity(e.Target)
					links[e.Source] = " " + q
					if e.Provenance == "inferred" {
						links[e.Source] += " ?"
					}
				}
			}
			var got []string
			for _, n := range nodes {
				if n.Kind == "rpc_call" {
					got = append(got, attr(n, "path")+" "+attr(n, "status")+links[n.Identity])
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
