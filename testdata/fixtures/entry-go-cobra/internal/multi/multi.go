// Package multi executes one of two roots (ECB-K3: each is a root).
package multi

import (
	"os"

	"github.com/spf13/cobra"
)

// Alpha and Beta return the two roots for the oracle driver.
func Alpha() *cobra.Command {
	return &cobra.Command{Use: "alpha", Run: alpha}
}

func Beta() *cobra.Command {
	b := &cobra.Command{Use: "beta"}
	b.AddCommand(&cobra.Command{Use: "one", Run: alpha})
	return b
}

// Run executes alpha or beta.
func Run() error {
	if len(os.Args) > 1 && os.Args[1] == "beta" {
		return Beta().Execute()
	}
	return Alpha().Execute()
}

func alpha(cmd *cobra.Command, args []string) {}
