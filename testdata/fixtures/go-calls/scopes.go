package calls

import "example.test/calls/sub"

func newB() B { return B{} }

func pair() (int, B) { return 0, B{} }

func helper() {}

func Before(s A) {
	s.Run()
	{
		s.Run()
		s := newB()
		s.Run()
	}
}

func After(s A, ok bool) {
	if s := newB(); ok {
		s.Run()
	}
	s.Run()
}

func Hidden(helper func(), sub B) {
	helper()
	sub.Run()
}

func Visible() {
	{
		helper := func() {}
		helper()
	}
	helper()
	sub.Open()
}

func Self(x A) {
	{
		x := x.Next
		x.Run()
		_, x2 := x.Twin()
		x2.Run()
	}
}

func Redeclared() {
	r, b := A{}.Twin()
	r.Run()
	n, b := pair()
	_ = n
	b.Run()
}

func Headers(list []B, c chan B, s A) {
	for _, s := range list {
		s.Run()
	}
	for s := newB(); ; {
		s.Run()
		break
	}
	switch s := newB(); {
	default:
		s.Run()
	}
	select {
	case s := <-c:
		s.Run()
	case s, ok := <-c:
		_ = ok
		s.Run()
	}
	s.Run()
}

func Clauses(v any, w Runner) {
	switch x := v.(type) {
	case A:
		x.Run()
		func() { x.Run() }()
	case *B:
		y := x
		y.Run()
	case Runner:
		x.Run()
	case nil:
	}
	switch x := w.(type) {
	case A2, *B:
		x.Run()
	case nil:
		x.Run()
	default:
		x.Run()
	}
}

type A2 struct{ B }

func ClauseAgain(v any) {
	switch x := v.(type) {
	case Runner:
		n, x := pair()
		_ = n
		x.Run()
	}
}

func LocalType() {
	type A struct{ B }
	var x A
	x.Run()
	x.Only()
	y := A{}
	y.Run()
}

func LocalGroup() {
	type (
		list[P any] []P
		A           struct{ B }
	)
	var x A
	x.Run()
	_ = list[int]{}
}

func Labels() {
A:
	for {
		B{Up: A{}}.Run()
		break A
	}
}

type user struct{}

func (user) name() {}

// ClauseOwn names the switch's variable like the types and packages of its
// clauses, which mean the declarations outside.
func ClauseOwn(v any) {
	switch user := v.(type) {
	case *user:
		user.name()
	case []user:
		user[0].name()
	}
	switch sub := v.(type) {
	case *sub.Store:
		sub.Load()
	case func() sub.Part:
		sub().Work()
	}
}
