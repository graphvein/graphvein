// Package ca15v (argument vector, variant): os.Args is rewritten before
// Execute.
package ca15v

import (
	"os"

	"github.com/spf13/cobra"
)

var betaCmd = &cobra.Command{Use: "beta", Run: run}

func init() {
	betaCmd.AddCommand(&cobra.Command{Use: "b", Run: run})
	os.Args = []string{"beta", "b"}
}

// Beta runs beta.
func Beta() error { return betaCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
