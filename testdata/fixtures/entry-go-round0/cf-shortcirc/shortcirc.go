// Package shortcirc (grammar row GG-116; T104 review RG, A1): the right
// operand of && and || runs only when the left one does not decide the
// result. A registration reached only through a right operand (an
// assignment, a condition, a return, a composite literal, an argument) is
// conditional; the extra run takes every right operand, the base run none.
package shortcirc

import (
	"os"

	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "shortcirc"}

func run(cmd *cobra.Command, args []string) {}

func extra() bool { return os.Getenv("ENTRY_FIXTURE_EXTRA") != "" }

func addA() bool { root.AddCommand(&cobra.Command{Use: "a", Run: run}); return true }
func addB() bool { root.AddCommand(&cobra.Command{Use: "b", Run: run}); return true }
func addC() bool { root.AddCommand(&cobra.Command{Use: "c", Run: run}); return true }
func addD() bool { root.AddCommand(&cobra.Command{Use: "d", Run: run}); return true }
func addE() bool { root.AddCommand(&cobra.Command{Use: "e", Run: run}); return true }

func check() bool { return extra() && addC() }

func use(bool) {}

// Execute builds and runs the program.
func Execute() {
	_ = extra() && addA()
	ok := !extra() || addB()
	_ = ok
	_ = check()
	if extra() && addD() {
		use(true)
	}
	flags := []bool{extra() && addE()}
	_ = flags
	_ = root.Execute()
}
