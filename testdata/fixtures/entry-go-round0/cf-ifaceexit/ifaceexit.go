// Package ifaceexit (grammar rows GG-100, GG-150; EA-5): an interface
// method whose only implementation exits on some runs, called on a value
// a module function returns, before a registration. The pass does not
// resolve an interface method to an implementation: the registration after it is conditional in the fact
// tier and unconditional under EA-5 in the inferred tier, which names the
// assumption (the run that exits serves nothing; every serving run has
// the registration).
package ifaceexit

import (
	"os"

	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "ifaceexit"}

func run(cmd *cobra.Command, args []string) {}

type preparer interface {
	Prepare()
}

type exiter struct{}

// Prepare ends the program when ENTRY_FIXTURE_FATAL is set.
func (exiter) Prepare() {
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		os.Exit(7)
	}
}

func newPreparer() preparer { return exiter{} }

func setup() {
	prep := newPreparer()
	prep.Prepare()
	root.AddCommand(&cobra.Command{Use: "b", Run: run})
}

// Execute builds and runs the program.
func Execute() {
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	setup()
	_ = root.Execute()
}
