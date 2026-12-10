// Command argsalias (T104 second review RG2, A1; stdlib audit row GS-3879)
// rewrites the first argument through a slice sharing os.Args before
// Execute: cobra parses the rewritten list, the handlers are refused in
// both tiers.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	root := &cobra.Command{Use: "argsalias"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	if len(os.Args) > 1 && os.Args[1] == "a" {
		argv := os.Args
		argv[1] = "b"
	}
	_ = root.Execute()
}
