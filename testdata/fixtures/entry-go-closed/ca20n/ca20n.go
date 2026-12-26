// Package ca20n (T147): the same generic function, one call passes the root
// that a cobra method returns: it renames the root, so every command of
// the module is refused (cli_name_dynamic).
package ca20n

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca20n"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func set[T any](into *T, v T) { *into = v }

// Rename replaces the root command.
func Rename(n *int) {
	set(n, 1)
	set(runCmd.Root(), cobra.Command{Use: "other"})
}

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
