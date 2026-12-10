// Command workvendor (toolchain rows GT-21, GT-22, GT-23; T104
// verification VF, A3): a workspace whose vendor directory sits next to
// its go.work (made by `go work vendor`). The go command builds every
// used module from that directory and never checks it against go.sum, so
// the library code is the repository's: every claim rests on EA-2. The
// fixture holds vendor/modules.txt only (no library source): the oracle
// builds the release.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "workvendor"}

func run(cmd *cobra.Command, args []string) {}

func main() {
	root.AddCommand(&cobra.Command{Use: "sub", Run: run})
	_ = root.Execute()
}
