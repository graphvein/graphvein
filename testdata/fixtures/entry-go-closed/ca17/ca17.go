// Package ca17 (T126): stores through pointers whose pointee holds no
// command by value, in the module of a root: the commands keep their
// names. A composite of a module type through a receiver, a new(T) local,
// a range variable over a table of anonymous structs, over a map table
// and over a local table, and a conversion to a standard library pointer.
package ca17

import (
	"runtime/cgo"
	"sync"
	"unsafe"

	"github.com/spf13/cobra"
)

type opts struct {
	name string
	mu   sync.Mutex
	tags []string
	next *opts
}

type part struct {
	n int
	o opts
}

var rootCmd = &cobra.Command{Use: "ca17"}

var runCmd = &cobra.Command{Use: "run", Run: runRun}

func (p *part) reset() { *p = part{n: 1} }

func clone(o *opts) *opts {
	n := new(opts)
	n.name = o.name
	return n
}

func fill(a, b *int, s *string) {
	for _, t := range []struct {
		name string
		dest *int
	}{{"a", a}, {"b", b}} {
		*t.dest = len(t.name)
	}
	for _, d := range map[string]**opts{"x": nil} {
		*d = nil
	}
	table := []struct{ dst *string }{{s}}
	for _, x := range table {
		*x.dst = ""
	}
	for _, x := range []struct{ dst *int }{{a}} {
		*x.dst = 0
	}
}

func handle() {
	h := (*cgo.Handle)(unsafe.Pointer(new(uintptr)))
	*h = cgo.NewHandle(1)
}

func copyOpts(o *opts) {
	n := new(opts)
	*n = *o
}

func init() { rootCmd.AddCommand(runCmd) }

// Execute runs the root.
func Execute() error { return rootCmd.Execute() }

func runRun(cmd *cobra.Command, args []string) {}
