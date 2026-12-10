// Package ca4 (A4): DisableDefaultCmd written through the address of
// CompletionOptions (alpha: the root's address is taken, not claimed)
// and through Root() (beta: the completion command is not claimed).
package ca4

import "github.com/spf13/cobra"

var alphaCmd = &cobra.Command{Use: "alpha", Run: run}

var betaCmd = &cobra.Command{Use: "beta", Run: run}

func init() {
	opts := &alphaCmd.CompletionOptions
	opts.DisableDefaultCmd = true
	c := betaCmd.Root()
	o := &c.CompletionOptions
	o.DisableDefaultCmd = true
}

// Alpha runs alpha.
func Alpha() error { return alphaCmd.Execute() }

// Beta runs beta.
func Beta() error { return betaCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
