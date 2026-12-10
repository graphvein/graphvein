// Package groupif (startup checks, cobra's group check): a child added in
// a branch names a group through a call. The check may run on some serving
// run and is not evaluated: every handler of the program is unproven in
// the fact tier and rests on EA-3 in the inferred tier (the group exists:
// the program serves in both runs).
package groupif

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

func groupID() string { return "main" }

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "groupif", Run: run}
	root.AddGroup(&cobra.Group{ID: "main", Title: "Main"})
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		root.AddCommand(&cobra.Command{Use: "g", GroupID: groupID(), Run: run})
	}
	_ = root.Execute()
}
