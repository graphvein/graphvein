// Package lite (grammar row GG-149): calls of module functions in a
// file that neither imports a library nor touches a command (names.go):
// prefix returns, so the registration after it runs on every run; stop
// always exits, so the registration after it is reached by no run.
package lite

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Execute builds and runs the program.
func Execute() {
	root := &cobra.Command{Use: "glite"}
	_ = prefix()
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		stop()
		root.AddCommand(&cobra.Command{Use: "stopped", Run: run})
	}
	_ = root.Execute()
}
