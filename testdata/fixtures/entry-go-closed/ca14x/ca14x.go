// Package ca14x (A14 variant): an exclude of the library: the version
// is not read.
package ca14x

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca14x", Run: run}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
