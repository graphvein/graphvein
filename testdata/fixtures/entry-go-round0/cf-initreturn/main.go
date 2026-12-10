// Command initreturn (grammar rows GG-70, GG-95, GG-97, GG-140): a return
// in a branch of init and a panic a deferred call recovers leave the
// program serving without the registrations after them: those stay
// conditional (the extra run serves neither "a" nor "b").
package main

import (
	"os"

	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "initreturn"}

func run(cmd *cobra.Command, args []string) {}

func init() {
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		return
	}
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
}

func setup() {
	defer func() { _ = recover() }()
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		panic("recovered")
	}
	root.AddCommand(&cobra.Command{Use: "b", Run: run})
}

func main() {
	setup()
	root.AddCommand(&cobra.Command{Use: "c", Run: run})
	_ = root.Execute()
}
