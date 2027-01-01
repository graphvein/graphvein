package calls

import "example.test/calls/sub"

type Level int

func (Level) Name() {}

const (
	low Level = iota
	mid
	high = Level(9)
	top
	bare = 1
)

var (
	first, second         = A{}, B{}
	count, fromTwo        = pair()
	stated         Runner = B{}
	store                 = sub.Open()
	table                 = map[string]func() B{"b": func() B { second.Run(); return B{} }}
	again                 = first
)

func Constants() {
	low.Name()
	mid.Name()
	high.Name()
	top.Name()
	const own, next = Level(1), low
	own.Name()
	next.Name()
	const (
		a Level = 1
		b
	)
	b.Name()
}

func Package() {
	first.Run()
	second.Run()
	fromTwo.Run()
	stated.Run()
	store.Load()
	again.Run()
	table["b"]().Run()
	sub.Default.Load()
	sub.Default.Part.Work()
}

func Made(v any, p *B, list []B) {
	B{}.Run()
	(&B{}).Run()
	new(B).Run()
	new(*p).Run()
	new(newB()).Run()
	make(Many, 1)[0].Run()
	Named(Like{}).Run()
	(*Named)(nil).Run()
	v.(B).Run()
	v.(Runner).Run()
	(*p).Run()
	list[1:][0].Run()
	if b, ok := v.(B); ok {
		b.Run()
	}
}

type Maker struct {
	make func() (B, error)
	part *Maker
}

func (Maker) One() *Named { return nil }

func (Maker) Two() (a, b B, n Named) { return }

func Results(m Maker) {
	newB().Run()
	m.One().Run()
	_, _, n := m.Two()
	n.Run()
	b, _ := m.part.part.make()
	b.Run()
	func() B { return B{} }().Run()
	f := m.One
	f().Run()
	_, c := pair()
	c.Run()
	var d, e = m.One(), m
	d.Run()
	e.One()
}

func take(b *B) B { return *b }

// Newer has values as the argument of new (Go 1.26).
func Newer(m Maker) {
	take(new(newB())).Run()
	take(new(m.One().Inner))
}

func CommaOk(m map[string]B, c chan B, v any) {
	a, ok := m["a"]
	a.Run()
	b, _ := <-c
	b.Run()
	d, _ := v.(B)
	d.Run()
	_ = ok
}

type Inbox chan B

func Elements(a [2]B, b *[2]B, m map[B]*A, c Inbox, r <-chan A, n [][]B, v ...B) {
	a[0].Run()
	b[1].Run()
	m[B{}].Run()
	(<-c).Run()
	x := <-r
	x.Run()
	n[0][1].Run()
	v[0].Run()
}

func Ranges(a [2]B, b *[2]B, m map[B]*A, c Inbox, seq func(func(B) bool), v ...B) {
	for _, x := range a {
		x.Run()
	}
	for _, x := range b {
		x.Run()
	}
	for k, x := range m {
		k.Run()
		x.Run()
	}
	for x := range c {
		x.Run()
	}
	for _, x := range v {
		x.Run()
	}
	for x := range seq {
		x.Run()
	}
	for i := range Level(3) {
		i.Name()
	}
}

func Others(list []B) {
	(low + mid).Name()
	max(low, mid).Name()
	append(list, B{})[0].Run()
	for _, x := range append(list, B{}) {
		x.Run()
	}
}

// Newest has literals in new: they are no types (Go 1.26).
func Newest() {
	_ = new("text")
	_ = new(1 + 2)
	_ = new(func() { newB() })
	_ = new([]B{newB()})
	_ = new(map[string]int{"a": flag(new(true))})
}

func flag(b *bool) int { return 0 }
