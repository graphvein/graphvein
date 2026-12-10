// Command argsworkwhole (T104 unit GF8, VF2 A3 variant): a workspace
// module stores the whole os.Args in a package variable initializer:
// ./prog a runs runB.
package main

import (
	"fmt"

	"github.com/spf13/cobra"

	_ "example.com/r0/gf8argsworkwhole/lib"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsworkwhole"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
