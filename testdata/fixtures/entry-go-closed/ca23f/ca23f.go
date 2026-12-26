// Package ca23f (T147 review, A3): a field of a generic struct whose type parameter has the
// name of a type of the package, the struct itself a field.
package ca23f

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca23f"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

type item struct{ n int }

type box[item any] struct{ at *item }

type outer struct{ in box[cobra.Command] }

func change() {
	o := outer{in: box[cobra.Command]{at: runCmd.Root()}}
	*o.in.at = cobra.Command{Use: "other", Run: runRun}
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
