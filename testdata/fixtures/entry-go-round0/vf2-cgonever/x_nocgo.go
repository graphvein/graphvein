//go:build !cgo

package main

import "C"

import "github.com/spf13/cobra"

func init() { root.AddCommand(&cobra.Command{Use: "never1", Run: runN}) }
