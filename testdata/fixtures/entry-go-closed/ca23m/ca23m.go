// Package ca23m (T147 review, A3): a field of a generic struct whose type parameter has the
// name of a type of the package, stored through in a method.
package ca23m

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca23m"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

type item struct{ n int }

type box[item any] struct{ at *item }

func (b *box[item]) put(v item) { *b.at = v }

func change() {
	b := &box[cobra.Command]{at: runCmd.Root()}
	b.put(cobra.Command{Use: "other", Run: runRun})
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
