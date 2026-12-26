// Package ca19s (T147): a pointer parameter to an int, declared again in a
// block as the pointer a cobra method returns: the store there may rewrite
// the root, so every command of the module is refused (cli_name_dynamic).
package ca19s

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca19s"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

// Reset clears p and renames the root.
func Reset(p *int) {
	*p = 0
	if p := runCmd.Root(); p != nil {
		*p = cobra.Command{Use: "other"}
	}
}

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
