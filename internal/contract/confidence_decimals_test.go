package contract

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func oneDecimal(c float64) bool { return strconv.FormatFloat(c, 'f', 1, 64) == ConfidenceText(c) }

var confidenceName = regexp.MustCompile(`(?i)confidence|band|unchecked|(checked|limited)cap|inferredoverride`)

// TestBuiltinConfidencesHaveOneDecimal keeps every confidence that
// Graphvein's own extractors give at one decimal: the numbers written in the
// code under a name of a confidence, and every confidence of the golden
// files, which hold what the extractors, the API and the MCP tools answer.
// An external indexer's numbers are not written in either.
func TestBuiltinConfidencesHaveOneDecimal(t *testing.T) {
	numbers := 0
	for _, dir := range []string{"../../internal", "../../cmd", "../../testdata"} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && d.Name() == "static":
				return filepath.SkipDir
			case strings.HasSuffix(p, ".golden.json"):
				numbers += goldenConfidences(t, p)
			case strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && dir != "../../testdata":
				numbers += writtenConfidences(t, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if numbers < 1000 {
		t.Errorf("only %d confidences found", numbers)
	}
}

func goldenConfidences(t *testing.T, file string) int {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	n, shown := 0, false
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if c, ok := x.(float64); ok && strings.Contains(k, "confidence") {
					if n++; !oneDecimal(c) && !shown {
						t.Errorf("%s: %s %v has more than one decimal", file, k, c)
						shown = true
					}
				}
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(v)
	if text := regexp.MustCompile(`inferred 0\.\d\d+`).Find(data); text != nil {
		t.Errorf("%s: %q has more than one decimal", file, text)
	}
	return n
}

// writtenConfidences checks the numbers that stand under a name of a
// confidence: a constant or variable, a field, an assignment, an argument.
func writtenConfidences(t *testing.T, file string) int {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	check := func(values ...ast.Expr) {
		for _, v := range values {
			ast.Inspect(v, func(x ast.Node) bool {
				lit, ok := x.(*ast.BasicLit)
				if !ok || lit.Kind != token.FLOAT {
					return true
				}
				n++
				if c, err := strconv.ParseFloat(lit.Value, 64); err != nil || c <= 1 && c > 1e-6 && !oneDecimal(c) {
					t.Errorf("%s: confidence %s has more than one decimal", fset.Position(lit.Pos()), lit.Value)
				}
				return true
			})
		}
	}
	name := func(e ast.Expr) bool {
		switch e := e.(type) {
		case *ast.Ident:
			return confidenceName.MatchString(e.Name)
		case *ast.SelectorExpr:
			return confidenceName.MatchString(e.Sel.Name)
		}
		return false
	}
	ast.Inspect(f, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.ValueSpec:
			for i, id := range x.Names {
				if name(id) && i < len(x.Values) {
					check(x.Values[i])
				}
			}
		case *ast.KeyValueExpr:
			if name(x.Key) {
				check(x.Value)
			}
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				if name(l) && i < len(x.Rhs) {
					check(x.Rhs[i])
				}
			}
		case *ast.CallExpr:
			if name(x.Fun) {
				check(x.Args...)
			}
		case *ast.FuncDecl:
			if name(x.Name) && x.Body != nil {
				ast.Inspect(x.Body, func(y ast.Node) bool {
					if r, ok := y.(*ast.ReturnStmt); ok {
						check(r.Results...)
					}
					return true
				})
			}
		}
		return true
	})
	return n
}

// TestRoundConfidence: to the nearest tenth, and an exact tenth stays.
func TestRoundConfidence(t *testing.T) {
	for in, want := range map[float64]float64{0.8849: 0.9, 0.8634: 0.9, 0.5655: 0.6, 0.8139: 0.8, 0.55: 0.6, 0.3: 0.3, 0.6: 0.6, 0.7: 0.7, 0.9: 0.9, 1: 1} {
		if got := RoundConfidence(in); got != want {
			t.Errorf("%v: %v, want %v", in, got, want)
		}
	}
}
