// Package main (T104 second review RG2, A2; toolchain row GT-9): a cgo
// file's init function runs after the init functions of the package's
// other files whatever its name, and only in builds with cgo. Here it
// executes the root: the child z.go's init adds before it is served on
// every serving run (only builds with cgo serve).
package main

import "C"

func init() {
	_ = root.Execute()
}
