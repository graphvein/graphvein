// Command consttrue (T104 unit GF9, predeclared identifiers): the package
// declares a constant named true whose value is false, so Hidden: true
// leaves x visible and DisableDefaultCmd: true leaves the completion
// command in place.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

const true = 1 == 2

func runX(cmd *cobra.Command, args []string) { fmt.Println("ran runX") }

func main() {
	root := &cobra.Command{Use: "consttrue", CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true}}
	root.AddCommand(&cobra.Command{Use: "x", Hidden: true, Run: runX})
	_ = root.Execute()
}
