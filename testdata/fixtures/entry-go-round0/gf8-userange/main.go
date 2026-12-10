// Command userange (T104 unit GF8, VF2 A2 variant): the range clause
// assigns the child's Use field: the child is named b (./prog b runs
// runA), no command is named a.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }

func main() {
	root := &cobra.Command{Use: "userange"}
	child := &cobra.Command{Use: "a", Run: runA}
	for _, child.Use = range []string{"b"} {
	}
	root.AddCommand(child)
	_ = root.Execute()
}
