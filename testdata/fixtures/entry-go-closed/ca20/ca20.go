// Package ca20 (T147): a generic function that stores through a pointer its
// callers pass: every call passes the address of a field, a pointer to a
// module type or a parameter of another such function. No such store can
// rewrite a command, so the commands keep their names.
package ca20

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{Use: "ca20"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

type kind string

type item struct {
	id   int
	kind kind
}

func set[T any](into *T, v T) { *into = v }

func setBoth[T any](a, b *T, v T) {
	set(a, v)
	set(b, v)
}

func (k *kind) UnmarshalText(text []byte) error {
	set(k, kind(text))
	return nil
}

func (i *item) merge(j item) {
	set(&i.id, j.id)
	setBoth(&i.kind, &j.kind, "")
}

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
