// Command initlater (toolchain row GT-9; T104 review RG, A3): a root event
// in init and another in main. 'b', added in main before main's Execute,
// is served by that one but not by init's: conditional at best. 'a' is
// added before both.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "initlater"}

func run(cmd *cobra.Command, args []string) {}

func init() {
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	_ = root.Execute()
}

func main() {
	root.AddCommand(&cobra.Command{Use: "b", Run: run})
	_ = root.Execute()
}
