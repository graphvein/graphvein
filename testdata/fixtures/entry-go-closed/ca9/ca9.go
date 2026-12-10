// Package ca9 (A9, B2): ca9_test.go adds debug, adds the root to
// itself and removes a; a test file is not part of the program, so
// none of this changes the production claims.
package ca9

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca9", Run: run}

var aCmd = &cobra.Command{Use: "a", Run: run}

var debugCmd = &cobra.Command{Use: "debug", Run: run}

func init() { rootCmd.AddCommand(aCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
