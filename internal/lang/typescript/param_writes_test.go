package typescript

import (
	"context"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestPWContract keeps the parameter-write claim contract table of
// docs/extract/clients.md and the code table ParameterWriteRows 1:1 (same
// rows, same order, the default PW-U last), and checks that every row has a
// tagged branch and every tag names a row. TestParameterWrites
// (internal/index) checks that the fixture reaches every row.
func TestPWContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	const heading = "\n### Parameter-write claim contract\n"
	i := strings.Index(text, heading)
	if i < 0 {
		t.Fatal("no parameter-write claim contract table")
	}
	var rows []string
	started := false
	for _, line := range strings.Split(text[i+len(heading):], "\n") {
		if !strings.HasPrefix(line, "|") {
			if started {
				break
			}
			continue
		}
		started = true
		if strings.HasPrefix(line, "| Row |") || strings.HasPrefix(line, "|---") {
			continue
		}
		rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
	}
	if !reflect.DeepEqual(rows, ParameterWriteRows) {
		t.Errorf("docs rows %v, code rows %v", rows, ParameterWriteRows)
	}
	if n := strings.Count(text, "| PW-"); n != len(ParameterWriteRows) {
		t.Errorf("docs/extract/clients.md has %d PW rows, the code table %d", n, len(ParameterWriteRows))
	}
	if ParameterWriteRows[len(ParameterWriteRows)-1] != "PW-U" {
		t.Error("the default branch must come last")
	}
	tagged := map[string]bool{}
	for _, file := range []string{"param_writes.go", "../../extract/clients/calls.go", "../../extract/tauri/invoke.go"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`ParameterWriteTag\("([^"]+)"\)`).FindAllStringSubmatch(string(data), -1) {
			tagged[m[1]] = true
			if !slices.Contains(ParameterWriteRows, m[1]) {
				t.Errorf("%s: tag %s is not a row", file, m[1])
			}
		}
	}
	// The identifier write rows report through target's row argument.
	data, err = os.ReadFile("param_writes.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`target\([^,]+, "([^"]+)"\)`).FindAllStringSubmatch(string(data), -1) {
		tagged[m[1]] = true
	}
	for _, row := range ParameterWriteRows {
		if !tagged[row] {
			t.Errorf("row %s has no tagged branch", row)
		}
	}
}

// TestParameterWriteForms checks each form of the contract on the
// parameter `p` of the outer function f.
func TestParameterWriteForms(t *testing.T) {
	cases := []struct {
		language, body string
		written        bool
	}{
		{"typescript", "p = 1", true},
		{"typescript", "((p as any)!) = 1", true},
		{"typescript", "(p satisfies any) = 1", true},
		{"typescript", "(<any>p) = 1", true},
		{"typescript", "p >>>= 1", true},
		{"typescript", "p ||= 1", true},
		{"typescript", "p++", true},
		{"typescript", "--p", true},
		{"typescript", "p!--", true},
		{"typescript", "[a, [p]] = x", true},
		{"typescript", "({ k: { p } } = x)", true},
		{"typescript", "({ [p]: a } = x)", false},
		{"typescript", "({ [k]: p } = x)", true},
		{"typescript", "[p = 1] = x", true},
		{"typescript", "({ p = 1 } = x)", true},
		{"typescript", "[...p] = x", true},
		{"typescript", "({ ...p } = x)", true},
		{"typescript", "[a.b, p!] = x", true},
		{"typescript", "[a.p, b[p]] = x", false},
		{"typescript", "for (p in x) {}", true},
		{"typescript", "for (let p of x) {}", true},
		{"typescript", "for await (const { p } of x) {}", true},
		{"typescript", "for (p.k of x) {}", false},
		{"javascript", "delete p", true},
		{"typescript", "delete p.k", false},
		{"javascript", "var p = 1", true},
		{"typescript", "{ let p = 1 }", true},
		{"typescript", "const { p } = x", true},
		{"typescript", "let p", false},
		{"javascript", "function p() {}", true},
		{"typescript", "{ class p {} }", true},
		{"typescript", "{ enum p { A } }", true},
		{"typescript", "const g = () => { p = 1 }", true},
		{"typescript", "function g(p) { p = 1 }", true},
		{"typescript", "function g(p = 1) { return p }", false},
		{"typescript", "try {} catch (p) {}", false},
		{"typescript", "x.p = 1; x[p] = 1; f(p)", false},
		{"javascript", "arguments[0] = 1", true},
		{"javascript", "const g = () => arguments", true},
		{"javascript", "function g() { return arguments }", false},
		{"javascript", "eval('p = 1')", true},
		{"javascript", "function g() { eval('') }", true},
		{"javascript", "with (x) {}", true},
		{"javascript", `\u0070 = 1`, true},
		{"typescript", "const s = 'a\n'", true},
		{"typescript", "const s = 'a\\\n'", false},
		{"javascript", "undefined = 1", true},
		{"javascript", "this.k = 1", false},
	}
	for _, c := range cases {
		src := []byte("function f(p, q = (p, 1)) { " + c.body + "; return p }\n")
		results, err := parse.Batch(context.Background(), []parse.Job{{Language: c.language, Source: src}}, parse.Options{CacheDir: parsetest.CacheDir(t)})
		if err != nil || results[0].Err != nil {
			t.Fatal(err, results[0].Err)
		}
		if results[0].SyntaxError {
			t.Errorf("%s: syntax error", c.body)
			continue
		}
		var f = results[0].Root.Children[0]
		w := parameterWrites(results[0].Root)[pwKey{f.Start, f.Kind}]
		got := w != nil && (w.all || w.names["p"])
		if got != c.written {
			t.Errorf("%s %q: written %v, want %v", c.language, c.body, got, c.written)
		}
		if w != nil && w.names["q"] {
			t.Errorf("%q: q is never written", c.body)
		}
	}
}
