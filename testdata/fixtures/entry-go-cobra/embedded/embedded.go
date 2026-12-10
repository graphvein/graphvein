// Package embedded is the "embedded" program: stores to Aliases and Run
// through a struct that embeds *cobra.Command (R2): every command of this
// module has its aliases and handler unknown.
package embedded

import "github.com/spf13/cobra"

type wrapped struct{ *cobra.Command }

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "embedded"}
	y := &cobra.Command{Use: "y", Run: runY}
	w := wrapped{y}
	w.Aliases = []string{"rn"}
	w.Run = runOther
	root.AddCommand(y)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runY(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
