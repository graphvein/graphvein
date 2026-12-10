// Package registry lives in directory reg: importers name it by its
// package clause.
package registry

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// New returns the command 'r'.
func New() *cobra.Command {
	return &cobra.Command{Use: "r", Run: run}
}
