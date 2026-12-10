// Package flagiffail (startup checks, pflag's flag definitions): a branch
// defines a literal name the root defines on every run. The check is
// proven to fail on every run that reaches it (the extra run panics: "flag
// redefined"): no handler of the program is claimed, in either tier.
package flagiffail

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "flagiffail", Run: run}
	root.Flags().Bool("verbose", false, "a flag")
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		root.Flags().Bool("verbose", false, "the same flag")
	}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
