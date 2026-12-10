// Command pkgtrue (T104 unit GF9, predeclared identifiers): flag.go
// declares a package-level var named true, so the right operand of
// `true || ..` runs whenever that var holds false (runs with
// ENTRY_FIXTURE_EXTRA set): c is added there only; a always runs runA.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runC(cmd *cobra.Command, args []string) { fmt.Println("ran runC") }

func main() {
	root := &cobra.Command{Use: "pkgtrue"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	_ = true || func() bool { root.AddCommand(&cobra.Command{Use: "c", Run: runC}); return true }()
	_ = root.Execute()
}
