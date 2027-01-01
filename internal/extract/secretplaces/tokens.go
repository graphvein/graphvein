package secretplaces

import (
	"path"
	"strings"
)

// Kinds of tokens.
const (
	word    = 'w'
	literal = 'l'
	sign    = 's'
)

// token is a piece of a program. The reader needs words, literals and signs,
// not the syntax of each language.
type token struct {
	text string // a literal's text without quotes
	line int
	// pos is the offset at which the token starts.
	pos  int32
	kind byte
	// gap says that white space stands before the token.
	gap bool
	// hole says that the literal is filled in at run time.
	hole bool
}

// language is what the reader must know to find literals and comments.
type language struct {
	slash, hash, markup bool // comments: // and /* */, #, <!-- -->
	character           bool // '...' holds one character
	backtick            bool
	triple              bool
	regex               bool
}

func languageOf(file string) language {
	switch strings.ToLower(path.Ext(exampleEnds.ReplaceAllString(file, ""))) {
	case ".py":
		return language{hash: true, triple: true}
	case ".rb", ".ex", ".exs":
		return language{hash: true, triple: true}
	case ".tf", ".tfvars", ".hcl":
		return language{hash: true, slash: true}
	case ".php":
		return language{hash: true, slash: true}
	case ".go":
		return language{slash: true, character: true, backtick: true}
	case ".rs", ".c", ".h", ".cc", ".cpp", ".hpp":
		return language{slash: true, character: true}
	case ".java", ".kt", ".kts", ".cs", ".swift", ".scala":
		return language{slash: true, character: true, triple: true}
	case ".dart", ".groovy", ".gradle":
		return language{slash: true, triple: true}
	case ".html", ".htm":
		return language{markup: true}
	case ".vue", ".svelte", ".astro":
		return language{markup: true, slash: true, backtick: true}
	case ".json", ".jsonc", ".json5":
		return language{slash: true}
	}
	return language{slash: true, backtick: true, regex: true}
}

// signs of more than one character that must not be read as "=" or ":".
var longSigns = []string{"===", "!==", "...", "**=", "||=", "??=", ":=", "==", "!=", "=>", "->", "::", "||", "??", "&&", "<=", ">=", "=~", "+=", "?:", "?."}

// secondInSign are the second characters of longSigns.
const secondInSign = "=.*|?:>&~"

func wordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c >= 0x80
}

// tokenize splits a program. A quote without an end on its line is a sign, so
// an apostrophe in a text costs at most the rest of that line. The tokens are
// put into out.
func tokenize(source string, l language, out []token) []token {
	line, gap := 1, false
	i := 0
	add := func(kind byte, text string, hole bool) {
		out = append(out, token{kind: kind, text: text, line: line, gap: gap, hole: hole, pos: int32(i)})
		gap = false
	}
	skip := func(from, to int) { line += strings.Count(source[from:to], "\n") }
	until := func(i int, end string) int {
		if k := strings.Index(source[i:], end); k >= 0 {
			return i + k + len(end)
		}
		return len(source)
	}
	for i < len(source) {
		c := source[i]
		rest := source[i:]
		switch {
		case c == '\n':
			line++
			gap = true
			i++
		case c == ' ' || c == '\t' || c == '\r':
			gap = true
			i++
		case l.slash && strings.HasPrefix(rest, "//") && !(l.markup && i > 0 && source[i-1] == ':'), l.hash && c == '#':
			for i < len(source) && source[i] != '\n' {
				i++
			}
		case l.slash && strings.HasPrefix(rest, "/*"):
			end := until(i+2, "*/")
			skip(i, end)
			i, gap = end, true
		case l.markup && strings.HasPrefix(rest, "<!--"):
			end := until(i+4, "-->")
			skip(i, end)
			i, gap = end, true
		case l.triple && (strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''")):
			end := until(i+3, rest[:3])
			text := source[i+3 : max(i+3, end-3)]
			add(literal, text, strings.Contains(text, "{"))
			skip(i, end)
			i = end
		case c == '`' && l.backtick:
			end, hole := template(source, i)
			add(literal, source[i+1:max(i+1, end-1)], hole)
			skip(i, end)
			i = end
		case c == '"' || c == '\'':
			end := quoteEnd(source, i)
			if end < 0 || c == '\'' && l.character && end-i > 10 {
				add(sign, string(c), false)
				i++
				continue
			}
			text := unescape(source[i+1 : end-1])
			if c == '\'' && l.character {
				add(sign, "'", false)
			} else {
				hole := false
				if n := len(out); n > 0 && !gap && out[n-1].kind == word && len(out[n-1].text) <= 2 && strings.Trim(out[n-1].text, "rRbBfFuUcL$@") == "" {
					// A prefix: f"...", b"...", $"...".
					hole = strings.ContainsAny(out[n-1].text, "fF$") && strings.Contains(text, "{")
					gap = out[n-1].gap
					out = out[:n-1]
				}
				add(literal, text, hole)
			}
			skip(i, end) // a backslash may stand before a line's end
			i = end
		case c == '/' && l.regex && regexBefore(out):
			end := regexEnd(source, i)
			add(sign, "/", false)
			i = end
		case wordByte(c):
			end := i + 1
			for end < len(source) && wordByte(source[end]) {
				end++
			}
			add(word, source[i:end], false)
			i = end
		default:
			text := source[i : i+1]
			if len(rest) > 1 && strings.IndexByte(secondInSign, rest[1]) >= 0 {
				for _, s := range longSigns {
					if strings.HasPrefix(rest, s) {
						text = s
						break
					}
				}
			}
			add(sign, text, false)
			i += len(text)
		}
	}
	return out
}

// quoteEnd is the offset behind the quote that ends the literal at i, -1 when
// its line ends first.
func quoteEnd(source string, i int) int {
	for k := i + 1; k < len(source); k++ {
		switch source[k] {
		case '\\':
			k++
		case '\n':
			return -1
		case source[i]:
			return k + 1
		}
	}
	return -1
}

// template is the end of the template literal at i, and whether it has a
// part in ${}.
func template(source string, i int) (end int, hole bool) {
	depth := 0
	for k := i + 1; k < len(source); k++ {
		switch c := source[k]; {
		case c == '\\':
			k++
		case c == '$' && k+1 < len(source) && source[k+1] == '{':
			depth++
			hole = true
			k++
		case depth > 0 && c == '{':
			depth++
		case depth > 0 && c == '}':
			depth--
		case c == '`' && depth == 0:
			return k + 1, hole
		}
	}
	return len(source), hole
}

// regexBefore reports that a slash after these tokens starts a regular
// expression of JavaScript.
func regexBefore(out []token) bool {
	if len(out) == 0 {
		return true
	}
	t := out[len(out)-1]
	return t.kind == sign && t.text != ")" && t.text != "]" && t.text != "}" && t.text != "<" && t.text != "'" && t.text != "\"" || t.kind == word && (t.text == "return" || t.text == "typeof")
}

func regexEnd(source string, i int) int {
	class := false
	for k := i + 1; k < len(source) && source[k] != '\n'; k++ {
		switch source[k] {
		case '\\':
			k++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				return k + 1
			}
		}
	}
	return i + 1
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	return strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\t`, "\t", `\"`, `"`, `\'`, `'`, `\$`, `$`, `\/`, `/`).Replace(s)
}
