// Package shared stores values.
package shared

// Put stores v.
func Put[T any](p *T, v T) { *p = v }
