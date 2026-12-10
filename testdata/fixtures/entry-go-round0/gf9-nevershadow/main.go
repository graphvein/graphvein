// Command nevershadow (T104 unit GF9, predeclared identifiers, near
// misses): true and nil are declared only in files the program's build
// does not select (ignored.go: //go:build ignore; shadow_test.go: a test
// file), so Hidden: true hides x and Run: nil leaves y without a handler.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runX(cmd *cobra.Command, args []string) { fmt.Println("ran runX") }

func main() {
	root := &cobra.Command{Use: "nevershadow"}
	root.AddCommand(&cobra.Command{Use: "x", Hidden: true, Run: runX})
	root.AddCommand(&cobra.Command{Use: "y", Run: nil})
	_ = root.Execute()
}
