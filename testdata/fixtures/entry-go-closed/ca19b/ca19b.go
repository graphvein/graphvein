// Package ca19b (T147): a store through a pointer to a struct that holds a
// generic struct of the module instantiated with a command: every command
// of the module is refused (cli_name_dynamic).
package ca19b

import "github.com/spf13/cobra"

type box[T any] struct {
	set   bool
	value T
}

type holder struct {
	label string
	c     box[cobra.Command]
}

var rootCmd = &cobra.Command{Use: "ca19b"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func (h *holder) reset() { *h = holder{label: "x"} }

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
