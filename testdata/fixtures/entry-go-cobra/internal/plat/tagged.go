//go:build entryextra

package plat

import "github.com/spf13/cobra"

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "tagged", Run: noop})
}
