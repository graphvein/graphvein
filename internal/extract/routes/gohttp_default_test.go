package routes

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestGoDefaultMuxAudit repeats the audit behind
// goDefaultMuxLibraryPatterns and goDefaultMuxOpaque (row GR-C7, T126)
// against the local toolchain's standard library: every non-test file
// outside cmd/ and testdata that registers on the DefaultServeMux
// (http.Handle, http.HandleFunc or a DefaultServeMux method) must be one
// the audit lists, and the patterns listed must be the ones the package
// registers (net/rpc's through its DefaultRPCPath and DefaultDebugPath
// constants).
func TestGoDefaultMuxAudit(t *testing.T) {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Skipf("go env GOROOT: %v", err)
	}
	src := filepath.Join(strings.TrimSpace(string(out)), "src")
	if _, err := os.Stat(filepath.Join(src, "net", "http")); err != nil {
		t.Skipf("no standard library source: %v", err)
	}
	found := map[string]string{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "cmd" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := string(data)
		f, err := parser.ParseFile(fset, p, data, parser.ParseComments)
		if err != nil {
			return nil
		}
		for _, cg := range f.Comments {
			if strings.Contains(cg.Text(), "go:build ignore") || strings.HasPrefix(cg.List[0].Text, "//go:build ignore") {
				return nil
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc" {
				return true
			}
			switch x := sel.X.(type) {
			case *ast.Ident:
				if x.Name == "http" || x.Name == "DefaultServeMux" {
					found[filepath.ToSlash(filepath.Dir(rel))] = text
				}
			case *ast.SelectorExpr:
				if x.Sel.Name == "DefaultServeMux" {
					found[filepath.ToSlash(filepath.Dir(rel))] = text
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []string
	for pkg := range found {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)
	for _, pkg := range pkgs {
		if _, ok := goDefaultMuxLibraryPatterns[pkg]; !ok {
			t.Errorf("%s registers on the DefaultServeMux and is not in the audit", pkg)
		}
	}
	rpcConst := map[string]string{"/_goRPC_": "DefaultRPCPath", "/debug/rpc": "DefaultDebugPath"}
	for pkg, patterns := range goDefaultMuxLibraryPatterns {
		text, ok := found[pkg]
		if !ok {
			t.Errorf("%s: listed but registers nothing", pkg)
			continue
		}
		for _, pat := range patterns {
			path := strings.TrimPrefix(pat, "GET ")
			if c := rpcConst[pat]; pkg == "net/rpc" && c != "" {
				if !regexp.MustCompile(c + `\s*=\s*"` + regexp.QuoteMeta(pat) + `"`).MatchString(text) {
					t.Errorf("%s: %s is not %q in its source", pkg, c, pat)
				}
				continue
			}
			if !strings.Contains(text, `"`+pat+`"`) && !strings.Contains(text, `prefix+"`+path+`"`) {
				t.Errorf("%s: pattern %q not found in its source", pkg, pat)
			}
		}
	}
	for pkg := range goDefaultMuxOpaque {
		if _, ok := found[pkg]; !ok {
			t.Errorf("%s: listed as opaque but registers nothing", pkg)
		}
	}
}

// TestGoDefaultMuxXNetAudit repeats the audit behind goDefaultMuxXPatterns
// (row GR-C7, developer decision 2026-12-21) against golang.org/x/net at
// goDefaultMuxXNetVersion in the local module cache (skipped when it is
// not there; `go mod download golang.org/x/net@v0.62.0` fetches it): the
// only non-test files (without //go:build ignore) registering on the DefaultServeMux are the listed
// packages', with the listed paths as the constants they register.
func TestGoDefaultMuxXNetAudit(t *testing.T) {
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Skipf("go env GOMODCACHE: %v", err)
	}
	root := filepath.Join(strings.TrimSpace(string(out)), "golang.org", "x", "net@"+goDefaultMuxXNetVersion)
	if _, err := os.Stat(filepath.Join(root, "trace")); err != nil {
		t.Skipf("golang.org/x/net@%s is not in the module cache: %v", goDefaultMuxXNetVersion, err)
	}
	found := map[string][]string{}
	consts := map[string]map[string]string{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return nil
		}
		for _, cg := range f.Comments {
			if strings.HasPrefix(cg.List[0].Text, "//go:build ignore") {
				// A program run by hand (webdav's litmus server).
				return nil
			}
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		pkg := "golang.org/x/net/" + filepath.ToSlash(rel)
		if consts[pkg] == nil {
			consts[pkg] = map[string]string{}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for i, name := range x.Names {
					if i < len(x.Values) {
						if lit, ok := x.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							v, _ := strconv.Unquote(lit.Value)
							consts[pkg][name.Name] = v
						}
					}
				}
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc" || len(x.Args) != 2 {
					return true
				}
				recv := ""
				switch r := sel.X.(type) {
				case *ast.Ident:
					recv = r.Name
				case *ast.SelectorExpr:
					recv = r.Sel.Name
				}
				if recv != "http" && recv != "DefaultServeMux" {
					return true
				}
				arg := ""
				switch a := x.Args[0].(type) {
				case *ast.Ident:
					arg = "const:" + a.Name
				case *ast.BasicLit:
					arg, _ = strconv.Unquote(a.Value)
				default:
					arg = "?"
				}
				found[pkg] = append(found[pkg], arg)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for pkg, args := range found {
		want, ok := goDefaultMuxXPatterns[pkg]
		if !ok {
			t.Errorf("%s registers on the DefaultServeMux and is not in the audit", pkg)
			continue
		}
		var got []string
		for _, a := range args {
			if name, ok := strings.CutPrefix(a, "const:"); ok {
				a = consts[pkg][name]
			}
			got = append(got, a)
		}
		sort.Strings(got)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s registers %v, the audit lists %v", pkg, got, want)
		}
	}
	for pkg := range goDefaultMuxXPatterns {
		if _, ok := found[pkg]; !ok {
			t.Errorf("%s: listed but registers nothing", pkg)
		}
	}
}
