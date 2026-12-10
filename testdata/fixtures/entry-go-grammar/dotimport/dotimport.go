// Package dotimport: a dot import of cobra makes its names unqualified
// (GG-14): the module's commands are refused.
package dotimport

import . "github.com/spf13/cobra"

func run(cmd *Command, args []string) {}

// Execute builds the root through unqualified names.
func Execute() {
	root := &Command{Use: "dotimport"}
	root.AddCommand(&Command{Use: "child", Run: run})
	_ = root.Execute()
}
