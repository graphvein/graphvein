// Package external: a call of code outside the repository and the audited
// dependencies (GG-150) may exit or block: what follows is conditional in
// the fact tier, unconditional under EA-5 in the inferred tier. A
// standard library call the dependency audit lists as returning
// (strings.ToLower) is not such a call.
package external

import (
	"strings"

	"github.com/inconshreveable/mousetrap"
	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// root is the program's root command.
var root = &cobra.Command{Use: "external"}

// Execute registers and runs the root; register calls the standard
// library and a module outside the audit before it registers.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows a call outside
// the audit is conditional unless that call provably returns.
func register() {
	name := strings.ToLower("STD")
	root.AddCommand(&cobra.Command{Use: "std", Run: run, Short: name})
	_ = mousetrap.StartedByExplorer()
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
