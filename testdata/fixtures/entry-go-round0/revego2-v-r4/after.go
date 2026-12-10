// Package after (REVEGO2 V-R4): a handler store in a helper called after
// Execute: the old handler is the one that ran.
package after

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "vr4"}

var aCmd = &cobra.Command{Use: "a", Run: runOld}

func rewire() { aCmd.Run = runNew }

// Main builds, executes, then rewires.
func Main() {
	rootCmd.AddCommand(aCmd)
	_ = rootCmd.Execute()
	rewire()
}

func runOld(cmd *cobra.Command, args []string) {}

func runNew(cmd *cobra.Command, args []string) {}
