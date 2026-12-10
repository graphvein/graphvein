// Package fallthru (grammar rows GG-80, GG-83, GG-84, GG-86): a
// fallthrough runs the next clause's body although its expression does
// not match; the default clause runs in the other runs.
package fallthru

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "fall"}
	switch os.Getenv("ENTRY_FIXTURE_EXTRA") {
	case "":
		root.AddCommand(&cobra.Command{Use: "first", Run: run})
		fallthrough
	case "never-set":
		root.AddCommand(&cobra.Command{Use: "second", Run: run})
	default:
		root.AddCommand(&cobra.Command{Use: "other", Run: run})
	}
	_ = root.Execute()
}
