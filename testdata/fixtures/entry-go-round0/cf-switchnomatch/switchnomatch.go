// Package switchnomatch (grammar rows GG-80, GG-83, GG-95): a switch
// without a default whose only clause returns; when no clause matches,
// the statement after it runs.
package switchnomatch

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

var rootCmd = &cobra.Command{Use: "swnone"}

func setup() {
	switch os.Getenv("ENTRY_FIXTURE_EXTRA") {
	case "":
		return
	}
	rootCmd.AddCommand(&cobra.Command{Use: "nomatch", Run: run})
}

// Main sets the program up and runs it.
func Main() {
	setup()
	_ = rootCmd.Execute()
}
