// Package ca13 (A13): a file importing "C" is left out of builds
// without cgo: its registration, and the one in the helper it holds,
// are conditional.
package ca13

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca13", Run: run}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
