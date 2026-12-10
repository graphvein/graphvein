// Package ca2 (A2): RemoveCommand taken as a method value removes d:
// the root is used where the rows cannot follow it.
package ca2

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca2"}

var dCmd = &cobra.Command{Use: "d", Run: run}

func init() {
	rootCmd.AddCommand(dCmd)
	rm := rootCmd.RemoveCommand
	rm(dCmd)
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
