package index_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/store"
)

// passRecorder records which entry point passes ran: a pass that runs
// stores its output (store.LinkCachePath), one that is replayed does not.
type passRecorder struct {
	store.Store
	ran []string
}

func (r *passRecorder) SaveFactCache(ctx context.Context, repo, path, hash, version string, data []byte) error {
	if pass, ok := strings.CutPrefix(path, store.LinkCachePath("")); ok {
		r.ran = append(r.ran, pass)
	}
	return r.Store.SaveFactCache(ctx, repo, path, hash, version, data)
}

// take returns the passes that ran since the last call, sorted.
func (r *passRecorder) take() []string {
	out := r.ran
	r.ran = nil
	sort.Strings(out)
	return out
}

// entryCacheRepo is a repository with a commander CLI (its payload, a lite
// module it imports, the manifest, lockfile, compiler configuration, a
// workflow and a Dockerfile it reads), a cobra CLI (its payload, go.mod
// and a vendor/modules.txt), a click CLI (its payload, a lite module it
// imports, pyproject.toml and uv.lock), and files no pass reads the bytes
// of.
var entryCacheRepo = map[string]string{
	"package.json":      `{"name":"tool","version":"1.0.0","dependencies":{"commander":"^12.0.0"}}`,
	"package-lock.json": `{"name":"tool","lockfileVersion":3,"packages":{"":{"name":"tool"},"node_modules/commander":{"version":"12.1.0"}}}`,
	"tsconfig.json":     `{"compilerOptions":{"module":"commonjs","strict":true}}`,
	"cli.ts": "import { Command } from 'commander';\nimport { greeting } from './util';\n\nconst program = new Command();\n" +
		"program.command('serve').action(() => { console.log(greeting); });\nprogram.command('stop').action(() => {});\nprogram.parse();\n",
	"util.ts":                     "export const greeting = 'hello';\n",
	".github/workflows/build.yml": "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npx tsx cli.ts serve\n",
	"Dockerfile":                  "FROM node:24\nCMD [\"npx\", \"tsx\", \"cli.ts\"]\n",
	"go.mod":                      "module example.com/tool\n\ngo 1.22\n\nrequire github.com/spf13/cobra v1.8.0\n",
	"vendor/modules.txt":          "# github.com/spf13/cobra v1.8.0\n## explicit; go 1.15\ngithub.com/spf13/cobra\n",
	"main.go": "package main\n\nimport \"github.com/spf13/cobra\"\n\nfunc main() {\n\troot := &cobra.Command{Use: \"tool\"}\n" +
		"\troot.AddCommand(&cobra.Command{Use: \"serve\", Run: func(*cobra.Command, []string) {}})\n\troot.Execute()\n}\n",
	"app.py": "def main():\n    return 1\n",
	"pyproject.toml": "[project]\nname = \"pytool\"\nversion = \"0.1.0\"\nrequires-python = \">=3.14\"\ndependencies = [\"click==8.5.1\"]\n\n" +
		"[project.scripts]\npytool = \"p.cli:cli\"\n",
	"uv.lock": "version = 1\nrevision = 3\nrequires-python = \">=3.14\"\n\n[[package]]\nname = \"click\"\nversion = \"8.5.1\"\n" +
		"source = { registry = \"https://pypi.org/simple\" }\n\n[[package]]\nname = \"pytool\"\nversion = \"0.1.0\"\nsource = { editable = \".\" }\n\n" +
		"[package.metadata]\nrequires-dist = [{ name = \"click\", specifier = \"==8.5.1\" }]\n",
	"p/__init__.py": "",
	"p/util.py":     "NAME = \"tool\"\n",
	"p/cli.py": "import click\n\nfrom p.util import NAME\n\n\n@click.group()\ndef cli():\n    pass\n\n\n" +
		"@cli.command(\"serve\")\ndef serve():\n    print(NAME)\n",
	// The Python outbound pass reads a request call.
	"client.py": "import requests\n\n\ndef fetch():\n    return requests.get(\"http://app:8080/items\")\n",
	"README.md": "# tool\n",
	// The identity pass reads the compose file, its env files (a
	// committed one and a local one the .gitignore leaves out of the scan)
	// and the Dockerfile.
	"compose.yaml": "services:\n  app:\n    build: .\n    env_file:\n      - app.env\n      - path: local.env\n        required: false\n" +
		"  gw:\n    image: nginx:1.27\n    volumes:\n      - ./gw/nginx.conf:/etc/nginx/nginx.conf:ro\n",
	// The identity pass reads the gateway's mounted configuration.
	"gw/nginx.conf": "events {}\nhttp {\n  server {\n    listen 80;\n    location /api/ { proxy_pass http://app:8080/; }\n  }\n}\n",
	"app.env":       "API_URL=http://app:8080\n",
	"local.env":     "LOCAL_URL=http://app:8080\n",
	".gitignore":    "local.env\n",
}

func writeRepo(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			// A directory without files (a namespace portion for Python).
			if err := os.MkdirAll(file, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// entryRecords returns the snapshot's entry point lines (cli_command and
// mcp_tool nodes and edges to them).
func entryRecords(snapshot []byte) []string {
	var out []string
	for _, line := range bytes.Split(snapshot, []byte("\n")) {
		if bytes.Contains(line, []byte(`"`+entry.KindCommand+`:`)) || bytes.Contains(line, []byte(`"`+entry.KindTool+`:`)) {
			out = append(out, string(line))
		}
	}
	return out
}

// TestEntryCacheReindex checks the entry point passes' cache end to end
// (ADR 0006 Revision 1): an unchanged re-index runs no pass and emits the
// same snapshot; changing one input of each file class runs exactly the
// passes that read it, and the snapshot equals a first index of the
// changed repository (the passes that run read back the entry payloads
// the replayed files' facts left out); a new extractor version runs every
// pass.
func TestEntryCacheReindex(t *testing.T) {
	root := t.TempDir()
	writeRepo(t, root, entryCacheRepo)
	s := &passRecorder{Store: open(t)}
	opt := options(t)
	first, _, _ := emit(t, root, s, opt)
	if got := s.take(); strings.Join(got, ",") != "go,identity,outbound,python,rust,typescript" {
		t.Fatalf("a first index ran %v", got)
	}
	records := entryRecords(first)
	var commands, goCommands, pyCommands int
	for _, r := range records {
		if strings.Contains(r, `"type":"node"`) {
			commands++
			if strings.Contains(r, `"framework":"cobra"`) {
				goCommands++
			}
			if strings.Contains(r, `"framework":"click"`) {
				pyCommands++
			}
		}
	}
	if commands-goCommands-pyCommands < 2 || goCommands < 1 || pyCommands < 2 {
		t.Fatalf("the fixture claims %d TypeScript, %d Go and %d Python commands:\n%s", commands-goCommands-pyCommands, goCommands, pyCommands, strings.Join(records, "\n"))
	}
	again, summary, _ := emit(t, root, s, opt)
	if got := s.take(); len(got) != 0 {
		t.Fatalf("an unchanged re-index ran %v", got)
	}
	if summary.Parsed != 0 || !bytes.Equal(again, first) {
		t.Fatalf("an unchanged re-index parsed %d files or changed the snapshot", summary.Parsed)
	}

	cases := []struct {
		name, file, text string
		want             string
	}{
		{"typescript payload", "cli.ts", strings.Replace(entryCacheRepo["cli.ts"], "'stop'", "'halt'", 1), "typescript"},
		{"lite module", "util.ts", "export const greeting = 'hi';\n", "typescript"},
		{"manifest", "package.json", strings.Replace(entryCacheRepo["package.json"], `"1.0.0"`, `"1.0.1"`, 1), "identity,typescript"},
		{"python request", "client.py", strings.Replace(entryCacheRepo["client.py"], "/items", "/orders", 1), "outbound,python"},
		{"lockfile", "package-lock.json", strings.Replace(entryCacheRepo["package-lock.json"], "12.1.0", "12.0.0", 1), "typescript"},
		{"compiler configuration", "tsconfig.json", `{"compilerOptions":{"module":"esnext","strict":true}}`, "typescript"},
		{"workflow", ".github/workflows/build.yml", strings.Replace(entryCacheRepo[".github/workflows/build.yml"], "tsx cli.ts", "tsx --trace-warnings cli.ts", 1), "identity,typescript"},
		{"dockerfile", "Dockerfile", "FROM node:24\nCMD [\"npx\", \"tsx\", \"--no-warnings\", \"cli.ts\"]\n", "identity,typescript"},
		{"compose file", "compose.yaml", strings.Replace(entryCacheRepo["compose.yaml"], "build: .", "build: ./", 1), "identity,typescript"},
		{"env file", "app.env", "API_URL=http://other:8080\n", "identity,outbound,typescript"},
		{"local env file", "local.env", "LOCAL_URL=http://other:8080\n", "identity,outbound"},
		{"gateway configuration", "gw/nginx.conf", strings.Replace(entryCacheRepo["gw/nginx.conf"], "/api/", "/v1/", 1), "identity,outbound,typescript"},
		{"go payload", "main.go", strings.Replace(entryCacheRepo["main.go"], `"serve"`, `"run"`, 1), "go"},
		{"go.mod", "go.mod", strings.Replace(entryCacheRepo["go.mod"], "v1.8.0", "v1.8.1", 1), "go"},
		{"go vendor", "vendor/modules.txt", strings.ReplaceAll(entryCacheRepo["vendor/modules.txt"], "v1.8.0", "v1.8.1"), "go"},
		{"python source", "app.py", "def main():\n    return 2\n", "outbound,python"},
		{"python payload", "p/cli.py", strings.Replace(entryCacheRepo["p/cli.py"], `"serve"`, `"run"`, 1), "outbound,python"},
		{"python lite module", "p/util.py", "NAME = \"tool2\"\n", "outbound,python"},
		{"pyproject", "pyproject.toml", strings.Replace(entryCacheRepo["pyproject.toml"], "pytool = ", "pytool2 = ", 1), "outbound,python"},
		// The TypeScript view keeps the bytes of files of no language
		// (uv.lock among them): a change re-runs that pass too. The
		// outbound pass keys on every Python source and pyproject.toml.
		{"uv.lock", "uv.lock", strings.ReplaceAll(entryCacheRepo["uv.lock"], "8.5.1", "8.5.0"), "python,typescript"},
		{"python namespace directory", "q/", "", "python"},
		{"markdown", "README.md", "# tool, renamed\n", ""},
	}
	files := map[string]string{}
	for k, v := range entryCacheRepo {
		files[k] = v
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files[c.file] = c.text
			writeRepo(t, root, map[string]string{c.file: c.text})
			got, _, _ := emit(t, root, s, opt)
			if ran := strings.Join(s.take(), ","); ran != c.want {
				t.Fatalf("ran %q, want %q", ran, c.want)
			}
			fresh := t.TempDir()
			writeRepo(t, fresh, files)
			want, _, _ := emit(t, fresh, open(t), opt)
			if !bytes.Equal(got, want) {
				t.Fatalf("the re-index differs from a first index:\n%s\n----\n%s", strings.Join(entryRecords(got), "\n"), strings.Join(entryRecords(want), "\n"))
			}
		})
	}

	opt.ExtractorVersion = "extractors-other"
	emit(t, root, s, opt)
	if got := s.take(); strings.Join(got, ",") != "go,identity,outbound,python,rust,typescript" {
		t.Fatalf("a new extractor version ran %v", got)
	}
}
