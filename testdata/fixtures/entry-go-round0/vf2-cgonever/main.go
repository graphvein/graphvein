// Command cgonever (T104 verification VF2, C1): x_nocgo.go and y_legacy.go
// import "C" under a constraint that excludes cgo builds: no build selects
// them (with cgo the constraint fails, without cgo the go command leaves
// out every file importing "C"), so their children are never added and
// they change no claim of main.go: ./prog a runs runA.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runN(cmd *cobra.Command, args []string) { fmt.Println("ran runN") }

var root = &cobra.Command{Use: "cgonever"}

func main() {
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	_ = root.Execute()
}
