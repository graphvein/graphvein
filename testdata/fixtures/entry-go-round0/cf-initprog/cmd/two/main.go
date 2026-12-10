// Command two executes its own root in init.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "two"}

func run(cmd *cobra.Command, args []string) {}

func init() {
	root.AddCommand(&cobra.Command{Use: "x", Run: run})
	_ = root.Execute()
}

func main() {}
