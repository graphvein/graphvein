// Package selfif (startup checks, cobra's self-add): the root is added as
// its own child in a branch. The check fails on every run that reaches it
// (the extra run panics): no handler of the program is claimed, in either
// tier; no panic is claimed (the base run serves).
package selfif

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "selfif", Run: run}
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		root.AddCommand(root)
	}
	_ = root.Execute()
}
