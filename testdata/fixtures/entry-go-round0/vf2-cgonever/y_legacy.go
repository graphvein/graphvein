// +build !cgo

package main

import "C"

import "github.com/spf13/cobra"

func init() { root.AddCommand(&cobra.Command{Use: "never2", Run: runN}) }
