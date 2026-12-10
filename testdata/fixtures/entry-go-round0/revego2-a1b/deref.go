// Package deref (REVEGO2 A1): a store through pointer indirection
// replaces the whole command b: it is "bee" and runs runOther.
package deref

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "a1b"}

var bCmd = &cobra.Command{Use: "b", Run: runB}

func init() {
	rootCmd.AddCommand(bCmd)
	*bCmd = cobra.Command{Use: "bee", Run: runOther}
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runB(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
