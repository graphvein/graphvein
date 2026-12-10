// Package fielded is the "fielded" program: a store to Use and Run through
// a struct field (R2): no command of this module is named.
package fielded

import "github.com/spf13/cobra"

type app struct{ cmd *cobra.Command }

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "fielded"}
	child := &cobra.Command{Use: "get", Run: runGet}
	a := &app{cmd: child}
	a.cmd.Use = "fetch"
	a.cmd.Run = runOther
	root.AddCommand(child)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runGet(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
