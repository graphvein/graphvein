// Package late is the "late" program: a registration after a plain return
// (dead code, R6), a registration and a handler store after Execute (R4,
// R14): none of them is in effect when the program runs.
package late

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "late", Run: noop}

var aCmd = &cobra.Command{Use: "a", Run: runA}

var bCmd = &cobra.Command{Use: "b", Run: runA}

var cCmd = &cobra.Command{Use: "c", Run: runA}

func setup() {
	rootCmd.AddCommand(aCmd)
	return
	rootCmd.AddCommand(bCmd)
}

// Run builds and executes the root, then changes it.
func Run() {
	setup()
	x := &cobra.Command{Use: "x", Run: runA}
	rootCmd.AddCommand(x)
	_ = rootCmd.Execute()
	rootCmd.AddCommand(cCmd)
	x.Run = runB
}

func noop(cmd *cobra.Command, args []string) {}

func runA(cmd *cobra.Command, args []string) {}

func runB(cmd *cobra.Command, args []string) {}
