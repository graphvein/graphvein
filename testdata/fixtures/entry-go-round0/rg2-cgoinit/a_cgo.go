// The cgo file: its init adds the child. The go command passes cgo files
// to the compiler after every other file of the package.
package main

import "C"

func init() { root.AddCommand(child) }
