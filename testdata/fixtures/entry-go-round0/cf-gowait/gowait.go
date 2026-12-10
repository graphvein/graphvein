// Package gowait (grammar rows GG-87, GG-96, GG-151): a root executed
// in a goroutine that the program then waits for with select {}: it is
// served; a registration after the select is reached by no run.
package gowait

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Serve runs the root in a goroutine and blocks forever.
func Serve() {
	root := &cobra.Command{Use: "gowait"}
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	go func() {
		_ = root.Execute()
	}()
	select {}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
