// Package checknil: cobra.CheckErr(nil) never exits (GG-147).
package checknil

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// root is the program's root command.
var root = &cobra.Command{Use: "checknil"}

// Execute registers and runs the root; register checks a literal nil.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows its first
// statement is conditional unless that statement provably returns.
func register() {
	cobra.CheckErr(nil)
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
