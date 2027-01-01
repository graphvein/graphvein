package index

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// outsideReaders are the packages of an index run that may read the disk or
// the environment themselves, and why such a read can't make a run that ends
// early wrong (Inputs). Every other package reads through internal/outside.
var outsideReaders = map[string]string{
	"internal/outside":       "notes each read",
	"internal/scan":          "every run scans before it decides, and the result of the scan is an input",
	"internal/config":        "graphvein.yaml is an input",
	"internal/parse":         "only the parsers' compile cache",
	"internal/extract/entry": "the program itself, which is an input",
}

// TestPassesReadThroughOutside fails when a package of an index run reads a
// file, a folder, the environment or a command of its own: the next run would
// not see a change of it and end early.
func TestPassesReadThroughOutside(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}\t{{.Dir}}\t{{range .GoFiles}}{{.}} {{end}}{{end}}", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	reads := map[string]map[string]bool{
		"os":       {"ReadFile": true, "ReadDir": true, "Open": true, "OpenFile": true, "OpenRoot": true, "DirFS": true, "Stat": true, "Lstat": true, "Readlink": true, "Getenv": true, "LookupEnv": true, "Environ": true, "Getwd": true, "UserHomeDir": true, "UserConfigDir": true},
		"filepath": {"Walk": true, "WalkDir": true, "Glob": true, "EvalSymlinks": true},
		"exec":     {"Command": true, "CommandContext": true},
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, rest, _ := strings.Cut(line, "\t")
		dir, files, _ := strings.Cut(rest, "\t")
		short, ours := strings.CutPrefix(pkg, "github.com/graphvein/graphvein/")
		if !ours {
			continue
		}
		seen[short] = true
		if outsideReaders[short] != "" {
			continue
		}
		for _, name := range strings.Fields(files) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil && reads[x.Name][sel.Sel.Name] {
					t.Errorf("%s: %s.%s: read it through internal/outside, so that the next run sees a change of it", fset.Position(n.Pos()), x.Name, sel.Sel.Name)
				}
				return true
			})
		}
	}
	for pkg := range outsideReaders {
		if !seen[pkg] {
			t.Errorf("%s is no package of an index run any more", pkg)
		}
	}
}
