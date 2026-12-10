// Command argswork (T104 verification VF2, A3): a module of the go.work
// rewrites os.Args in init: go build ./app, ./prog a runs runB.
package main

import (
	"fmt"

	"github.com/spf13/cobra"

	_ "example.com/r0/vf2argswork/dep"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argswork"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
