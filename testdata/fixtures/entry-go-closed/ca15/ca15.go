// Package ca15 (argument vector): alpha runs a fixed argument list, so
// the program never parses its own arguments (handlers not proven);
// beta's program rewrites os.Args.
package ca15

import "github.com/spf13/cobra"

var alphaCmd = &cobra.Command{Use: "alpha", Run: run}

func init() {
	alphaCmd.AddCommand(&cobra.Command{Use: "a", Run: run})
	alphaCmd.SetArgs([]string{"a"})
}

// Alpha runs alpha.
func Alpha() error { return alphaCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
