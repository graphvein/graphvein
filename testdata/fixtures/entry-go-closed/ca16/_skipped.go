package ca16

import "github.com/spf13/cobra"

func init() { rootCmd.AddCommand(&cobra.Command{Use: "underscore", Run: run}) }
