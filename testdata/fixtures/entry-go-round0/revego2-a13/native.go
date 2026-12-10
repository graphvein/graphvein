package ca13

import "C"

import "github.com/spf13/cobra"

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "native", Run: run})
	addHelper()
}

func addHelper() { rootCmd.AddCommand(&cobra.Command{Use: "helper", Run: run}) }
