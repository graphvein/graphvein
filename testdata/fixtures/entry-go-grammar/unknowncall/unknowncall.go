// Package unknowncall: a call of an unknown function (a call result,
// GG-100) may exit or block: what follows is conditional.
package unknowncall

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

func pick() func() { return func() {} }

// root is the program's root command.
var root = &cobra.Command{Use: "unknowncall"}

// Execute registers and runs the root; register calls a function value first.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows its first
// statement is conditional unless that statement provably returns.
func register() {
	pick()()
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
