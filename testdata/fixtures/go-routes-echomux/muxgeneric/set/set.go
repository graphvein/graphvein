// Package set stores whole values of any type; it imports nothing.
package set

func To[T any](p *T, v T) { *p = v }

type Box[T any] struct{ Held *T }

func (b Box[T]) Put(v T) { *b.Held = v }
