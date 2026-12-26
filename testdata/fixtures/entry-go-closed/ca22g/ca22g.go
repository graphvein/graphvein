// Package ca22g (T147 review, A3): the type parameter in a function
// parameter, a slice and a generic receiver.
package ca22g

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22g"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

type item struct{ n int }

func each[item any](v item, get func() *item) { *get() = v }

func all[item any](v item, list []*item) {
	for _, x := range list {
		*x = v
	}
}

type box[item any] struct{ at *item }

func (b box[item]) put(v item) { *b.at = v }

func change() {
	each(cobra.Command{Use: "other", Run: runRun}, runCmd.Root)
	all(cobra.Command{Use: "other", Run: runRun}, []*cobra.Command{runCmd.Root()})
	box[cobra.Command]{at: runCmd.Root()}.put(cobra.Command{Use: "other", Run: runRun})
}

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
