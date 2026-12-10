// Package ca3 (A3): RemoveCommand through an interface parameter: an
// interface value may hold any command, so no child of the module is
// claimed.
package ca3

import "github.com/spf13/cobra"

type remover interface{ RemoveCommand(...*cobra.Command) }

var rootCmd = &cobra.Command{Use: "ca3", Run: run}

var bCmd = &cobra.Command{Use: "b", Run: run}

var cCmd = &cobra.Command{Use: "c", Run: run}

func drop(r remover) { r.RemoveCommand(bCmd) }

func init() {
	rootCmd.AddCommand(bCmd, cCmd)
	drop(rootCmd)
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
