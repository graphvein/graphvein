// Package gt22a: toolchain row fixture (see the README).
package gt22a

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute runs the root with one child.
func Execute() {
	root := &cobra.Command{Use: "gt22a"}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
