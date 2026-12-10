// Command apiexit computes, for every function and method of one package
// of an extracted module release, how a call of it may end other than by
// returning: the panics, exits and blocking statements it holds, directly
// or through the package's own functions it calls, and the calls of the
// standard library and of function values it makes (T104 Go dependency
// audit, an internal record). It is the evidence behind the classes
// returns-normally, may-panic, may-exit and blocks of an audited
// dependency's symbols; every may-panic, may-exit and blocks row is read
// by hand against the source it points to.
//
// The analysis is syntactic and deliberately over-approximate, as
// apieffect's: a call x.M(..) reaches every function or method of the
// package named M; a call of a value that is not a declared function (a
// field, a parameter, a local) is reported as "calls value", since it may
// run code outside the package; a call of another package's function is
// reported by import path and name ("std:fmt.Fprintf"). Blocking
// statements are a receive outside a select with a default case, a select
// without a default case, and a for loop without a condition. It parses
// the source only; it never builds or runs it.
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/apiexit -dir DIR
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
	"strconv"
	"strings"
)

// fn is one function or method and how it may end.
type fn struct {
	Name string `json:"name"`
	Pos  string `json:"pos"`
	// Direct events: "panic@file:line", "exit:os.Exit@file:line",
	// "block:recv@file:line", "block:select@file:line",
	// "block:loop@file:line".
	Events []string `json:"events,omitempty"`
	// Calls of other packages ("std:path.Name" for an import path
	// without a dot in its first element, else "dep:path.Name").
	Imports []string `json:"imports,omitempty"`
	Values  []string `json:"calls_value,omitempty"`
	// Calls are the package's functions and methods it calls, by name.
	Calls []string `json:"calls,omitempty"`
	// Closure fields are filled after the fixpoint.
	AllEvents  []string `json:"all_events,omitempty"`
	AllImports []string `json:"all_imports,omitempty"`
	AllValues  []string `json:"all_calls_value,omitempty"`

	events, imports, calls, values map[string]bool
}

func main() {
	dir := flag.String("dir", "", "package directory")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "usage: apiexit -dir DIR")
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
	// Calls of the package's types and of predeclared types are
	// conversions, not calls.
	types := map[string]bool{}
	for _, t := range []string{"bool", "byte", "complex64", "complex128", "error", "float32", "float64", "int", "int8", "int16", "int32", "int64",
		"rune", "string", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "any"} {
		types[t] = true
	}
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
		imports := map[string]string{}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			local := path[strings.LastIndex(path, "/")+1:]
			if imp.Name != nil {
				local = imp.Name.Name
			}
			imports[local] = path
		}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
				for _, sp := range g.Specs {
					types[sp.(*ast.TypeSpec).Name.Name] = true
				}
			}
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if fd.Recv != nil {
				name = "(" + recvName(fd.Recv.List[0].Type) + ")." + name
			}
			p := fset.Position(fd.Pos())
			x := &fn{Name: name, Pos: fmt.Sprintf("%s:%d", filepath.Base(p.Filename), p.Line),
				events: map[string]bool{}, imports: map[string]bool{}, calls: map[string]bool{}, values: map[string]bool{}}
			collect(fset, fd.Body, x, imports)
			fns = append(fns, x)
			byName[fd.Name.Name] = append(byName[fd.Name.Name], x)
		}
	}
	for _, x := range fns {
		for c := range x.calls {
			if strings.HasPrefix(c, "value:") {
				n := strings.TrimPrefix(c, "value:")
				delete(x.calls, c)
				switch {
				case n == "panic":
				case builtin(n), types[n] && len(byName[n]) == 0:
				case len(byName[n]) == 0:
					x.values[n] = true
				default:
					x.calls[n] = true
				}
			}
		}
	}
	all, imps, vals := map[*fn]map[string]bool{}, map[*fn]map[string]bool{}, map[*fn]map[string]bool{}
	for _, x := range fns {
		all[x], imps[x], vals[x] = copySet(x.events), copySet(x.imports), copySet(x.values)
	}
	for changed := true; changed; {
		changed = false
		for _, x := range fns {
			for c := range x.calls {
				for _, y := range byName[c] {
					for _, pair := range [][2]map[string]bool{{all[x], all[y]}, {imps[x], imps[y]}, {vals[x], vals[y]}} {
						for k := range pair[1] {
							if !pair[0][k] {
								pair[0][k] = true
								changed = true
							}
						}
					}
				}
			}
		}
	}
	sort.Slice(fns, func(i, j int) bool { return fns[i].Name < fns[j].Name })
	enc := json.NewEncoder(os.Stdout)
	for _, x := range fns {
		x.Events, x.Imports, x.Values, x.Calls = keys(x.events), keys(x.imports), keys(x.values), keys(x.calls)
		x.AllEvents, x.AllImports, x.AllValues = keys(all[x]), keys(imps[x]), keys(vals[x])
		if err := enc.Encode(x); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func builtin(n string) bool {
	switch n {
	case "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new", "print", "println", "real", "recover":
		return true
	}
	return false
}

// collect records the events and calls of a body.
func collect(fset *token.FileSet, body ast.Node, x *fn, imports map[string]string) {
	at := func(n ast.Node) string {
		p := fset.Position(n.Pos())
		return fmt.Sprintf("@%s:%d", filepath.Base(p.Filename), p.Line)
	}
	// Receives that are the communication of a select case with a
	// default are not blocking; mark them first.
	nonBlocking := map[ast.Node]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectStmt)
		if !ok {
			return true
		}
		hasDefault := false
		for _, c := range s.Body.List {
			if cc, ok := c.(*ast.CommClause); ok && cc.Comm == nil {
				hasDefault = true
			}
		}
		if hasDefault {
			nonBlocking[s] = true
			for _, c := range s.Body.List {
				if cc, ok := c.(*ast.CommClause); ok && cc.Comm != nil {
					ast.Inspect(cc.Comm, func(m ast.Node) bool {
						if u, ok := m.(*ast.UnaryExpr); ok && u.Op == token.ARROW {
							nonBlocking[u] = true
						}
						return true
					})
				}
			}
		}
		return true
	})
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.FuncLit:
			// A function literal runs when it is called; its events are
			// the enclosing function's only through that call, which
			// the analysis cannot place: keep them, over-approximate.
			return true
		case *ast.SelectStmt:
			if !nonBlocking[s] {
				x.events["block:select"+at(s)] = true
			}
		case *ast.UnaryExpr:
			if s.Op == token.ARROW && !nonBlocking[s] {
				x.events["block:recv"+at(s)] = true
			}
		case *ast.RangeStmt:
			// A range over a channel receives until it is closed.
			if u, ok := s.X.(*ast.UnaryExpr); ok && u.Op == token.ARROW {
				x.events["block:recv"+at(s)] = true
			}
		case *ast.ForStmt:
			if s.Cond == nil {
				x.events["block:loop"+at(s)] = true
			}
		case *ast.CallExpr:
			switch f := s.Fun.(type) {
			case *ast.Ident:
				if f.Name == "panic" {
					x.events["panic"+at(s)] = true
				}
				x.calls["value:"+f.Name] = true
			case *ast.SelectorExpr:
				if id, ok := f.X.(*ast.Ident); ok {
					if path, ok := imports[id.Name]; ok {
						kind := "dep:"
						if !strings.Contains(strings.Split(path, "/")[0], ".") {
							kind = "std:"
						}
						x.imports[kind+path+"."+f.Sel.Name] = true
						switch path + "." + f.Sel.Name {
						case "os.Exit", "syscall.Exit", "runtime.Goexit", "log.Fatal", "log.Fatalf", "log.Fatalln", "log.Panic", "log.Panicf", "log.Panicln":
							x.events["exit:"+path+"."+f.Sel.Name+at(s)] = true
						}
						return true
					}
				}
				x.calls[f.Sel.Name] = true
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
