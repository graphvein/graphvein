// Package ca22k (T147 review): another module of the repository with types
// and stores that reach no command: the commands keep their names.
package ca22k

import (
	"github.com/spf13/cobra"

	"example.com/shared"
)

var rootCmd = &cobra.Command{Use: "ca22k"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

var otherCmd = cobra.Command{Use: "other", Run: runRun}

type state struct {
	total shared.Total
	list  []shared.Total
}

func (s *state) reset() { *s = state{} }

func change() {
	s := &state{}
	s.reset()
	shared.Fill(map[string]any{"n": new(int)})
}

// Execute runs the root.
func Execute() error {
	change()
	return rootCmd.Execute()
}

func init() { rootCmd.AddCommand(runCmd) }

func runRun(cmd *cobra.Command, args []string) {}
