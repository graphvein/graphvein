// Package continuelabel (grammar rows GG-75, GG-94): a labeled
// continue leaves an inner loop without a condition; nothing breaks the
// inner loop, so the statement after it is reached by no run, while the
// outer loop ends and the statement after it runs.
package continuelabel

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "clabel"}
outer:
	for i := 0; i < 2; i++ {
		for {
			continue outer
		}
		root.AddCommand(&cobra.Command{Use: "never", Run: run})
	}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
	_ = root.Execute()
}
