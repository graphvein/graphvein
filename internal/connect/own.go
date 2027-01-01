package connect

import (
	"flag"
	"io"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// projectManifest is the file graphvein mcp --project also takes.
const projectManifest = "graphvein-project.yaml"

// entry is one server of an agent's settings.
type entry struct {
	name    string
	command []string // program and arguments; nil when it has none
	program string   // command, in its two parts
	args    []string
	raw     string // the text of a command that could not be read
	cwd     string // the folder the agent starts it in, "" when not known
	off     bool
	offFile string   // where it is switched off, "" for its own file
	file    string   // where it stands
	parent  []string // the names above it there
	inner   []string // the names between it and its command
	scope   string   // "project" in a file of the repository; for Claude Code also "local" and "user"
	more    []string // its other settings, by name (Claude Code)
	hidden  bool     // the agent does not use it, or it cannot be updated
	pending bool     // the user has not approved it yet (Claude Code)
	has     []string // what it sets itself, of the names merge knows
	text    string   // all it holds, to look for a path in it
}

// ownership says whose an entry is.
type ownership int

const (
	foreign ownership = iota // another program, or graphvein for another index
	unclear                  // it may start graphvein mcp for the target
	ours                     // it starts graphvein mcp for the target
)

// whose is the one place that decides whether an entry is Graphvein's for
// this target: by the program it starts, its first argument mcp, and the
// folder it serves. An entry in a form it does not know, or one whose folder
// depends on where the agent runs, is unclear: it is shown and never changed.
func (s System) whose(e entry, t Target) ownership {
	launch, args := s.launchOf(e.command)
	if launch == nil {
		return s.wrapped(e, t)
	}
	if len(args) > 0 && args[0] == "--" {
		return s.wrapped(e, t) // npx takes it away, graphvein would not
	}
	if len(args) == 0 || args[0] != "mcp" {
		return foreign
	}
	if strings.Contains(s.slash(launch[0]), "/") && !s.absolute(launch[0]) {
		return unclear
	}
	folder, project, ok := ServerArgs(args[1:])
	if !ok {
		return unclear
	}
	return s.serves(folder, e.cwd, project, t)
}

// serves compares the folder an entry names with the target.
func (s System) serves(folder, cwd string, project bool, t Target) ownership {
	folder = s.slash(folder)
	if !s.absolute(folder) {
		if cwd = s.slash(cwd); !s.absolute(cwd) || strings.HasPrefix(folder, "~") || strings.Contains(folder, "$") {
			return unclear
		}
		// The system starts the program behind the links of cwd.
		folder = path.Join(s.slash(s.Resolve(cwd)), folder)
	}
	if project && path.Base(folder) == projectManifest {
		folder = path.Dir(folder)
	}
	switch {
	case s.samePath(folder, t.Path):
		if project == t.Project {
			return ours
		}
	case strings.Contains(folder, "${") || strings.Contains(folder, "{env:"):
		return unclear // the agent fills in a variable
	}
	return foreign
}

// launchOf splits a command into the words that start Graphvein and the rest.
// It knows these forms, each also behind cmd /c: graphvein itself (by name,
// by path, or the running program), npx [-y|--yes] graphvein[@VERSION], bunx
// graphvein[@VERSION] and pnpm dlx graphvein[@VERSION].
func (s System) launchOf(command []string) (launch, args []string) {
	if len(command) > 2 && s.program(command[0]) == "cmd" && strings.EqualFold(command[1], "/c") {
		command = command[2:]
	}
	if len(command) == 0 {
		return nil, nil
	}
	n := 0
	switch s.program(command[0]) {
	case "graphvein":
		return command[:1], command[1:]
	case "npx":
		n = 1
		if len(command) > 1 && (command[1] == "-y" || command[1] == "--yes") {
			n = 2
		}
	case "bunx":
		n = 1
	case "pnpm":
		if len(command) > 1 && command[1] == "dlx" {
			n = 2
		}
	default:
		if s.absolute(command[0]) && s.samePath(command[0], s.Executable) {
			return command[:1], command[1:]
		}
	}
	if n == 0 || len(command) <= n || !packageName(command[n]) {
		return nil, nil
	}
	return command[:n+1], command[n+1:]
}

func packageName(word string) bool {
	return word == "graphvein" || strings.HasPrefix(word, "graphvein@")
}

// program is the name a command starts, without folder and ending.
func (s System) program(word string) string {
	name := path.Base(s.slash(word))
	if s.OS == "windows" {
		name = strings.ToLower(name)
	}
	for _, ending := range []string{".exe", ".cmd"} {
		name = strings.TrimSuffix(name, ending)
	}
	return name
}

// wrapped looks at a command of another program: unclear when graphvein mcp
// stands in it, as behind sh -c, env or node, unless it names another folder.
func (s System) wrapped(e entry, t Target) ownership {
	text := e.raw + " " + strings.Join(e.command, " ")
	words := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" \t\r\n\"'`,;[]()", r) })
	words = slices.DeleteFunc(words, func(w string) bool { return w == "--" })
	for i := 1; i < len(words); i++ {
		name := strings.TrimSuffix(s.program(words[i-1]), ".js")
		if words[i] != "mcp" || !packageName(name) {
			continue
		}
		if s.names(text, t.Path) {
			return unclear
		}
		folder, project, ok := ServerArgs(words[i+1:])
		if ok && s.absolute(folder) && s.serves(folder, "", project, t) == foreign {
			return foreign
		}
		return unclear
	}
	return foreign
}

// names reports whether text holds the full path p, and not only as a part of
// a longer one.
func (s System) names(text, p string) bool {
	text, p = s.slash(text), path.Clean(s.slash(p))
	if s.OS == "windows" {
		text, p = strings.ToLower(text), strings.ToLower(p)
	}
	edge := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_-.", r)
	}
	for from := 0; ; {
		i := strings.Index(text[from:], p)
		if i < 0 {
			return false
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		rest := strings.TrimPrefix(text[i+len(p):], "/")
		after, _ := utf8.DecodeRuneInString(rest)
		if (i == 0 || edge(before) && before != '/') && (rest == "" || edge(after)) {
			return true
		}
		from = i + 1
	}
}

// ServerArgs reads the arguments behind graphvein mcp as that command does:
// the folder it serves ("." without one) and whether that is a project. ok is
// false for arguments the command refuses.
func ServerArgs(args []string) (folder string, project, ok bool) {
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.String("repository", "", "")
	flags.Bool("structured-only", false, "")
	manifest := flags.String("project", "", "")
	first := len(args) > 0 && args[0] != "" && args[0][0] != '-'
	if first {
		folder, args = args[0], args[1:]
	}
	if flags.Parse(args) != nil {
		return "", false, false
	}
	switch n := flags.NArg(); {
	case n > 1, n == 1 && first, *manifest != "" && (n > 0 || first):
		return "", false, false
	case *manifest != "":
		return *manifest, true, true
	case n == 1:
		folder = flags.Arg(0)
	}
	if folder == "" {
		folder = "."
	}
	return folder, false, true
}

// absolute reports whether p names one place wherever it is read.
func (s System) absolute(p string) bool {
	p = s.slash(p)
	if s.OS == "windows" {
		return strings.HasPrefix(p, "//") || len(p) > 2 && p[1] == ':' && p[2] == '/'
	}
	return strings.HasPrefix(p, "/")
}

// samePath compares two full paths, links resolved. SameFile also knows the
// systems that take small and capital letters for the same.
func (s System) samePath(a, b string) bool {
	same := func(a, b string) bool {
		a, b = path.Clean(s.slash(a)), path.Clean(s.slash(b))
		return a == b || s.OS == "windows" && strings.EqualFold(a, b)
	}
	return same(a, b) || same(s.Resolve(a), s.Resolve(b)) || s.SameFile(a, b)
}

// starts reports whether the entry's program is still there. A package
// runner gives way to an installed graphvein.
func (s System) starts(e entry) bool {
	launch, _ := s.launchOf(e.command)
	if len(launch) > 1 && len(s.Launch()) == 1 {
		return false
	}
	if strings.Contains(s.slash(launch[0]), "/") {
		return s.Exists(launch[0])
	}
	_, err := s.LookPath(launch[0])
	return err == nil
}

// merge gives what Codex and OpenCode use when a name stands in several of
// their files: entries come with the strongest file first, and a setting an
// entry lacks is taken from the next one of its name. The weaker ones are
// hidden. Such a joined entry cannot be updated in one file, so one that does
// not start counts as hidden too.
func (s System) merge(entries []entry) []entry {
	out := slices.Clone(entries)
	for i := range out {
		e, joined := &out[i], out[i].scope == "project"
		if e.hidden {
			continue
		}
		e.has = slices.Clone(e.has)
		for j := i + 1; j < len(out); j++ {
			w := &out[j]
			if w.name != e.name || w.hidden {
				continue
			}
			w.hidden = true
			if !slices.Equal(w.parent, e.parent) {
				continue // OpenCode's other place, which it does not join
			}
			joined = true
			for _, key := range w.has {
				if slices.Contains(e.has, key) {
					continue
				}
				if len(w.raw) > 0 && e.raw == "" {
					e.raw = w.raw
				}
				e.has = append(e.has, key)
				switch key {
				case "command":
					e.program = w.program
				case "args":
					e.args = w.args
				case "cwd":
					e.cwd = w.cwd
				case "enabled":
					e.off = w.off
				}
			}
			e.text += " " + w.text
		}
		e.join()
		if launch, _ := s.launchOf(e.command); joined && launch != nil && !s.starts(*e) {
			e.hidden = true
		}
	}
	return out
}

// join makes the command of its two parts.
func (e *entry) join() {
	e.command = nil
	if slices.Contains(e.has, "command") && e.raw == "" {
		e.command = append([]string{e.program}, e.args...)
	}
}

// settle fills in the plan's name and state from all entries the agent has.
// A new entry gets none of the names in not.
// It returns the entries the plan is about: with remove every one of this
// target, otherwise the one that connects it.
func (s System) settle(p *Plan, entries []entry, remove bool, not ...string) []entry {
	var found []entry
	for _, e := range entries {
		switch s.whose(e, p.Target) {
		case ours:
			found = append(found, e)
		case unclear:
			if !e.hidden || remove {
				holds := s.names(e.text, p.Target.Path) || s.names(e.text, s.Resolve(p.Target.Path))
				p.Unclear = append(p.Unclear, fileEntry{e.name, e.file, holds})
			}
		}
	}
	if remove {
		p.State = Absent
		if len(found) > 0 {
			p.State, p.Name = Remove, found[0].name
		}
		return found
	}
	// One that works comes first, then one the user has not approved or has
	// switched off.
	const works, pending, off, broken, hidden = 0, 1, 2, 3, 4
	rank := func(e entry) int {
		switch {
		case e.hidden:
			return hidden
		case !s.starts(e):
			return broken
		case e.off:
			return off
		case e.pending:
			return pending
		}
		return works
	}
	slices.SortStableFunc(found, func(a, b entry) int { return rank(a) - rank(b) })
	if len(found) == 0 || rank(found[0]) == hidden {
		p.State, p.Name = Add, s.freeName(entries, p.Target, not)
		return nil
	}
	e := found[0]
	p.Name, p.Off, p.Pending, p.State = e.name, e.off, e.pending, Connected
	if rank(e) == broken {
		p.State = Change
	}
	return found[:1]
}
