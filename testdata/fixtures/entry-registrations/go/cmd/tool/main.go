package main

import (
	"os"

	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{Use: os.Args[0]}
	root.AddCommand(&cobra.Command{Use: "run", Run: func(cmd *cobra.Command, args []string) {}})
	_ = root.Execute()
}
