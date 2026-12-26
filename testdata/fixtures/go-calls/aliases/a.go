// Package aliases declares a method on an alias of an alias.
package aliases

type Base struct{}

func (Base) Run() {}

type T struct{ Base }

type (
	hop = T
	Hop = hop
)

func (Hop) Run() {}

func Use(t T, h Hop) {
	t.Run()
	h.Run()
}
