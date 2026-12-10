// Package pruned removes a child after adding it (ECB-C1 refusal: no child
// of the root is claimed).
package pruned

import "github.com/spf13/cobra"

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "pruned"}
	old := &cobra.Command{Use: "old", Run: noop}
	keep := &cobra.Command{Use: "keep", Run: noop}
	root.AddCommand(old, keep)
	root.RemoveCommand(old)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func noop(cmd *cobra.Command, args []string) {}
