// Package switchall (grammar rows GG-80, GG-84, GG-95): every clause
// of a switch with a default returns; the statement after the switch is
// reached by no run.
package switchall

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

var rootCmd = &cobra.Command{Use: "swall"}

func setup() {
	rootCmd.AddCommand(&cobra.Command{Use: "early", Run: run})
	switch os.Getenv("ENTRY_FIXTURE_EXTRA") {
	case "":
		return
	default:
		return
	}
	rootCmd.AddCommand(&cobra.Command{Use: "dead", Run: run})
}

// Main sets the program up and runs it.
func Main() {
	setup()
	_ = rootCmd.Execute()
}
