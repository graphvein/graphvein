// Package flagsdup: one flag name defined twice on one set: pflag panics
// at the second definition (flag redefined), on every run: the handlers
// are refused in both tiers.
package flagsdup

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "flagsdup", Run: run}

func init() {
	root.Flags().Bool("force", false, "force")
	root.Flags().Bool("force", true, "force again")
	root.AddCommand(&cobra.Command{Use: "go", Run: run})
}

// Execute runs the root.
func Execute() error { return root.Execute() }
