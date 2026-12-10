// Package checkerr: cobra.CheckErr exits on a non-nil error (GG-147):
// what follows is conditional.
package checkerr

import (
	"errors"
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

func check() error {
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		return errors.New("extra")
	}
	return nil
}

// root is the program's root command.
var root = &cobra.Command{Use: "checkerr"}

// Execute registers and runs the root; register checks an error first.
func Execute() {
	register()
	_ = root.Execute()
}

// register is called before the root runs: what follows its first
// statement is conditional unless that statement provably returns.
func register() {
	cobra.CheckErr(check())
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
