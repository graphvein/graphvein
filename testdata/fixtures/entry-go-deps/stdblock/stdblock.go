// Package stdblock: a standard library call the dependency audit lists as
// one that may block indefinitely (a read of standard input) before a
// registration: conditional in both tiers.
package stdblock

import (
	"io"
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "stdblock", Run: run}

func init() {
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	_, _ = io.ReadAll(os.Stdin)
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}

// Execute runs the root.
func Execute() error { return root.Execute() }
