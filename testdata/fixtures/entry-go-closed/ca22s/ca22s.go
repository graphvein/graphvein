// Package ca22s (T147 review, A2): a name declared in an inner block hides a
// parameter; the assignment to the parameter says nothing about it.
package ca22s

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22s"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

func apply(p *int, x any) {
	p = new(int)
	*p = 1
	if p, ok := x.(*cobra.Command); ok {
		*p = cobra.Command{Use: "other", Run: runRun}
	}
}

func change() { apply(nil, runCmd.Root()) }

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
