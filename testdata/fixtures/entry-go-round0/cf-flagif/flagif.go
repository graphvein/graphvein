// Package flagif (startup checks, pflag's flag definitions): a flag whose
// name the rows do not read is defined in a branch. The check may run on
// some serving run and is not evaluated: the handlers are unproven in the
// fact tier and rest on EA-3 in the inferred tier (the extra run defines
// it once: the program serves in both runs).
package flagif

import (
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "flagif", Run: run}
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		root.Flags().String(strings.ToLower("Mode"), "", "a flag")
	}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
