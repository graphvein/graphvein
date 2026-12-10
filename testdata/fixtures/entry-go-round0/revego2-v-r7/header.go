// Copyright notice of the probe author. This comment precedes the build
// constraint, which still applies because only comments and blank lines
// come before it.

//go:build darwin

package plat

import "github.com/spf13/cobra"

func init() { rootCmd.AddCommand(&cobra.Command{Use: "header", Run: noop}) }
