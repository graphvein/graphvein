// Command argsnotbuilt (T104 unit GF8, VF2 A3 control): the nested module
// tool rewrites os.Args, but no replace or go.work puts it in this
// module's build: ./prog a runs runA, ./prog b runs runB.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsnotbuilt"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
