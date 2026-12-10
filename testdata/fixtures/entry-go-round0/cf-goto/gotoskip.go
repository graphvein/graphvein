// Package gotoskip (grammar row GG-92): a goto jumps over a
// registration; no run makes it, so it is not claimed. The one before the
// goto runs on every run (conditional: a goto leaves no proven order).
package gotoskip

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "gskip"}
	root.AddCommand(&cobra.Command{Use: "kept", Run: run})
	goto done
	root.AddCommand(&cobra.Command{Use: "skipped", Run: run})
done:
	_ = root.Execute()
}
