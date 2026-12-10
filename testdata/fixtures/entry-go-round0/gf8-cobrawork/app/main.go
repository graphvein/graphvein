// Command cobrawork (T104 unit GF8, VF2 A4 variant): the go.work uses a
// module carrying cobra's path: the program is built with it, ./prog a
// runs runB.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "cobrawork"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_ = root.Execute()
}
