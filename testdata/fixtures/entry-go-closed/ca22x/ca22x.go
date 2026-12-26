// Package ca22x (T147 review, A5): a generic function of another module of
// the repository stores through the pointer it is given.
package ca22x

import (
	"github.com/spf13/cobra"

	"example.com/shared"
)

var rootCmd = &cobra.Command{Use: "ca22x"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

func change() { shared.Put(runCmd.Root(), cobra.Command{Use: "other", Run: runRun}) }

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
