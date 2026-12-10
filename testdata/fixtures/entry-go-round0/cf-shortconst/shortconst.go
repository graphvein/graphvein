// Package shortconst (grammar row GG-116; T104 review RG, A1): a left
// operand that is the literal deciding the result (false &&, true ||)
// keeps the right operand from ever running: its registration claims
// nothing. The other registration, reached on every run, is a fact; the
// implicit help follows the children every serving run has.
package shortconst

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "shortconst"}

func run(cmd *cobra.Command, args []string) {}

func addA() bool { root.AddCommand(&cobra.Command{Use: "a", Run: run}); return true }
func addB() bool { root.AddCommand(&cobra.Command{Use: "b", Run: run}); return true }
func addC() bool { root.AddCommand(&cobra.Command{Use: "c", Run: run}); return true }

// Execute builds and runs the program.
func Execute() {
	_ = false && addA()
	_ = (true) || addB()
	_ = addC()
	_ = root.Execute()
}
