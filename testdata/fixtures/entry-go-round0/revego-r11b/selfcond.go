// Package selfcond is the "selfcond" program: a self-add in a branch that
// does not run (R11): no panic is claimed and the tree is kept.
package selfcond

import (
	"os"

	"github.com/spf13/cobra"
)

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "selfcond"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	if os.Getenv("ENTRY_FIXTURE_SELF") != "" {
		root.AddCommand(root)
	}
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runA(cmd *cobra.Command, args []string) {}
