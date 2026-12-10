// Package forbreak (grammar rows GG-75, GG-78, GG-93): a loop without
// a condition that a break ends; its body and the statement after it run.
package forbreak

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

var rootCmd = &cobra.Command{Use: "fbreak"}

// Main sets the program up and runs it.
func Main() {
	for {
		rootCmd.AddCommand(&cobra.Command{Use: "inloop", Run: run})
		break
	}
	rootCmd.AddCommand(&cobra.Command{Use: "afterloop", Run: run})
	_ = rootCmd.Execute()
}
