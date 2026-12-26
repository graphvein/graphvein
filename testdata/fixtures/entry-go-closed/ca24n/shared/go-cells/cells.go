// Package cells stores values.
package cells

// Put stores v.
func Put[T any](p *T, v T) { *p = v }
