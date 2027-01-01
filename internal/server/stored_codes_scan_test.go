package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// diagnosticCodes reads from the source of the indexer every code a stored
// diagnostic can have: the Code of a contract.Diagnostic, as a literal or a
// constant, also when a function takes it as its parameter "code". A code that
// is made in another way is returned as a place in unread.
func diagnosticCodes(t *testing.T, roots ...string) (codes map[string]string, unread []string) {
	t.Helper()
	fset := token.NewFileSet()
	packages := map[string][]*ast.File{}
	constants := map[string]map[string]string{} // by package name
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			dir := filepath.Dir(p)
			packages[dir] = append(packages[dir], f)
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, s := range g.Specs {
					v, ok := s.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range v.Names {
						if i < len(v.Values) {
							if text, ok := stringLiteral(v.Values[i]); ok {
								for _, key := range []string{dir, f.Name.Name} {
									if constants[key] == nil {
										constants[key] = map[string]string{}
									}
									constants[key][name.Name] = text
								}
							}
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	codes = map[string]string{}
	for dir, files := range packages {
		value := func(e ast.Expr) (string, bool) {
			switch x := e.(type) {
			case *ast.Ident:
				s, ok := constants[dir][x.Name]
				return s, ok
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok {
					s, ok := constants[pkg.Name][x.Sel.Name]
					return s, ok
				}
			}
			return stringLiteral(e)
		}
		// makers are the functions that store their parameter "code", with
		// its position. The model readers share one of another package; their
		// codes all start with schema_ and are read by that prefix.
		makers := map[string]int{}
		type function struct {
			name string
			at   int
			body *ast.BlockStmt
		}
		var functions []function
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				name, typ, body := "", (*ast.FuncType)(nil), (*ast.BlockStmt)(nil)
				switch x := n.(type) {
				case *ast.FuncDecl:
					name, typ, body = x.Name.Name, x.Type, x.Body
				case *ast.AssignStmt:
					if len(x.Lhs) == 1 && len(x.Rhs) == 1 {
						if l, ok := x.Rhs[0].(*ast.FuncLit); ok {
							if id, ok := x.Lhs[0].(*ast.Ident); ok {
								name, typ, body = id.Name, l.Type, l.Body
							}
						}
					}
				}
				if typ == nil || body == nil {
					return true
				}
				at := 0
				for _, p := range typ.Params.List {
					for _, id := range p.Names {
						if id.Name == "code" {
							functions = append(functions, function{name, at, body})
						}
						at++
					}
				}
				return true
			})
		}
		isCode := func(e ast.Expr) bool { id, ok := e.(*ast.Ident); return ok && id.Name == "code" }
		for again := true; again; {
			again = false
			for _, f := range functions {
				if _, ok := makers[f.name]; ok {
					continue
				}
				ast.Inspect(f.body, func(n ast.Node) bool {
					if e, ok := diagnosticCode(n); ok && isCode(e) || forwards(n, makers, isCode) {
						makers[f.name], again = f.at, true
					}
					return true
				})
			}
		}
		add := func(e ast.Expr) {
			if isCode(e) {
				return
			}
			if s, ok := value(e); ok {
				codes[s] = dir
				return
			}
			unread = append(unread, fset.Position(e.Pos()).String())
		}
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				if e, ok := diagnosticCode(n); ok {
					add(e)
				}
				if c, ok := n.(*ast.CallExpr); ok {
					if at, ok := makers[calledName(c)]; ok && at < len(c.Args) {
						add(c.Args[at])
					}
				}
				return true
			})
		}
	}
	return codes, unread
}

func stringLiteral(e ast.Expr) (string, bool) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(b.Value)
	return s, err == nil
}

// diagnosticCode is the Code of a diagnostic a node writes.
func diagnosticCode(n ast.Node) (ast.Expr, bool) {
	c, ok := n.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	name := ""
	switch x := c.Type.(type) {
	case *ast.SelectorExpr:
		name = x.Sel.Name
	case *ast.Ident:
		name = x.Name
	}
	written, code := false, ast.Expr(nil)
	for _, e := range c.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				written = written || id.Name == "Severity"
				if id.Name == "Code" {
					code = kv.Value
				}
			}
		}
	}
	// A list of diagnostics leaves the type of its elements out.
	return code, code != nil && (name == "Diagnostic" || name == "" && written)
}

func calledName(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func forwards(n ast.Node, makers map[string]int, isCode func(ast.Expr) bool) bool {
	c, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	at, ok := makers[calledName(c)]
	return ok && at < len(c.Args) && isCode(c.Args[at])
}
