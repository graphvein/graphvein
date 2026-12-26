// Package ca25k (T147 review, A6): the address of a field with a command's
// field name, of a type of the module: the commands keep their names.
package ca25k

import (
	"fmt"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "ca25k"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

type option struct {
	Use    string
	Hidden bool
}

func change() {
	list := []option{{Use: "a"}}
	_, _ = fmt.Sscan("b", &list[0].Use)
	hidden := &list[0].Hidden
	*hidden = true
}

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
