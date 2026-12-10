// Command apieffect computes, for every function and method of one package
// of an extracted module release, the struct fields and package variables
// it may write, directly or through the package's own functions it calls
// (T104 Go API audit, an internal record). It is the evidence
// behind a "no effect" row: a method whose closure writes none of the
// fields the rows read changes no name, tree, handler or listing.
//
// The analysis is syntactic and deliberately over-approximate: a field is
// known by its name only (x.Use and y.Use are one field), a call x.M(..)
// reaches every function or method of the package named M, a method
// called on a package variable counts as a write to it, and an address
// taken of a field (&x.f) is reported as "&f". A call of a value that is not a declared function (a field, a parameter, a local)
// is reported as "calls value", since it may run code outside the
// package. It parses the source only; it never builds or runs it.
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/apieffect -dir DIR
//
// DIR is the package directory. One JSON object per function goes to
// standard output.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// fn is one function or method and its direct effects.
type fn struct {
	Name   string   `json:"name"`
	Pos    string   `json:"pos"`
	Writes []string `json:"writes"`
	Calls  []string `json:"calls,omitempty"`
	Values []string `json:"calls_value,omitempty"`
	// Closure fields are filled after the fixpoint.
	AllWrites []string `json:"all_writes"`
	AllValues []string `json:"all_calls_value,omitempty"`

	writes, calls, values map[string]bool
	key                   string
}

func main() {
	dir := flag.String("dir", "", "package directory")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "usage: apieffect -dir DIR")
		os.Exit(2)
	}
	fset := token.NewFileSet()
	entries, err := os.ReadDir(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var fns []*fn
	byName := map[string][]*fn{}
	pkgVars := map[string]bool{}
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(*dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		files = append(files, f)
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
				for _, s := range g.Specs {
					for _, n := range s.(*ast.ValueSpec).Names {
						pkgVars[n.Name] = true
					}
				}
			}
		}
	}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if fd.Recv != nil {
				name = "(" + recvName(fd.Recv.List[0].Type) + ")." + name
			}
			p := fset.Position(fd.Pos())
			x := &fn{Name: name, Pos: fmt.Sprintf("%s:%d", filepath.Base(p.Filename), p.Line), writes: map[string]bool{}, calls: map[string]bool{}, values: map[string]bool{}, key: fd.Name.Name}
			locals := map[string]bool{}
			collect(fd.Body, x, pkgVars, locals)
			fns = append(fns, x)
			byName[fd.Name.Name] = append(byName[fd.Name.Name], x)
		}
	}
	// Function values called by name that are no declared function of
	// the package are calls of values (parameters, locals, fields).
	for _, x := range fns {
		for c := range x.calls {
			if strings.HasPrefix(c, "value:") {
				n := strings.TrimPrefix(c, "value:")
				if len(byName[n]) == 0 && !builtin(n) {
					x.values[n] = true
				} else {
					x.calls[n] = true
				}
				delete(x.calls, c)
			}
		}
	}
	// Fixpoint: a function's closure is its own effects and those of
	// every function of the package it may call.
	all := map[*fn]map[string]bool{}
	vals := map[*fn]map[string]bool{}
	for _, x := range fns {
		all[x] = copySet(x.writes)
		vals[x] = copySet(x.values)
	}
	for changed := true; changed; {
		changed = false
		for _, x := range fns {
			for c := range x.calls {
				for _, y := range byName[c] {
					for w := range all[y] {
						if !all[x][w] {
							all[x][w] = true
							changed = true
						}
					}
					for v := range vals[y] {
						if !vals[x][v] {
							vals[x][v] = true
							changed = true
						}
					}
				}
			}
		}
	}
	sort.Slice(fns, func(i, j int) bool { return fns[i].Name < fns[j].Name })
	enc := json.NewEncoder(os.Stdout)
	for _, x := range fns {
		x.Writes, x.Calls, x.Values = keys(x.writes), keys(x.calls), keys(x.values)
		x.AllWrites, x.AllValues = keys(all[x]), keys(vals[x])
		if err := enc.Encode(x); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func builtin(n string) bool {
	switch n {
	case "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new", "panic", "print", "println", "real", "recover":
		return true
	}
	return false
}

// collect records the writes and calls of a body.
func collect(body ast.Node, x *fn, pkgVars, locals map[string]bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			for _, l := range s.Lhs {
				if id, ok := l.(*ast.Ident); ok && s.Tok == token.DEFINE {
					locals[id.Name] = true
				}
				target(l, x, pkgVars, locals)
			}
		case *ast.IncDecStmt:
			target(s.X, x, pkgVars, locals)
		case *ast.UnaryExpr:
			if s.Op == token.AND {
				// An address taken may be written through.
				if sel, ok := s.X.(*ast.SelectorExpr); ok {
					x.writes["&"+sel.Sel.Name] = true
				}
			}
		case *ast.CallExpr:
			switch f := s.Fun.(type) {
			case *ast.Ident:
				x.calls["value:"+f.Name] = true
				if f.Name == "delete" && len(s.Args) > 0 {
					target(s.Args[0], x, pkgVars, locals)
				}
			case *ast.SelectorExpr:
				x.calls[f.Sel.Name] = true
				if id, ok := f.X.(*ast.Ident); ok && pkgVars[id.Name] && !locals[id.Name] {
					x.writes[id.Name] = true
				}
			case *ast.IndexExpr, *ast.IndexListExpr:
				if id := baseIdent(f); id != "" {
					x.calls["value:"+id] = true
				}
			}
		}
		return true
	})
}

func baseIdent(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return baseIdent(t.X)
	case *ast.IndexListExpr:
		return baseIdent(t.X)
	}
	return ""
}

// target records an assignment target: every selector name on its path
// (x.f.g = v writes f and g), an index base, a package variable.
func target(e ast.Expr, x *fn, pkgVars, locals map[string]bool) {
	for {
		switch t := e.(type) {
		case *ast.SelectorExpr:
			x.writes[t.Sel.Name] = true
			e = t.X
			continue
		case *ast.IndexExpr:
			e = t.X
			continue
		case *ast.StarExpr:
			x.writes["*"] = true
			e = t.X
			continue
		case *ast.ParenExpr:
			e = t.X
			continue
		case *ast.Ident:
			if pkgVars[t.Name] && !locals[t.Name] {
				x.writes[t.Name] = true
			}
		}
		return
	}
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return "*" + recvName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	}
	return "?"
}

func copySet(m map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func keys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
