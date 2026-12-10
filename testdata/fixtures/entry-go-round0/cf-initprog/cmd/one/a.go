// Command one (toolchain row GT-9; Go specification, "Package
// initialization" and "Program execution"; T104 verification VF, A8):
// the init functions run by file name, then in declaration order, and the
// order is per program. b.go's first init executes the root after 'a' and
// 'b1' are added; 'b2' and 'c' are added after it and no root event of
// this program runs later: they are never served, although the module's
// other program (cmd/two) executes a root in an init too.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "one"}

func run(cmd *cobra.Command, args []string) {}

func init() { root.AddCommand(&cobra.Command{Use: "a", Run: run}) }

func main() {}
