package main

import "github.com/spf13/cobra"

func init() {
	root.AddCommand(&cobra.Command{Use: "c", Run: run})
}
