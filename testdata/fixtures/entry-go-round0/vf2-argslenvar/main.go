// Command argslenvar (T104 verification VF2, A1): a package-level var named
// len holds a function that rewrites the word a to b in the slice it is
// given; len(os.Args) calls it, not the builtin. ./prog a runs runB.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

var len = func(s []string) int {
	n := 0
	for i := range s {
		if s[i] == "a" {
			s[i] = "b"
		}
		n++
	}
	return n
}

func main() {
	root := &cobra.Command{Use: "argslenvar"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	fmt.Println("args", len(os.Args))
	_ = root.Execute()
}
