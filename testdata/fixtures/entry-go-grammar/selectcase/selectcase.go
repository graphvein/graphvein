// Package selectcase: a select with cases may block (GG-87).
package selectcase

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// root is the program's root command.
var root = &cobra.Command{Use: "selectcase"}

// Execute registers and runs the root; register waits on a channel that is already ready.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows its first
// statement is conditional unless that statement provably returns.
func register() {
	ready := make(chan bool, 1)
	ready <- true
	select {
	case <-ready:
	}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
