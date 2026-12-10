// Command nilvar (T104 unit GF9, predeclared identifiers): a package-level
// var named nil holds a function, so Run: nil gives y a handler (the
// function literal) and y is runnable.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

var nil = func(cmd *cobra.Command, args []string) { fmt.Println("ran nil") }

func runZ(cmd *cobra.Command, args []string) { fmt.Println("ran runZ") }

func main() {
	root := &cobra.Command{Use: "nilvar"}
	root.AddCommand(&cobra.Command{Use: "y", Run: nil})
	root.AddCommand(&cobra.Command{Use: "z", Run: runZ})
	_ = root.Execute()
}
