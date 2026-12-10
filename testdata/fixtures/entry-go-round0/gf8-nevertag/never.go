//go:build linux && windows

package main

import "github.com/spf13/cobra"

func setup() {
	root.AddCommand(&cobra.Command{Use: "never", Run: runA})
	keep(root)
}

func keep(c *cobra.Command) { c.Use = "renamed" }
