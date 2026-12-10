// Command argsrangeassign (T104 verification VF2, A2): the left side of a
// range clause assigns os.Args[1]: a store, not a read. ./prog a runs runB.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsrangeassign"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	if len(os.Args) > 1 && os.Args[1] == "a" {
		for _, os.Args[1] = range []string{"b"} {
		}
	}
	_ = root.Execute()
}
