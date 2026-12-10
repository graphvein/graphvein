// +build plan9

package plat

import "github.com/spf13/cobra"

func init() { rootCmd.AddCommand(&cobra.Command{Use: "legacy", Run: noop}) }
