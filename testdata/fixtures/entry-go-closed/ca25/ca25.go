// Package ca25 (T147 review, A6): the address of a field of the command a
// method returns: the root is renamed through it.
package ca25

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca25"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

func change() {
	p := &runCmd.Root().Use
	*p = "other"
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
