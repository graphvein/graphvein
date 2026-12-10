// Package stores (REVEGO2 V-R2): a store into a map element holding a
// command, and a store through a method of a struct embedding a command.
package stores

import "github.com/spf13/cobra"

type wrap struct{ *cobra.Command }

func (w wrap) rewire() {
	w.Use = "wired"
	w.Run = runOther
}

var rootCmd = &cobra.Command{Use: "vr2"}

var aCmd = &cobra.Command{Use: "a", Run: runA}

var bCmd = &cobra.Command{Use: "b", Run: runA}

func init() {
	m := map[string]*cobra.Command{"a": aCmd}
	m["a"].Use = "mapped"
	wrap{bCmd}.rewire()
	rootCmd.AddCommand(aCmd, bCmd)
}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runA(cmd *cobra.Command, args []string) {}

func runOther(cmd *cobra.Command, args []string) {}
