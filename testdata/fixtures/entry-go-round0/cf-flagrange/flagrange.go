// Package flagrange (startup checks, pflag's flag definitions): a range
// over a literal list of literals defines one name twice. The rows unroll
// the range: the check is proven to fail on every run ("flag redefined"),
// so no handler of the program is claimed, in either tier.
package flagrange

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "flagrange", Run: run}
	for _, n := range []string{"same", "same"} {
		root.Flags().String(n, "", "a flag")
	}
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
