// Command replver (toolchain row GT-14; Go modules reference, "replace
// directive"; T104 verification VF, B2): a replace naming the required
// version on the left applies to it: the build selects cobra v1.8.1, whose
// content the checksum database fixes. A root without children gets no
// completion command there (v1.9.0 adds it on demand).
package main

import "github.com/spf13/cobra"

var root = &cobra.Command{Use: "replver", Run: run}

func run(cmd *cobra.Command, args []string) {}

func main() { _ = root.Execute() }
