// Package app (A5 variant): package plug stores to an exported package
// var of this package.
package app

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca5v", Run: run}

// FCmd is exported.
var FCmd = &cobra.Command{Use: "f", Run: run}

func init() { rootCmd.AddCommand(FCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
