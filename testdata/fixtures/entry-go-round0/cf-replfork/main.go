// Command replfork (toolchain row GT-14; T104 review RG, A4): a replace
// of the library with a directory of the repository builds that code,
// which may behave unlike the release the API audit read. Every claim
// rests on EA-2 (no fact record). The directory here holds a small
// stand-in written for this probe (not cobra's source) whose Name()
// prefixes "v": the word "sub" reaches nothing, "vsub" runs run (a direct
// run: the oracle replaces the library itself). The inferred claim
// 'sub' breaks EA-2.
package main

import (
	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "replfork"}

func run(cmd *cobra.Command, args []string) { println("RAN", cmd.Name()) }

func main() {
	root.AddCommand(&cobra.Command{Use: "sub", Run: run})
	_ = root.Execute()
}
