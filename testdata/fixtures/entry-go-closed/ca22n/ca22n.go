// Package ca22n (T147 review, A3): an alias declared in a function with the
// name of a type of the package.
package ca22n

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22n"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

type node struct{ n int }

func change() {
	type node = cobra.Command
	var p *node = runCmd.Root()
	*p = node{Use: "other", Run: runRun}
}

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
