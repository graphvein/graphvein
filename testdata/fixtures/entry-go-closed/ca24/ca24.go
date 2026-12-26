// Package ca24 (T147 review): a generic helper of another module of the
// repository that only ever gets the address of a number: the commands keep
// their names.
package ca24

import (
	"example.com/base24"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "ca24"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

func change() {
	var n int
	base24.Put(&n, 1)
	put(&n, 2)
}

func put[T any](p *T, v T) { base24.Put(p, v) }

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
