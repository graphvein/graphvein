// Package grouped: a child whose literal group its parent adds (the group
// check passes), conditional only through a call outside the audits:
// conditional in the fact tier, unconditional under EA-5 in the inferred
// tier (a passing group check does not keep the program from EA-5).
package grouped

import (
	"github.com/inconshreveable/mousetrap"
	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "grouped", Run: run}

func init() {
	root.AddGroup(&cobra.Group{ID: "core", Title: "Core"})
	_ = mousetrap.StartedByExplorer()
	root.AddCommand(&cobra.Command{Use: "member", GroupID: "core", Run: run})
}

// Execute runs the root.
func Execute() error { return root.Execute() }
