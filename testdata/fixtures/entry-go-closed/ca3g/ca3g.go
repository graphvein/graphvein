// Package ca3g (A3 variant): RemoveCommand through a struct that
// embeds an interface: no child of the module is claimed.
package ca3g

import "github.com/spf13/cobra"

type remover interface{ RemoveCommand(...*cobra.Command) }

type tool struct{ remover }

var rootCmd = &cobra.Command{Use: "ca3g", Run: run}

var bCmd = &cobra.Command{Use: "b", Run: run}

func drop(t tool) { t.RemoveCommand(bCmd) }

func init() {
	rootCmd.AddCommand(bCmd)
	drop(tool{rootCmd})
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
