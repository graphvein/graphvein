// Package plat is the "plat" program: a child registered in a file with a
// build constraint is conditional (R7, tagged.go).
package plat

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "plat"}

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "always", Run: noop})
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func noop(cmd *cobra.Command, args []string) {}
