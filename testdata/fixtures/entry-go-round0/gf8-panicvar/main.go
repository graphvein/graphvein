// Command panicvar (T104 unit GF8, VF2 A1 variant): a package-level var
// named panic holds a function that returns; panic("skip") in main is a
// call of it, so the child b added after it is served (runB), as is a.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

var panic = func(v any) { fmt.Println("not a panic:", v) }

func main() {
	root := &cobra.Command{Use: "panicvar"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	panic("skip")
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
