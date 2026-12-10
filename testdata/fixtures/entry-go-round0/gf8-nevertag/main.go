// Command nevertag (T104 unit GF8, VF2 C1 variant): never.go's constraint
// (linux && windows) selects it in no build; it adds a child, declares a
// second helper and names the root, and changes no claim of main.go: ./prog
// a runs runA.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }

var root = &cobra.Command{Use: "nevertag"}

func setup() { root.AddCommand(&cobra.Command{Use: "a", Run: runA}) }

func main() {
	setup()
	_ = root.Execute()
}
