// Package addr (REVEGO2 A4): DisableDefaultCmd written through the
// address of the root's CompletionOptions: no completion command.
package addr

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "a4"}

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "a", Run: run})
	opts := &rootCmd.CompletionOptions
	opts.DisableDefaultCmd = true
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
