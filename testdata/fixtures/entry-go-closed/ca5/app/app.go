// Package app (A5) holds the commands; package plug, which imports no
// cobra package and is no entry package, renames and hides one.
package app

import "github.com/spf13/cobra"

// App holds the subcommand.
type App struct{ Sub *cobra.Command }

var rootCmd = &cobra.Command{Use: "ca5", Run: run}

// Default is the program's app.
var Default = &App{Sub: &cobra.Command{Use: "f", Run: run}}

func init() { rootCmd.AddCommand(Default.Sub) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
