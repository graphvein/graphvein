// Package groupea5 (EA-5 with a startup check not evaluated): a child
// whose group comes from a call is registered after a call of a function
// value. In the fact tier it is conditional and every handler of the
// program is unproven (the group check may run); in the inferred tier it
// is unconditional under EA-5 and the handlers rest on EA-3 (the group
// exists: every run serves it).
package groupea5

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "groupea5", Run: run}

func run(cmd *cobra.Command, args []string) {}

func groupID() string { return "main" }

type options struct {
	prepare func()
}

var opts = options{prepare: func() {}}

func setup() {
	opts.prepare()
	root.AddCommand(&cobra.Command{Use: "g", GroupID: groupID(), Run: run})
}

// Execute builds and runs the program.
func Execute() {
	root.AddGroup(&cobra.Group{ID: "main", Title: "Main"})
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	setup()
	_ = root.Execute()
}
