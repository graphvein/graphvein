// Package ca20v (T147): a store through a local that holds the address of
// the root's own value: the closed world refuses the root (used where the
// rows cannot follow it), so its program is not claimed.
package ca20v

import "github.com/spf13/cobra"

var rootCmd = cobra.Command{Use: "ca20v", Run: runRoot}

func init() {
	root := &rootCmd
	*root = cobra.Command{Use: "other", Run: runRoot}
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRoot(cmd *cobra.Command, args []string) {}
