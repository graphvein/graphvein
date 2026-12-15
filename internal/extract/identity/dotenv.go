package identity

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// dotenvEntry is one statement of a dotenv file as Compose's parser reads
// it (compose-go v2.16.2 `dotenv`, row CE-11): a key with its value before
// variable expansion, or an inherited key (a line `KEY` without `=`).
type dotenvEntry struct {
	key  string
	line int
	// raw is the value after quote removal (and, for double quotes, escape
	// expansion); expand is false for a single-quoted value, which is
	// literal (row CE-10).
	raw       string
	expand    bool
	inherited bool
}

var exportPrefix = regexp.MustCompile(`^export\s+`)

// parseDotenv reads a dotenv file by compose-go's rules: `#` comment
// lines, `export ` prefixes, `=` or `:` delimiters, unquoted values to the
// end of the line with an inline comment only after " #", single quotes
// literal, double quotes with escapes, quoted values over several lines.
// A key with a character outside `[A-Za-z0-9_.\-\[\]]` or a space, or an
// unterminated quote, fails the whole file, as it fails Compose.
func parseDotenv(source []byte) ([]dotenvEntry, error) {
	src := strings.TrimPrefix(string(source), "\uFEFF")
	var out []dotenvEntry
	pos := 0
	lineAt := func(i int) int { return 1 + strings.Count(src[:i], "\n") }
	for {
		pos = statementStart(src, pos)
		if pos >= len(src) {
			return out, nil
		}
		start := pos
		rest := src[pos:]
		if loc := exportPrefix.FindStringIndex(rest); loc != nil {
			rest = strings.TrimLeftFunc(strings.TrimPrefix(rest, "export"), dotenvSpace)
		}
		keyEnd, delim := -1, rune(0)
		for i, r := range rest {
			if dotenvSpace(r) {
				continue
			}
			if r == '=' || r == ':' || r == '\n' {
				keyEnd, delim = i, r
				break
			}
			if r == '_' || r == '.' || r == '-' || r == '[' || r == ']' || unicode.IsLetter(r) || unicode.IsNumber(r) {
				continue
			}
			return nil, fmt.Errorf("line %d: unexpected character %q in variable name", lineAt(start), string(r))
		}
		if keyEnd < 0 {
			// The last line holds a name and no delimiter: compose-go reads
			// it as an empty name; nothing is set under a usable key.
			return out, nil
		}
		key := strings.TrimRightFunc(rest[:keyEnd], unicode.IsSpace)
		if strings.Contains(key, " ") {
			return nil, fmt.Errorf("line %d: key cannot contain a space", lineAt(start))
		}
		consumed := len(src) - len(rest) + keyEnd + 1
		if delim == '\n' {
			out = append(out, dotenvEntry{key: key, line: lineAt(start), inherited: true})
			pos = consumed
			continue
		}
		valueStart := consumed
		for valueStart < len(src) {
			r := rune(src[valueStart])
			if !dotenvSpace(r) {
				break
			}
			valueStart++
		}
		value := src[valueStart:]
		entry := dotenvEntry{key: key, line: lineAt(start)}
		if value != "" && (value[0] == '"' || value[0] == '\'') {
			quote := value[0]
			var chars []byte
			escaped := false
			closed := -1
			for i := 1; i < len(value); i++ {
				c := value[i]
				if c != quote {
					if !escaped && c == '\\' {
						escaped = true
						continue
					}
					if escaped {
						escaped = false
						chars = append(chars, '\\')
					}
					chars = append(chars, c)
					continue
				}
				if escaped {
					escaped = false
					chars = append(chars, c)
					continue
				}
				closed = i
				break
			}
			if closed < 0 {
				return nil, fmt.Errorf("line %d: unterminated quoted value", lineAt(start))
			}
			entry.raw = string(chars)
			if quote == '"' {
				entry.raw, entry.expand = expandEscapes(entry.raw), true
			}
			pos = valueStart + closed + 1
		} else {
			text, _, found := strings.Cut(value, "\n")
			pos = valueStart + len(text)
			if found {
				pos++
			}
			text, _, _ = strings.Cut(text, " #")
			entry.raw, entry.expand = strings.TrimRightFunc(text, unicode.IsSpace), true
		}
		out = append(out, entry)
	}
}

// statementStart skips white space and comment lines from pos.
func statementStart(src string, pos int) int {
	for {
		for pos < len(src) && unicode.IsSpace(rune(src[pos])) {
			pos++
		}
		if pos >= len(src) || src[pos] != '#' {
			return pos
		}
		nl := strings.IndexByte(src[pos:], '\n')
		if nl < 0 {
			return len(src)
		}
		pos += nl
	}
}

// dotenvSpace is a space that is not a line break (compose-go isSpace).
func dotenvSpace(r rune) bool {
	switch r {
	case '\t', '\v', '\f', '\r', ' ', 0x85, 0xA0:
		return true
	}
	return false
}

var escapeSequence = regexp.MustCompile(`(\\(?:[abcfnrtv$"\\]|0\d{0,3}))`)

// expandEscapes expands the escapes of a double-quoted value as compose-go
// does; `\$` becomes `$$`, the interpolation escape of a literal dollar.
func expandEscapes(s string) string {
	return escapeSequence.ReplaceAllStringFunc(s, func(m string) string {
		if m == `\$` {
			return "$$"
		}
		if strings.HasPrefix(m, `\0`) {
			m = strings.Replace(m, `\0`, `\`, 1)
		}
		v, _, _, err := strconv.UnquoteChar(m, '"')
		if err != nil {
			return m
		}
		return string(v)
	})
}
