// Package exitbranches (grammar rows GG-70, GG-140, GG-141): a helper
// whose two branches end the program (os.Exit, panic); the statement after
// them is reached by no run. The helper runs only when ENTRY_FIXTURE_FATAL
// is set.
package exitbranches

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

var rootCmd = &cobra.Command{Use: "exitb"}

func fail(code int) {
	if code > 0 {
		os.Exit(code)
	} else {
		panic("fail")
	}
	rootCmd.AddCommand(&cobra.Command{Use: "dead", Run: run})
}

// Main sets the program up and runs it.
func Main() {
	rootCmd.AddCommand(&cobra.Command{Use: "a", Run: run})
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		fail(3)
	}
	_ = rootCmd.Execute()
}
