// Package alias (REVEGO2 A8): a child aliased "completion" by a store:
// cobra adds no completion command, and "a8 completion" runs runB.
package alias

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "a8"}

var bCmd = &cobra.Command{Use: "b", Run: runB}

func init() {
	bCmd.Aliases = []string{"completion"}
	rootCmd.AddCommand(bCmd)
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runB(cmd *cobra.Command, args []string) {}
