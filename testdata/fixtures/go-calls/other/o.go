// Package other is a module of its own.
package other

type Thing struct{}

func (Thing) Do() {}

func New() Thing { return Thing{} }
