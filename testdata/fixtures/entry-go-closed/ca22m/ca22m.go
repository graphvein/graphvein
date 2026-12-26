// Package ca22m (T147 review, A4): an alias of cobra.Command that another
// module of the repository declares.
package ca22m

import (
	"github.com/spf13/cobra"

	"example.com/shared"
)

var rootCmd = &cobra.Command{Use: "ca22m"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

func change() {
	var p *shared.Command = runCmd.Root()
	*p = shared.Command{Use: "other", Run: runRun}
}

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
