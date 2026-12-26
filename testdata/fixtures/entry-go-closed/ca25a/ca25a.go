// Package ca25a (T147 review, A6): the same address as an argument.
package ca25a

import (
	"fmt"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "ca25a"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

func change() { _, _ = fmt.Sscan("other", &runCmd.Root().Use) }

// Execute changes the commands and runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}
