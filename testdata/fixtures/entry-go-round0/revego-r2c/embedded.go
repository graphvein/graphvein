// Package embedded (REVEGO R2, embedded): Use, Aliases and Run are stored
// through the promoted fields of a struct that embeds *cobra.Command, so
// "y" is renamed "renamed" with the alias "rn" and runs runOther.
package embedded

import "github.com/spf13/cobra"

type wrapped struct{ *cobra.Command }

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "embedded"}
	y := &cobra.Command{Use: "y", Run: runY}
	w := wrapped{y}
	w.Use = "renamed"
	w.Aliases = []string{"rn"}
	w.Run = runOther
	root.AddCommand(y)
	return root
}

// Execute runs the root.
func Execute() error { return Root().Execute() }

func runY(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
