package typescript

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// entryLanguage is the bundled grammar a file uses by its extension
// (internal/scan Language).
func entryLanguage(name string) string {
	switch path.Ext(name) {
	case ".ts", ".mts", ".cts":
		return "typescript"
	case ".tsx":
		return "tsx"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	}
	return ""
}

// parseEntrySources parses sources with the grammar of each name.
func parseEntrySources(t *testing.T, names []string, sources [][]byte) []parse.Result {
	t.Helper()
	jobs := make([]parse.Job, len(names))
	for i, name := range names {
		jobs[i] = parse.Job{Language: entryLanguage(name), Source: sources[i]}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// TestEntryDispatchTS is test (b) of the grammar audit (design 4.1): the
// capture's dispatch has a case for every read kind of the audit's kind
// table, skips every inert kind, and sends every refused kind, the
// parser's ERROR node and every kind the table does not list to the
// refuse handler; no case handles a kind the audit does not read.
func TestEntryDispatchTS(t *testing.T) {
	counts := map[string]int{}
	for kind, class := range EntryGrammar {
		counts[class]++
		got := entryDispatch(kind)
		switch class {
		case "read":
			if got != entryRead || !entryCases[kind] {
				t.Errorf("read kind %s: dispatch %s, case %v", kind, got, entryCases[kind])
			}
		case "inert":
			if got != entrySkip {
				t.Errorf("inert kind %s: dispatch %s", kind, got)
			}
		case "refuse":
			if got != entryRefuse || EntryRefuseRows[kind] == "" {
				t.Errorf("refused kind %s: dispatch %s, row %q", kind, got, EntryRefuseRows[kind])
			}
		default:
			t.Errorf("kind %s has class %q", kind, class)
		}
	}
	if len(EntryGrammar) != 194 || counts["read"] != 117 || counts["refuse"] != 2 || counts["inert"] != 75 {
		t.Errorf("the table has %d kinds (read %d, refuse %d, inert %d), the audit 194 (117, 2, 75)", len(EntryGrammar), counts["read"], counts["refuse"], counts["inert"])
	}
	for kind := range entryCases {
		if EntryGrammar[kind] != "read" {
			t.Errorf("a case handles %s, which the audit classes %q", kind, EntryGrammar[kind])
		}
	}
	for _, kind := range []string{"ERROR", "a_kind_no_grammar_has"} {
		if entryDispatch(kind) != entryRefuse {
			t.Errorf("%s: dispatch %s, want the refuse handler", kind, entryDispatch(kind))
		}
	}
	if EntryRefuseRows["ERROR"] != "TSG-237" {
		t.Errorf("the ERROR row is %q", EntryRefuseRows["ERROR"])
	}

	// The handlers themselves: a refused kind and a kind outside the
	// audit leave a refusal marker (the latter with row "unlisted") and
	// are walked for the names they hold; an inert kind is skipped.
	id := func(name string) *parse.Node {
		return &parse.Node{Kind: "identifier", Text: name, Fields: map[string]*parse.Node{}}
	}
	stmt := func(kind string, inner *parse.Node) *parse.Node {
		return &parse.Node{Kind: kind, Fields: map[string]*parse.Node{}, Children: []*parse.Node{inner}}
	}
	root := &parse.Node{Kind: "program", Fields: map[string]*parse.Node{}, Children: []*parse.Node{
		stmt("with_statement", id("a")),
		stmt("a_kind_no_grammar_has", id("b")),
		stmt("type_alias_declaration", id("c")),
		stmt("ERROR", id("d")),
	}}
	e := CaptureEntry("x.ts", []byte{}, root, false)
	if e == nil {
		t.Fatal("no payload")
	}
	var rows []string
	for _, r := range e.Refusals {
		rows = append(rows, r.Row+" "+r.Kind)
	}
	if want := "TSG-193 with_statement|unlisted a_kind_no_grammar_has|TSG-237 ERROR"; strings.Join(rows, "|") != want {
		t.Errorf("refusals %q, want %q", strings.Join(rows, "|"), want)
	}
}

// TestEntryCaptureTS checks the capture of the fixtures under
// testdata/fixtures/entry-ts-capture against their goldens: one fixture
// per group of read kinds (statements and control flow, lazily evaluated
// operands, evaluation order, deferred work, unreachable code, startup
// check call sites, identifier and property forms, module forms,
// classes, JSX, using declarations, immediately called functions), a
// lite record, a bin script and a file with a parse error.
func TestEntryCaptureTS(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-ts-capture")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var sources [][]byte
	for _, e := range entries {
		if e.IsDir() || entryLanguage(e.Name()) == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, e.Name())
		sources = append(sources, data)
	}
	if len(names) < 16 {
		t.Fatalf("found %d fixtures", len(names))
	}
	results := parseEntrySources(t, names, sources)
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			r := results[i]
			if r.Err != nil {
				t.Fatal(r.Err)
			}
			f := Extract(name, sources[i], r.Root)
			if r.SyntaxError {
				f = RefuseSyntaxError(f)
			}
			if !f.TypeScript.EntryValid() {
				t.Fatalf("the payload is not valid: %+v", f.TypeScript)
			}
			golden.Check(t, filepath.Join(dir, name+".golden.json"), f.TypeScript.Entry)
		})
	}
}

// TestEntryCaptureRound0TS captures every source file of round 0's
// probes (testdata/fixtures/entry-ts-round0, the 93 probes of
// the TypeScript round-0 manifest of the T104 task records) without a failure, each
// payload valid, and the probes that import a library captured in full.
func TestEntryCaptureRound0TS(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-ts-round0")
	var names []string
	var sources [][]byte
	probes := map[string]bool{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || entryLanguage(p) == "" {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		probes[strings.Split(filepath.ToSlash(rel), "/")[0]] = true
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		names = append(names, filepath.ToSlash(rel))
		sources = append(sources, data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(probes) != 289 {
		t.Fatalf("round 0 has %d probes with sources, want 289", len(probes))
	}
	results := parseEntrySources(t, names, sources)
	full := map[string]bool{}
	for i, name := range names {
		r := results[i]
		if r.Err != nil {
			t.Errorf("%s: %v", name, r.Err)
			continue
		}
		f := Extract(name, sources[i], r.Root)
		if r.SyntaxError {
			f = RefuseSyntaxError(f)
		}
		if !f.TypeScript.EntryValid() {
			t.Errorf("%s: the payload is not valid", name)
			continue
		}
		if e := f.TypeScript.Entry; e != nil && !e.Lite {
			full[strings.Split(name, "/")[0]] = true
		}
	}
	var none []string
	for p := range probes {
		if !full[p] {
			none = append(none, p)
		}
	}
	sort.Strings(none)
	// Every probe program imports or requires an admitted library in a
	// file of its own (the probe of a vendored copy imports it by a relative path: lite).
	for _, p := range none {
		if p != "cls-vendored" {
			t.Errorf("probe %s has no file captured in full", p)
		}
	}
}

// TestEntryPayloadVersionTS checks that a payload of another version, or
// a file without the version, is not valid (a cache miss).
func TestEntryPayloadVersionTS(t *testing.T) {
	results := parseEntrySources(t, []string{"a.ts"}, [][]byte{[]byte("import { Command } from 'commander';\nnew Command().parse();\n")})
	f := Extract("a.ts", []byte("import { Command } from 'commander';\nnew Command().parse();\n"), results[0].Root)
	if !f.TypeScript.EntryValid() || f.TypeScript.Entry == nil || f.TypeScript.Entry.Gate != facts.TSGateImport {
		t.Fatalf("payload %+v", f.TypeScript)
	}
	old := *f.TypeScript
	old.EntryVersion = facts.TSEntryVersion - 1
	if old.EntryValid() {
		t.Error("a payload of the previous version is valid")
	}
	var missing *facts.TypeScriptFacts
	if missing.EntryValid() {
		t.Error("facts without the entry version are valid")
	}
	damaged := *f.TypeScript
	entry := *damaged.Entry
	entry.Funcs = nil
	damaged.Entry = &entry
	if damaged.EntryValid() {
		t.Error("a payload without the module record is valid")
	}
}
