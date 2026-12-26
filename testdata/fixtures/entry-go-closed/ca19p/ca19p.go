// Package ca19p (T147): a store through a pointer a module function returns,
// the declared result a command: it may rewrite the root, so every command
// of the module is refused (cli_name_dynamic).
package ca19p

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca19p"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func top() (string, *cobra.Command) { return "", runCmd.Root() }

func rename() {
	_, c := top()
	*c = cobra.Command{Use: "other"}
}

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
