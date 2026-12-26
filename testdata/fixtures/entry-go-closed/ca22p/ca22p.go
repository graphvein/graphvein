// Package ca22p (T147 review, A1): the same in a parameter, although every
// call passes an address.
package ca22p

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22p"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

func apply(p, q *cobra.Command, v cobra.Command) {
	r := &p
	*r = q
	*p = v
}

func change() {
	var spare cobra.Command
	apply(&spare, runCmd.Root(), cobra.Command{Use: "other", Run: runRun})
}

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
