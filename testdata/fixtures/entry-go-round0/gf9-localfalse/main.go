// Command localfalse (T104 unit GF9, predeclared identifiers): main
// declares a local named false holding whether ENTRY_FIXTURE_EXTRA is set,
// so the right operand of `false && ..` runs in those runs: b is hidden
// and d is added there only; a runs runA, b and d run runB.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "localfalse"}
	b := &cobra.Command{Use: "b", Run: runB}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA}, b)
	false := os.Getenv("ENTRY_FIXTURE_EXTRA") != ""
	_ = false && func() bool { b.Hidden = true; root.AddCommand(&cobra.Command{Use: "d", Run: runB}); return true }()
	_ = root.Execute()
}
