package rust

import (
	"fmt"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// A chain of conditions gives the same flow for each operand, whatever its
// length. The list of the places it can come from once doubled at every
// operand, and a program with 30 of them ended the run.
func TestFlowOfLongConditions(t *testing.T) {
	const operands = 2000
	program := func(chain string) []byte {
		return []byte("fn main() {\n    let r = " + chain + ";\n    if " + chain + " { run(r); }\n}\nfn run(r: bool) {}\n")
	}
	names := make([]string, operands)
	for i := range names {
		names[i] = fmt.Sprintf("a%d", i)
	}
	for name, chain := range map[string]string{
		"and":       strings.Join(names, " && "),
		"or":        strings.Join(names, " || "),
		"let chain": "let Some(x) = o && " + strings.Join(names, " && "),
	} {
		source := program(chain)
		if name == "let chain" {
			source = []byte("fn main() {\n    if " + chain + " { run(x); }\n}\nfn run(r: bool) {}\n")
		}
		got := extractEntryFacts("src/main.rs", source, parseEntrySources(t, [][]byte{source})[0])
		var flow []facts.RsFlow
		for _, f := range got.Entry.Funcs {
			if f.Name == "main" {
				flow = f.Flow
			}
		}
		if len(flow) == 0 || len(flow) > 6 {
			t.Errorf("%s: %d places in the flow of main, want a few", name, len(flow))
		}
	}
}
