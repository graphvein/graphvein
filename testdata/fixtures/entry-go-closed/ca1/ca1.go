// Package ca1 (A1): writes the payload did not record. A tuple store
// with a two-result call renames c; a store through *b replaces b; a
// copy d of a command written through *p; a tuple store with equal
// counts sets e's attributes.
package ca1

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca1"}

var bCmd = &cobra.Command{Use: "b", Run: runB}

var cCmd = &cobra.Command{Use: "c", Run: runB}

var dCmd = &cobra.Command{Use: "d", Run: runB}

var eCmd = &cobra.Command{Use: "e", Run: runB}

func names() (string, string) { return "sea", "short" }

func init() {
	rootCmd.AddCommand(bCmd, cCmd, dCmd, eCmd)
	cCmd.Use, cCmd.Short = names()
	*bCmd = cobra.Command{Use: "bee", Run: runOther}
	p := dCmd
	*p = cobra.Command{Use: "dee", Run: runOther}
	eCmd.Hidden, eCmd.Deprecated = true, "old"
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runB(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
