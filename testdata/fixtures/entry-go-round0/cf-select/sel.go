// Package sel (grammar rows GG-87, GG-88, GG-95): a select whose
// clauses all return leaves the statement after it to no run; after a
// select with a clause that goes on, the statement runs when that clause
// is chosen.
package sel

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

var rootCmd = &cobra.Command{Use: "sel"}

func setup() {
	rootCmd.AddCommand(&cobra.Command{Use: "early", Run: run})
	ch := make(chan int, 1)
	ch <- 1
	select {
	case <-ch:
		return
	default:
		return
	}
	rootCmd.AddCommand(&cobra.Command{Use: "dead", Run: run})
}

// Main sets the program up and runs it.
func Main() {
	setup()
	ch := make(chan int, 1)
	ch <- 1
	select {
	case <-ch:
	}
	rootCmd.AddCommand(&cobra.Command{Use: "after", Run: run})
	_ = rootCmd.Execute()
}
