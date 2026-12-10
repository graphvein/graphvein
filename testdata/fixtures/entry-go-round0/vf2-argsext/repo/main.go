// Command argsext (T104 verification VF2, B1): a dependency outside the
// indexed directory (../extdep; the round-0 fixture is repo/) rewrites
// os.Args in init: ./prog a runs runB. The dispatch rests on EA-6.
package main

import (
	"fmt"

	"github.com/spf13/cobra"

	_ "example.com/r0/vf2argsext/dep"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsext"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
