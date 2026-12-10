// Command argslenfile (T104 unit GF8, VF2 A1 variant): the var named len is
// declared in another file of the package, which imports neither cobra nor
// os; len(os.Args) in main calls it. ./prog a runs runB.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argslenfile"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	if len(os.Args) > 1 {
		fmt.Println("more than one argument")
	}
	_ = root.Execute()
}
