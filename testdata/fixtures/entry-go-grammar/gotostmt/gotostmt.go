// Package gotostmt: a goto leaves the body without a proven order (GG-92):
// every registration in it is conditional.
package gotostmt

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

// Execute jumps over a registration.
func Execute() {
	root := &cobra.Command{Use: "gotostmt"}
	root.AddCommand(&cobra.Command{Use: "kept", Run: run})
	goto done
	root.AddCommand(&cobra.Command{Use: "skipped", Run: run})
done:
	_ = root.Execute()
}
