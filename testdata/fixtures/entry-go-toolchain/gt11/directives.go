package gt11

import (
	_ "embed"
	_ "unsafe"
)

//go:generate echo generated at go generate time only

//go:embed directives.go
var source string

//line renamed.go:100
func helper() string { return source }
