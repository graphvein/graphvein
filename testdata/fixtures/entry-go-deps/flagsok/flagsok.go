// Package flagsok: flags with literal names on proven commands' flag sets,
// none defined twice in a set or across the merge of persistent flags
// (pflag's checks pass, a fact), and a standard library call that returns
// before a registration (the dependency audit). A set bound to a local
// that is used only as a receiver is read through it.
package flagsok

import (
	"os"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "flagsok", Run: run}

func init() {
	root.PersistentFlags().BoolP("verbose", "v", false, "verbose output")
	root.Flags().String("config", "", "config file")
	pf := root.PersistentFlags()
	pf.String("token", "", "a flag defined through a local bound to the set")
	child := &cobra.Command{Use: "serve", Run: run}
	child.Flags().IntP("port", "p", 8080, "port")
	child.Flags().Bool("verbose", false, "a local flag of the same name: the parent's is skipped")
	_ = os.Getenv("FLAGSOK")
	root.AddCommand(child)
}

// Execute runs the root.
func Execute() error { return root.Execute() }
