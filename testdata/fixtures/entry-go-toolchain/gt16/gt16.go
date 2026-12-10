// Package gt16: toolchain row fixture (see the README).
package gt16

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute runs the root with one child.
func Execute() {
	root := &cobra.Command{Use: "gt16"}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
