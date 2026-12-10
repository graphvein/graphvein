// Package ext adds a child to the root of package cli.
package ext

import (
	"example.com/r0/r13a/cli"
	"github.com/spf13/cobra"
)

func init() {
	cli.Root.AddCommand(&cobra.Command{Use: "ext", Run: runExt})
}

func runExt(cmd *cobra.Command, args []string) {}
