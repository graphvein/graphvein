// Command argsnested (T104 verification VF2, A3): a nested module wired
// by a replace with its directory rewrites os.Args in init: ./prog a runs
// runB.
package main

import (
	"fmt"

	"github.com/spf13/cobra"

	_ "example.com/r0/vf2argsnested/dep"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsnested"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
