// Package callback (grammar row GG-21): a root executed only in a
// function literal handed to an API (time.AfterFunc) serves nothing before
// the program ends: no root is claimed from it. The other root runs.
package callback

import (
	"time"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Execute registers the callback and runs the other root.
func Execute() {
	ghost := &cobra.Command{Use: "ghostcb"}
	ghost.AddCommand(&cobra.Command{Use: "sub", Run: run})
	time.AfterFunc(time.Hour, func() {
		_ = ghost.Execute()
	})
	anchor := &cobra.Command{Use: "anchorcb"}
	anchor.AddCommand(&cobra.Command{Use: "real", Run: run})
	_ = anchor.Execute()
}
