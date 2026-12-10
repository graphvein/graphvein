// Command replnoop (toolchain row GT-14; Go modules reference, "replace
// directive"; T104 verification VF, B2): a replace naming another version
// on the left does not apply to the selected v1.10.2, which adds the
// completion command on demand to a root without children.
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "replnoop", Run: run}

func run(cmd *cobra.Command, args []string) {}

func main() { _ = root.Execute() }
