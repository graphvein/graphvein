// Package ca16 (test and configured code by the go command): files the
// go command never builds (a testdata directory, a leading underscore,
// //go:build ignore) register nothing.
package ca16

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca16", Run: run}

func init() { rootCmd.AddCommand(&cobra.Command{Use: "real", Run: run}) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func run(cmd *cobra.Command, args []string) {}
