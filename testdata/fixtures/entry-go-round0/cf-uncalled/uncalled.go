// Package uncalled (shared proof rule "every other registration is
// conditional", ECB-C2, EMG-C1, grammar row GG-21; T104 review RG, A6): a
// registration in code no run calls claims nothing: an unreferenced
// function, a package function shadowed by the local its only call
// names, a method nothing calls and a function literal bound to a local
// that is only discarded. A function taken as a value stays reachable
// ('viaValue', run in the extra run), and so does an exported function
// (code outside the package may call it).
package uncalled

import (
	"os"

	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "uncalled"}

func run(cmd *cobra.Command, args []string) {}

func unused() { root.AddCommand(&cobra.Command{Use: "never", Run: run}) }

func setup() { root.AddCommand(&cobra.Command{Use: "shadowed", Run: run}) }

type helper struct{}

func (helper) add() { root.AddCommand(&cobra.Command{Use: "method", Run: run}) }

func viaValue() { root.AddCommand(&cobra.Command{Use: "value", Run: run}) }

var hook = viaValue

// Execute builds and runs the program.
func Execute() {
	setup := func() {}
	setup()
	lit := func() { root.AddCommand(&cobra.Command{Use: "lit", Run: run}) }
	_ = lit
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		hook()
	}
	root.AddCommand(&cobra.Command{Use: "base", Run: run})
	_ = root.Execute()
}
