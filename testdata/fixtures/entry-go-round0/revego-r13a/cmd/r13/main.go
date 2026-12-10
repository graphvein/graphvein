// Command r13 executes the root of package cli.
package main

import (
	"os"

	"example.com/r0/r13a/cli"
	_ "example.com/r0/r13a/ext"
)

func main() {
	if err := cli.Root.Execute(); err != nil {
		os.Exit(1)
	}
}
