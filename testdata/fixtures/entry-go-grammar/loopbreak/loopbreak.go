// Package loopbreak: a loop without condition with a break (GG-93): what
// follows may run.
package loopbreak

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// root is the program's root command.
var root = &cobra.Command{Use: "loopbreak"}

// Execute registers and runs the root; register builds the root after a loop that ends.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows its first
// statement is conditional unless that statement provably returns.
func register() {
	n := 0
	for {
		n++
		if n > 2 {
			break
		}
	}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
