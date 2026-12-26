package golang

import (
	"go/ast"
	"go/token"
	"path"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file says which names a function declares itself, read in Go's lexical
// scopes, and how the builds of two files relate (rows GS-C1 to GS-C4 of
// docs/lang/go-structure.md).

// localNames maps the byte offset of each name a call starts with (f of
// f(), x of x.M()) to the type its declaration states, for the names the
// enclosing function declares: T for a receiver, parameter, named result or
// `var x T` of type T, *T or T[...] with T a type of the package, "" for
// every other local name (:=, range, type switch, const, a local type, a
// type parameter, another type). A name that is not in the map is declared
// outside every function.
//
// The scopes are go/parser's own identifier resolution. Its known limit
// (the keys of composite literals need types) concerns no such name; the
// test TestGoCallsOracle compares every claimed call with go/types.
func localNames(f *ast.File, fset *token.FileSet) map[int]string {
	out := map[int]string{}
	if f == nil {
		return out
	}
	local := func(id *ast.Ident) bool {
		return id.Obj != nil && (f.Scope == nil || f.Scope.Lookup(id.Name) != id.Obj)
	}
	var receiver map[string]bool // the type parameters of the method's receiver
	stated := func(t ast.Expr) string {
		if star, ok := t.(*ast.StarExpr); ok {
			t = star.X
		}
		switch g := t.(type) {
		case *ast.IndexExpr:
			t = g.X
		case *ast.IndexListExpr:
			t = g.X
		}
		if id, ok := t.(*ast.Ident); ok && !local(id) && !receiver[id.Name] {
			return id.Name
		}
		return ""
	}
	add := func(e ast.Expr) {
		id, ok := e.(*ast.Ident)
		if !ok || !local(id) {
			return
		}
		typ := ""
		if id.Obj.Kind == ast.Var {
			switch d := id.Obj.Decl.(type) {
			case *ast.Field:
				typ = stated(d.Type)
			case *ast.ValueSpec:
				typ = stated(d.Type)
			}
		}
		out[fset.PositionFor(id.Pos(), false).Offset] = typ
	}
	calls := func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			switch fun := c.Fun.(type) {
			case *ast.Ident:
				add(fun)
			case *ast.SelectorExpr:
				add(fun.X)
			}
		}
		return true
	}
	for _, d := range f.Decls {
		receiver = nil
		if m, ok := d.(*ast.FuncDecl); ok {
			receiver = receiverTypeNames(m)
		}
		ast.Inspect(d, calls)
	}
	return out
}

// callLinker answers the call rows' build question, remembering the
// answer per pair of files.
type callLinker struct {
	files map[string]facts.Facts
	pairs map[[2]string]buildPair
}

// buildPair says how the builds of a caller's file relate to another file:
// together, some build holds both; always, every build with the first holds
// the second.
type buildPair struct{ together, always bool }

func (l *callLinker) pair(caller, target string) buildPair {
	if caller == target {
		return buildPair{true, true}
	}
	key := [2]string{caller, target}
	if p, ok := l.pairs[key]; ok {
		return p
	}
	file := func(p string) buildFile {
		out := buildFile{name: path.Base(p), cgo: importsC(l.files[p])}
		if g := l.files[p].Go; g != nil {
			out.lines = g.Build
		}
		return out
	}
	from := file(caller)
	if selected, known := buildSelected(from.name, from.lines, from.cgo); known && !selected {
		// A file no build selects (//go:build ignore) runs only when it is
		// named to the go command, which then reads no constraint of it.
		from = buildFile{}
	}
	p := buildPair{always: true}
	known := buildConfigurations([]buildFile{from, file(target)}, func(selected []bool) bool {
		if selected[0] && selected[1] {
			p.together = true
		}
		if selected[0] && !selected[1] {
			p.always = false
		}
		return p.together && !p.always
	})
	if !known {
		p = buildPair{}
	}
	l.pairs[key] = p
	return p
}

func hasWord(list []string, name string) bool {
	for _, s := range list {
		if s == name {
			return true
		}
	}
	return false
}
