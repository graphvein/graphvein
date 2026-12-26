package clients

import (
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Values a bundler configuration gives a build-time constant (rows BV-1 and
// BV-U of docs/extract/clients.md, "Page addresses, build constants, class
// fields and interceptor writes (T137)"). `declare const API_URL: string`
// has no value in the source; `define: { API_URL: '""' }` in the
// configuration of the package that holds the code gives it one.

// constantDefinition is one place that defines a build-time constant.
type constantDefinition struct {
	// dir is the directory of the package the configuration belongs to.
	dir   string
	value string
	// read is false when the value is no string the configuration writes.
	read bool
}

var (
	defineAssigned = regexp.MustCompile(`\bdefine\s*(?:\?\.|\.)?\s*(?:\[\s*['"])?([A-Za-z_$][\w$]*)(?:['"]\s*\])?\s*=[^=>]`)
	defineOption   = regexp.MustCompile(`--define\b|(?:^|[\s"',\[])-d[\s"']`)
	// testRunnerConfig names the configurations of programs that never
	// build the application.
	testRunnerConfig = regexp.MustCompile(`^(?:vitest|jest|karma|cypress|playwright)[.-]`)
)

// buildConstant returns the value of the build-time constant name in a file:
// every definition in the repository's bundler configurations must be the
// same string literal, one of them in a package that holds the file.
func (r *resolver) buildConstant(file, name string) (string, bool) {
	definitions := r.constantDefinitions()[name]
	if len(definitions) == 0 {
		return "", false
	}
	held := false
	for _, d := range definitions {
		if !d.read || d.value != definitions[0].value {
			pageTag("BV-U")
			return "", false
		}
		held = held || d.dir == "." || strings.HasPrefix(file, d.dir+"/")
	}
	if !held {
		pageTag("BV-U")
		return "", false
	}
	pageTag("BV-1")
	return definitions[0].value, true
}

// constantDefinitions reads, once per link, what the scanned configurations
// define for the names the source declares without a value.
func (r *resolver) constantDefinitions() map[string][]constantDefinition {
	if r.constants != nil {
		return r.constants
	}
	r.constants = map[string][]constantDefinition{}
	r.ambientConstant("")
	names := map[string]bool{}
	for n := range r.ambient {
		names[n] = true
	}
	for _, f := range r.files {
		if f.Routes == nil || len(f.Routes.Scopes) == 0 {
			continue
		}
		for n, b := range f.Routes.Scopes[0].Bindings {
			if plainName(n) && b.ModuleConst && b.Value.Kind == "" && b.Module == "" && len(b.Returns) == 0 {
				names[n] = true
			}
		}
	}
	if len(names) == 0 {
		return r.constants
	}
	sources := r.parsedSources()
	files := make([]string, 0, len(sources))
	for file := range sources {
		files = append(files, file)
	}
	slices.Sort(files)
	imported := map[string]bool{}
	for _, file := range files {
		base := path.Base(file)
		if testRunnerConfig.MatchString(base) {
			continue
		}
		src := r.source(file).src
		add := func(name, value string, read bool) {
			if names[name] {
				r.constants[name] = append(r.constants[name], constantDefinition{dir: r.packageDirectory(file), value: value, read: read})
			}
		}
		if commandFile(file) && defineOption.MatchString(src) {
			commandDefinitions(src, names, add)
		}
		switch {
		case base == "angular.json" || base == "workspace.json" || base == "project.json":
			var tree any
			if json.Unmarshal(sources[file], &tree) == nil {
				jsonDefinitions(tree, add)
			}
		case auditedJS(file) && definesHere(src):
			r.scriptFileDefinitions(file, names, true, add)
			pending := []string{file}
			for len(pending) > 0 {
				at := pending[0]
				pending = pending[1:]
				for _, next := range r.localImports(at) {
					if !imported[next] {
						imported[next] = true
						pending = append(pending, next)
					}
				}
			}
		}
	}
	// What a configuration imports may hold the definitions it hands on.
	for _, file := range slices.Sorted(maps.Keys(imported)) {
		if definesHere(r.source(file).src) && auditedJS(file) {
			continue
		}
		dir := r.packageDirectory(file)
		add := func(name, value string, read bool) {
			r.constants[name] = append(r.constants[name], constantDefinition{dir: dir, value: value, read: read})
		}
		if auditedJS(file) {
			r.scriptFileDefinitions(file, names, false, add)
			continue
		}
		for _, m := range definedKey.FindAllStringSubmatch(r.source(file).src, -1) {
			if names[m[1]] {
				add(m[1], "", false)
			}
		}
	}
	return r.constants
}

var definingText = regexp.MustCompile(`\bdefine\b|\bDefinePlugin\b|(?:^|[^\w$.])replace\s*\(|plugin-replace`)

// definesHere reports a script that may hand constants to a bundler.
func definesHere(src string) bool {
	return (strings.Contains(src, "efine") || strings.Contains(src, "replace")) && definingText.MatchString(src)
}

var localLoad = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["'](\.[^"'\n]*)["']`)

// localImports are the files a script loads by a relative path.
func (r *resolver) localImports(file string) []string {
	if !auditedJS(file) {
		return nil
	}
	var out []string
	for _, m := range localLoad.FindAllStringSubmatch(r.source(file).src, -1) {
		p := path.Join(path.Dir(file), m[1])
		for _, ext := range []string{"", ".js", ".cjs", ".mjs", ".ts", ".cts", ".mts", ".json", "/index.js", "/index.ts"} {
			if _, ok := r.files[p+ext]; ok {
				out = append(out, p+ext)
				break
			}
		}
	}
	return out
}

// packageDirectory is the nearest directory at or above file's that holds a
// package.json, the repository root without one.
func (r *resolver) packageDirectory(file string) string {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if _, ok := r.sources[path.Join(dir, "package.json")]; ok || dir == "." || dir == "/" {
			return dir
		}
	}
}

// commandDefinitions reads a file of commands: a definition on a command
// line is one whose value is not read.
func commandDefinitions(src string, names map[string]bool, add func(string, string, bool)) {
	seen := map[string]bool{}
	for _, line := range strings.Split(src, "\n") {
		at := defineOption.FindStringIndex(line)
		if at == nil {
			continue
		}
		for _, name := range scriptName.FindAllString(line[at[0]:], -1) {
			if names[name] && !seen[name] {
				seen[name] = true
				add(name, "", false)
			}
		}
	}
}

// jsonDefinitions reads the `define` objects of an Angular workspace.
func jsonDefinitions(tree any, add func(string, string, bool)) {
	switch v := tree.(type) {
	case []any:
		for _, x := range v {
			jsonDefinitions(x, add)
		}
	case map[string]any:
		for key, x := range v {
			if defined, ok := x.(map[string]any); ok && key == "define" {
				for name, value := range defined {
					text, _ := value.(string)
					value, read := scriptString(text)
					add(name, value, read)
				}
				continue
			}
			jsonDefinitions(x, add)
		}
	}
}

// scriptFileDefinitions reads the definitions a configuration script
// writes: the keys of an object literal that is the value of `define`, the
// argument of a `DefinePlugin(…)` or `replace(…)` call, or of an
// `Object.assign(….define, …)`, and assignments to a member of `define`. Any
// other key or member write of the name, but below `globals` (a linter's
// list), may reach the bundler: its value is not read. defines is false for a
// file such a script imports, none of whose keys says where it goes.
func (r *resolver) scriptFileDefinitions(file string, names map[string]bool, defines bool, add func(string, string, bool)) {
	stripped, ok := r.texts.strip(r.source(file).src)
	if !ok {
		return
	}
	c := r.source(file).text()
	code := c.code
	for _, m := range defineAssigned.FindAllStringSubmatchIndex(stripped, -1) {
		if name := stripped[m[2]:m[3]]; names[name] {
			value, read := definedValue(c, stripped, m[1]-1)
			add(name, value, read)
		}
	}
	for _, m := range memberWrite.FindAllStringSubmatchIndex(stripped, -1) {
		at := m[2:4]
		if at[0] < 0 {
			at = m[4:6]
		}
		if name := stripped[at[0]:at[1]]; names[name] && !strings.HasSuffix(strings.TrimRight(stripped[:m[0]], " \t\r\n?"), "define") {
			add(name, "", false)
		}
	}
	var spreads []int
	for i := 0; ; i++ {
		next := strings.Index(code[i:], "...")
		if next < 0 {
			break
		}
		i += next
		spreads = append(spreads, i)
	}
	for _, m := range definedKey.FindAllStringSubmatchIndex(stripped, -1) {
		name, start := stripped[m[2]:m[3]], m[0]
		if !names[name] || (stripped[start] == '\'' || stripped[start] == '"') != (m[3] < m[1] && stripped[m[3]] == stripped[start]) {
			continue
		}
		if before := c.before(start); !strings.HasSuffix(before, "{") && !strings.HasSuffix(before, ",") {
			continue
		}
		open := c.enclosingOpen(start)
		if open < 0 || code[open] != '{' || belowGlobals(c, open) {
			continue
		}
		if !defines || !definesConstants(c, open) {
			add(name, "", false)
			continue
		}
		value, read := definedValue(c, stripped, m[1])
		close, ok := c.closeOf(open)
		if !ok || sort.SearchInts(spreads, close) > sort.SearchInts(spreads, start) {
			// A later spread may define the name again.
			read = false
		}
		add(name, value, read)
	}
}

// belowGlobals reports an object literal that is, or is in, the value of a
// key `globals`.
func belowGlobals(c *codeText, open int) bool {
	for i := 0; open >= 0 && i < 8; i++ {
		before := c.before(open)
		if globalsHead.MatchString(before[max(0, len(before)-40):]) {
			return true
		}
		open = c.enclosingOpen(open)
	}
	return false
}

var globalsHead = regexp.MustCompile(`\bglobals['"]?\s*:$`)

var (
	memberWrite = regexp.MustCompile(`(?:\.\s*([A-Za-z_$][\w$]*)|\[\s*['"]([A-Za-z_$][\w$]*)['"]\s*\])\s*=[^=>]`)
	definedKey  = regexp.MustCompile(`['"]?\b([A-Za-z_][\w$]*)['"]?\s*:`)
	scriptName  = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
)

var definingHead = regexp.MustCompile(`(?:\bdefine['"]?\s*:|\bdefine\s*(?::[^=;{}]*)?=|\bDefinePlugin\s*\(|\breplace\s*\(|\bObject\s*\.\s*assign\s*\([^()]*\bdefine\s*,)$`)

// definesConstants reports an object literal whose keys the bundler
// replaces.
func definesConstants(c *codeText, open int) bool {
	before := c.before(open)
	return definingHead.MatchString(before[max(0, len(before)-200):])
}

// definedValue reads the value that starts at offset at: a string literal
// holding a string literal, or JSON.stringify of a string literal.
func definedValue(c *codeText, stripped string, at int) (string, bool) {
	at = c.blankEnd(at)
	rest := stripped[at:]
	if m := stringifyCall.FindStringSubmatch(rest); m != nil {
		text, ok := unquoted(m[1])
		return text, ok && valueEnds(rest[len(m[0]):])
	}
	m := quotedText.FindString(rest)
	if m == "" || !valueEnds(rest[len(m):]) {
		return "", false
	}
	text, ok := unquoted(m)
	if !ok {
		return "", false
	}
	return scriptString(text)
}

var (
	quotedText    = regexp.MustCompile("^(?:'(?:[^'\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\n]|\\\\.)*\"|`(?:[^`\\\\$]|\\\\.)*`)")
	stringifyCall = regexp.MustCompile("^JSON\\s*\\.\\s*stringify\\s*\\(\\s*('(?:[^'\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\n]|\\\\.)*\"|`(?:[^`\\\\$]|\\\\.)*`)\\s*\\)")
)

// valueEnds reports that nothing continues a value.
func valueEnds(rest string) bool {
	line := strings.TrimLeft(rest, " \t\r\n")
	return line == "" || strings.IndexByte(",};)", line[0]) >= 0 || strings.HasPrefix(strings.TrimLeft(rest, " \t\r"), "\n") && asiBreak("''", line)
}

// scriptString is the value of a JavaScript expression that is one string
// literal.
func scriptString(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || quotedText.FindString(text) != text {
		return "", false
	}
	return unquoted(text)
}

// unquoted is the text of a string literal without escapes other than a
// quote's or a backslash's.
func unquoted(literal string) (string, bool) {
	body := literal[1 : len(literal)-1]
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		if body[i] == '\\' {
			i++
			if i >= len(body) || strings.IndexByte("'\"`\\/", body[i]) < 0 {
				return "", false
			}
		}
		b.WriteByte(body[i])
	}
	return b.String(), true
}
