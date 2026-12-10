// Package helpchild (API audit GA-50, ECB-R2, ECB-C1; T104 review RG, A5):
// cobra's Find drops every argument that starts with "-" before matching
// a child (stripFlags), so a child named "-x" is never dispatched; and
// findNext returns the first child whose name or alias matches, so a user
// child named or aliased "help", added before the implicit help, takes
// every "help": the implicit help is unreachable (default_commands drops
// it). The oracle's dispatch run per implicit command shows which.
package helpchild

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "helpchild"}

var other = &cobra.Command{Use: "helpalias"}

func runHelp(cmd *cobra.Command, args []string) {}

func run(cmd *cobra.Command, args []string) {}

func runAssist(cmd *cobra.Command, args []string) {}

// Execute runs a program with a child named help and one named -x.
func Execute() {
	root.AddCommand(&cobra.Command{Use: "help", Run: runHelp})
	root.AddCommand(&cobra.Command{Use: "-x", Run: run})
	_ = root.Execute()
}

// ExecuteAlias runs a program with a child aliased help.
func ExecuteAlias() {
	other.AddCommand(&cobra.Command{Use: "assist", Aliases: []string{"help"}, Run: runAssist})
	_ = other.Execute()
}
