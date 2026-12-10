// Package block (REVEGO2 V-R6): a plain block holding only a return,
// before a registration in a helper: the registration is dead.
package block

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "vr6"}

func setup() {
	rootCmd.AddCommand(&cobra.Command{Use: "a", Run: runA})
	{
		return
	}
	rootCmd.AddCommand(&cobra.Command{Use: "dead", Run: runA})
}

// Main sets the root up and runs it.
func Main() {
	setup()
	_ = rootCmd.Execute()
}

func runA(cmd *cobra.Command, args []string) {}
