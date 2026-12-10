// Package old (A14 variant): a workspace selects cobra v1.10.2 (the
// other module's requirement) for this module, which requires v1.1.3.
package old

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca14w", Run: run}

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
