// Package admin is the "admin" program: package vars joined in init and in
// a helper (unconditional), a helper called in a branch (conditional), and
// the default completion command disabled (ECB-R2).
package admin

import (
	"context"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:               "admin",
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}

var usersCmd = &cobra.Command{Use: "users", RunE: listUsers}

var auditCmd = &cobra.Command{Use: "audit", Run: audit}

var lateCmd = &cobra.Command{Use: "late", Run: audit}

func init() {
	rootCmd.AddCommand(usersCmd)
	registerAudit()
}

func registerAudit() {
	rootCmd.AddCommand(auditCmd)
}

func registerLate() {
	rootCmd.AddCommand(lateCmd)
}

// Execute runs the root (ECB-K3 through ExecuteContext).
func Execute() error {
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		registerLate()
	}
	return rootCmd.ExecuteContext(context.Background())
}

func listUsers(cmd *cobra.Command, args []string) error { return nil }

func audit(cmd *cobra.Command, args []string) {}
