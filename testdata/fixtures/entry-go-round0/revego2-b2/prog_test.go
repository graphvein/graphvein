package prog

import "testing"

func init() { rootCmd.RemoveCommand(aCmd) }

func init() { aCmd.Use = "renamed" }

func init() { aCmd.Hidden = true }

func TestNothing(t *testing.T) {}
