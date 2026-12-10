// Package compl is the "compl" program: the completion command disabled by
// a store of the whole CompletionOptions struct (R5): default_commands is
// not claimed.
package compl

import "github.com/spf13/cobra"

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "compl"}
	root.AddCommand(&cobra.Command{Use: "a", Run: noop})
	root.CompletionOptions = cobra.CompletionOptions{DisableDefaultCmd: true}
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func noop(cmd *cobra.Command, args []string) {}
