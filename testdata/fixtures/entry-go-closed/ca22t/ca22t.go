// Package ca22t (T147 review, A3): a type parameter with the name of a type
// of the package.
package ca22t

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca22t"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

type item struct{ n int }

func set[item any](p *item, v item) { *p = v }

func change() { set(runCmd.Root(), cobra.Command{Use: "other", Run: runRun}) }

// Execute renames the root and runs it.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
