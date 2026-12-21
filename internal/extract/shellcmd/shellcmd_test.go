package shellcmd

import (
	"fmt"
	"strings"
	"testing"
)

// TestMakefileOneShell checks the two ways make runs a recipe: one shell
// per line, or one shell per recipe with `.ONESHELL` (a `cd` then moves
// the later lines), and Lost where the reading is not known.
func TestMakefileOneShell(t *testing.T) {
	cases := []struct {
		name, file, text string
		// want lists "line cwd lost position" per command.
		want []string
	}{
		{"one shell per line", "Makefile", "images:\n\tcd orders\n\tdocker build -t shopco/orders .\n",
			[]string{"3 . false true"}},
		{"one shell per line, cd on the line", "Makefile", "images:\n\tcd orders && docker build -t shopco/orders .\n",
			[]string{"2 orders false true"}},
		{".ONESHELL follows a cd to the later lines", "Makefile", ".ONESHELL:\nimages:\n\tcd orders\n\tdocker build -t shopco/orders .\n",
			[]string{"4 orders false true"}},
		{".ONESHELL anywhere, prefixes removed from every line", "Makefile", "images:\n\t@cd orders\n\t-docker build -t shopco/orders .\n.ONESHELL:\n",
			[]string{"3 orders false true"}},
		{".ONESHELL: a recipe is its own shell", "Makefile", ".ONESHELL:\na:\n\tcd orders\nb:\n\tdocker build -t shopco/b .\n",
			[]string{"5 . false true"}},
		{".ONESHELL: a cd the reading cannot follow", "Makefile", ".ONESHELL:\nimages:\n\tcd $(DIR)\n\tdocker build -t shopco/orders .\n",
			[]string{"4 . true true"}},
		{".ONESHELL: continuation lines keep their lines", "Makefile", ".ONESHELL:\nimages:\n\tcd orders\n\tdocker build \\\n\t  -t shopco/orders .\n",
			[]string{"4 orders false true"}},
		{".ONESHELL: a conditional inside the recipe", "Makefile", ".ONESHELL:\nimages:\n\tcd orders\nifdef X\n\tcd ..\nendif\n\tdocker build -t shopco/orders .\n",
			[]string{"7 . true true"}},
		{"an include may set .ONESHELL", "Makefile", "include common.mk\nimages:\n\tcd orders\n\tdocker build -t shopco/orders .\nother:\n\tdocker build -t shopco/other other\n",
			[]string{"4 . true true", "6 . false true"}},
		{"a .mk file may be included by a .ONESHELL makefile", "build.mk", "images:\n\tcd orders\n\tdocker build -t shopco/orders .\n",
			[]string{"3 . true true"}},
		{"a continued variable line is no recipe", "Makefile", "FILES = a \\\n\tb\nimages:\n\tdocker build -t shopco/orders .\n",
			[]string{"4 . false true"}},
		{"a recipe line inside a conditional is no command position", "Makefile", "ifdef X\nimages:\n\tdocker build -t shopco/orders .\nendif\n",
			[]string{"3 . false false"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, cmd := range MakefileCommands(c.file, []string{"."}, c.text) {
				if len(cmd.Words) == 0 || cmd.Words[0].Text != "docker" {
					continue
				}
				cwd := cmd.Cwd
				if cwd == "" {
					cwd = "."
				}
				got = append(got, fmt.Sprintf("%d %s %v %v", cmd.Line, cwd, cmd.Lost, cmd.Position))
			}
			if strings.Join(got, "|") != strings.Join(c.want, "|") {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
