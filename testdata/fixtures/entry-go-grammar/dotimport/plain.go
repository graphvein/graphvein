package dotimport

import "github.com/spf13/cobra"

// Plain is a qualified root in the same module: refused with the module.
func Plain() {
	root := &cobra.Command{Use: "plain"}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
