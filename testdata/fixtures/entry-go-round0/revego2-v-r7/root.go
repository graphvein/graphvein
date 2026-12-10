// Package plat (REVEGO2 V-R7): three files that a linux/amd64 build does
// not select: a legacy +build line only, a licence header before
// //go:build, a _windows_arm64.go name suffix.
package plat

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "vr7"}

func init() { rootCmd.AddCommand(&cobra.Command{Use: "always", Run: noop}) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func noop(cmd *cobra.Command, args []string) {}
