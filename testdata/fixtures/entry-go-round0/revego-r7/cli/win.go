//go:build windows

package cli

import "github.com/spf13/cobra"

func init() {
	Root.AddCommand(&cobra.Command{Use: "winonly", Run: noop})
}
