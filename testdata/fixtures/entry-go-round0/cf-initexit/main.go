// Command initexit (grammar rows GG-70, GG-140..GG-147, GG-149): exits in
// branches before the root event end the program, so a run that takes
// them serves nothing and the registrations after them run on every
// serving run: a panic in a branch of init, cobra.CheckErr in init, a
// helper that may call log.Fatal (called from init) or os.Exit (called
// from a function main calls before Execute).
package main

import (
	"log"
	"os"

	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "initexit"}

func run(cmd *cobra.Command, args []string) {}

func check() error { return nil }

func mustEnv() {
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		log.Fatal("fatal")
	}
}

func stop() {
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		os.Exit(5)
	}
}

func init() {
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		panic("init: fatal")
	}
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	cobra.CheckErr(check())
	mustEnv()
	root.AddCommand(&cobra.Command{Use: "b", Run: run})
}

func setup() {
	stop()
	if os.Getenv("ENTRY_FIXTURE_FATAL") != "" {
		os.Exit(6)
	}
	root.AddCommand(&cobra.Command{Use: "c", Run: run})
}

func main() {
	setup()
	_ = root.Execute()
}
