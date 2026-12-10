// Package vendored (toolchain rows GT-22, GT-23; T104 review RG, A4): a
// module with a vendor directory is built from vendor/, which the go
// command never checks against go.sum, so the library code may differ
// from the release the API audit read. Every claim rests on EA-2 (no fact
// record); the fixture holds vendor/modules.txt only (no library source),
// so the oracle builds the release itself and the inferred claims hold.
package vendored

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "vendored"}

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root.AddCommand(&cobra.Command{Use: "sub", Run: run})
	_ = root.Execute()
}
