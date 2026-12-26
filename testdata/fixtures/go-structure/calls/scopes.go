// Package calls holds the call cases of rows GS-C1 to GS-C3: which
// declaration of a name is in scope where the call is written.
package calls

import "example.test/structure/calls/dep"

type A struct{}

func (A) Run() {}

type B struct{}

func (B) Run() {}

type Runner interface{ Run() }

type Box[T any] struct{ V T }

func (Box[T]) Run() {}

func newB() B { return B{} }

func run() {}

// Stated calls A.Run through every declaration that states the type.
func (a A) Stated(p *A, b Box[int], ok bool) (r A) {
	a.Run()
	p.Run()
	b.Run()
	r.Run()
	var v A
	v.Run()
	if ok {
		v.Run()
	}
	return
}

// Before calls A.Run once, before the inner variable exists.
func Before(s A) {
	{
		s.Run()
		s := newB()
		s.Run()
	}
}

// After calls A.Run once, after the block of the inner variable.
func After(s A, ok bool) {
	if s := newB(); ok {
		s.Run()
	} else {
		s.Run()
	}
	s.Run()
}

// Switch hides the parameter with the type switch's variable.
func Switch(s A, v any) {
	switch s := v.(type) {
	case B:
		s.Run()
	}
}

// Range hides the parameter with a range variable.
func Range(s A, list []B) {
	for _, s := range list {
		s.Run()
	}
}

// For hides the parameter with the loop's variable.
func For(s A) {
	for s := newB(); ; {
		s.Run()
		return
	}
}

// Receive hides the parameter with a select clause's variable.
func Receive(s A, c chan B) {
	select {
	case s := <-c:
		s.Run()
	}
}

// Param has a type parameter with the name of a package type.
func Param[A Runner](x A) { x.Run() }

// Method has a receiver type parameter with the name of a package type.
func (b Box[A]) Method(x A) { any(x).(Runner).Run() }

// Inner declares a type with the name of a package type.
func Inner() {
	type A struct{ B }
	var x A
	x.Run()
}

// InnerAfter calls the package's A.Run before the inner type exists.
func InnerAfter() {
	var x A
	x.Run()
	type A struct{ B }
	x.Run()
}

// Twice declares the name with var in two blocks: nothing is claimed.
func Twice() {
	{
		var x A
		x.Run()
	}
	{
		var x B
		x.Run()
	}
}

// Named has a function result with the name of a package function.
func Named() (run func()) {
	run = func() {}
	run()
	return
}

// Converted declares a type with the name of a package function.
func Converted(n int) any {
	type run int
	return run(n)
}

// Received hides a package function with a select clause's variable.
func Received(c chan func()) {
	select {
	case run := <-c:
		run()
	}
}

// Import calls dep.Load.
func Import() { dep.Load() }

// Result hides the import with a result.
func Result() (dep dep.Store) {
	dep.Load()
	return
}

// Plain calls run.
func Plain() { run() }
