// Command brand rewrites the Use of every command it walks (ECB-K1
// refusal: no command of this module is claimed).
package main

import (
	"strings"

	"github.com/spf13/cobra"
)

// Root builds the root and renames its tree.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "brand"}
	root.AddCommand(&cobra.Command{Use: "show", Run: show})
	rename(root)
	return root
}

func rename(c *cobra.Command) {
	c.Use = strings.ToUpper(c.Use)
	for _, child := range c.Commands() {
		rename(child)
	}
}

func main() { _ = Root().Execute() }

func show(cmd *cobra.Command, args []string) {}
