package clients

import (
	"regexp"
	"strings"
)

// The next.config forms rows NE-1 to NE-3 read (row NE-R1, T125 review
// fixes cuc-A1): `next build` loads the app's next.config before it
// compiles, and whatever that file runs may define `env` entries or
// change process.env, which Next.js then inlines in place of the env
// files' values. A config is read only when every token of the file is
// of a form that cannot do so; any other config refuses the whole app.
// The rules hold for the whole file, so every branch of a phase function
// (`module.exports = async phase => {...}`, owncast's form) is checked
// whichever phase runs.
//
// The forms read:
//   - imports and requires of an npm package (or a Node.js builtin) only:
//     never a relative or absolute specifier, a specifier that resolves to
//     a repository file (a workspace package, a path alias), a dynamic
//     `import()`, a non-literal `require`, or a package whose name
//     contains "env" (dotenv, @next/env and the like load env files);
//   - calls whose callee is rooted at such a package binding (a plugin
//     wrapper `withX(config)`, `path.join(...)`: the case NE-V1 names "no
//     next.config plugin defines it"), `process` (reads only) or a pure
//     conversion (Number, String, Boolean, parseInt, parseFloat); a call
//     of anything else (a local function, `Object.assign`, a parameter,
//     a subscript) is refused;
//   - spreads only of a name the file binds with let, const or var whose
//     every value is an object literal or such a plugin call;
//   - `process.env` read only through a member (`process.env.X`,
//     `process.env[...]`), never written, passed or spread;
//   - no `env` string, `delete`, `with`, subscript assignment,
//     DefinePlugin or EnvironmentPlugin, and every template substitution a
//     plain name or member chain.

// nextConfigPure are the global functions a read config may call.
var nextConfigPure = map[string]bool{"Number": true, "String": true, "Boolean": true, "parseInt": true, "parseFloat": true, "process": true}

// nextConfigKeywords are words followed by `(` that are no call.
var nextConfigKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true,
	"typeof": true, "void": true, "await": true, "async": true, "yield": true, "in": true, "of": true,
	"instanceof": true, "case": true, "do": true, "else": true, "throw": true, "new": true, "require": true,
	"import": true, "satisfies": true, "as": true, "get": true, "set": true, "static": true,
}

// nextConfigBuiltins are the Node.js builtin modules a config may import.
var nextConfigBuiltins = map[string]bool{
	"path": true, "fs": true, "url": true, "os": true, "module": true, "crypto": true, "util": true,
	"child_process": true, "fs/promises": true, "path/posix": true,
}

var (
	nextConfigTemplateName = regexp.MustCompile(`^[A-Za-z_$][\w$]*(\.[A-Za-z_$][\w$]*)*$`)
	nextConfigPublicName   = regexp.MustCompile(`NEXT_PUBLIC_[A-Za-z0-9_]`)
)

// cfgToken is one token of a next.config file.
type cfgToken struct {
	text  string
	str   bool
	value string
	bad   bool
}

func (t cfgToken) ident() bool {
	if t.str || t.text == "" {
		return false
	}
	c := t.text[0]
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// cfgTokens splits a config into identifiers, numbers, strings (with
// their value), `...` and single punctuation characters, dropping
// comments; false for an unterminated string or comment.
func cfgTokens(src string) ([]cfgToken, bool) {
	var out []cfgToken
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, false
			}
			i += end + 4
		case c == '\'' || c == '"' || c == '`':
			t, n := cfgString(src[i:])
			if n == 0 {
				return nil, false
			}
			out = append(out, t)
			i += n
		case strings.HasPrefix(src[i:], "..."):
			out = append(out, cfgToken{text: "..."})
			i += 3
		case c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80:
			j := i
			for j < len(src) && (src[j] == '_' || src[j] == '$' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9' || src[j] >= 0x80) {
				j++
			}
			out = append(out, cfgToken{text: src[i:j]})
			i = j
		default:
			out = append(out, cfgToken{text: string(c)})
			i++
		}
	}
	return out, true
}

// cfgString reads a string at the start of s: its token and length (0
// when unterminated). A template's substitutions must each be a plain
// name or member chain (bad otherwise).
func cfgString(s string) (cfgToken, int) {
	q := s[0]
	t := cfgToken{str: true}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == q:
			t.value, t.text = b.String(), s[:i+1]
			return t, i + 1
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case c == '\n' && q != '`':
			return t, 0
		case q == '`' && c == '$' && i+1 < len(s) && s[i+1] == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return t, 0
			}
			if !nextConfigTemplateName.MatchString(strings.TrimSpace(s[i+2 : i+end])) {
				t.bad = true
			}
			b.WriteString(s[i : i+end+1])
			i += end
		default:
			b.WriteByte(c)
		}
	}
	return t, 0
}

// cfgMatch returns the index of the token closing the bracket at open
// (-1 when unbalanced).
func cfgMatch(toks []cfgToken, open int) int {
	pairs := map[string]string{"(": ")", "[": "]", "{": "}"}
	closing, ok := pairs[toks[open].text]
	if !ok {
		return -1
	}
	depth := 0
	for i := open; i < len(toks); i++ {
		switch toks[i].text {
		case toks[open].text:
			if !toks[i].str {
				depth++
			}
		case closing:
			if !toks[i].str {
				depth--
				if depth == 0 {
					return i
				}
			}
		}
	}
	return -1
}

// cfgOpen returns the index of the token opening the bracket closed at
// end (-1 when unbalanced).
func cfgOpen(toks []cfgToken, end int) int {
	pairs := map[string]string{")": "(", "]": "[", "}": "{"}
	opening, ok := pairs[toks[end].text]
	if !ok {
		return -1
	}
	depth := 0
	for i := end; i >= 0; i-- {
		if toks[i].str {
			continue
		}
		switch toks[i].text {
		case toks[end].text:
			depth++
		case opening:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func cfgAt(toks []cfgToken, i int) cfgToken {
	if i >= 0 && i < len(toks) {
		return toks[i]
	}
	return cfgToken{}
}

// cfgAssign reports whether the token at i is a plain `=` (no `==`,
// `===`, `=>`, and not the end of `<=`, `>=`, `!=`).
func cfgAssign(toks []cfgToken, i int) bool {
	if cfgAt(toks, i).text != "=" || cfgAt(toks, i).str {
		return false
	}
	next, prev := cfgAt(toks, i+1).text, cfgAt(toks, i-1).text
	return next != "=" && next != ">" && prev != "=" && prev != "!" && prev != "<" && prev != ">"
}

// readNextConfig applies the config forms to one next.config file;
// external reports whether a specifier names an npm package (or a
// builtin) and no repository file. It returns "" when the file is read,
// otherwise the reason it is not.
func readNextConfig(src string, external func(spec string) bool) string {
	toks, ok := cfgTokens(src)
	if !ok {
		return "unterminated string or comment"
	}
	spec := func(s cfgToken) string {
		if !s.str || s.bad || strings.Contains(s.value, "${") {
			return "a computed module specifier"
		}
		v := s.value
		if strings.Contains(strings.ToLower(v), "env") {
			return "a module that may load env values (" + v + ")"
		}
		if v == "" || strings.HasPrefix(v, ".") || strings.HasPrefix(v, "/") || strings.HasPrefix(v, "file:") {
			return "a repository module (" + v + ")"
		}
		if nextConfigBuiltins[strings.TrimPrefix(v, "node:")] {
			return ""
		}
		if !external(v) {
			return "a module that is no npm package (" + v + ")"
		}
		return ""
	}
	declaration := func(i int) bool {
		switch cfgAt(toks, i).text {
		case "const", "let", "var":
			return !cfgAt(toks, i).str
		}
		return false
	}
	// Pass 1: module bindings, the names bound to an import or a require
	// of a package (every specifier is checked here).
	module := map[string]bool{}
	for i, t := range toks {
		if t.str || cfgAt(toks, i-1).text == "." {
			continue
		}
		switch t.text {
		case "import":
			if cfgAt(toks, i+1).text == "(" {
				return "a dynamic import()"
			}
			if cfgAt(toks, i+1).text == "." {
				// import.meta
				continue
			}
			// import X, { A, B as C }, * as N from 's' (type imports too).
			for j := i + 1; j < len(toks) && toks[j].text != "from" && !toks[j].str; j++ {
				if toks[j].ident() && cfgAt(toks, j+1).text != "as" && toks[j].text != "type" && toks[j].text != "as" {
					module[toks[j].text] = true
				}
			}
		case "require":
			if cfgAt(toks, i+1).text != "(" || cfgAt(toks, i+3).text != ")" {
				return "a require that is not of one literal"
			}
			if why := spec(cfgAt(toks, i+2)); why != "" {
				return why
			}
			if cfgAssign(toks, i-1) {
				if name := cfgAt(toks, i-2); name.ident() && declaration(i-3) {
					module[name.text] = true
				}
				if cfgAt(toks, i-2).text == "}" && declaration(cfgOpen(toks, i-2)-1) {
					// const { A, B: C } = require('pkg')
					for j := cfgOpen(toks, i-2) + 1; j < i-2; j++ {
						if toks[j].ident() && cfgAt(toks, j+1).text != ":" {
							module[toks[j].text] = true
						}
					}
				}
			}
		case "from":
			if s := cfgAt(toks, i+1); s.str {
				if why := spec(s); why != "" {
					return why
				}
			}
		}
	}
	// rooted reports whether the callee chain ending at the identifier at
	// i (`a.b.c`, `a?.b`) starts at a module binding or an allowed global.
	rooted := func(i int) bool {
		j := i
		for cfgAt(toks, j-1).text == "." {
			k := j - 2
			if cfgAt(toks, k).text == "?" {
				k--
			}
			if !cfgAt(toks, k).ident() {
				return false
			}
			j = k
		}
		return module[toks[j].text] || nextConfigPure[toks[j].text]
	}
	// value reports whether the expression starting at i is an object
	// literal or a call rooted at a module binding.
	value := func(i int) bool {
		if cfgAt(toks, i).text == "{" {
			return true
		}
		j := i
		for cfgAt(toks, j).ident() && cfgAt(toks, j+1).text == "." {
			j += 2
		}
		return cfgAt(toks, j).ident() && cfgAt(toks, j+1).text == "(" && rooted(j)
	}
	// Pass 2: local objects (names bound with let, const or var whose
	// every value is an object literal or a plugin call; tainted when any
	// other value reaches them) and every other form.
	local, tainted := map[string]bool{}, map[string]bool{}
	for i := range toks {
		if !declaration(i) {
			continue
		}
		name := cfgAt(toks, i+1)
		if !name.ident() {
			if name.text == "{" || name.text == "[" {
				if end := cfgMatch(toks, i+1); end > 0 && cfgAssign(toks, end+1) && cfgAt(toks, end+2).text == "require" {
					continue
				}
			}
			return "a declaration no rule reads"
		}
		if module[name.text] {
			continue
		}
		local[name.text] = true
		j := i + 2
		if cfgAt(toks, j).text == ":" {
			// A TypeScript annotation: skip to the `=`.
			for j < len(toks) && !cfgAssign(toks, j) && toks[j].text != ";" && toks[j].text != "\n" {
				j++
			}
		}
		if cfgAssign(toks, j) && !value(j+1) {
			tainted[name.text] = true
		}
	}
	for i, t := range toks {
		if t.str {
			if t.bad {
				return "a template substitution that is no name"
			}
			v := t.value
			if v == "env" || strings.Contains(v, "process.env") || strings.HasSuffix(v, ".env") {
				return "an env string (" + v + ")"
			}
			if strings.Contains(v, "NEXT_PUBLIC_") && !nextConfigPublicName.MatchString(v) {
				return "a computed NEXT_PUBLIC_ name"
			}
			continue
		}
		member := cfgAt(toks, i-1).text == "."
		switch t.text {
		case "delete", "with", "eval", "DefinePlugin", "EnvironmentPlugin", "globalThis", "Reflect", "Proxy", "arguments":
			return "a " + t.text
		case "...":
			name := cfgAt(toks, i+1)
			next := cfgAt(toks, i+2).text
			if !name.ident() || !local[name.text] || tainted[name.text] || next != "," && next != "}" && next != "]" {
				return "a spread of anything but a local object"
			}
		case "env":
			if member && cfgAt(toks, i-2).text == "process" {
				next := cfgAt(toks, i+1).text
				if next != "." && next != "[" && next != "?" {
					return "process.env used as a value"
				}
				// process.env.X = ... or process.env[k] = ...
				k := i + 2
				if next == "?" {
					k++
				}
				if next == "[" {
					if k = cfgMatch(toks, i+1); k < 0 {
						return "unbalanced brackets"
					}
				}
				if cfgAssign(toks, k+1) {
					return "a write of process.env"
				}
			}
		case "=":
			if !cfgAssign(toks, i) {
				continue
			}
			prev := cfgAt(toks, i-1)
			if prev.text == "]" {
				if open := cfgOpen(toks, i-1); open <= 0 || !declaration(open-1) {
					return "a subscript assignment"
				}
				continue
			}
			if !prev.ident() || cfgAt(toks, i-2).text == "." || cfgAt(toks, i-2).text == ":" || declaration(i-2) {
				continue
			}
			if module[prev.text] {
				return "a module binding reassigned (" + prev.text + ")"
			}
			if !value(i + 1) {
				tainted[prev.text] = true
			}
		case "(":
			prev := cfgAt(toks, i-1)
			switch {
			case prev.str:
				return "a call of a string"
			case prev.text == ")":
				open := cfgOpen(toks, i-1)
				callee := cfgAt(toks, open-1)
				if open <= 0 || !callee.ident() || nextConfigKeywords[callee.text] && callee.text != "require" && cfgAt(toks, open-2).text != "." {
					return "a call of an expression"
				}
			case prev.text == "]":
				return "a call of a subscript"
			case prev.ident():
				if cfgAt(toks, i-2).text != "." && (nextConfigKeywords[prev.text] || cfgAt(toks, i-2).text == "function") {
					continue
				}
				end := cfgMatch(toks, i)
				if end < 0 {
					return "unbalanced brackets"
				}
				after, before := cfgAt(toks, end+1).text, cfgAt(toks, i-2).text
				if before != "." && (after == "{" || after == ":" && (before == "{" || before == "," || before == "async" || before == "get" || before == "set" || before == "static" || before == "*")) {
					// A method definition.
					continue
				}
				if !rooted(i - 1) {
					return "a call no rule reads (" + prev.text + ")"
				}
			}
		}
	}
	return ""
}
