package python

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// parseEntrySources parses Python sources.
func parseEntrySources(t *testing.T, sources [][]byte) []parse.Result {
	t.Helper()
	jobs := make([]parse.Job, len(sources))
	for i, s := range sources {
		jobs[i] = parse.Job{Language: "python", Source: s}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// extractEntryFacts extracts a parsed file as the indexer does (a file the
// parser recovered from is refused, PS-F2).
func extractEntryFacts(name string, source []byte, r parse.Result) facts.PythonFacts {
	f := Extract(name, source, r.Root)
	if r.SyntaxError {
		f = RefuseSyntaxError(f, name)
	}
	return *f.Python
}

// TestEntryDispatchPy is test (b) of the grammar audit (design 4.1): the
// capture's dispatch has a case for every read kind of the audit's kind
// table, skips every inert kind, and sends every refused kind, the
// parser's ERROR node and every kind the table does not list to the
// refuse handler; no case handles a kind the audit does not read.
func TestEntryDispatchPy(t *testing.T) {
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
	if len(EntryGrammar) != 129 || counts["read"] != 115 || counts["refuse"] != 3 || counts["inert"] != 11 {
		t.Errorf("the table has %d kinds (read %d, refuse %d, inert %d), the audit 129 (115, 3, 11)", len(EntryGrammar), counts["read"], counts["refuse"], counts["inert"])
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
	if EntryRefuseRows["ERROR"] != "PYG-335" {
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
	root := &parse.Node{Kind: "module", Fields: map[string]*parse.Node{}, Children: []*parse.Node{
		stmt("print_statement", id("a")),
		stmt("a_kind_no_grammar_has", id("b")),
		stmt("pass_statement", id("c")),
		stmt("ERROR", id("d")),
	}}
	e := CaptureEntry("x.py", []byte{}, root)
	if e == nil {
		t.Fatal("no payload")
	}
	var rows []string
	for _, r := range e.Refusals {
		rows = append(rows, r.Row+" "+r.Kind)
	}
	if want := "PYG-86 print_statement|unlisted a_kind_no_grammar_has|PYG-335 ERROR"; strings.Join(rows, "|") != want {
		t.Errorf("refusals %q, want %q", strings.Join(rows, "|"), want)
	}
	var uses []string
	for _, u := range e.Funcs[0].Uses {
		uses = append(uses, u.Name)
	}
	if got := strings.Join(uses, " "); got != "a b d" {
		t.Errorf("uses %q, want the names under the refused and unlisted kinds (a b d), none under the inert one", got)
	}
}

// TestEntryCapturePy checks the capture of the fixtures under
// testdata/fixtures/entry-py-capture against their goldens: one fixture
// per group of read kinds (statements and control flow, lazily evaluated
// operands, module order, deferred work, unreachable code, startup check
// call sites, dynamic forms, identifier and literal forms, imports,
// classes, matching modes, process inputs), the gates (import, a
// package's __main__.py, a __main__ guard, a PEP 723 script, a relative
// import of a vendored copy), a lite record, a file without anything to
// keep, and the rejected files (a parse error, Python 2 statements,
// barry_as_FLUFL).
func TestEntryCapturePy(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-py-capture")
	var names []string
	var sources [][]byte
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".py" {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		names = append(names, filepath.ToSlash(rel))
		sources = append(sources, data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) < 22 {
		t.Fatalf("found %d fixtures", len(names))
	}
	results := parseEntrySources(t, sources)
	rows := map[string]bool{}
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			r := results[i]
			if r.Err != nil {
				t.Fatal(r.Err)
			}
			p := extractEntryFacts(name, sources[i], r)
			if !p.EntryValid() {
				t.Fatalf("the payload is not valid: %+v", p.Entry)
			}
			if p.Entry != nil {
				for _, ref := range p.Entry.Refusals {
					rows[ref.Row] = true
				}
			}
			golden.Check(t, filepath.Join(dir, filepath.FromSlash(name)+".golden.json"), p.Entry)
		})
	}
	// Every marked row and every refused kind's row has a fixture, and no
	// fixture leaves a marker of another row.
	want := map[string]bool{}
	for _, id := range EntryMarkedRows {
		want[id] = true
	}
	for _, id := range EntryRefuseRows {
		want[id] = true
	}
	for id := range want {
		if !rows[id] {
			t.Errorf("no fixture leaves a marker of %s", id)
		}
	}
	for id := range rows {
		if !want[id] {
			t.Errorf("a fixture leaves a marker of %s, which is no refusal row of the capture", id)
		}
	}
}

// TestEntryCaptureRound0Py captures every source file of round 0's probes
// (testdata/fixtures/entry-py-round0, its 137 probes) without a failure, each
// payload valid, and every probe with a file captured in full.
func TestEntryCaptureRound0Py(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-py-round0")
	var names []string
	var sources [][]byte
	probes := map[string]bool{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && !strings.Contains(rel, "/") {
				probes[rel] = true
			}
			return nil
		}
		if filepath.Ext(p) != ".py" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		names = append(names, rel)
		sources = append(sources, data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(probes) != 137 {
		t.Fatalf("round 0 has %d probe directories, want 137", len(probes))
	}
	results := parseEntrySources(t, sources)
	full := map[string]bool{}
	for i, name := range names {
		r := results[i]
		if r.Err != nil {
			t.Errorf("%s: %v", name, r.Err)
			continue
		}
		p := extractEntryFacts(name, sources[i], r)
		if !p.EntryValid() {
			t.Errorf("%s: the payload is not valid", name)
			continue
		}
		e := p.Entry
		if e == nil {
			continue
		}
		for _, ref := range e.Refusals {
			if ref.Row == "capture_failed" {
				t.Errorf("%s: the capture failed", name)
			}
		}
		if !e.Lite {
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
	if len(none) > 0 {
		t.Errorf("probes without a file captured in full: %v", none)
	}
}

// TestEntryPayloadVersionPy checks that a payload of another version, or
// facts without the version, are not valid (a cache miss), and that a
// rejected file keeps its payload marked rejected.
func TestEntryPayloadVersionPy(t *testing.T) {
	source := []byte("import click\n\n@click.command()\ndef cli():\n    pass\n\ncli()\n")
	results := parseEntrySources(t, [][]byte{source, []byte("import click\nprint 'x'\n")})
	p := extractEntryFacts("a.py", source, results[0])
	if !p.EntryValid() || p.Entry == nil || p.Entry.Gate != facts.PyGateImport {
		t.Fatalf("payload %+v", p.Entry)
	}
	old := p
	old.EntryVersion = facts.PyEntryVersion - 1
	if old.EntryValid() {
		t.Error("a payload of the previous version is valid")
	}
	var missing *facts.PythonFacts
	if missing.EntryValid() {
		t.Error("facts without the entry version are valid")
	}
	damaged := p
	entry := *damaged.Entry
	entry.Funcs = nil
	damaged.Entry = &entry
	if damaged.EntryValid() {
		t.Error("a payload without the module record is valid")
	}
	rejected := extractEntryFacts("b.py", []byte("import click\nprint 'x'\n"), results[1])
	if !rejected.Rejected || !rejected.EntryValid() || rejected.Entry == nil || !rejected.Entry.Rejected || rejected.Entry.RejectForm == "" {
		t.Fatalf("rejected file: %+v", rejected.Entry)
	}
}
