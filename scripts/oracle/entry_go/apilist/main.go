// Command apilist lists the exported API of the Go packages of one
// extracted module release (T104 Go API audit,
// an internal record of the project): exported functions, types, methods of
// exported types, exported struct fields, interface methods, variables and
// constants, each with its signature and file:line. It parses the source
// only (go/parser); it never builds or runs the library.
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/apilist -module PATH -dir DIR -release vX.Y.Z
//
// DIR is the extracted module (a module cache directory). One JSON object
// per line goes to standard output, sorted by package and name.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// symbol is one exported API element of a release.
type symbol struct {
	Module    string `json:"module"`
	Release   string `json:"release"`
	Package   string `json:"package"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Signature string `json:"signature"`
	Pos       string `json:"pos"`
}

// skipDir reports directories that hold no public API of the module:
// internal packages, examples, test data, conformance suites, scripts and
// documentation generators.
func skipDir(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		switch part {
		case "internal", "examples", "example", "testdata", "conformance", "e2e", "scripts", "docs", "design", "www":
			return true
		}
		if strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
			return true
		}
	}
	return false
}

func main() {
	module := flag.String("module", "", "module path")
	dir := flag.String("dir", "", "extracted module directory")
	release := flag.String("release", "", "release version")
	flag.Parse()
	if *module == "" || *dir == "" || *release == "" {
		fmt.Fprintln(os.Stderr, "usage: apilist -module PATH -dir DIR -release VERSION")
		os.Exit(2)
	}
	var out []symbol
	err := filepath.WalkDir(*dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(*dir, p)
		if rel != "." && skipDir(rel) {
			return filepath.SkipDir
		}
		if rel != "." {
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				return filepath.SkipDir // a nested module
			}
		}
		syms, err := listDir(*dir, rel)
		if err != nil {
			return fmt.Errorf("listing %s: %w", rel, err)
		}
		for i := range syms {
			syms[i].Module = *module
			syms[i].Release = *release
		}
		out = append(out, syms...)
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Package != out[j].Package {
			return out[i].Package < out[j].Package
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Pos < out[j].Pos
	})
	enc := json.NewEncoder(os.Stdout)
	seen := map[string]bool{}
	for _, s := range out {
		// One row per name: a symbol declared in several files (per GOOS)
		// keeps its first position.
		key := s.Package + "\x00" + s.Kind + "\x00" + s.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		if err := enc.Encode(s); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

// listDir lists the exported API of the package in root/rel (non-test,
// non-main files only).
func listDir(root, rel string) ([]symbol, error) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(filepath.Join(root, rel))
	if err != nil {
		return nil, err
	}
	pkg := filepath.ToSlash(rel)
	var out []symbol
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(root, rel, name)
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if f.Name.Name == "main" || strings.HasSuffix(f.Name.Name, "_test") {
			continue
		}
		pos := func(n ast.Node) string {
			p := fset.Position(n.Pos())
			r, _ := filepath.Rel(root, p.Filename)
			return fmt.Sprintf("%s:%d", filepath.ToSlash(r), p.Line)
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				if d.Recv == nil {
					out = append(out, symbol{Package: pkg, Kind: "func", Name: d.Name.Name, Signature: render(fset, funcType(d)), Pos: pos(d)})
					continue
				}
				recv := recvName(d.Recv.List[0].Type)
				if recv == "" || !ast.IsExported(strings.TrimPrefix(recv, "*")) {
					continue
				}
				out = append(out, symbol{Package: pkg, Kind: "method", Name: "(" + recv + ")." + d.Name.Name, Signature: render(fset, d.Type), Pos: pos(d)})
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if !s.Name.IsExported() {
							continue
						}
						kind := "type"
						if s.Assign.IsValid() {
							kind = "alias"
						}
						out = append(out, symbol{Package: pkg, Kind: kind, Name: s.Name.Name, Signature: typeSummary(fset, s.Type), Pos: pos(s)})
						switch t := s.Type.(type) {
						case *ast.StructType:
							for _, fld := range t.Fields.List {
								names := fld.Names
								if len(names) == 0 {
									n := embeddedName(fld.Type)
									if ast.IsExported(n) {
										out = append(out, symbol{Package: pkg, Kind: "field", Name: s.Name.Name + "." + n, Signature: "embedded " + render(fset, fld.Type), Pos: pos(fld)})
									}
									continue
								}
								for _, n := range names {
									if n.IsExported() {
										out = append(out, symbol{Package: pkg, Kind: "field", Name: s.Name.Name + "." + n.Name, Signature: render(fset, fld.Type), Pos: pos(n)})
									}
								}
							}
						case *ast.InterfaceType:
							for _, m := range t.Methods.List {
								for _, n := range m.Names {
									if n.IsExported() {
										out = append(out, symbol{Package: pkg, Kind: "ifacemethod", Name: s.Name.Name + "." + n.Name, Signature: render(fset, m.Type), Pos: pos(n)})
									}
								}
								if len(m.Names) == 0 {
									out = append(out, symbol{Package: pkg, Kind: "ifaceembed", Name: s.Name.Name + "." + render(fset, m.Type), Signature: "embedded", Pos: pos(m)})
								}
							}
						}
					case *ast.ValueSpec:
						kind := "var"
						if d.Tok == token.CONST {
							kind = "const"
						}
						for _, n := range s.Names {
							if n.IsExported() {
								sig := ""
								if s.Type != nil {
									sig = render(fset, s.Type)
								}
								out = append(out, symbol{Package: pkg, Kind: kind, Name: n.Name, Signature: sig, Pos: pos(n)})
							}
						}
					}
				}
			}
		}
	}
	return out, nil
}

// funcType renders a function declaration's type with its type
// parameters.
func funcType(d *ast.FuncDecl) ast.Node { return d.Type }

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		n := recvName(t.X)
		if n == "" {
			return ""
		}
		return "*" + n
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	}
	return ""
}

func embeddedName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return embeddedName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.IndexExpr:
		return embeddedName(t.X)
	}
	return ""
}

// typeSummary renders a type declaration's kind: struct and interface
// bodies are listed as their own rows, other types in full.
func typeSummary(fset *token.FileSet, e ast.Expr) string {
	switch e.(type) {
	case *ast.StructType:
		return "struct"
	case *ast.InterfaceType:
		return "interface"
	}
	return render(fset, e)
}

func render(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n); err != nil {
		return ""
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
