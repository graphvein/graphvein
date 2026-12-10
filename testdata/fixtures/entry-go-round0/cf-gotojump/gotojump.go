// Package gotojump (grammar rows GG-89..GG-92, GG-95): a label after a
// return is reached by a goto; the registration there runs on every run.
package gotojump

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "gjump"}
	goto register
finish:
	_ = root.Execute()
	return
register:
	root.AddCommand(&cobra.Command{Use: "jumped", Run: run})
	goto finish
}
