package golang

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestEntryGrammarAuditGo keeps the entry capture's kind table
// (EntryGrammar) equal to the bundled tree-sitter-go grammar and to the
// public grammar audit (docs/contract/claims/entry-go.md, "Grammar
// audit"), and checks the capture's dispatch:
//
//   - every concrete kind of the table is a NUL-terminated symbol name of the bundled
//     parser (internal/parse/grammars/wasitter-go.wasm); the five
//     supertypes are hidden and are not;
//   - every named kind the parser produces for the Go files of the
//     repository's test data is in the table (a grammar update that adds
//     a kind fails here until the audit classifies it);
//   - the claim file lists exactly the table's kinds per class;
//   - the capture walks every read kind, skips every inert kind and sends
//     a kind the table does not list to its refuse handler (a refused
//     hold), never to a silent default.
func TestEntryGrammarAuditGo(t *testing.T) {
	wasm, err := os.ReadFile("../../parse/grammars/wasitter-go.wasm")
	if err != nil {
		t.Fatal(err)
	}
	classes := map[string][]string{}
	for kind, class := range EntryGrammar {
		classes[class] = append(classes[class], kind)
		if strings.HasPrefix(kind, "_") {
			if class != "inert" {
				t.Errorf("supertype %s is %s, want inert", kind, class)
			}
			continue
		}
		// A NUL-terminated symbol name (the linker may share a name's
		// tail with a longer one, so no NUL is required before it).
		if !bytes.Contains(wasm, []byte(kind+"\x00")) {
			t.Errorf("kind %s is not a symbol of the bundled grammar", kind)
		}
	}
	for class := range classes {
		sort.Strings(classes[class])
	}
	if len(EntryGrammar) != 112 || len(classes["read"]) != 94 || len(classes["refuse"]) != 4 || len(classes["inert"]) != 14 {
		t.Errorf("the table has %d kinds (read %d, refuse %d, inert %d), the audit 112 (94, 4, 14)",
			len(EntryGrammar), len(classes["read"]), len(classes["refuse"]), len(classes["inert"]))
	}

	// The claim file's lists.
	doc, err := os.ReadFile("../../../docs/contract/claims/entry-go.md")
	if err != nil {
		t.Fatal(err)
	}
	section := string(doc)
	start := strings.Index(section, "### Grammar audit")
	if start < 0 {
		t.Fatal("entry-go.md has no section \"### Grammar audit\"")
	}
	section = section[start:]
	if end := strings.Index(section[4:], "\n## "); end >= 0 {
		section = section[:end+4]
	}
	for _, class := range []string{"read", "refuse", "inert"} {
		m := regexp.MustCompile(`(?m)^\| ` + class + ` \| \d+ \| ([^|]*)\|`).FindStringSubmatch(section)
		if m == nil {
			t.Errorf("the grammar audit section has no %s row", class)
			continue
		}
		var listed []string
		for _, k := range strings.Split(m[1], ",") {
			if k = strings.Trim(strings.TrimSpace(k), "`"); k != "" {
				listed = append(listed, k)
			}
		}
		sort.Strings(listed)
		if !slices.Equal(listed, classes[class]) {
			t.Errorf("claim file %s kinds %v, code %v", class, listed, classes[class])
		}
	}

	// Every named kind of the repository's Go test data is classified.
	var jobs []parse.Job
	var names []string
	for _, dir := range []string{"../../../testdata/fixtures", "../../../internal"} {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") && (dir != "../../../internal" || strings.Contains(p, "testdata")) {
				if src, err := os.ReadFile(p); err == nil {
					jobs = append(jobs, parse.Job{Language: "go", Source: src})
					names = append(names, p)
				}
			}
			return nil
		})
	}
	if len(jobs) < 100 {
		t.Fatalf("only %d Go test data files", len(jobs))
	}
	met := map[string]string{}
	var visit func(n *parse.Node, file string)
	visit = func(n *parse.Node, file string) {
		if n == nil {
			return
		}
		if _, ok := met[n.Kind]; !ok {
			met[n.Kind] = file
		}
		for _, ch := range n.Children {
			visit(ch, file)
		}
	}
	err = parse.Consume(context.Background(), jobs, parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}, func(i int, r parse.Result) {
		if r.Err == nil {
			visit(r.Root, names[i])
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	for kind, file := range met {
		if kind == "ERROR" {
			continue
		}
		if _, ok := EntryGrammar[kind]; !ok {
			t.Errorf("kind %s (first in %s) is not in the grammar audit", kind, file)
		}
	}
	if len(met) < 80 {
		t.Errorf("the test data meets only %d kinds", len(met))
	}

	// The dispatch: a kind outside the table goes to the refuse handler;
	// an inert kind holds nothing; a read kind is walked.
	c := &entryCapture{out: &facts.GoEntry{}, records: map[*parse.Node]int{}, sites: map[*parse.Node]int{}}
	f := facts.GoEntryFunc{Blocks: []facts.GoBlock{{Kind: facts.GoBlockBody}}}
	fr := &entryFrame{f: &f}
	call := &parse.Node{Kind: "call_expression", Fields: map[string]*parse.Node{}}
	call.Fields["function"] = &parse.Node{Kind: "parenthesized_expression"}
	c.walk(fr, &parse.Node{Kind: "a_kind_no_grammar_has", Children: []*parse.Node{call}}, 0)
	c.walk(fr, &parse.Node{Kind: "float_literal", Children: []*parse.Node{call}}, 0)
	c.walk(fr, &parse.Node{Kind: "expression_statement", Children: []*parse.Node{call}}, 0)
	var kinds []string
	for _, h := range f.Holds {
		kinds = append(kinds, h.Kind+":"+h.Detail)
	}
	want := []string{"refused:a_kind_no_grammar_has", "call:", "call:"}
	if !slices.Equal(kinds, want) {
		t.Errorf("holds %v, want %v (refused, then the call walked inside the unknown kind and the read kind; nothing inside the inert one)", kinds, want)
	}
}
