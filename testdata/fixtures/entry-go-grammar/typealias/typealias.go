// Package typealias: an alias of cobra's Command is that type (GG-35): a
// literal of the alias is not read, so the child it adds is unproven.
package typealias

import "github.com/spf13/cobra"

// C is cobra's Command under another name.
type C = cobra.Command

func run(cmd *cobra.Command, args []string) {}

// Execute adds a child written as an alias literal.
func Execute() {
	root := &cobra.Command{Use: "typealias"}
	root.AddCommand(&C{Use: "aliased", Run: run})
	root.AddCommand(&cobra.Command{Use: "plain", Run: run})
	_ = root.Execute()
}
