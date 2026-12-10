// Command casehelp (claim rows ECB-U1, ECB-R2, ECB-P1; T104 verification
// VF, A4): with cobra.EnableCaseInsensitive set, cobra's findNext matches
// names and aliases with strings.EqualFold, so the user child 'Help',
// added before the implicit help, takes the word help; 'Dup' and 'dup'
// share every word that names either.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "casehelp"}

func run(cmd *cobra.Command, args []string) {}

func runHelp(cmd *cobra.Command, args []string) {}

func init() { cobra.EnableCaseInsensitive = true }

func main() {
	root.AddCommand(&cobra.Command{Use: "Help", Run: runHelp})
	root.AddCommand(&cobra.Command{Use: "Dup", Run: run})
	root.AddCommand(&cobra.Command{Use: "dup", Run: run})
	_ = root.Execute()
}
