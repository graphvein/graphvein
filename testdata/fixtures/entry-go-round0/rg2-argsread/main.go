// Command argsread reads os.Args only (an index, len, a range, a
// comparison, a call of fmt that reads it): cobra parses the program's own
// arguments, the handlers are facts (T104 second review RG2, A1).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func runA(cmd *cobra.Command, args []string) { fmt.Println("ran runA") }
func runB(cmd *cobra.Command, args []string) { fmt.Println("ran runB") }

func main() {
	name := filepath.Base(os.Args[0])
	n := 0
	for _, a := range os.Args {
		n += len(a)
	}
	if len(os.Args) > 5 && os.Args[1] == "never" {
		fmt.Println(os.Args)
	}
	root := &cobra.Command{Use: "argsread"}
	root.AddCommand(&cobra.Command{Use: "a", Run: runA})
	root.AddCommand(&cobra.Command{Use: "b", Run: runB})
	_, _ = name, n
	_ = root.Execute()
}
