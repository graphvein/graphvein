// Package cli (REVEGO R13) declares the root; package ext adds a child
// and package main executes it, each through the qualified name cli.Root.
package cli

import "github.com/spf13/cobra"

// Root is the program's root command.
var Root = &cobra.Command{Use: "r13", Run: RunRoot}

// RunRoot is the root's handler.
func RunRoot(cmd *cobra.Command, args []string) {}
