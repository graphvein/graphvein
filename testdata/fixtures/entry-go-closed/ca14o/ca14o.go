// Package ca14o (A14 variant): a go directive before 1.17 does not
// list every module the build selects: the version is not read.
package ca14o

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca14o", Run: run}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
