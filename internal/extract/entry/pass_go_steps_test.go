package entry_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// goStepsHead is a cobra program beside code whose functions, locals or
// types refer to each other in many ways: reading every path through them
// would not end (T147 review, B1).
const goStepsHead = `package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "steps"}

var run = &cobra.Command{Use: "run", Run: func(cmd *cobra.Command, args []string) {}}

func init() { root.AddCommand(run) }

func main() { _ = root.Execute() }

type state struct{ n int }

func set[T any](p *T, v T) { *p = v }

`

// TestGoStoreStepsStayLinear counts the steps of the pointer store proofs:
// they must grow with the code. The step count does not depend on the
// machine, so the test bounds it and not the time. A pass runs twice (once
// for the fact tier alone).
func TestGoStoreStepsStayLinear(t *testing.T) {
	cases := []struct {
		name     string
		code     func() string
		most     int
		commands int
	}{
		{"30 layers of 2 functions", func() string {
			// The pointer's type is a type parameter in every layer, so
			// each layer's proof needs its callers.
			var b strings.Builder
			for i := range 30 {
				for _, x := range []string{"a", "b"} {
					fmt.Fprintf(&b, "func %s%d[T any](p *T, v T) {\n", x, i)
					if i == 0 {
						b.WriteString("\tset(p, v)\n")
					} else {
						fmt.Fprintf(&b, "\ta%d(p, v)\n\tb%d(p, v)\n", i-1, i-1)
					}
					b.WriteString("}\n\n")
				}
			}
			b.WriteString("func start(s *state) {\n\ta29(&s.n, 1)\n\tb29(&s.n, 1)\n}\n")
			return b.String()
		}, 300, 2},
		{"15 functions that call each other", func() string {
			return goMutual("&s.n", "1")
		}, 500, 2},
		{"15 functions that call each other, one with the root", func() string {
			return goMutual("run.Root()", "cobra.Command{Use: \"other\"}")
		}, 500, 0},
		{"typed layers need no walk", func() string {
			var b strings.Builder
			for i := range 30 {
				for _, x := range []string{"a", "b"} {
					fmt.Fprintf(&b, "func %s%d(s *state) {\n\tset(s, state{1})\n", x, i)
					if i > 0 {
						fmt.Fprintf(&b, "\ta%d(s)\n\tb%d(s)\n", i-1, i-1)
					}
					b.WriteString("}\n\n")
				}
			}
			return b.String()
		}, 150, 2},
		{"30 locals assigned to each other", func() string {
			var b strings.Builder
			b.WriteString("func locals(x any) {\n")
			for i := range 30 {
				fmt.Fprintf(&b, "\tp%d, _ := x.(*state)\n", i)
			}
			for i := range 30 {
				for j := range 30 {
					if i != j {
						fmt.Fprintf(&b, "\tp%d = p%d\n", i, j)
					}
				}
			}
			b.WriteString("\t*p0 = value()\n}\n\nfunc value() (v state) { return }\n")
			return b.String()
		}, 100, 2},
		{"20 structs that hold the next one twice", func() string {
			var b strings.Builder
			for i := range 20 {
				fmt.Fprintf(&b, "type t%d struct{ a, b t%d }\n\n", i, i+1)
			}
			b.WriteString("type t20 struct{ n int }\n\nfunc (t *t0) reset() { *t = t0{} }\n")
			return b.String()
		}, 60, 2},
		{"a command passed on through 30 layers", func() string {
			return goLayers("func %s(c *cobra.Command)", "\t%s(c)\n", "\tc.Short = \"x\"\n") + "func start() { a29(run) }\n"
		}, 400, 2},
		{"a command passed between 15 functions", func() string {
			return goCallsAll("func %s(c *cobra.Command)", "\t%s(c)\n", "\tc.Short = \"x\"\n") + "func start() { m7(run) }\n"
		}, 2000, 2},
		{"15 functions that reach Execute and nothing calls", func() string {
			return goCallsAll("func %s()", "\t%s()\n", "\t_ = root.Execute()\n")
		}, 2000, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := goInput(t, map[string][]byte{
				"go.mod":  []byte("module example.com/steps\n\ngo 1.24\n\nrequire github.com/spf13/cobra v1.10.2\n"),
				"main.go": []byte(goStepsHead + c.code()),
			})
			steps := 0
			entry.SetGoStepHook(func() {
				if steps++; steps > 100*c.most {
					panic("the proof reads paths, not calls")
				}
			})
			defer entry.SetGoStepHook(nil)
			nodes, _, diags := entry.Link(in)
			commands := 0
			for _, n := range nodes {
				if n.Kind == entry.KindCommand {
					commands++
				}
			}
			t.Logf("%d steps, %d commands", steps, commands)
			if steps > c.most {
				t.Errorf("%d steps, want at most %d", steps, c.most)
			}
			if commands != c.commands {
				t.Errorf("%d commands, want %d: %v", commands, c.commands, diags)
			}
		})
	}
}

// goMutual is 15 generic functions that each pass their parameter to all
// the others, one of them called with first.
func goMutual(first, value string) string {
	var b strings.Builder
	for i := range 15 {
		fmt.Fprintf(&b, "func m%d[T any](p *T, v T, n int) {\n\tset(p, v)\n\tif n == 0 {\n\t\treturn\n\t}\n", i)
		for j := range 15 {
			if i != j {
				fmt.Fprintf(&b, "\tm%d(p, v, n-1)\n", j)
			}
		}
		b.WriteString("}\n\n")
	}
	fmt.Fprintf(&b, "func start(s *state) { m7(%s, %s, 3) }\n", first, value)
	return b.String()
}

// goLayers is 30 layers of two functions, each calling both of the layer
// below; the lowest holds base.
func goLayers(head, call, base string) string {
	var b strings.Builder
	for i := range 30 {
		for _, x := range []string{"a", "b"} {
			fmt.Fprintf(&b, head+" {\n", fmt.Sprintf("%s%d", x, i))
			if i == 0 {
				b.WriteString(base)
			} else {
				fmt.Fprintf(&b, call+call, fmt.Sprintf("a%d", i-1), fmt.Sprintf("b%d", i-1))
			}
			b.WriteString("}\n\n")
		}
	}
	return b.String()
}

// goCallsAll is 15 functions that hold base and call all the others.
func goCallsAll(head, call, base string) string {
	var b strings.Builder
	for i := range 15 {
		fmt.Fprintf(&b, head+" {\n"+base, fmt.Sprintf("m%d", i))
		for j := range 15 {
			if i != j {
				fmt.Fprintf(&b, call, fmt.Sprintf("m%d", j))
			}
		}
		b.WriteString("}\n\n")
	}
	return b.String()
}
