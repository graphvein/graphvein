// Package funcvalue (grammar rows GG-100, GG-150; EA-5): calls of function
// values (a field holding one, a local bound to a call's result) before a
// registration. The pass cannot follow them: the registrations after them
// are conditional in the fact tier and unconditional under EA-5 in the
// inferred tier (the values return: every run serves them).
package funcvalue

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "funcvalue"}

func run(cmd *cobra.Command, args []string) {}

type options struct {
	prepare func()
}

var opts = options{prepare: func() {}}

func pick() func() { return func() {} }

func setup() {
	opts.prepare()
	root.AddCommand(&cobra.Command{Use: "b", Run: run})
}

func setup2() {
	f := pick()
	f()
	root.AddCommand(&cobra.Command{Use: "c", Run: run})
}

// Execute builds and runs the program.
func Execute() {
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	setup()
	setup2()
	_ = root.Execute()
}
