// Package predeclared declares names Go declares itself.
package predeclared

type T struct{}

func (T) Run() {}

type U struct{}

func (U) Run() {}

func new(T) U { return U{} }

func max(a, b int) T { return T{} }

func Calls() {
	new(T{}).Run()
	max(1, 2).Run()
	cap := func(T) U { return U{} }
	cap(T{}).Run()
}

type rune struct{ T }

func (rune) Run() {}

func Basic(r rune) { r.Run() }
