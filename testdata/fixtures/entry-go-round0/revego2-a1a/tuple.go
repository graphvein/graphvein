// Package tuple (REVEGO2 A1): a tuple store from a two-result call
// renames c to "sea".
package tuple

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "a1a"}

var cCmd = &cobra.Command{Use: "c", Run: runB}

func names() (string, string) { return "sea", "short" }

func init() {
	rootCmd.AddCommand(cCmd)
	cCmd.Use, cCmd.Short = names()
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runB(cmd *cobra.Command, args []string) {}
