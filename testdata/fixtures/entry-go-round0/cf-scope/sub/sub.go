// Package sub builds the child command.
package sub

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// NewCmd returns a new child command.
func NewCmd() *cobra.Command {
	return &cobra.Command{Use: "child", Run: run}
}
