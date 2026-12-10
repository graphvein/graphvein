// Package forever: a loop nothing ends (grammar row GG-75): what follows
// it never runs.
package forever

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds the root, then spins.
func Execute() {
	root := &cobra.Command{Use: "forever"}
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	go func() { _ = root.Execute() }()
	n := 0
	for {
		n++
	}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
