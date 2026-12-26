// Package ca23x (T147 review, A3): a field of a generic struct whose type parameter has the
// name of a type of the package, declared in another module of the repository.
package ca23x

import (
	"example.com/shared"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "ca23x"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

func change() {
	b := shared.Box[cobra.Command]{At: runCmd.Root()}
	*b.At = cobra.Command{Use: "other", Run: runRun}
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
