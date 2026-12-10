// Package ungated is the "ungated" program: tweak.go, which imports no
// cobra package, renames a child, replaces its handler and removes
// another (R3, P4): the children are not claimed.
package ungated

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ungated", Run: noop}

var aCmd = &cobra.Command{Use: "a", Run: runA}

var bCmd = &cobra.Command{Use: "b", Run: runA}

func init() {
	rootCmd.AddCommand(aCmd, bCmd)
	tweak()
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func noop(cmd *cobra.Command, args []string) {}

func runA(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
