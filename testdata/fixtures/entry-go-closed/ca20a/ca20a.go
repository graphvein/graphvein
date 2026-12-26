// Package ca20a (T147): the address of the root's own variable passed to a
// function that stores through its parameter: the closed world refuses the
// root (used where the rows cannot follow it), so its program is not
// claimed.
package ca20a

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca20a"}

var otherCmd = &cobra.Command{Use: "other", Run: runOther}

func set[T any](into *T, v T) { *into = v }

func init() { set(&rootCmd, otherCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runOther(cmd *cobra.Command, args []string) {}
