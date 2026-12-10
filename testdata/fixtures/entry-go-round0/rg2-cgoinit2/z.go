package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runChild(cmd *cobra.Command, args []string) { fmt.Println("ran runChild") }

var root = &cobra.Command{Use: "cgoinit2", Run: func(cmd *cobra.Command, args []string) { fmt.Println("ran root", args) }, Args: cobra.ArbitraryArgs}
var child = &cobra.Command{Use: "child", Run: runChild}

func init() { root.AddCommand(child) }

func main() {}
