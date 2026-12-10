// Package late (REVEGO R4): a registration after the root's Execute in
// the same function: "late" is added after the program ran.
package late

import "github.com/spf13/cobra"

// Main adds a, executes the root, then adds late.
func Main() {
	root := &cobra.Command{Use: "r4"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	_ = root.Execute()
	root.AddCommand(&cobra.Command{Use: "late", Run: runLate})
}

func runA(cmd *cobra.Command, args []string) {}

func runLate(cmd *cobra.Command, args []string) {}
