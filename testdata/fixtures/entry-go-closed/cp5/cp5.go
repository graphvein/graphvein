// Package cp5 (P5, open point): cobra's group check. "grouped" names a
// group its parent never adds and is added in a branch: every run that
// adds it panics (not claimed). broken's child does so unconditionally:
// the program panics on every Execute (not claimed). good's child names
// a literal group its parent adds (claimed); open's parent adds a
// group cobra reads from a call (handler not proven).
package cp5

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{Use: "cp5", Run: run}

var brokenCmd = &cobra.Command{Use: "broken", Run: run}

var goodCmd = &cobra.Command{Use: "good", Run: run}

var openCmd = &cobra.Command{Use: "open", Run: run}

func group() *cobra.Group { return &cobra.Group{ID: "g", Title: "G"} }

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "plain", Run: run})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		rootCmd.AddCommand(&cobra.Command{Use: "grouped", GroupID: "nope", Run: run})
	}
	brokenCmd.AddCommand(&cobra.Command{Use: "bad", GroupID: "nope", Run: run})
	goodCmd.AddGroup(&cobra.Group{ID: "g", Title: "G"})
	goodCmd.AddCommand(&cobra.Command{Use: "member", GroupID: "g", Run: run})
	openCmd.AddGroup(group())
	openCmd.AddCommand(&cobra.Command{Use: "member", GroupID: "g", Run: run})
}

// Execute runs cp5.
func Execute() error { return rootCmd.Execute() }

// Broken runs broken.
func Broken() error { return brokenCmd.Execute() }

// Good runs good.
func Good() error { return goodCmd.Execute() }

// Open runs open.
func Open() error { return openCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
