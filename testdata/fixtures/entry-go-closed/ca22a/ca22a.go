// Package ca22a (T147 review, A1): a pointer whose own address is taken
// is written through it: it no longer points to the variable it was bound
// to, and the store renames the root. Every command is refused.
package ca22a

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22a"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

func change() {
	var spare cobra.Command
	p := &spare
	pp := &p
	*pp = runCmd.Root()
	*p = cobra.Command{Use: "other", Run: runRun}
}

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
