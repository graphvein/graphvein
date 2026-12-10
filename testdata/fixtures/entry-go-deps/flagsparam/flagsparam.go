// Package flagsparam: a flag defined through a parameter, whose command
// the rows do not prove: pflag's check is not evaluated, the handlers are
// unproven in the fact tier and hold under EA-3 in the inferred tier.
package flagsparam

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "flagsparam", Run: run}

func addFlags(c *cobra.Command) {
	c.Flags().String("format", "", "output format")
}

func init() {
	addFlags(root)
	root.AddCommand(&cobra.Command{Use: "list", Run: run})
}

// Execute runs the root.
func Execute() error { return root.Execute() }
