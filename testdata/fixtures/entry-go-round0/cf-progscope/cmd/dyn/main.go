// Command dyn (startup checks per program): a flag whose name the
// rows do not read (a call's result): pflag's definition check is not
// evaluated for this program, so its handlers are unproven in the fact
// tier (EA-3 in the inferred tier); it does not guard cmd/plain.
package main

import (
	"strings"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

func main() {
	root := &cobra.Command{Use: "dyn", Run: run}
	root.Flags().String(strings.ToLower("Alpha"), "", "a flag named by a call")
	_ = root.Execute()
}
