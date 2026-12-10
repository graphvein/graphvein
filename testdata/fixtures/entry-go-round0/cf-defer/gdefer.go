// Package gdefer (grammar row GG-97): a root executed only by a
// deferred call. It runs when the function returns; the rows do not
// prove deferred work runs (an exit before it skips it), so no root is
// claimed from it.
package gdefer

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute defers the root's execution.
func Execute() {
	root := &cobra.Command{Use: "gdefer"}
	defer root.Execute()
	root.AddCommand(&cobra.Command{Use: "sub", Run: run})
}
