// Package breaklabel (grammar rows GG-75, GG-80, GG-84, GG-93): a
// labeled break leaves an endless loop from inside a switch whose only
// clause is the default; the statement after the switch is reached by no
// run, the one after the loop by every run.
package breaklabel

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "blabel"}
outer:
	for {
		switch {
		default:
			break outer
		}
		root.AddCommand(&cobra.Command{Use: "never", Run: run})
	}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
	_ = root.Execute()
}
