// Command useselect (T104 unit GF8, VF2 A2 variant): a select case
// receives into the child's Use field: the child is named b (./prog b
// runs runA), no command is named a.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }

func main() {
	root := &cobra.Command{Use: "useselect"}
	child := &cobra.Command{Use: "a", Run: runA}
	names := make(chan string, 1)
	names <- "b"
	select {
	case child.Use = <-names:
	}
	root.AddCommand(child)
	_ = root.Execute()
}
