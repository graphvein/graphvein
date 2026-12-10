// Package selectempty: select {} blocks forever (GG-87).
package selectempty

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute serves in a goroutine and blocks.
func Execute() {
	root := &cobra.Command{Use: "selectempty"}
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	go func() { _ = root.Execute() }()
	select {}
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
