// Command initexec (toolchain row GT-9; T104 review RG, A3): init runs
// before main, so a root event in init serves only what was registered
// before it. 'a' (init, before Execute) is served; 'b' is added in main
// after the only Execute returned, and 'c' in an init of a later file
// (z_late.go: files run in name order): neither is ever served.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "initexec"}

func run(cmd *cobra.Command, args []string) {}

func init() {
	root.AddCommand(&cobra.Command{Use: "a", Run: run})
	_ = root.Execute()
}

func main() {
	root.AddCommand(&cobra.Command{Use: "b", Run: run})
}
