// Package comphelper is the "comphelper" program: the completion command
// disabled through a helper's parameter (R5): default_commands is not
// claimed.
package comphelper

import "github.com/spf13/cobra"

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "comphelper"}
	root.AddCommand(&cobra.Command{Use: "a", Run: noop})
	configure(root)
	return root
}

func configure(c *cobra.Command) {
	c.CompletionOptions.DisableDefaultCmd = true
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func noop(cmd *cobra.Command, args []string) {}
