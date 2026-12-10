package ca9

import "testing"

func init() { rootCmd.AddCommand(debugCmd) }

func init() { rootCmd.AddCommand(rootCmd) }

func init() { rootCmd.RemoveCommand(aCmd) }

func init() { aCmd.Use = "renamed" }

func TestNothing(t *testing.T) {}
