// Package ca6 (A6): an exit is a property of a call. run executes the
// root, so "late" is added after the program ran (not claimed); maybe
// may exit, so "after" is conditional; outer reaches Execute through
// inner, so "last" is not claimed either.
package ca6

import (
	"log"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "ca6", Run: noop}

var aCmd = &cobra.Command{Use: "a", Run: noop}

var afterCmd = &cobra.Command{Use: "after", Run: noop}

var lateCmd = &cobra.Command{Use: "late", Run: noop}

var otherCmd = &cobra.Command{Use: "other", Run: noop}

var lastCmd = &cobra.Command{Use: "last", Run: noop}

func run() { _ = rootCmd.Execute() }

func maybe() {
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		log.Fatal("fatal")
	}
}

// Main builds and runs ca6.
func Main() {
	rootCmd.AddCommand(aCmd)
	maybe()
	rootCmd.AddCommand(afterCmd)
	run()
	rootCmd.AddCommand(lateCmd)
}

func inner() { _ = otherCmd.Execute() }

func outer() { inner() }

// Other runs "other" through two helpers.
func Other() {
	outer()
	otherCmd.AddCommand(lastCmd)
}

func noop(cmd *cobra.Command, args []string) {}
