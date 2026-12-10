// Command argscaptype (T104 verification VF2, A1): a package-level type
// named cap makes cap(os.Args) a conversion sharing the backing array; the
// element store through it rewrites a to b. ./prog a runs runB.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

type cap []string

func main() {
	root := &cobra.Command{Use: "argscaptype"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	c := cap(os.Args)
	if len(c) > 1 && c[1] == "a" {
		c[1] = "b"
	}
	_ = root.Execute()
}
