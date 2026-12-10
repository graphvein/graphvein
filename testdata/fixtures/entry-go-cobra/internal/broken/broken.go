// Package broken adds a command to itself: cobra panics (ECB-P2).
package broken

import "github.com/spf13/cobra"

// Root builds the root; AddCommand(r) panics.
func Root() *cobra.Command {
	r := &cobra.Command{Use: "broken"}
	r.AddCommand(r)
	return r
}

// Execute runs the root.
func Execute() error { return Root().Execute() }
