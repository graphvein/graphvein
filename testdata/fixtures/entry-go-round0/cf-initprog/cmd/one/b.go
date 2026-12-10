package main

import "github.com/spf13/cobra"

func init() {
	root.AddCommand(&cobra.Command{Use: "b1", Run: run})
	_ = root.Execute()
}

func init() { root.AddCommand(&cobra.Command{Use: "b2", Run: run}) }
