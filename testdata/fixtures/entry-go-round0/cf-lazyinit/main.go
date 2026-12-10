// Command lazyinit (grammar row GG-116; claim rows ECB-C2; T104
// verification VF, A5 and A6): the right operand of && behind the literal
// false (or of || behind true) never runs, in a package variable's
// initializer as in a function, also when it is a function literal called
// where it is written. 'b', 'c' and 'e' are never added; 'd' (a package
// variable's initializer that runs) and 'base' are served.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "lazyinit"}

func run(cmd *cobra.Command, args []string) {}

func addB() bool { root.AddCommand(&cobra.Command{Use: "b", Run: run}); return true }

func addD() bool { root.AddCommand(&cobra.Command{Use: "d", Run: run}); return true }

var gateB = false && addB()

var gateC = true || func() bool { root.AddCommand(&cobra.Command{Use: "c", Run: run}); return true }()

var gateD = addD()

func main() {
	_, _, _ = gateB, gateC, gateD
	root.AddCommand(&cobra.Command{Use: "base", Run: run})
	_ = false && func() bool { root.AddCommand(&cobra.Command{Use: "e", Run: run}); return true }()
	_ = root.Execute()
}
