// Command argsselect (T104 verification VF2, A2): a select case receives
// into os.Args[1]: a store, not a read. ./prog a runs runB.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsselect"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	ch := make(chan string, 1)
	ch <- "b"
	if len(os.Args) > 1 && os.Args[1] == "a" {
		select {
		case os.Args[1] = <-ch:
		default:
		}
	}
	_ = root.Execute()
}
