// Package ca22e (T147 review, C3): Execute on a parameter and on the result
// of a function that returns a call: neither names a command, and a notice
// says so.
package ca22e

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22e"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

func build() *cobra.Command { return rootCmd.Root() }

// Execute runs the command it is given.
func Execute(root *cobra.Command) error { return root.Execute() }

// ExecuteBuilt runs the command a function returns.
func ExecuteBuilt() error {
	cmd := build()
	return cmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
