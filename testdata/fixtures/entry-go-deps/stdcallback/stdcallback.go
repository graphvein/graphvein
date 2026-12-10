// Package stdcallback: a standard library call that returns, given a
// literal (unconditional after it), and one given a value of a module type
// whose String method fmt runs (repository code the audit does not
// follow: conditional in the fact tier, unconditional under EA-5).
package stdcallback

import (
	"fmt"

	"github.com/spf13/cobra"
)

type label struct{ text string }

func (l label) String() string { return l.text }

func run(cmd *cobra.Command, args []string) {}

var root = &cobra.Command{Use: "stdcallback", Run: run}

func init() {
	fmt.Println("starting")
	root.AddCommand(&cobra.Command{Use: "plain", Run: run})
	fmt.Println(label{text: "stringer"})
	root.AddCommand(&cobra.Command{Use: "later", Run: run})
}

// Execute runs the root.
func Execute() error { return root.Execute() }
