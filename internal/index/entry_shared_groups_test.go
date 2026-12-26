package index_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// TestSharedGroupsAreBounded indexes programs of 40 levels of two groups
// that both hold both groups of the level below: 2^40 commands and more. The
// run lists the commands up to the limit, says how many are not listed, and
// takes a number of steps that grows with the source, not with the paths
// (T155).
func TestSharedGroupsAreBounded(t *testing.T) {
	const levels, limit = 40, 200
	groups := func(format string) string {
		var b strings.Builder
		for i := range levels {
			for _, x := range []string{"a", "b"} {
				b.WriteString(strings.NewReplacer("GROUP", fmt.Sprintf("%s%d", x, i)).Replace(format))
			}
		}
		return b.String()
	}
	holds := func(format string) string {
		var b strings.Builder
		for i := 1; i < levels; i++ {
			for _, x := range []string{"a", "b"} {
				for _, y := range []string{"a", "b"} {
					b.WriteString(strings.NewReplacer("GROUP", fmt.Sprintf("%s%d", x, i), "CHILD", fmt.Sprintf("%s%d", y, i-1)).Replace(format))
				}
			}
		}
		return b.String()
	}
	pyproject := func(library string) string {
		return "[project]\nname = \"w\"\nversion = \"1\"\ndependencies = [\"" + library + "\"]\n\n[project.scripts]\nw = \"w:main\"\n"
	}
	cases := []struct {
		framework string
		files     map[string]string
		all       uint64
	}{
		{"cobra", map[string]string{
			"go.mod": "module example.com/w\n\ngo 1.24\n\nrequire github.com/spf13/cobra v1.10.2\n",
			"main.go": "package main\n\nimport \"github.com/spf13/cobra\"\n\n" + groups("var GROUP = &cobra.Command{Use: \"GROUP\"}\n") +
				"\nfunc main() {\n" + holds("\tGROUP.AddCommand(CHILD)\n") + "\t_ = a39.Execute()\n}\n",
		}, 1<<levels - 1},
		{"click", map[string]string{
			"pyproject.toml": pyproject("click==8.1.7"),
			"w.py":           "import click\n\n" + groups("@click.group()\ndef GROUP():\n    pass\n\n") + holds("GROUP.add_command(CHILD)\n") + "\ndef main():\n    a39()\n",
		}, 1<<levels - 1},
		{"typer", map[string]string{
			"pyproject.toml": pyproject("typer==0.29.2"),
			"w.py": "import typer\n\n" + groups("GROUP = typer.Typer()\n") + "\n@a0.command()\ndef r():\n    pass\n\n@a0.command()\ndef s():\n    pass\n\n@b0.command()\ndef u():\n    pass\n\n@b0.command()\ndef v():\n    pass\n\n" +
				holds("GROUP.add_typer(CHILD, name=\"CHILD\")\n") + "\ndef main():\n    a39()\n",
		}, 1<<(levels+1) - 1},
		{"commander", map[string]string{
			"package.json": `{"name":"w","version":"1.0.0","bin":{"w":"index.js"},"dependencies":{"commander":"12.1.0"}}`,
			"index.js": "#!/usr/bin/env node\nconst { Command } = require('commander');\n" + groups("const GROUP = new Command('GROUP');\n") +
				holds("GROUP.addCommand(CHILD);\n") + "a39.parse();\n",
		}, 1<<levels - 1},
	}
	for _, c := range cases {
		t.Run(c.framework, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range c.files {
				if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var steps atomic.Int64
			defer entry.OverrideTree(limit, func() {
				if steps.Add(1) > 100_000 {
					panic("the run reads paths, not commands")
				}
			})()
			defer entry.SetInferredOverride(0.85)()
			entryTierFixed = true
			defer func() { entryTierFixed = false }()
			nodes, _, diags := entryGoRecordsAt(t, root)
			if len(nodes) < limit || len(nodes) > limit+4*levels {
				t.Errorf("%d commands listed, want about %d", len(nodes), limit)
			}
			want := fmt.Sprintf("so one command has many paths: %d commands are listed, %s are not", len(nodes), digits(c.all-uint64(len(nodes))))
			found := false
			for _, d := range diags {
				found = found || strings.HasSuffix(d.Message, want)
			}
			if !found {
				t.Errorf("no notice %q in %v", want, diags)
			}
			t.Logf("%d steps, %d commands", steps.Load(), len(nodes))
		})
	}
}

// digits writes 1234567 as 1,234,567.
func digits(n uint64) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return digits(n/1000) + fmt.Sprintf(",%03d", n%1000)
}
