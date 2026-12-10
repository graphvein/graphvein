// Package ca8 (A8): a child aliased completion by a store (alpha), and
// a child whose name is not a literal (beta): cobra adds no completion
// command when a child is named or aliased completion, so the implicit
// commands are not claimed.
package ca8

import (
	"os"

	"github.com/spf13/cobra"
)

var alphaCmd = &cobra.Command{Use: "alpha", Run: run}

var bCmd = &cobra.Command{Use: "b", Run: run}

var betaCmd = &cobra.Command{Use: "beta", Run: run}

var name = os.Getenv("ENTRY_FIXTURE_NAME") + "completion"

func init() {
	bCmd.Aliases = []string{"completion"}
	alphaCmd.AddCommand(bCmd)
	betaCmd.AddCommand(&cobra.Command{Use: name, Run: run})
}

// Alpha runs alpha.
func Alpha() error { return alphaCmd.Execute() }

// Beta runs beta.
func Beta() error { return betaCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
