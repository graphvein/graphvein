package server

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPlain checks that a stored message loses the names of contract rows and
// decision records and nothing else.
func TestPlain(t *testing.T) {
	for in, want := range map[string]string{
		"the helper h is not read (row SQ-A1)":                                                           "the helper h is not read",
		"a.ts: the columns are not an object literal (row DR-T1: D)":                                     "a.ts: the columns are not an object literal",
		"dialect gel of a.ts is not read (row D)":                                                        "dialect gel of a.ts is not read",
		"not applied (assumption NX-V1)":                                                                 "not applied",
		"(DR-V5: drizzle-kit reads it)":                                                                  "(drizzle-kit reads it)",
		"a family has no labels (ADR 0065): the type is unknown":                                         "a family has no labels: the type is unknown",
		"3 Go declarations or imports are outside the structural claim contract and claim nothing (x=3)": "3 Go declarations or imports aren't read (x=3)",
		"numeric (precision, scale unknown), see UTF-8 (RFC 3629) and CHECK (a)":                         "numeric (precision, scale unknown), see UTF-8 (RFC 3629) and CHECK (a)",
	} {
		if got := plainMessage(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	data, err := json.Marshal(plainAnswer{map[string]string{"reason": "x (row D)", "expression": "f (row D)"}})
	if err != nil || string(data) != `{"expression":"f (row D)","reason":"x"}` {
		t.Errorf("%s %v", data, err)
	}
}

// TestNoInternalWords keeps the names of decision records out of the texts of
// the program and out of the answers a page is made from.
func TestNoInternalWords(t *testing.T) {
	record := regexp.MustCompile(`\bADR [0-9]{4}\b`)
	// Rules that stand beside the code and are never shown.
	inside := regexp.MustCompile(`catalogue|contract|besteffort|fastapi_starts|internal/precision/|internal/lang/`)
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || inside.MatchString(filepath.ToSlash(p)) {
				return err
			}
			set := token.NewFileSet()
			file, err := parser.ParseFile(set, p, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING && record.MatchString(l.Value) && !strings.HasPrefix(l.Value, "`{\"") {
					t.Errorf("%s names a decision record: %.100s", set.Position(l.Pos()), l.Value)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	shown := regexp.MustCompile(`"(?:reason|message|text|title|detail|full)": "[^"]*(?:\((?:row|assumption) [A-Z]|ADR [0-9]{4}|claim contract and claim)`)
	files, _ := filepath.Glob("testdata/*unread*causes*.json")
	schema, _ := filepath.Glob("testdata/schema*.json")
	for _, p := range append(files, schema...) {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if m := shown.Find(data); m != nil {
			t.Errorf("%s: %s", p, m)
		}
	}
}
