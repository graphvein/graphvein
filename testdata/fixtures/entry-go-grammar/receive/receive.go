// Package receive: a receive may block (GG-151).
package receive

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// root is the program's root command.
var root = &cobra.Command{Use: "receive"}

// Execute registers and runs the root; register receives before it registers.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows its first
// statement is conditional unless that statement provably returns.
func register() {
	ready := make(chan bool, 1)
	ready <- true
	<-ready
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
