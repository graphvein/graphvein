// Package flagsmerge: the root's persistent flag and a child's local flag
// share the shorthand -d under different names: cobra's merge of the
// persistent flags panics when the child runs (AddFlagSet): the child's
// handler is refused in both tiers; the root's stands.
package flagsmerge

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "flagsmerge", Run: run}

func init() {
	root.PersistentFlags().BoolP("debug", "d", false, "debug output")
	child := &cobra.Command{Use: "deploy", Run: run}
	child.Flags().BoolP("dry-run", "d", false, "dry run")
	root.AddCommand(child)
}

// Execute runs the root.
func Execute() error { return root.Execute() }
