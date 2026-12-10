// Package scope (grammar rows GG-56, GG-124): a local declared in a
// nested block has the name of an imported package; outside that block
// the name is the package, so the factory call before it is read.
package scope

import (
	"os"

	sub "example.com/r0/gscope/sub"
	"github.com/spf13/cobra"
)

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "gscope"}
	root.AddCommand(sub.NewCmd())
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		sub := "local"
		_ = sub
	}
	_ = root.Execute()
}
