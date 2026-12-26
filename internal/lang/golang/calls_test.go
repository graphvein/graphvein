package golang

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// linkCalls returns the targets of every call edge when the paths unread
// were found and not read.
func linkCalls(t *testing.T, sources map[string]string, unread ...string) string {
	t.Helper()
	root := t.TempDir()
	for name, source := range sources {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, edges, _ := Link(runStructure(t, root).files, map[string]string{".": "example.test/m"}, Repository{Unread: unread})
	var out []string
	for _, e := range edges {
		if e.Kind == "calls" {
			out = append(out, e.Target)
		}
	}
	return strings.Join(out, " ")
}

// TestGoCallsUnreadFile: a Go file the scanner leaves out may declare a
// method that hides the promoted one (audit row P14).
func TestGoCallsUnreadFile(t *testing.T) {
	sources := map[string]string{"main.go": `package main

type base struct{}

func (base) Close() {}

func (base) own() { base{}.Close() }

type T struct{ base }

func main() { T{}.Close() }
`}
	const own = "method:main.go#base.Close"
	for _, c := range []struct {
		unread string
		want   int
	}{{"", 2}, {"gen.go", 1}, {"_gen.go", 2}, {"gen.go/", 2}, {"other/gen.go", 2}, {"notes.md", 2}} {
		got := linkCalls(t, sources, c.unread)
		if strings.Count(got, own) != c.want {
			t.Errorf("unread %q: calls %q, want %d of %s", c.unread, got, c.want, own)
		}
	}
}

// TestGoCallsFileWithoutPayload: a file that was too large or not parsed in
// time has no payload, no package clause and no declaration (audit row P14).
// It may hide the promoted method, or give the name another meaning in the
// builds that lack the declaration.
func TestGoCallsFileWithoutPayload(t *testing.T) {
	root := t.TempDir()
	for name, source := range map[string]string{
		"a.go":         "package a\n\ntype E struct{}\n\nfunc (E) M() {}\n\ntype T struct{ E }\n\nfunc (T) Own() {}\n\nfunc Use(t T) {\n\tt.M()\n\tt.Own()\n\tonly()\n\tnew(T).Own()\n}\n",
		"b_windows.go": "package a\n\nfunc only() {}\n",
		"big.go":       "package a\n\nfunc (T) M() {}\n\nfunc new(int) E { return E{} }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := runStructure(t, root).files
	files["big.go"] = facts.Facts{}
	_, edges, _ := Link(files, map[string]string{".": "example.test/a"})
	var got []string
	for _, e := range edges {
		if e.Kind == "calls" {
			got = append(got, e.Target)
			if len(e.Evidence) != 1 {
				t.Errorf("%s: %d calls, want the one on t", e.Target, len(e.Evidence))
			}
		}
	}
	if strings.Join(got, " ") != "method:a.go#T.Own" {
		t.Errorf("calls %q, want T.Own only", got)
	}
}

// TestGoCallsSelfReference: declarations that name themselves, in every
// place that is followed, end in a refusal. Not all of it compiles.
func TestGoCallsSelfReference(t *testing.T) {
	deep := "package p\n\ntype T struct{ n *T }\n\nfunc (t *T) M() *T { return t }\n\nfunc Deep(x0 *T) {\n"
	for i := range maxCallDepth + 500 {
		deep += fmt.Sprintf("\tx%d := x%d.n\n", i+1, i)
	}
	deep += fmt.Sprintf("\tx%d.M()\n}\n", maxCallDepth+500)
	vars := "package p\n\ntype T struct{}\n\nfunc (T) M() {}\n\n"
	for i := range maxCallDepth + 500 {
		vars += fmt.Sprintf("var v%d = v%d\n", i, i+1)
	}
	vars += fmt.Sprintf("var v%d T\n\nfunc Use() { v0.M() }\n", maxCallDepth+500)
	chain := "package p\n\ntype T struct{}\n\nfunc (t *T) M() *T { return t }\n\nfunc Use(t *T) { t" + strings.Repeat(".M()", 2000) + " }\n"
	for name, source := range map[string]string{
		"deep locals": deep, "deep variables": vars, "long chain": chain,
		"clause": `package p

import "go/ast"

type user struct{}

func (user) name() {}

func f(v any, w any) {
	switch user := v.(type) {
	case *user:
		user.name()
	case []user, map[string]user:
		user.name()
	case func() (user, error):
		user().name()
	case struct{ user }:
		user.name()
	case interface{ user() user }:
		user.user().name()
	}
	switch ast := v.(type) {
	case *ast.Ident:
		ast.Pos()
	}
	switch a := v.(type) {
	case *a:
		switch b := w.(type) {
		case *a, *b:
			b.name()
		case chan a:
			(<-b).name()
			switch a := b.(type) {
			case b:
				a.name()
			}
		}
	}
	switch v := v.(type) {
	case v:
		v.name()
	}
}
`,
		"values": `package p

var a, b = b, a
var c = c.d.e()
var d = func() T { return d }()
var e = e[0]
var g = *g
var h = &h
var i, j = j(), i()
const k = k

type T struct{}

func (T) M() T { return x.M() }

var x = x.M()

func f() {
	a.M(); b.M(); c.M(); d.M(); e.M(); g.M(); h.M(); i.M(); j.M(); k.M(); x.M()
	y := y.M()
	y.M()
	var z = func() T { return z.M() }()
	z.M()
	for q := range q { q.M() }
	var r T = r
	r.M()
	u, w := w, u
	u.M(); w.M()
}
`,
		"types": `package p

type A A
type B C
type C B
type D = D
type E = F
type F = *E
type G struct{ G }
type H struct{ *I }
type I struct{ *H; J }
type J interface{ J; K }
type K interface{ J }
type L []L
type M map[M]M
type N func() N
type O *O
type P = *P
type Q chan Q
type R[X any] struct{ *R[R[X]]; f X }
type S = R[S]

func (D) M() {}
func (E) M() {}
func (P) M() {}
func (S) M() {}

func f(a A, b B, c C, d D, e E, g G, h H, i I, j J, k K, l L, m M, n N, o O, p P, q Q, r R[A], s S) {
	a.M(); b.M(); c.M(); d.M(); e.M(); g.M(); h.M(); i.M(); j.M(); k.M(); l.M(); m.M(); n.M(); o.M(); p.M(); q.M(); r.M(); s.M()
	l[0][0][0].M(); m[m][m].M(); n()()().M(); (***o).M(); (**p).M(); (<-<-q).M(); (*o).M(); (*p).M()
	for _, x := range l { for _, y := range x { y.M() } }
}
`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			run := runStructure(t, root)
			if g := run.files["p.go"].Go; g == nil || g.Calls == nil {
				t.Fatal("the file has no call payload: nothing was tried")
			}
		})
	}
}

// TestGoCallsDamagedPayload: a payload that is not the extractor's gives no
// call and no panic.
func TestGoCallsDamagedPayload(t *testing.T) {
	for _, nodes := range []string{"s", "sM", "sM 9", "c 1", "g 0 5\nx 1", "q 1", "nA\nsM 2", "nA\nsM x", "nA\nc 1 -1"} {
		files := map[string]facts.Facts{"a.go": {Package: "a", Exports: map[string]string{}, Go: &facts.GoFacts{Calls: &facts.GoCalls{Nodes: nodes, Decls: "TA 7\nFf -3\nMA.M 1"}},
			Calls: []facts.Call{{Source: "function:a.go#f", Callee: 1}, {Source: "function:a.go#f", Callee: 2}, {Source: "function:a.go#f", Callee: 99}}}}
		_, edges, _ := Link(files, nil)
		for _, e := range edges {
			t.Errorf("%q: edge %v", nodes, e)
		}
	}
}
