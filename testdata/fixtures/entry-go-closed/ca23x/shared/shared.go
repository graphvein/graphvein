// Package shared holds a generic struct.
package shared

// Item is a type of the package.
type Item struct{ N int }

// Box holds a pointer.
type Box[Item any] struct{ At *Item }
