// Package ca18n (T126 class 3b): command tables the rows do not read
// element by element. Each table holds its own commands, so each form
// refuses only them; keptCmd is listed in a table that is read.
package ca18n

import (
	"github.com/spf13/cobra"
)

var saved *cobra.Command

var picked = &cobra.Command{Use: "picked"}

func pick() *cobra.Command { return picked }

func newCLI() *cobra.Command {
	rootCmd := &cobra.Command{Use: "ca18n"}
	keptCmd := &cobra.Command{Use: "kept", Run: run}
	appendCmd := &cobra.Command{Use: "appended", Run: run}
	caseCmd := &cobra.Command{Use: "cased", Run: run}
	addrCmd := &cobra.Command{Use: "addressed", Run: run}
	againCmd := &cobra.Command{Use: "again", Run: run}
	assignCmd := &cobra.Command{Use: "assigned", Run: run}
	indexCmd := &cobra.Command{Use: "indexed", Run: run}
	savedCmd := &cobra.Command{Use: "saved", Run: run}

	for _, kc := range []*cobra.Command{keptCmd} {
		kc.SetUsageTemplate("")
	}
	// A range over a value that is no literal.
	cmds := append([]*cobra.Command{}, appendCmd)
	for _, ac := range cmds {
		ac.SetUsageTemplate("")
	}
	// A case value that is no proven command.
	for _, cc := range []*cobra.Command{caseCmd} {
		switch cc {
		case pick():
			cc.Hidden = true
		}
	}
	// The variable's address.
	for _, pc := range []*cobra.Command{addrCmd} {
		p := &pc
		_ = p
	}
	// The variable bound again.
	for _, gc := range []*cobra.Command{againCmd} {
		gc = pick()
		gc.Hidden = true
	}
	// A range clause that assigns an outer variable.
	var outer *cobra.Command
	for _, outer = range []*cobra.Command{assignCmd} {
	}
	_ = outer
	// An indexed element.
	for _, ic := range [...]*cobra.Command{0: indexCmd} {
		ic.SetUsageTemplate("")
	}
	// The variable copied out of the loop.
	for _, sc := range []*cobra.Command{savedCmd} {
		saved = sc
	}

	rootCmd.AddCommand(keptCmd, appendCmd, caseCmd, addrCmd, againCmd, assignCmd, indexCmd, savedCmd)
	return rootCmd
}

// Main runs the command line.
func Main() {
	cobra.CheckErr(newCLI().Execute())
}

func run(cmd *cobra.Command, args []string) {}
