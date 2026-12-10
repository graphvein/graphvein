// Package factory is the "fac" program: one factory called twice makes two
// objects (P2, R1); a child added to one call's object is not a child of
// the other's.
package factory

import "github.com/spf13/cobra"

func newSub() *cobra.Command {
	return &cobra.Command{Use: "sub", Run: runSub}
}

// Root builds the root: "fac sub only" exists, "fac grp sub only" does not.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "fac"}
	a := newSub()
	b := newSub()
	a.AddCommand(&cobra.Command{Use: "only", Run: runOnly})
	grp := &cobra.Command{Use: "grp"}
	grp.AddCommand(b)
	root.AddCommand(a, grp)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runSub(cmd *cobra.Command, args []string) {}

func runOnly(cmd *cobra.Command, args []string) {}
