// Command tool runs the cli package's root command. This file imports no
// cobra package, so it carries no entry syntax; the root is the object
// cli.Execute calls Execute on.
package main

import (
	"os"

	"example.com/entrycobra/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
