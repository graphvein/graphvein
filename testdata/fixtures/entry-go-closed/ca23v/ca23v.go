// Package ca23v (T147 review, A3): a field of a generic struct whose type parameter has the
// name of a type of the package, stored through a declared var.
package ca23v

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca23v"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

type item struct{ n int }

type box[item any] struct{ at *item }

func change() {
	var b box[cobra.Command]
	b.at = runCmd.Root()
	*b.at = cobra.Command{Use: "other", Run: runRun}
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
