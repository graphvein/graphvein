// Package other declares a struct with a refused jsonschema tag on a field
// named with a non-ASCII capital.
package other

// Bad is reached from package unitag.
type Bad struct {
	Ü string `json:"u" jsonschema:"x=y"`
}
