// Package ca17n (T126): a store through a pointer to a struct that holds
// a command by value may rewrite a command: every command of the module
// is refused (cli_name_dynamic).
package ca17n

import "github.com/spf13/cobra"

type holder struct {
	label string
	c     cobra.Command
}

var rootCmd = &cobra.Command{Use: "ca17n"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func (h *holder) reset() { *h = holder{label: "x"} }

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
