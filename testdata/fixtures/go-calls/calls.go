package calls

import "example.test/calls/sub"

func Expressions(a A) {
	A.Twin(a)
	(*A).Run(&a)
	sub.Store.Load(sub.Store{})
}

func Values(a A, list []func()) {
	f := a.Run
	f()
	g := helper
	g()
	list[0]()
	var m Maker
	m.make()
}

type Source interface {
	Part() B
	Inner
}

type Inner interface{ Deep() *Named }

func Interfaces(s Source, r Runner) {
	r.Run()
	s.Part().Run()
	s.Deep().Run()
	x := s.Deep()
	x.Ping()
}

func Bodyless(a A)

var handler = func(a A) {
	a.Run()
	helper()
}

func Literals(a A) {
	go func() {
		a.Run()
		helper()
		sub.Open()
		inner := func(a B) { a.Run() }
		inner(B{})
	}()
	Bodyless(a)
}

func Later(a A) {
	defer a.Run()
	go a.Reset()
	defer func() { a.Clear() }()
}

func Chained(m Maker) {
	m.One().Base.Inner.Up.Next.Twin()
	NewBox(m).Next.
		Next.
		Get()
}

func Conversions(n int) {
	_ = Level(n)
	_ = string("a")
	println(len("a"))
	Level(n).Name()
}
