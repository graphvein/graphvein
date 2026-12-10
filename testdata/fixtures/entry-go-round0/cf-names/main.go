// Command names (Go specification, "Import declarations", "Predeclared
// identifiers", "Declarations and scope"; grammar rows GG-14, GG-56,
// GG-116): cobra is imported under another name; the module package in
// directory reg is named registry by its package clause; a local named
// false shadows the predeclared constant, so the right operand of
// `false && ..` runs ('f' is served: the capture reads the token, so the
// pass claims nothing for 'f', a refusal).
package main

import (
	cb "github.com/spf13/cobra"

	"example.com/r0/names/reg"
)

var root = &cb.Command{Use: "names"}

func run(cmd *cb.Command, args []string) {}

func addF() bool { root.AddCommand(&cb.Command{Use: "f", Run: run}); return true }

func main() {
	root.AddCommand(&cb.Command{Use: "a", Run: run})
	root.AddCommand(registry.New())
	false := true
	_ = false && addF()
	_ = root.Execute()
}
