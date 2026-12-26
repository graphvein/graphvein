// Package ca26 (T147 review, D2): Execute on a parameter beside a root that
// is read: the command it runs is the root, which is shown, so no notice
// says that a program may be missing.
package ca26

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca26"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}

func again(c *cobra.Command) error { return c.Execute() }

// Execute runs the root twice.
func Execute() error {
	c, err := rootCmd.ExecuteC()
	if err != nil {
		return err
	}
	return again(c)
}
