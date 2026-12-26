//go:build !windows

package builds

var mask = func(int) int { return 0 }

type kind int

// Off calls the variable: no claim, Windows alone has the function.
func Off() { mask(2) }
