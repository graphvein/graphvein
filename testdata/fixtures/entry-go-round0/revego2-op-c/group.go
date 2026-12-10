// Package group (REVEGO2 open point, cobra): a child naming a group its
// parent never adds, added in a branch: every run that adds it panics
// in Execute (group id 'nope' is not defined); the other runs serve
// "plain" only.
package group

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "opc", Run: run}

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "plain", Run: run})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		rootCmd.AddCommand(&cobra.Command{Use: "grouped", GroupID: "nope", Run: run})
	}
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
