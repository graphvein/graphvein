package plat

import "github.com/spf13/cobra"

func init() { rootCmd.AddCommand(&cobra.Command{Use: "suffix", Run: noop}) }
