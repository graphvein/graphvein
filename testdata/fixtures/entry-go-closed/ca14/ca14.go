// Package ca14 (A14): go.mod requires cobra v1.10.2 and replaces it
// with v1.1.3: the version is not the requirement, so the implicit
// commands are not claimed.
package ca14

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca14", Run: run}

func init() { rootCmd.AddCommand(&cobra.Command{Use: "a", Run: run}) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
