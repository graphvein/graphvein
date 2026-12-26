package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// fetchInitFixture is the fixture of the fetch init identifier rows.
const fetchInitFixture = "../../testdata/fixtures/fetch-init-identifier"

// fetchInitExpected is the expected outcome of every fixture call: its
// row, method attribute ("" for none), status and edge target ("" for
// none), independent of the golden. Every link is exact at 0.9.
func fetchInitExpected() map[string]clientPrecisionWant {
	route := func(method string) string { return "route:backend.ts#" + method + "%20%2Ft085-items" }
	linked := func(row, method string) clientPrecisionWant {
		return clientPrecisionWant{row, method, "linked", route(method), 0.9}
	}
	dynamic := func(row string) clientPrecisionWant {
		return clientPrecisionWant{row: row, status: "dynamic"}
	}
	return map[string]clientPrecisionWant{
		// FI-1: module consts read as an inline init (own entries and
		// proven spreads; no or undefined method is GET; CP-2 casing; a
		// null body with GET; member reads and spreads are no escape; a
		// call in a function may precede the declaration).
		"module.ts:12": linked("FI-1", "POST"),
		"module.ts:13": linked("FI-1", "PATCH"),
		"module.ts:14": linked("FI-1", "DELETE"),
		"module.ts:15": linked("FI-1", "GET"),
		"module.ts:16": linked("FI-1", "GET"),
		"module.ts:17": linked("FI-1", "PUT"),
		"module.ts:18": linked("FI-1", "DELETE"),
		"module.ts:19": linked("FI-1", "GET"),
		"module.ts:20": linked("FI-1", "POST"),
		"module.ts:21": linked("FI-1", "PUT"),
		// FI-D: the existing rules.
		"module.ts:24": linked("FI-D", "PATCH"),
		"module.ts:25": linked("FI-D", "POST"),
		"module.ts:26": linked("FI-D", "GET"),
		"module.ts:27": dynamic("FI-D"),
		// FI-1 refusals: imported, let, two declarators, a conditional
		// initializer, __proto__, a method, an arrow, a getter, a body with
		// GET or HEAD (own or spread), a top-level call before the
		// declaration.
		"refused.ts:26": dynamic("FI-1"),
		"refused.ts:27": dynamic("FI-1"),
		"refused.ts:28": dynamic("FI-1"),
		"refused.ts:29": dynamic("FI-1"),
		"refused.ts:37": dynamic("FI-1"),
		"refused.ts:38": dynamic("FI-1"),
		"refused.ts:39": dynamic("FI-1"),
		"refused.ts:40": dynamic("FI-1"),
		"refused.ts:41": dynamic("FI-1"),
		"refused.ts:42": dynamic("FI-1"),
		"refused.ts:43": dynamic("FI-1"),
		"refused.ts:44": dynamic("FI-1"),
		"tdz.ts:2":      dynamic("FI-1"),
		// FI-3: exported (two forms), written, Object.assign, passed to a
		// call, aliased, written in a closure after the call.
		"refused.ts:30": dynamic("FI-3"),
		"refused.ts:31": dynamic("FI-3"),
		"refused.ts:32": dynamic("FI-3"),
		"refused.ts:33": dynamic("FI-3"),
		"refused.ts:34": dynamic("FI-3"),
		"refused.ts:35": dynamic("FI-3"),
		"refused.ts:36": dynamic("FI-3"),
		// FI-2: a local const (the owncast shape), a block const, an
		// enclosing function's const read in an arrow, a shadowing const;
		// refused: a shadowing parameter or let, a declaration after the
		// call, a sibling scope.
		"local.ts:4":  linked("FI-2", "POST"),
		"local.ts:10": linked("FI-2", "DELETE"),
		"local.ts:16": linked("FI-2", "PATCH"),
		"local.ts:19": linked("FI-2", "PUT"),
		"local.ts:20": dynamic("FI-2"),
		"local.ts:21": dynamic("FI-2"),
		"local.ts:22": dynamic("FI-2"),
		"local.ts:23": dynamic("FI-2"),
		// A pattern name shadows the module const (row CP-7, T093):
		// destructured, arrow, renamed, rest, array, for-of head, catch.
		"local.ts:25": dynamic("FI-2"),
		"local.ts:26": dynamic("FI-2"),
		"local.ts:27": dynamic("FI-2"),
		"local.ts:28": dynamic("FI-2"),
		"local.ts:29": dynamic("FI-2"),
		"local.ts:30": dynamic("FI-2"),
		"local.ts:31": dynamic("FI-2"),
		// FI-4: a wrapper's options stay the object-literal rule; a const
		// identifier argument stays unknown. A function whose own fetch has
		// a local init identifier is no wrapper: its request (URL a
		// parameter) reads the init under FI-2 and its invocation adds
		// nothing.
		"wrappers.ts:2": {row: "FI-4", status: "wrapper"},
		"wrappers.ts:4": dynamic("FI-4"),
		"wrappers.ts:5": linked("FI-4", "DELETE"),
		// Its caller gives the path (row HP-1).
		"wrappers.ts:6": {row: "FI-2", method: "DELETE", status: "wrapper"},
		"wrappers.ts:7": linked("FI-2", "DELETE"),
		// FI-5 (T096): an inline or wrapper init with GET or HEAD and a
		// body not proven null or undefined.
		"inline.ts:3":  {row: "FI-5", status: "wrapper"},
		"inline.ts:4":  dynamic("FI-5"),
		"inline.ts:5":  dynamic("FI-5"),
		"inline.ts:6":  dynamic("FI-5"),
		"inline.ts:7":  dynamic("FI-5"),
		"inline.ts:8":  linked("FI-5", "GET"),
		"inline.ts:9":  linked("FI-5", "GET"),
		"inline.ts:10": linked("FI-5", "POST"),
		"inline.ts:11": dynamic("FI-5"),
		"inline.ts:12": linked("FI-5", "GET"),
		// FI-6 to FI-14 (T096): init members that make the Request
		// constructor throw (or never send); FI-D: members no row names.
		"members.ts:6":  linked("FI-6", "POST"),
		"members.ts:7":  linked("FI-6", "POST"),
		"members.ts:8":  dynamic("FI-6"),
		"members.ts:9":  dynamic("FI-6"),
		"members.ts:10": linked("FI-7", "POST"),
		"members.ts:11": linked("FI-7", "POST"),
		"members.ts:12": dynamic("FI-7"),
		"members.ts:13": dynamic("FI-7"),
		"members.ts:14": dynamic("FI-7"),
		"members.ts:15": dynamic("FI-7"),
		"members.ts:16": dynamic("FI-7"),
		"members.ts:17": linked("FI-8", "POST"),
		"members.ts:18": dynamic("FI-8"),
		"members.ts:19": linked("FI-8", "POST"),
		"members.ts:20": dynamic("FI-8"),
		"members.ts:21": linked("FI-8", "POST"),
		"members.ts:22": dynamic("FI-8"),
		"members.ts:23": linked("FI-8", "POST"),
		"members.ts:24": dynamic("FI-8"),
		"members.ts:25": linked("FI-9", "POST"),
		"members.ts:26": dynamic("FI-9"),
		"members.ts:27": dynamic("FI-9"),
		"members.ts:28": dynamic("FI-9"),
		"members.ts:29": linked("FI-10", "POST"),
		"members.ts:30": linked("FI-10", "POST"),
		"members.ts:31": dynamic("FI-10"),
		"members.ts:32": dynamic("FI-10"),
		"members.ts:33": linked("FI-11", "POST"),
		"members.ts:34": linked("FI-11", "POST"),
		"members.ts:35": linked("FI-11", "POST"),
		"members.ts:36": linked("FI-11", "POST"),
		"members.ts:37": linked("FI-11", "POST"),
		"members.ts:38": linked("FI-11", "POST"),
		"members.ts:39": dynamic("FI-11"),
		"members.ts:40": dynamic("FI-11"),
		"members.ts:41": linked("FI-11", "POST"),
		"members.ts:42": dynamic("FI-11"),
		"members.ts:43": dynamic("FI-11"),
		"members.ts:44": dynamic("FI-11"),
		"members.ts:45": linked("FI-12", "POST"),
		"members.ts:46": dynamic("FI-12"),
		"members.ts:47": linked("FI-13", "POST"),
		"members.ts:48": linked("FI-13", "POST"),
		"members.ts:49": dynamic("FI-13"),
		"members.ts:50": dynamic("FI-13"),
		"members.ts:51": dynamic("FI-13"),
		"members.ts:52": dynamic("FI-13"),
		"members.ts:53": linked("FI-13", "POST"),
		"members.ts:54": linked("FI-13", "POST"),
		"members.ts:55": dynamic("FI-13"),
		"members.ts:56": linked("FI-14", "POST"),
		"members.ts:57": linked("FI-14", "POST"),
		"members.ts:58": linked("FI-14", "POST"),
		"members.ts:59": linked("FI-14", "POST"),
		"members.ts:60": dynamic("FI-6"),
		"members.ts:61": linked("FI-D", "POST"),
		// FI-11 through two wrappers: the inner wrapper's JSON.stringify
		// is resolved in its own file when frozen.
		"members.ts:64": {row: "FI-11", status: "wrapper"},
		"members.ts:65": {row: "FI-11", method: "POST", status: "wrapper"},
		"members.ts:66": linked("FI-11", "POST"),
		// FI-14 (Revision 2): a signal proven no AbortSignal, null or
		// undefined throws on every run; any other value keeps the claim.
		"members.ts:67": dynamic("FI-14"),
		"members.ts:68": dynamic("FI-14"),
		"members.ts:69": dynamic("FI-14"),
		"members.ts:70": dynamic("FI-14"),
		// FI-15 (T111): a block `let` that nothing in its block writes is
		// read as a const by rows FI-11 and FI-13; refused: a write after
		// the call, in a closure, in a nested block, in a hoisted
		// function, two declarators, a top-level `let`, eval, with.
		"lets.ts:5":      linked("FI-15", "PUT"),
		"lets.ts:9":      linked("FI-15", "POST"),
		"lets.ts:13":     dynamic("FI-15"),
		"lets.ts:21":     dynamic("FI-15"),
		"lets.ts:26":     dynamic("FI-15"),
		"lets.ts:31":     dynamic("FI-15"),
		"lets.ts:36":     dynamic("FI-15"),
		"lets.ts:38":     dynamic("FI-15"),
		"lets-eval.ts:5": dynamic("FI-15"),
		"lets-with.js:5": dynamic("FI-15"),
		// FI-16 (T111): a wrapper's init member read in the wrapper's own
		// file as the set of values a direct fetch there proves (an
		// imported helper, two wrapper levels, an imported const);
		// refused: a helper with an unknown branch or a bad value, a
		// member reading a parameter. ":7" is the direct-fetch control.
		"wrapper-members.ts:3":  {row: "FI-16", method: "POST", status: "wrapper"},
		"wrapper-members.ts:4":  linked("FI-16", "POST"),
		"wrapper-members.ts:5":  {row: "FI-16", method: "POST", status: "wrapper"},
		"wrapper-members.ts:6":  linked("FI-16", "POST"),
		"wrapper-members.ts:7":  linked("FI-8", "POST"),
		"wrapper-members.ts:8":  {row: "FI-16", status: "wrapper"},
		"wrapper-members.ts:9":  linked("FI-16", "POST"),
		"wrapper-members.ts:10": {row: "FI-16", status: "wrapper"},
		"wrapper-members.ts:11": dynamic("FI-16"),
		"wrapper-members.ts:12": {row: "FI-16", status: "wrapper"},
		"wrapper-members.ts:13": dynamic("FI-16"),
		"wrapper-members.ts:14": {row: "FI-16", status: "wrapper"},
		"wrapper-members.ts:15": dynamic("FI-16"),
		// Row CP-1's guard for the bound values rows FI-11, FI-13 and
		// FI-15 read (T111 Revision 1): a member write, Object.assign,
		// passed to a call, an alias, an export or a member call refuse a
		// bound object (`let` and `const`); a member read and a fetch init
		// property value do not, nor any reference of a primitive value.
		// Refused as before: a `var`, a `let` without an initializer, a
		// `let` in a `switch` case.
		"escapes.ts:5":  dynamic("FI-15"),
		"escapes.ts:6":  dynamic("FI-15"),
		"escapes.ts:7":  dynamic("FI-15"),
		"escapes.ts:8":  dynamic("FI-15"),
		"escapes.ts:9":  dynamic("FI-15"),
		"escapes.ts:10": dynamic("FI-13"),
		"escapes.ts:11": dynamic("FI-13"),
		"escapes.ts:12": dynamic("FI-13"),
		"escapes.ts:13": dynamic("FI-13"),
		"escapes.ts:14": dynamic("FI-11"),
		"escapes.ts:15": dynamic("FI-11"),
		"escapes.ts:16": dynamic("FI-13"),
		"escapes.ts:17": dynamic("FI-13"),
		"escapes.ts:18": linked("FI-13", "POST"),
		"escapes.ts:19": linked("FI-13", "POST"),
		"escapes.ts:20": linked("FI-11", "PUT"),
		"escapes.ts:21": linked("FI-15", "PUT"),
		"escapes.ts:22": dynamic("FI-15"),
		"escapes.ts:23": dynamic("FI-15"),
		"escapes.ts:24": dynamic("FI-15"),
		// A `new FormData()` body with `form.append(…)`: refused in
		// Revision 1 (a member call row CP-1 does not admit), admitted by
		// row FI-17 since Revision 2.
		"escapes.ts:25": linked("FI-17", "POST"),
		// FI-17 (T111 Part B Revision 2): a `new FormData()` or `new
		// URLSearchParams()` body whose other references are only
		// two-argument append/set and one-argument delete statements
		// (const and FI-15 let, after the fetch, in a closure's statement,
		// without parentheses, a module const, a shorthand body).
		"mutators.ts:6":  linked("FI-17", "POST"),
		"mutators.ts:7":  linked("FI-17", "PUT"),
		"mutators.ts:8":  linked("FI-17", "PATCH"),
		"mutators.ts:9":  linked("FI-17", "DELETE"),
		"mutators.ts:10": linked("FI-17", "POST"),
		"mutators.ts:11": linked("FI-17", "PUT"),
		"mutators.ts:12": linked("FI-17", "POST"),
		"mutators.ts:13": linked("FI-17", "POST"),
		"mutators.ts:14": linked("FI-17", "POST"),
		// FI-17 refusals: Headers with set (row FI-13), three-argument
		// append (non-Blob and Blob), an alias, passed to a call, a
		// prototype replaced, a member write, a constructor argument, a
		// two-argument delete, an optional call, an arrow expression
		// body, a spread argument, an export, a body stored in an init
		// object; with GET the body refuses (row FI-5).
		"mutators.ts:15": dynamic("FI-13"),
		"mutators.ts:16": dynamic("FI-11"),
		// T111 Part B Revision 3: a three-argument append with a direct
		// new Blob(...) (row FI-17), a body stored in an init object
		// (row FI-18).
		"mutators.ts:17":       linked("FI-17", "POST"),
		"mutators.ts:18":       dynamic("FI-11"),
		"mutators.ts:19":       dynamic("FI-11"),
		"mutators.ts:20":       dynamic("FI-11"),
		"mutators.ts:21":       dynamic("FI-11"),
		"mutators.ts:22":       dynamic("FI-11"),
		"mutators.ts:23":       dynamic("FI-11"),
		"mutators.ts:24":       dynamic("FI-11"),
		"mutators.ts:25":       dynamic("FI-11"),
		"mutators.ts:26":       dynamic("FI-11"),
		"mutators.ts:27":       dynamic("FI-5"),
		"mutators.ts:28":       dynamic("FI-11"),
		"mutators.ts:29":       linked("FI-18", "POST"),
		"mutators-shadow.ts:3": dynamic("FI-11"),
		// Rows FI-17 and FI-18 (T111 Part B Revision 3): three-argument
		// append/set with a direct new Blob/new File on a FormData
		// (module const, before a delete, an undefined name), bodies
		// read through a const init object (inline-filled, shorthand,
		// unfilled, a FI-15 let body, a type assertion, a module init
		// object).
		"init-bodies.ts:8":  linked("FI-17", "POST"),
		"init-bodies.ts:9":  linked("FI-17", "PUT"),
		"init-bodies.ts:10": linked("FI-17", "PATCH"),
		"init-bodies.ts:11": linked("FI-18", "POST"),
		"init-bodies.ts:12": linked("FI-18", "PUT"),
		"init-bodies.ts:13": linked("FI-18", "POST"),
		"init-bodies.ts:14": linked("FI-18", "DELETE"),
		"init-bodies.ts:15": linked("FI-18", "PATCH"),
		"init-bodies.ts:16": linked("FI-18", "POST"),
		// Refused near misses: a Blob in a variable, new Blob with a
		// spread, URLSearchParams with three arguments, a string value
		// (the mutator throws), an exported init object (FI-3), a
		// written or passed init object (FI-3), the body read from the
		// init object, a spread of it, a let init object (FI-2), a body
		// with another reference, a nested init object (FI-D), the form
		// under another key (FI-13), GET with the body (FI-1), a Blob
		// bound in the file.
		"init-bodies.ts:17": dynamic("FI-11"),
		"init-bodies.ts:18": dynamic("FI-11"),
		"init-bodies.ts:19": dynamic("FI-11"),
		"init-bodies.ts:20": dynamic("FI-11"),
		"init-bodies.ts:21": dynamic("FI-3"),
		"init-bodies.ts:22": dynamic("FI-3"),
		"init-bodies.ts:23": dynamic("FI-3"),
		"init-bodies.ts:24": dynamic("FI-11"),
		"init-bodies.ts:25": dynamic("FI-11"),
		"init-bodies.ts:26": dynamic("FI-2"),
		"init-bodies.ts:27": dynamic("FI-11"),
		"init-bodies.ts:28": dynamic("FI-D"),
		"init-bodies.ts:29": dynamic("FI-13"),
		"init-bodies.ts:30": dynamic("FI-1"),
		"blob-shadow.ts:3":  dynamic("FI-11"),
		// T111 Revision 4 (V-1): a named function or class expression
		// binds its own name inside itself (FormData through row FI-17,
		// URLSearchParams through row FI-18, a class expression FormData,
		// JSON, Headers, Blob); before: POST, PATCH, POST, PUT, POST, PUT
		// 0.9.
		"shadow-expr.ts:6":  dynamic("FI-11"),
		"shadow-expr.ts:11": dynamic("FI-11"),
		"shadow-expr.ts:15": dynamic("FI-11"),
		"shadow-expr.ts:19": dynamic("FI-11"),
		"shadow-expr.ts:24": dynamic("FI-13"),
		"shadow-expr.ts:29": dynamic("FI-11"),
		// T111 Revision 4 (V-4): globalThis.FormData assigned, a
		// window['URLSearchParams'] subscript, Object.assign(globalThis,
		// {Headers}), a top-level var String; before: POST, PUT, PATCH
		// 0.9, and dynamic (the var already bound String).
		"shadow-global.ts:7":  dynamic("FI-11"),
		"shadow-global.ts:8":  dynamic("FI-11"),
		"shadow-global.ts:9":  dynamic("FI-13"),
		"shadow-global.ts:10": dynamic("FI-11"),
		// T111 Revision 4 (V-2): plain object and array literal bodies
		// (inline, through a const, nested) stay proven; a method, an
		// async iterator (inline and through a const), a __proto__
		// entry, a toString data key (arrow, number), a spread, a getter,
		// an array element that throws or is a symbol refuse (before:
		// POST or PUT 0.9 each).
		"object-bodies.ts:5":  linked("FI-11", "PUT"),
		"object-bodies.ts:6":  linked("FI-11", "POST"),
		"object-bodies.ts:7":  linked("FI-11", "PATCH"),
		"object-bodies.ts:8":  dynamic("FI-11"),
		"object-bodies.ts:9":  dynamic("FI-11"),
		"object-bodies.ts:10": dynamic("FI-11"),
		"object-bodies.ts:11": dynamic("FI-11"),
		"object-bodies.ts:12": dynamic("FI-11"),
		"object-bodies.ts:13": dynamic("FI-11"),
		"object-bodies.ts:14": dynamic("FI-11"),
		"object-bodies.ts:15": dynamic("FI-11"),
		"object-bodies.ts:16": dynamic("FI-11"),
		"object-bodies.ts:17": dynamic("FI-11"),
		"object-bodies.ts:18": dynamic("FI-11"),
		// Row FI-19 (T111 Revision 4, V-3): a Request input (inline,
		// through an init object, a variable, with an init without a
		// method or with an undefined one) and a wrapper's parameter input
		// claim no default GET (before: GET each); an init's own method
		// holds; a string literal, a const and a template input keep GET.
		"request-input.ts:4":  dynamic("FI-19"),
		"request-input.ts:5":  dynamic("FI-19"),
		"request-input.ts:6":  dynamic("FI-19"),
		"request-input.ts:7":  dynamic("FI-19"),
		"request-input.ts:8":  dynamic("FI-19"),
		"request-input.ts:9":  {row: "FI-19", status: "wrapper"},
		"request-input.ts:10": {row: "FI-D", method: "PUT", status: "dynamic"},
		"request-input.ts:11": linked("FI-19", "GET"),
		"request-input.ts:12": linked("FI-19", "GET"),
		"request-input.ts:13": linked("FI-19", "GET"),
		// The wrapper of :9 invoked with a string (GET) and with a Request
		// (before: GET).
		"request-input.ts:14": linked("FI-19", "GET"),
		"request-input.ts:15": dynamic("FI-19"),
	}
}

// TestFIContract keeps the code table (clients.FetchInitIdentifierRows)
// and the table in docs/extract/clients.md ("Fetch init identifier (T085
// FI)") 1:1, the default FI-D last, and checks every call of the
// fetch-init-identifier fixture against its row (independent of the
// golden), the golden of its nodes, edges and diagnostics, that every
// row's branch reports, and the warm replay.
func TestFIContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "## Fetch init identifier (T085 FI)")
	if start < 0 {
		t.Fatal("no Fetch init identifier section")
	}
	section := text[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| FI-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(rows, clients.FetchInitIdentifierRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.FetchInitIdentifierRows)
	}
	if n := strings.Count(text, "| FI-"); n != len(clients.FetchInitIdentifierRows) {
		t.Errorf("docs/extract/clients.md has %d FI rows, the code table %d", n, len(clients.FetchInitIdentifierRows))
	}
	if last := clients.FetchInitIdentifierRows[len(clients.FetchInitIdentifierRows)-1]; last != "FI-D" {
		t.Errorf("the default branch must come last, got %s", last)
	}

	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fetchInitFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	var first []byte
	tags := map[string]int{}
	clients.SetFetchInitTagHook(func(row string) { tags[row]++ })
	first, _, _ = emit(t, root, s, opt)
	clients.SetFetchInitTagHook(nil)
	for row := range tags {
		if !slices.Contains(clients.FetchInitIdentifierRows, row) {
			t.Errorf("a branch reports %s, which is not a fetch init identifier row", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, fetchInitFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	expected := fetchInitExpected()
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	covered := map[string]bool{}
	seen := map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		w, ok := expected[key]
		if !ok {
			t.Errorf("%s: call without a row (%s) %v", key, n.Identity, n.Attributes["status"])
			continue
		}
		seen[key] = true
		covered[w.row] = true
		method, _ := n.Attributes["method"].(string)
		if method != w.method || n.Attributes["status"] != w.status {
			t.Errorf("%s (%s): method %q status %v, want %q %s", key, w.row, method, n.Attributes["status"], w.method, w.status)
		}
		if _, has := n.Attributes["method_expression"]; w.status != "wrapper" && has != (method == "") {
			t.Errorf("%s (%s): method_expression %v with method %q", key, w.row, n.Attributes["method_expression"], method)
		}
		got, confidence := "", 0.0
		if len(edges[n.Identity]) == 1 {
			got, confidence = edges[n.Identity][0].Target, edges[n.Identity][0].Confidence
		}
		if len(edges[n.Identity]) > 1 || got != w.target || confidence != w.confidence {
			t.Errorf("%s (%s): edges %+v, want %s at %v", key, w.row, edges[n.Identity], w.target, w.confidence)
		}
	}
	for key := range expected {
		if !seen[key] {
			t.Errorf("%s: expected call missing", key)
		}
	}
	for _, row := range clients.FetchInitIdentifierRows {
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	warm, summary, writes := emit(t, root, s, opt)
	if string(first) != string(warm) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Fatal("fetch init identifier replay differs", summary, writes)
	}
}

// TestFINodeOracle runs the fixture's own functions in Node
// (scripts/oracle/fetch_init_identifier.mjs) with a stub fetch that
// records Node's `new Request(url, init).method` for every call, and
// checks that every method the index claims is the one Node sends and that
// no claimed call makes the constructor throw. Node from GRAPHVEIN_NODE or
// PATH (22.6 or later: type stripping); skipped without.
func TestFINodeOracle(t *testing.T) {
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fetchInitFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	files := []string{"module.ts", "refused.ts", "local.ts", "tdz.ts", "wrappers.ts", "shared.ts", "inline.ts", "members.ts", "lets.ts", "lets-eval.ts", "credentials.ts", "wrapper-members.ts", "escapes.ts", "mutators.ts", "mutators-shadow.ts", "init-bodies.ts", "blob-shadow.ts", "shadow-expr.ts", "shadow-global.ts", "object-bodies.ts", "request-input.ts"}
	run := t.TempDir()
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(data), "from './shared'", "from './shared.ts'")
		text = strings.ReplaceAll(text, "from './credentials'", "from './credentials.ts'")
		if err := os.WriteFile(filepath.Join(run, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	harness, err := filepath.Abs("../../scripts/oracle/fetch_init_identifier.mjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, append([]string{"--experimental-strip-types", "--no-warnings", harness, run}, files...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "T085_FLAG=") })
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node oracle: %v", err)
	}
	byLine := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line, found := strings.CutPrefix(line, "ORACLE ")
		if !found {
			continue
		}
		var f struct {
			Method string
			Lines  []string
		}
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("oracle line %q: %v", line, err)
		}
		for _, at := range f.Lines {
			byLine[at] = append(byLine[at], f.Method)
		}
	}
	checked, claims := 0, 0
	var disagreements []string
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.Attributes["library"] != "fetch" || n.Attributes["status"] == "wrapper" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		runs := byLine[key]
		if len(runs) == 0 {
			continue
		}
		checked++
		method, claimed := n.Attributes["method"].(string)
		if claimed {
			claims++
		}
		for _, sent := range runs {
			if claimed && sent != method {
				disagreements = append(disagreements, fmt.Sprintf("%s: claims %s, Node %s", key, method, sent))
			}
		}
	}
	sort.Strings(disagreements)
	for _, d := range disagreements {
		t.Error(d)
	}
	if checked < 105 || claims < 45 {
		t.Errorf("the oracle checked %d fetch calls (%d claimed methods), want at least 105 (45)", checked, claims)
	}
	t.Logf("Node oracle: %d fetch calls checked, %d claimed methods, %d disagreements", checked, claims, len(disagreements))
}
