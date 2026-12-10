// Package flagloop (startup checks, pflag's flag definitions): a counted
// loop defines one literal name on every iteration. The definition may run
// more than once on the set, which the rows do not evaluate: the handlers
// are unproven in the fact tier and rest on EA-3 in the inferred tier
// (every run panics: "flag redefined").
package flagloop

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "flagloop", Run: run}
	for i := 0; i < 2; i++ {
		root.Flags().Bool("twice", false, "a flag")
	}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
