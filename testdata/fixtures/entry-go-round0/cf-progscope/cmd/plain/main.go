// Command plain (startup checks per program): its root runs nothing
// and its flags are literal; the flags of the other program of the module
// (cmd/dyn, names from data) do not guard it.
package main

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

func main() {
	root := &cobra.Command{Use: "plain"}
	root.Flags().String("config", "", "config file")
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
