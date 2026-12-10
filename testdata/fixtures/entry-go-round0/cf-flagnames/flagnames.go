// Package flagnames (startup checks, pflag's flag definitions): a range
// over a call's result defines flags whose names the rows do not read. The
// check may run and is not evaluated: the handlers are unproven in the
// fact tier and rest on EA-3 in the inferred tier (the names differ: the
// program serves).
package flagnames

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

func names() []string { return []string{"alpha", "beta"} }

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "flagnames", Run: run}
	for _, n := range names() {
		root.Flags().String(n, "", "a flag")
	}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
