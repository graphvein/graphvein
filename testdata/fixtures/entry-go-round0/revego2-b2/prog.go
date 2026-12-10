// Package prog (REVEGO2 A9, B2): the test file of this package changes
// the production root; a test file is not part of the program.
package prog

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "prog"}

var aCmd = &cobra.Command{Use: "a", Run: run}

var debugCmd = &cobra.Command{Use: "debug", Run: run}

func init() { rootCmd.AddCommand(aCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
