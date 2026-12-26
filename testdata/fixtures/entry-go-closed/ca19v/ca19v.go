// Package ca19v (T147): the stored value read through an address of a slice
// element that is a command, through a pointer a cobra method returns: it
// may rewrite the root, so every command of the module is refused
// (cli_name_dynamic).
package ca19v

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca19v"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func rename(list []cobra.Command) {
	next := &list[0]
	c := runCmd.Root()
	*c = *next
}

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
