// Command deferreg (grammar rows GG-96, GG-97, GG-100; claim rows ECB-C2;
// T104 verification VF, A7 and C3): a deferred call runs when its function
// returns, after the root event that function's straight-line part holds
// (here through the helper start): the deferred registration, the
// deferred function literal and the deferred parenthesized literal ('b',
// 'c', 'd') are never served. A parenthesized literal called where it is
// written runs there ('p', served with 'base').
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "deferreg"}

func run(cmd *cobra.Command, args []string) {}

func start() { _ = root.Execute() }

func main() {
	defer root.AddCommand(&cobra.Command{Use: "b", Run: run})
	defer func() { root.AddCommand(&cobra.Command{Use: "c", Run: run}) }()
	defer (func() { root.AddCommand(&cobra.Command{Use: "d", Run: run}) })()
	(func() { root.AddCommand(&cobra.Command{Use: "p", Run: run}) })()
	root.AddCommand(&cobra.Command{Use: "base", Run: run})
	start()
}
