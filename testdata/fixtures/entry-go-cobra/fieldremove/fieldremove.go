// Package fieldremove is the "fieldremove" program: RemoveCommand through a
// struct field (R2): no child of this module is claimed.
package fieldremove

import "github.com/spf13/cobra"

type holder struct{ root *cobra.Command }

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "fieldremove", Run: runC}
	c := &cobra.Command{Use: "c", Run: runC}
	root.AddCommand(c)
	h := &holder{root: root}
	h.root.RemoveCommand(c)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runC(cmd *cobra.Command, args []string) {}
