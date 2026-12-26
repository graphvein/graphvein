// Package ca24n (T147 review): the package of the other module does not have the
// name of its folder, and one call passes the root: every command is refused.
package ca24n

import (
	"example.com/ca24nshared/go-cells"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "ca24n"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

func change() {
	var n int
	cells.Put(&n, 1)
	cells.Put(runCmd.Root(), cobra.Command{Use: "other", Run: runRun})
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
