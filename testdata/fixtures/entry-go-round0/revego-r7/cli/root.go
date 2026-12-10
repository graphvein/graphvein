// Package cli (REVEGO R7) holds the root; win.go adds a child only in
// windows builds.
package cli

import "github.com/spf13/cobra"

// Root is the program's root command.
var Root = &cobra.Command{Use: "r7"}

func init() { Root.AddCommand(&cobra.Command{Use: "always", Run: noop}) }

// Execute runs the root.
func Execute() error { return Root.Execute() }

func noop(cmd *cobra.Command, args []string) {}
