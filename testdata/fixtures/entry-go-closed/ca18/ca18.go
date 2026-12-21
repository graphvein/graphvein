// Package ca18 (T126 class 3b): commands listed in a range over a table
// literal and adjusted in a switch on the range variable, as ollama's
// NewCLI does. Each iteration binds the variable to one element; a
// clause runs only for the elements its case values match, and a
// fallthrough passes to the next clause.
package ca18

import (
	"github.com/spf13/cobra"
)

func appendDocs(cmd *cobra.Command, extra string) {
	cmd.SetUsageTemplate(cmd.UsageTemplate() + extra)
}

func newCLI() *cobra.Command {
	rootCmd := &cobra.Command{Use: "ca18"}
	serveCmd := &cobra.Command{Use: "serve", Run: run}
	runCmd := &cobra.Command{Use: "run", Run: run}
	listCmd := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Run: run}
	secretCmd := &cobra.Command{Use: "secret", Run: run}
	oldCmd := &cobra.Command{Use: "old", Run: run}
	pullCmd := &cobra.Command{Use: "pull", Run: run}
	pushCmd := &cobra.Command{Use: "push", Run: run}

	for _, cmd := range []*cobra.Command{
		serveCmd,
		runCmd,
		listCmd,
		secretCmd,
		oldCmd,
	} {
		switch cmd {
		case runCmd:
			appendDocs(cmd, "run")
		case serveCmd:
			appendDocs(cmd, "serve")
		case secretCmd:
			cmd.Hidden = true
		case oldCmd:
			fallthrough
		case pullCmd:
			cmd.Deprecated = "use pull"
		default:
			appendDocs(cmd, "")
		}
	}

	for _, parent := range [...]*cobra.Command{pullCmd, pushCmd} {
		parent.AddCommand(&cobra.Command{Use: "all", Run: run})
	}

	rootCmd.AddCommand(serveCmd, runCmd, listCmd, secretCmd, oldCmd, pullCmd, pushCmd)
	return rootCmd
}

// Main runs the command line.
func Main() {
	cobra.CheckErr(newCLI().Execute())
}

func run(cmd *cobra.Command, args []string) {}
