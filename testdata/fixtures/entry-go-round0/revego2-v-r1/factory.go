// Package factory (REVEGO2 V-R1): the factory is a method of a stated
// type and its results are bound to package-level vars; a child added to
// one result is a child of that result only.
package factory

import "github.com/spf13/cobra"

type maker struct{}

func (maker) newSub() *cobra.Command {
	return &cobra.Command{Use: "sub", Run: runSub}
}

var m maker

var first = m.newSub()

var second = m.newSub()

var rootCmd = &cobra.Command{Use: "vr1"}

var grpCmd = &cobra.Command{Use: "grp"}

func init() {
	first.AddCommand(&cobra.Command{Use: "only", Run: runOnly})
	grpCmd.AddCommand(second)
	rootCmd.AddCommand(first, grpCmd)
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runSub(cmd *cobra.Command, args []string) {}

func runOnly(cmd *cobra.Command, args []string) {}
