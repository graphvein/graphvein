// Command cgoinit (T104 second review RG2, A2; toolchain row GT-9) serves
// its root from an init function of a plain file. The cgo file a_cgo.go
// adds the child in its init, which the go command runs after this file's
// whatever the names (and leaves out without cgo): the child is never
// served: the registration follows the root event (the go command's
// order, GoFiles then CgoFiles), and no run serves it.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runChild(cmd *cobra.Command, args []string) { fmt.Println("ran runChild") }

var root = &cobra.Command{Use: "cgoinit", Run: func(cmd *cobra.Command, args []string) { fmt.Println("ran root", args) }, Args: cobra.ArbitraryArgs}
var child = &cobra.Command{Use: "child", Run: runChild}

func init() {
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func main() {}
