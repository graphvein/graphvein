package electron

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// A script beside the app is one that Node runs on its own, such as a script
// of the folder scripts or a build configuration, that no code of an app
// loads and that names no object of Electron. There require("electron") is
// the path of the program, so nothing in it registers a handler (row EL-U6).

// toolFolder is a folder for such scripts, outside of the source folders.
var toolFolder = setOf("scripts", "script", "tools")

func toolScript(file string) bool {
	if strings.Contains(path.Base(file), ".config.") {
		return true
	}
	for _, folder := range strings.Split(path.Dir(file), "/") {
		if folder == "src" || folder == "source" || folder == "lib" {
			return false
		}
		if toolFolder[folder] {
			return true
		}
	}
	return false
}

// besideApp reports such a script.
func (l *linker) besideApp(file string) bool {
	yes, ok := l.beside[file]
	if !ok {
		if l.beside == nil {
			l.beside = map[string]bool{}
		}
		// Scripts that load each other count as long as nothing else speaks
		// against one of them.
		from := len(l.besideOrder)
		l.beside[file], l.besideOrder = true, append(l.besideOrder, file)
		yes = l.standsBeside(file)
		if !yes {
			// What was said meanwhile may rest on this one.
			for _, f := range l.besideOrder[from:] {
				if l.beside[f] {
					delete(l.beside, f)
				}
			}
			l.besideOrder = l.besideOrder[:from]
		}
		l.beside[file] = yes
	}
	return yes
}

func (l *linker) standsBeside(file string) bool {
	source := l.in.Sources[file]
	if !scriptFile(file) || l.test(file) || !toolScript(file) || works.Match(source) || startsApp(source) {
		return false
	}
	// The answer stands until a file imports it, or names it in another way.
	l.rests(file)
	name := path.Base(file)
	l.lookFor(regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `["'\x60]`))
	l.readManifests()
	for dir, main := range l.mains {
		if main != "" && path.Join(dir, main) == file {
			return false
		}
	}
	for other, text := range l.in.Sources {
		if path.Base(other) == "package.json" {
			// "start": "electron scripts/start.js"
			for _, command := range byElectron.FindAll(text, -1) {
				for _, word := range strings.Fields(string(command))[1:] {
					at := strings.TrimPrefix(path.Clean(strings.Trim(word, `\'`)), "./")
					for _, of := range []string{file, strings.TrimSuffix(file, path.Ext(file))} {
						if of == path.Join(path.Dir(other), at) || strings.Contains(at, "/") && strings.HasSuffix(of, "/"+at) {
							return false
						}
					}
				}
			}
			continue
		}
		if other != file && (scriptFile(other) || componentFile(other)) && !toolScript(other) && !l.test(other) && l.namesFile(other, text, name) {
			// Other code names it as a text, and may run it.
			return false
		}
	}
	for _, module := range l.loads(file) {
		// It may get an object of Electron from the app's code.
		if to, _ := l.module(file, module); to != "" && scriptFile(to) && l.holdsElectron(to) && !l.besideApp(to) {
			return false
		}
	}
	for _, other := range l.loaders(file) {
		if !l.besideApp(other) {
			return false
		}
	}
	return true
}

// loaders are the files outside tests that load a script for which
// toolScript is true.
func (l *linker) loaders(file string) []string {
	if l.toolLoaders == nil {
		l.toolLoaders = map[string][]string{}
		for _, other := range facts.Paths(l.in.TypeScript) {
			if !scriptFile(other) || l.test(other) {
				continue
			}
			for _, module := range l.loads(other) {
				if to, _ := l.module(other, module); to != "" && toolScript(to) {
					l.toolLoaders[to] = append(l.toolLoaders[to], other)
				}
			}
		}
	}
	return l.toolLoaders[file]
}

// holdsElectron reports a file that names an object of Electron, or exports
// what such a file holds.
func (l *linker) holdsElectron(file string) bool {
	return works.Match(l.in.Sources[file]) || len(l.in.TypeScript[file].ExportClauses) > 0 && l.naming(file)
}

// namesFile reports a text of a file that ends with a script's name. Where an
// import leads is known: it says nothing more here.
func (l *linker) namesFile(file string, source []byte, name string) bool {
	return places(source, name, func(at int) bool {
		end := at + len(name)
		if at > 0 && (wordByte(source[at-1]) || source[at-1] == '.' || source[at-1] == '-') || end >= len(source) || strings.IndexByte("\"'`", source[end]) < 0 {
			return false
		}
		if u := l.unit(file); u != nil && !inString(u.root, uint32(at)) {
			// A comment.
			return false
		}
		from := bytes.LastIndexAny(source[:at], "\"'`\n") + 1
		module := string(source[from:end])
		x := l.in.TypeScript[file]
		return !slices.ContainsFunc(x.Imports, func(i facts.Import) bool { return i.Module == module }) &&
			!slices.ContainsFunc(x.ExportClauses, func(c facts.ExportClause) bool { return c.Module == module })
	})
}

func inString(n *parse.Node, at uint32) bool {
	for _, c := range n.Children {
		if c.Start <= at && at < c.End {
			return c.Kind == "string" || c.Kind == "template_string" || inString(c, at)
		}
	}
	return false
}

var byElectron = regexp.MustCompile(`\belectron(?:mon)?\s[^"\n&|;]*`)

// runsProgram reports the path of Electron's program where it can only be
// that: the command of spawn or execFile, or fork's execPath.
func (l *linker) runsProgram(u *unit, n *parse.Node) bool {
	of := l.known(l.read(u, n, nil))
	if len(of) == 0 || slices.ContainsFunc(of, func(v value) bool { return v.kind != token || v.text != "electron" }) {
		return false
	}
	p := outer(u, n)
	if p == nil {
		return false
	}
	starts := func(call *parse.Node, names ...string) bool {
		if call == nil || call.Kind != "call_expression" {
			return false
		}
		got := l.known(l.calleeValues(u, call))
		return len(got) > 0 && !slices.ContainsFunc(got, func(v value) bool {
			module, name, _ := strings.Cut(strings.TrimPrefix(v.text, "node:"), " ")
			return v.kind != external || module != "child_process" || !slices.Contains(names, name)
		})
	}
	if p.Kind == "arguments" {
		list := children(p)
		return len(list) > 0 && plain(list[0]) == n && starts(u.parents[p], "spawn", "spawnSync", "execFile", "execFileSync")
	}
	if p.Kind == "pair" && keyOf(p.Fields["key"]) == "execPath" && plain(p.Fields["value"]) == n {
		if options := outer(u, u.parents[p]); options != nil && options.Kind == "arguments" {
			return starts(u.parents[options], "fork", "spawn", "spawnSync", "execFile", "execFileSync")
		}
	}
	return false
}
