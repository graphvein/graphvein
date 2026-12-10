// Package deferargs (grammar rows GG-96, GG-97; T104 review RG, C1): the
// function value and the arguments of a go or defer statement's call are
// evaluated where the statement is written; only the call runs later or
// on another goroutine. 'b' and 'c' are registered on every run before
// Execute; 'd', in the deferred function's own body, runs after it.
package deferargs

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "deferargs"}

func run(cmd *cobra.Command, args []string) {}

func finish(bool) {}

func addB() bool { root.AddCommand(&cobra.Command{Use: "b", Run: run}); return true }
func addC() bool { root.AddCommand(&cobra.Command{Use: "c", Run: run}); return true }
func addD(bool) { root.AddCommand(&cobra.Command{Use: "d", Run: run}) }

// Execute builds and runs the program.
func Execute() {
	defer finish(addB())
	go finish(addC())
	defer addD(true)
	_ = root.Execute()
}
