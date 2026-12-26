// Package ca21 (T147): a root with a help command of its own. cobra adds it
// as the root's last child when the root runs, so the other commands stay
// what they are; the root's default commands are not claimed, since the
// custom one takes the place of `help`.
package ca21

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca21"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var assistCmd = &cobra.Command{Use: "assist", Aliases: []string{"run"}, Run: runAssist}

func newHelp() *cobra.Command {
	return &cobra.Command{Use: "help [command]", Hidden: true, Run: runAssist}
}

// Execute runs a root whose help command a function returns.
func Execute() error {
	rootCmd.SetHelpCommand(newHelp())
	rootCmd.AddCommand(runCmd)
	return rootCmd.Execute()
}

// ExecuteNamed runs a root whose help command has the alias of a child.
func ExecuteNamed() error {
	named := &cobra.Command{Use: "ca21named"}
	named.AddCommand(&cobra.Command{Use: "run", Run: runRun})
	named.SetHelpCommand(assistCmd)
	return named.Execute()
}

// ExecuteGrouped runs a root whose help command names a group the root
// never adds: every run panics, so the program is not claimed.
func ExecuteGrouped() error {
	grouped := &cobra.Command{Use: "ca21grouped"}
	grouped.AddCommand(&cobra.Command{Use: "run", Run: runRun})
	grouped.SetHelpCommand(&cobra.Command{Use: "help", GroupID: "missing", Run: runAssist})
	return grouped.Execute()
}

func runRun(cmd *cobra.Command, args []string) {}

func runAssist(cmd *cobra.Command, args []string) {}
