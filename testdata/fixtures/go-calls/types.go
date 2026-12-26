// Package calls holds one function per way a call can be written.
package calls

import "example.test/calls/sub"

type A struct{ Next *A }

func (*A) Run() {}

func (A) Twin() (A, B) { return A{}, B{} }

type B struct{ Up A }

func (B) Run() {}

func (B) Only() {}

type Runner interface{ Run() }

type (
	Same         = A
	Point        = *A
	Chain        = Same
	Far          = sub.Store
	Many         = []B
	BoxOf[P any] = Box[P]
)

// Reset is declared with an alias as its receiver: a method of A.
func (a Same) Reset() {}

// Clear is declared with an alias of *A: a method of A.
func (a Point) Clear() {}

// Quiet has a parenthesised receiver: it has no node.
func (a Named) Quiet() {}

func (Base) Quiet() {}

type Base struct{ Inner B }

func (Base) Ping() {}

func (Base) Run() {}

type Named struct {
	Base
	Ping2 B
}

// Like has the fields of Named and the methods of Base, not those of Named.
type Like Named

func (Named) Run() {}

type AlsoRunner Runner

type Pointer *Named

func Stated(a A, b *A, c sub.Store, d Box[int], e *(A)) {
	a.Run()
	b.Run()
	c.Load()
	d.Get()
	e.Run()
	var f, g A
	f.Run()
	g.Run()
}

func Double(a **A, b *Point) {
	(*a).Run()
	(*b).Run()
}

func Aliases(a Same, b Point, c Chain, d Far, e Many, f BoxOf[int]) {
	a.Run()
	b.Run()
	c.Run()
	d.Load()
	e[0].Run()
	f.Get()
}

func AliasReceiver(a A, b *A) {
	a.Reset()
	b.Clear()
}

func Defined(a Like) {
	a.Run()
	a.Ping()
	a.Base.Run()
}

func DefinedInterface(a AlsoRunner) { a.Run() }

func (p Holder) Pointer(a Pointer) {
	a.Base.Run()
	a.Inner.Only()
}

type (
	Way          *Named
	WayOf[X any] *Twice[X]
	Twice[X any] struct{ Base }
	Again        Way
	WayAlias     = Way
)

func (Twice[X]) Run() {}

// Dereferenced reads what a declared pointer type points to: Named has its
// own Run, which hides Base's.
func Dereferenced(p Way, q WayOf[int], r Again, s WayAlias, t *Way, list []Way) {
	(*p).Run()
	(*q).Run()
	(*r).Run()
	(*s).Run()
	(**t).Run()
	(*list[0]).Run()
	x := *p
	x.Run()
	(*new(Way)).Base.Run()
	(**new(Way)).Run()
	y := &x
	(*y).Run()
	(**&y).Run()
	p.Ping2.Run()
}

func Parenthesised(a Named) { a.Quiet() }

type Holder struct {
	part struct {
		*A
		list []struct{ b B }
	}
}

func (h Holder) Unnamed() {
	h.part.Run()
	h.part.list[0].b.Run()
	var v struct{ B }
	v.Run()
}
