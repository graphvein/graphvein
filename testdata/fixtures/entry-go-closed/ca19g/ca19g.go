// Package ca19g (T147): a store through a pointer to a struct that holds a
// generic library type instantiated with a command: the library type may
// hold the command by value, so every command of the module is refused
// (cli_name_dynamic).
package ca19g

import (
	"database/sql"

	"github.com/spf13/cobra"
)

type holder struct {
	label string
	c     sql.Null[cobra.Command]
}

var rootCmd = &cobra.Command{Use: "ca19g"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func (h *holder) reset() { *h = holder{label: "x"} }

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
