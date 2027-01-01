package deploy

import (
	"bytes"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/shellcmd"
)

// Compose file names a committed command gives (row DC-S1, T096;
// docs/extract/deploy.md "Compose file names"). Docker Compose discovers
// files by itself only under its standard names; `-f`/`--file` accepts a
// file of any name. A file a `*.sh` script or a Makefile recipe names that
// way is read as a compose file too; the claim is that the file is a
// compose file, not that the command runs.

// composeValueOptions and composeFlags are Docker Compose v5.7.1's global
// options before the subcommand (`docker compose --help`): those that take
// a value and the boolean flags. `-f`/`--file` is read apart.
var (
	composeValueOptions = map[string]bool{"--ansi": true, "--env-file": true, "--parallel": true, "--profile": true, "--progress": true, "--project-directory": true, "-p": true, "--project-name": true}
	composeFlags        = map[string]bool{"--all-resources": true, "--compatibility": true, "--dry-run": true}
)

// composePrograms are the programs a compose command starts with: the
// first word, and whether a literal `compose` subcommand must follow it.
var composePrograms = map[string]bool{"docker": true, "podman": true, "docker-compose": false, "podman-compose": false}

// shellAssignment matches a shell `NAME=value` word.
var shellAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// makeReference matches a whole word `$(V)` or `${V}`.
var makeReference = regexp.MustCompile(`^\$[({]([A-Za-z_][A-Za-z0-9_]*)[)}]$`)

// NamedComposeFiles returns the retained `.yml`/`.yaml` files a compose
// command of a committed `*.sh` file or Makefile recipe names with
// `-f`/`--file`, whatever their names (row DC-S1, T096).
func NamedComposeFiles(sources map[string][]byte) map[string]bool {
	files := make([]string, 0, len(sources))
	for p := range sources {
		files = append(files, p)
	}
	sort.Strings(files)
	named := map[string]bool{}
	for _, file := range files {
		src := sources[file]
		if !bytes.Contains(src, []byte("compose")) {
			continue
		}
		text := strings.ReplaceAll(string(src), "\r\n", "\n")
		dir := path.Dir(file)
		base := path.Base(file)
		var cmds []shellcmd.Command
		var vars map[string]string
		switch {
		case strings.HasSuffix(base, ".sh"):
			cmds = shellcmd.Commands(file, []string{dir, "."}, text)
		case base == "Makefile" || base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk"):
			cmds = shellcmd.MakefileCommands(file, []string{dir}, text)
			vars = makeVariables(file, sources)
		default:
			continue
		}
		for _, c := range cmds {
			for _, f := range composeFileArgs(c, vars, sources) {
				named[f] = true
			}
		}
	}
	return named
}

// composeFileArgs returns the retained files one command names with -f.
func composeFileArgs(c shellcmd.Command, vars map[string]string, sources map[string][]byte) []string {
	if c.Lost {
		return nil
	}
	w := c.Words
	i := 0
	for i < len(w) && !w[i].Expands && (shellAssignment.MatchString(w[i].Text) || w[i].Text == "exec" || w[i].Text == "env") {
		i++
	}
	if i >= len(w) {
		return nil
	}
	program := w[i].Text
	if w[i].Expands {
		m := makeReference.FindStringSubmatch(program)
		if m == nil || vars == nil {
			return nil
		}
		program = vars[m[1]]
	}
	sub, ok := composePrograms[program]
	if !ok {
		return nil
	}
	i++
	if sub {
		if i >= len(w) || w[i].Expands || w[i].Text != "compose" {
			return nil
		}
		i++
	}
	var values []shellcmd.Word
	for ; i < len(w); i++ {
		t := w[i]
		if t.Expands && !strings.HasPrefix(t.Text, "-") {
			// An expanding subcommand or value position: the options
			// before it still name their files.
			break
		}
		if !strings.HasPrefix(t.Text, "-") || t.Text == "-" || t.Text == "--" {
			break
		}
		if t.Expands {
			return nil
		}
		name, value, inline := strings.Cut(t.Text, "=")
		switch {
		case name == "-f" || name == "--file":
			if inline {
				values = append(values, shellcmd.Word{Text: value})
				continue
			}
			if i+1 >= len(w) {
				return nil
			}
			i++
			values = append(values, w[i])
		case strings.HasPrefix(t.Text, "-f") && !strings.HasPrefix(t.Text, "--"):
			values = append(values, shellcmd.Word{Text: strings.TrimPrefix(t.Text, "-f")})
		case composeValueOptions[name]:
			if !inline {
				if i+1 >= len(w) {
					return nil
				}
				i++
			}
		case composeFlags[name]:
		default:
			// pflag refuses an unknown flag: the command names nothing.
			return nil
		}
	}
	var out []string
	for _, v := range values {
		if f, ok := resolveNamed(c, v, sources); ok {
			out = append(out, f)
		}
	}
	return out
}

// resolveNamed resolves a -f value against the command's working
// directories; it names a file when exactly one resolves to a retained
// source.
func resolveNamed(c shellcmd.Command, v shellcmd.Word, sources map[string][]byte) (string, bool) {
	p := v.Text
	ext := path.Ext(p)
	if v.Expands || p == "" || p == "-" || path.IsAbs(p) || strings.HasPrefix(p, "~") || strings.ContainsAny(p, "$`*?[") || ext != ".yml" && ext != ".yaml" {
		return "", false
	}
	found := map[string]bool{}
	for _, b := range c.Bases {
		f := path.Join(b, c.Cwd, p)
		if f == ".." || strings.HasPrefix(f, "../") {
			continue
		}
		if _, ok := sources[f]; ok {
			found[f] = true
		}
	}
	if len(found) != 1 {
		return "", false
	}
	for f := range found {
		tag("DC-S1/named")
		return f, true
	}
	return "", false
}

// makeAssignment matches a top-level make variable assignment; a
// target-specific one is matched by targetAssignment.
var (
	makeAssignment   = regexp.MustCompile(`^(override\s+|export\s+)?([A-Za-z_][A-Za-z0-9_.-]*)\s*(=|:=|::=|:::=|\?=|\+=|!=)\s*(.*)$`)
	targetAssignment = regexp.MustCompile(`^[^\t:=#][^:=]*:\s*(?:override\s+|export\s+)?([A-Za-z_][A-Za-z0-9_.-]*)\s*(?:=|:=|::=|:::=|\?=|\+=|!=)`)
	makeInclude      = regexp.MustCompile(`^(-?include|sinclude)\s+(.*)$`)
)

// makeVariables returns the Makefile variables a compose program word may
// name: each assigned exactly once, with `=`, `:=` or `::=`, outside
// conditionals, `override` and `define`, across the Makefile and the files
// it includes by literal name, to one of the compose program words. An
// include that expands or names a file the sources do not hold makes every
// variable unknown (nil).
func makeVariables(file string, sources map[string][]byte) map[string]string {
	type assigned struct {
		count int
		value string
		plain bool
	}
	seen := map[string]assigned{}
	visited := map[string]bool{}
	known := true
	var read func(f string, depth int)
	read = func(f string, depth int) {
		if visited[f] || depth > 8 {
			known = known && visited[f]
			return
		}
		visited[f] = true
		text := strings.ReplaceAll(string(sources[f]), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		cond, define := 0, false
		for i := 0; i < len(lines); i++ {
			line := lines[i]
			for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
				i++
				line = strings.TrimSuffix(line, "\\") + " " + lines[i]
			}
			if strings.HasPrefix(line, "\t") {
				continue
			}
			trimmed := strings.TrimSpace(line)
			first := strings.Fields(trimmed + " x")[0]
			switch {
			case define:
				if first == "endef" {
					define = false
				}
				continue
			case first == "define" || (first == "override" || first == "export") && strings.HasPrefix(strings.Fields(trimmed + " x x")[1], "define"):
				define = true
				if fs := strings.Fields(trimmed); len(fs) > 1 {
					name := fs[1]
					if name == "define" && len(fs) > 2 {
						name = fs[2]
					}
					a := seen[name]
					a.count++
					a.plain = false
					seen[name] = a
				}
				continue
			case first == "ifdef" || first == "ifndef" || first == "ifeq" || first == "ifneq":
				cond++
				continue
			case first == "endif":
				if cond > 0 {
					cond--
				}
				continue
			}
			if m := makeInclude.FindStringSubmatch(trimmed); m != nil {
				for _, name := range strings.Fields(m[2]) {
					if strings.ContainsAny(name, "$`*?[~") {
						known = false
						continue
					}
					inc := path.Join(path.Dir(file), name)
					if _, ok := sources[inc]; !ok {
						if m[1] == "include" {
							known = false
						}
						continue
					}
					read(inc, depth+1)
				}
				continue
			}
			if m := targetAssignment.FindStringSubmatch(trimmed); m != nil {
				a := seen[m[1]]
				a.count++
				a.plain = false
				seen[m[1]] = a
				continue
			}
			if m := makeAssignment.FindStringSubmatch(trimmed); m != nil {
				a := seen[m[2]]
				a.count++
				value := strings.TrimSpace(m[4])
				if j := strings.Index(value, "#"); j >= 0 {
					value = strings.TrimSpace(value[:j])
				}
				a.value = value
				a.plain = m[1] == "" && cond == 0 && (m[3] == "=" || m[3] == ":=" || m[3] == "::=")
				seen[m[2]] = a
			}
		}
	}
	read(file, 0)
	if !known {
		return nil
	}
	out := map[string]string{}
	for name, a := range seen {
		if _, program := composePrograms[a.value]; a.count == 1 && a.plain && program {
			out[name] = a.value
		}
	}
	return out
}
