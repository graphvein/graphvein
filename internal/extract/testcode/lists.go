package testcode

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// list is one entry of a test runner's configuration: a pattern of files, or
// the folder that holds the suite.
type list struct {
	file   string
	line   int
	base   string
	re     *regexp.Regexp
	folder string
	// marked: the pattern's last part tells tests from other files
	// (*.servertest.ts). A wide one, such as src/**/*.ts, does not: it also
	// stands for type tests and for tests inside production files, so only
	// files that call the runner count by it.
	marked bool
}

func (l list) matches(file string) bool {
	if l.re == nil {
		return false
	}
	rel, ok := strings.CutPrefix(file, l.base+"/")
	if l.base == "." || l.base == "" {
		rel, ok = file, true
	}
	return ok && l.re.MatchString(rel)
}

var (
	vitestFile     = regexp.MustCompile(`^(?:vitest|vite)(?:\.[\w-]+)*\.config\.[cm]?[jt]s$|^vitest\.(?:workspace|projects)\.(?:[cm]?[jt]s|json)$`)
	jestFile       = regexp.MustCompile(`^jest(?:[.-][\w-]+)*\.config\.(?:[cm]?[jt]s|json)$|^jest\.config(?:\.[\w-]+)*\.(?:[cm]?[jt]s|json)$`)
	playwrightFile = regexp.MustCompile(`^playwright(?:[.-][\w-]+)*\.config\.[cm]?[jt]s$|^playwright\.config(?:\.[\w-]+)*\.[cm]?[jt]s$`)
)

// lists reads the literal entries of every runner configuration. An entry that
// is put together while the runner starts is not read.
func (f *finder) lists() []list {
	var out []list
	for _, p := range f.files {
		name := path.Base(p)
		kind := ""
		switch {
		case vitestFile.MatchString(name):
			kind = "vitest"
		case jestFile.MatchString(name):
			kind = "jest"
		case playwrightFile.MatchString(name):
			kind = "playwright"
		case name == "package.json" && strings.Contains(string(f.in.Sources[p]), `"jest"`):
			kind = "package"
		default:
			continue
		}
		out = append(out, readLists(p, kind, string(f.in.Sources[p]))...)
	}
	return out
}

func readLists(file, kind, source string) []list {
	base := path.Dir(file)
	values := literals(source)
	within := func(v literal, keys ...string) bool {
		n := len(v.path) - len(keys)
		return n >= 0 && slices.Equal(v.path[n:], keys)
	}
	root := base
	for _, v := range values {
		if kind == "vitest" && (len(v.path) == 1 && v.path[0] == "root" || within(v, "test", "root")) || kind == "jest" && within(v, "rootDir") || kind == "package" && within(v, "jest", "rootDir") {
			root = path.Join(base, v.text)
		}
	}
	if strings.HasPrefix(root, "..") {
		return nil
	}
	var out []list
	add := func(v literal, base string) {
		l := list{file: file, line: v.line, base: base}
		text := strings.TrimPrefix(v.text, "<rootDir>/")
		if v.regex {
			re, err := regexp.Compile(text)
			if err != nil {
				return
			}
			// A runner tests the whole path of a file.
			l.re, l.marked = re, regexWords(text)
			out = append(out, l)
			return
		}
		if strings.HasPrefix(text, "!") || text == "" {
			return
		}
		for strings.HasPrefix(text, "../") && l.base != "." {
			text, l.base = text[3:], path.Dir(l.base)
		}
		text = strings.TrimPrefix(strings.TrimPrefix(text, "./"), "/")
		if strings.HasPrefix(text, "../") {
			return
		}
		re, ok := glob(text)
		if !ok {
			return
		}
		l.re, l.marked = re, marked(text)
		out = append(out, l)
	}
	folder := base
	for _, v := range values {
		if kind == "playwright" && !v.regex && within(v, "testDir") {
			dir := path.Join(base, v.text)
			if len(v.path) == 1 {
				folder = dir
			}
			if dir != "." && dir != base && !strings.HasPrefix(dir, "..") {
				out = append(out, list{file: file, line: v.line, folder: dir})
			}
		}
	}
	for _, v := range values {
		switch {
		case kind == "vitest" && within(v, "test", "include"):
			add(v, root)
		case kind == "jest" && (within(v, "testMatch") || within(v, "testRegex")) || kind == "package" && (within(v, "jest", "testMatch") || within(v, "jest", "testRegex")):
			v.regex = v.path[len(v.path)-1] == "testRegex"
			add(v, root)
		case kind == "playwright" && within(v, "testMatch"):
			add(v, folder)
		}
	}
	return out
}

// extension are the parts of a pattern's last segment that say which language a
// file is in and nothing else.
var extension = map[string]bool{"ts": true, "tsx": true, "js": true, "jsx": true, "mts": true, "cts": true, "mjs": true, "cjs": true, "x": true, "m": true, "c": true, "cm": true, "mc": true,
	"jt": true, "tj": true, "t": true, "j": true, "d": true, "vue": true, "svelte": true, "s": true}

var word = regexp.MustCompile(`[A-Za-z0-9_-]+`)

// marked reports a pattern whose last segment holds a word beside the
// extension.
func marked(pattern string) bool {
	return slices.ContainsFunc(word.FindAllString(path.Base(pattern), -1), func(w string) bool { return !extension[w] })
}

// regexWords does the same for a regular expression.
func regexWords(text string) bool {
	for _, w := range word.FindAllString(regexp.MustCompile(`\\[wdsb]`).ReplaceAllString(text, ""), -1) {
		if !extension[w] && len(w) > 2 && w != "src" && w != "lib" && w != "app" {
			return true
		}
	}
	return false
}

// glob turns a pattern of picomatch or minimatch into an expression; false for a
// form it does not read.
func glob(text string) (*regexp.Regexp, bool) {
	var b strings.Builder
	b.WriteString("^")
	var closers []string
	for i := 0; i < len(text); i++ {
		c := text[i]
		extended := i+1 < len(text) && text[i+1] == '('
		switch {
		case (c == '?' || c == '+' || c == '*' || c == '@') && extended:
			b.WriteString("(?:")
			closers = append(closers, map[byte]string{'?': ")?", '+': ")+", '*': ")*", '@': ")"}[c])
			i++
		case c == '!' && extended:
			return nil, false
		case c == '(':
			b.WriteString("(?:")
			closers = append(closers, ")")
		case c == '{':
			b.WriteString("(?:")
			closers = append(closers, "}")
		case (c == ')' || c == '}') && len(closers) > 0:
			end := closers[len(closers)-1]
			closers = closers[:len(closers)-1]
			if end == "}" {
				end = ")"
			}
			b.WriteString(end)
		case c == '|' && len(closers) > 0:
			b.WriteByte('|')
		case c == ',' && len(closers) > 0 && closers[len(closers)-1] == "}":
			b.WriteByte('|')
		case c == '*' && strings.HasPrefix(text[i:], "**/"):
			b.WriteString(`(?:[^/]+/)*`)
			i += 2
		case c == '*' && strings.HasPrefix(text[i:], "**"):
			b.WriteString(`.*`)
			i++
		case c == '*':
			b.WriteString(`[^/]*`)
		case c == '?':
			b.WriteString(`[^/]`)
		case c == '[':
			end := strings.IndexByte(text[i:], ']')
			if end < 2 {
				return nil, false
			}
			b.WriteString(strings.Replace(text[i:i+end+1], "[!", "[^", 1))
			i += end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	if len(closers) > 0 {
		return nil, false
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return re, err == nil
}

// literal is a text or regular expression of a configuration with the keys of
// the objects around it.
type literal struct {
	path  []string
	text  string
	regex bool
	line  int
}

// Text is a text of a configuration with the keys of the objects around it.
type Text struct {
	Path []string
	Text string
}

// Texts reads the texts of a JavaScript or JSON configuration, for a reader of
// another tool's settings.
func Texts(source string) []Text {
	var out []Text
	for _, l := range literals(source) {
		if !l.regex {
			out = append(out, Text{l.path, l.text})
		}
	}
	return out
}

// literals reads the texts of a JavaScript or JSON configuration. It follows
// brackets and keys only: what a function puts together is not there.
func literals(source string) []literal {
	type frame struct {
		open byte
		key  string
	}
	var out []literal
	stack := []frame{{open: '{'}}
	key, last, line := "", byte(0), 1
	pathOf := func() []string {
		var p []string
		for _, f := range stack {
			if f.key != "" {
				p = append(p, f.key)
			}
		}
		if key != "" {
			p = append(p, key)
		}
		return p
	}
	// follows reports the byte after spaces and comments from i.
	follows := func(i int) byte {
		for i < len(source) {
			switch {
			case source[i] == ' ' || source[i] == '\t' || source[i] == '\n' || source[i] == '\r':
				i++
			case strings.HasPrefix(source[i:], "//"):
				if n := strings.IndexByte(source[i:], '\n'); n >= 0 {
					i += n
				} else {
					return 0
				}
			case strings.HasPrefix(source[i:], "/*"):
				if n := strings.Index(source[i:], "*/"); n >= 0 {
					i += n + 2
				} else {
					return 0
				}
			default:
				return source[i]
			}
		}
		return 0
	}
	inObject := func() bool {
		return stack[len(stack)-1].open == '{' && (last == '{' || last == ',')
	}
	give := func(text string, regex bool, at int) {
		out = append(out, literal{path: pathOf(), text: text, regex: regex, line: at})
	}
	for i := 0; i < len(source); i++ {
		c := source[i]
		switch {
		case c == '\n':
			line++
		case c == ' ' || c == '\t' || c == '\r':
		case strings.HasPrefix(source[i:], "//"):
			n := strings.IndexByte(source[i:], '\n')
			if n < 0 {
				return out
			}
			i += n - 1
		case strings.HasPrefix(source[i:], "/*"):
			n := strings.Index(source[i:], "*/")
			if n < 0 {
				return out
			}
			line += strings.Count(source[i:i+n], "\n")
			i += n + 1
		case c == '"' || c == '\'' || c == '`':
			at, start := line, i+1
			for i++; i < len(source) && source[i] != c; i++ {
				if source[i] == '\\' {
					i++
				}
				if i < len(source) && source[i] == '\n' {
					line++
				}
			}
			if i >= len(source) {
				return out
			}
			text := source[start:i]
			if inObject() && follows(i+1) == ':' {
				key = text
				last = 'k'
				continue
			}
			// A text that is a part of something, or that a call gets, is no
			// entry.
			next := follows(i + 1)
			if (last == '[' || last == ',' || last == ':') && (next == ',' || next == ']' || next == '}' || next == 0) && stack[len(stack)-1].open != '(' && !(c == '`' && strings.Contains(text, "${")) && !strings.Contains(text, "\\") {
				give(text, false, at)
			} else if strings.Contains(text, "\\") && (last == '[' || last == ',' || last == ':') {
				give(strings.ReplaceAll(text, `\\`, `\`), false, at)
			}
			last = '"'
		case c == '/' && (last == ':' || last == '[' || last == ',' || last == '(' || last == '='):
			start, class := i+1, false
			for i++; i < len(source) && source[i] != '\n' && (class || source[i] != '/'); i++ {
				switch source[i] {
				case '\\':
					i++
				case '[':
					class = true
				case ']':
					class = false
				}
			}
			if i < len(source) && source[i] == '/' {
				give(strings.ReplaceAll(source[start:i], `\/`, `/`), true, line)
			}
			last = '"'
		case c == '{' || c == '[' || c == '(':
			if c == '{' && last != ':' && last != '[' && last != ',' && last != '(' && last != 0 && last != '?' {
				// The body of a function: its statements hold no keys.
				key = ""
			}
			stack = append(stack, frame{open: c, key: key})
			key, last = "", c
		case c == '}' || c == ']' || c == ')':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			key, last = "", c
		case c == ',':
			if stack[len(stack)-1].open == '{' {
				key = ""
			}
			last = c
		case word.MatchString(string(c)) || c == '$':
			start := i
			for i+1 < len(source) && (word.MatchString(string(source[i+1])) && source[i+1] != '-' || source[i+1] == '$') {
				i++
			}
			if inObject() && follows(i+1) == ':' {
				key, last = source[start:i+1], 'k'
				continue
			}
			last = 'w'
		default:
			last = c
		}
	}
	return out
}
