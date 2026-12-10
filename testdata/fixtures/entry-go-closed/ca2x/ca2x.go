// Package ca2x (A2 variant): RemoveCommand passed as a function value
// to a helper that calls it: the root is used where the rows cannot
// follow it.
package ca2x

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca2x", Run: run}

var dCmd = &cobra.Command{Use: "d", Run: run}

func apply(f func(...*cobra.Command), c *cobra.Command) { f(c) }

func init() {
	rootCmd.AddCommand(dCmd)
	apply(rootCmd.RemoveCommand, dCmd)
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
