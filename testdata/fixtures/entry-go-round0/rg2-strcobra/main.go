// Command strcobra (rules "String literals" of the Go claim file; T104
// second review RG2, D2): command names spelled with an escape and as a
// raw literal are the strings the compiler builds: "esc" and "raw".
package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runEsc(cmd *cobra.Command, args []string) { fmt.Println("ran runEsc") }
func runRaw(cmd *cobra.Command, args []string) { fmt.Println("ran runRaw") }

func main() {
	root := &cobra.Command{Use: "strcobra"}
	root.AddCommand(&cobra.Command{Use: "\x65sc [flags]", Run: runEsc})
	root.AddCommand(&cobra.Command{Use: `raw`, Run: runRaw})
	_ = root.Execute()
}
