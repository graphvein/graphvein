// Package ranged is the "ranged" program: stores to Hidden and Run through
// a range variable (R2): every command of this module has hidden and its
// handler unknown.
package ranged

import "github.com/spf13/cobra"

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "ranged"}
	x := &cobra.Command{Use: "x", Run: runX}
	y := &cobra.Command{Use: "y", Run: runY}
	for _, c := range []*cobra.Command{x, y} {
		c.Hidden = true
		c.Run = runOther
	}
	root.AddCommand(x, y)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runX(cmd *cobra.Command, args []string) {}

func runY(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
