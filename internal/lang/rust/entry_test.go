package rust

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

// parseEntrySources parses Rust sources.
func parseEntrySources(t *testing.T, sources [][]byte) []parse.Result {
	t.Helper()
	jobs := make([]parse.Job, len(sources))
	for i, s := range sources {
		jobs[i] = parse.Job{Language: "rust", Source: s}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// extractEntryFacts extracts a parsed file as the indexer does (a file the
// parser recovered from is refused, RS-F2, and keeps its payload marked
// rejected).
func extractEntryFacts(name string, source []byte, r parse.Result) facts.RustFacts {
	f := Extract(name, source, r.Root)
	if r.SyntaxError {
		f = Refuse(f, false)
	}
	return *f.Rust
}

// TestEntryDispatchRS is test (b) of the grammar audit (design 4.1): the
// capture's dispatch has a case for every read kind of the audit's kind
// table, skips every inert kind, and sends every refused kind, the
// parser's ERROR node and every kind the table does not list to the
// refuse handler; no case handles a kind the audit does not read.
func TestEntryDispatchRS(t *testing.T) {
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
	if len(EntryGrammar) != 169 || counts["read"] != 132 || counts["refuse"] != 5 || counts["inert"] != 32 {
		t.Errorf("the table has %d kinds (read %d, refuse %d, inert %d), the audit 169 (132, 5, 32)", len(EntryGrammar), counts["read"], counts["refuse"], counts["inert"])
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
	if EntryRefuseRows["ERROR"] != "RSG-215" {
		t.Errorf("the ERROR row is %q", EntryRefuseRows["ERROR"])
	}

	// The handlers themselves: in a function body, a refused kind and a
	// kind outside the audit leave a refusal marker (the latter with row
	// "unlisted") and are walked for the names they hold; an inert kind is
	// skipped.
	node := func(kind, text string, kids ...*parse.Node) *parse.Node {
		return &parse.Node{Kind: kind, Text: text, Fields: map[string]*parse.Node{}, Children: kids}
	}
	stmt := func(inner *parse.Node) *parse.Node {
		return node("expression_statement", "", inner)
	}
	body := node("block", "",
		stmt(node("yield_expression", "", node("identifier", "a"))),
		stmt(node("a_kind_no_grammar_has", "", node("identifier", "b"))),
		stmt(node("const_block", "", node("identifier", "c"))),
		node("ERROR", "", node("identifier", "d")),
	)
	fn := node("function_item", "fn f")
	fn.Fields["name"] = node("identifier", "f")
	fn.Fields["body"] = body
	fn.Children = []*parse.Node{fn.Fields["name"], body}
	root := node("source_file", "", fn)
	e := CaptureEntry("src/main.rs", []byte{}, root)
	if e == nil {
		t.Fatal("no payload")
	}
	var rows []string
	for _, r := range e.Refusals {
		rows = append(rows, r.Row+" "+r.Kind)
	}
	if want := "RSG-169 yield_expression|unlisted a_kind_no_grammar_has|RSG-215 ERROR"; strings.Join(rows, "|") != want {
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

// TestEntryCaptureRS checks the capture of the fixtures under
// testdata/fixtures/entry-rs-capture against their goldens: one fixture
// per group of read kinds and per class of the audits' common context
// (items, control flow, lazily evaluated operands, exits, shadowing,
// startup checks, macros, identifiers, process inputs), the gates
// (library, bin by name, a module-level fn main), a lite record, a file
// without anything to keep, the refused kinds and a parse error.
func TestEntryCaptureRS(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-rs-capture")
	var names []string
	var sources [][]byte
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".rs" {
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
	if len(names) < 16 {
		t.Fatalf("found %d fixtures", len(names))
	}
	results := parseEntrySources(t, sources)
	rows := map[string]bool{}
	gates := map[string]bool{}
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
				gates[p.Entry.Gate] = true
			}
			golden.Check(t, filepath.Join(dir, filepath.FromSlash(name)+".golden.json"), p.Entry)
		})
	}
	// Every marked row and every refused kind's row has a fixture, and no
	// fixture leaves a marker of another row; every gate and the lite
	// record have one.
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
	for _, g := range []string{facts.RsGateLibrary, facts.RsGateBin, facts.RsGateMain, ""} {
		if !gates[g] {
			t.Errorf("no fixture has gate %q", g)
		}
	}
}

// TestEntryCaptureRound0RS captures every source file of round 0's probes
// (testdata/fixtures/entry-rs-round0, its 99 probes) without a failure,
// each payload valid, and every probe with a file captured in full.
func TestEntryCaptureRound0RS(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-rs-round0")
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
		if filepath.Ext(p) != ".rs" {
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
	if len(probes) != 99 {
		t.Fatalf("round 0 has %d probe directories, want 99", len(probes))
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

// TestEntryPayloadVersionRS checks that a payload of another version, or
// facts without the version, are not valid (a cache miss), that a damaged
// payload is not valid, and that a rejected file keeps its payload marked
// rejected.
func TestEntryPayloadVersionRS(t *testing.T) {
	source := []byte("use clap::Parser;\n\n#[derive(Parser)]\nstruct Cli {}\n\nfn main() {\n    let _ = Cli::parse();\n}\n")
	broken := []byte("use clap::Parser;\nfn main( {\n")
	results := parseEntrySources(t, [][]byte{source, broken})
	p := extractEntryFacts("src/main.rs", source, results[0])
	if !p.EntryValid() || p.Entry == nil || p.Entry.Gate != facts.RsGateLibrary || !p.Entry.Bin || !p.Entry.Main {
		t.Fatalf("payload %+v", p.Entry)
	}
	old := p
	old.EntryVersion = facts.RsEntryVersion - 1
	if old.EntryValid() {
		t.Error("a payload of the previous version is valid")
	}
	var missing *facts.RustFacts
	if missing.EntryValid() {
		t.Error("facts without the entry version are valid")
	}
	damaged := p
	entry := *damaged.Entry
	entry.Funcs = append([]facts.RsEntryFunc(nil), entry.Funcs...)
	entry.Funcs[0].Blocks = nil
	damaged.Entry = &entry
	if damaged.EntryValid() {
		t.Error("a payload whose record has no body block is valid")
	}
	if !results[1].SyntaxError {
		t.Fatal("the broken source parsed without an error")
	}
	rejected := extractEntryFacts("src/main.rs", broken, results[1])
	if !rejected.Rejected || !rejected.EntryValid() || rejected.Entry == nil || !rejected.Entry.Rejected {
		t.Fatalf("rejected file: %+v", rejected.Entry)
	}
}

// TestEntryTokensRS checks that a token tree's anonymous tokens are placed
// between its named tokens in the parser's order, delimiters taken off,
// and that cfg predicates and derive paths are read from them.
func TestEntryTokensRS(t *testing.T) {
	source := []byte("#[cfg(all(feature = \"a\", not(any(unix, target_os = \"wasi\"))))]\n#[derive(clap::Parser, Debug)]\n#[cfg_attr(test, derive(Default), command(name = \"t\"))]\nstruct S;\nfn f() { println!(\"{}\", a.b(c, 1) + d); }\n")
	results := parseEntrySources(t, [][]byte{source})
	e := CaptureEntry("src/lib.rs", source, results[0].Root)
	if e == nil || len(e.Items) < 1 {
		t.Fatalf("payload %+v", e)
	}
	attrs := e.Items[0].Attrs
	if len(attrs) != 3 {
		t.Fatalf("attributes %+v", attrs)
	}
	cfg := attrs[0].Cfg
	if cfg == nil || cfg.Kind != facts.RsCfgAll || len(cfg.Args) != 2 || cfg.Args[0].Kind != facts.RsCfgOption || cfg.Args[0].Name != "feature" || cfg.Args[0].Value != "a" ||
		cfg.Args[1].Kind != facts.RsCfgNot || cfg.Args[1].Args[0].Kind != facts.RsCfgAny || cfg.Args[1].Args[0].Args[1].Value != "wasi" {
		t.Errorf("cfg %+v", cfg)
	}
	if got := strings.Join(attrs[1].Derives, ","); got != "clap::Parser,Debug" {
		t.Errorf("derives %q", got)
	}
	ca := attrs[2]
	if ca.Cfg == nil || ca.Cfg.Name != "test" || len(ca.Then) != 2 || ca.Then[0].Path != "derive" || strings.Join(ca.Then[0].Derives, ",") != "Default" || ca.Then[1].Path != "command" {
		t.Errorf("cfg_attr %+v", ca)
	}
	var m *facts.RsEntryMacro
	for i := range e.Macros {
		if e.Macros[i].Name == "println" {
			m = &e.Macros[i]
		}
	}
	if m == nil || m.Read != facts.RsReadStd || m.Delim != "(" {
		t.Fatalf("println %+v", m)
	}
	var texts []string
	for _, tok := range m.Tokens {
		if tok.Kind == facts.RsTokTree {
			texts = append(texts, tok.Text+"..")
			continue
		}
		texts = append(texts, tok.Text)
	}
	if got := strings.Join(texts, " "); got != "\"{}\" , a . b (.. + d" {
		t.Errorf("tokens %q", got)
	}
}
