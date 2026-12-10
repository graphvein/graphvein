// Package dead (REVEGO R6): a plain return in a helper's straight-line
// part makes the registration after it unreachable (go build accepts it).
package dead

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "r6"}

var aCmd = &cobra.Command{Use: "a", Run: runA}

var bCmd = &cobra.Command{Use: "b", Run: runB}

func setup() {
	rootCmd.AddCommand(aCmd)
	return
	rootCmd.AddCommand(bCmd)
}

// Main sets the root up and runs it.
func Main() {
	setup()
	_ = rootCmd.Execute()
}

func runA(cmd *cobra.Command, args []string) {}

func runB(cmd *cobra.Command, args []string) {}
