package python

import (
	"regexp"
	"strings"
)

// NamingConventionWrite is a statement that may change a SQLAlchemy
// MetaData's naming_convention after the MetaData was constructed (T101
// review finding F19): `<receiver>.naming_convention = ...`, an
// augmented assignment, a subscript or a method call on it
// (`.update(...)`), or `setattr(<receiver>, "naming_convention", ...)`.
// Receiver is the dotted expression before `.naming_convention`; empty
// when it is not a dotted name.
type NamingConventionWrite struct {
	Line     int
	Receiver string
}

var setattrConvention = regexp.MustCompile(`setattr\(\s*([A-Za-z_][A-Za-z0-9_.]*)?[^,]*,\s*['"]naming_convention['"]`)

// NamingConventionWrites lists the naming-convention writes of a Python
// source, read from its text: comments and string literals are skipped,
// and a mere read of the attribute (passed as an argument, compared) is
// not a write. Model front ends use it to leave constraint names unknown
// for a metadata whose convention may change at run time.
func NamingConventionWrites(src []byte) []NamingConventionWrite {
	const attr = ".naming_convention"
	text := string(src)
	if !strings.Contains(text, "naming_convention") {
		return nil
	}
	code := blankStringsAndComments(text)
	var out []NamingConventionWrite
	for i := 0; ; {
		j := strings.Index(code[i:], attr)
		if j < 0 {
			break
		}
		at := i + j
		end := at + len(attr)
		i = end
		if end < len(code) && isIdentByte(code[end]) {
			continue
		}
		rest := strings.TrimLeft(code[end:], " \t")
		write := false
		switch {
		case strings.HasPrefix(rest, "=") && !strings.HasPrefix(rest, "=="):
			write = true
		case strings.HasPrefix(rest, "|=") || strings.HasPrefix(rest, "[") || strings.HasPrefix(rest, "."):
			write = true
		}
		if !write {
			continue
		}
		start := at
		for start > 0 && (isIdentByte(code[start-1]) || code[start-1] == '.') {
			start--
		}
		recv := code[start:at]
		if recv == "" || strings.HasPrefix(recv, ".") || recv[0] >= '0' && recv[0] <= '9' {
			recv = ""
		}
		if start > 0 && (code[start-1] == ')' || code[start-1] == ']') {
			recv = ""
		}
		out = append(out, NamingConventionWrite{Line: 1 + strings.Count(code[:at], "\n"), Receiver: recv})
	}
	for _, m := range setattrConvention.FindAllStringSubmatchIndex(text, -1) {
		if code[m[0]] == ' ' {
			continue // inside a comment or string
		}
		recv := ""
		if m[2] >= 0 {
			recv = text[m[2]:m[3]]
		}
		out = append(out, NamingConventionWrite{Line: 1 + strings.Count(text[:m[0]], "\n"), Receiver: recv})
	}
	return out
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// blankStringsAndComments replaces the contents of comments and string
// literals (single, triple and prefixed quotes) with spaces, keeping
// newlines and offsets, so a text search sees code only.
func blankStringsAndComments(text string) string {
	b := []byte(text)
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c == '#':
			for i < len(b) && b[i] != '\n' {
				b[i] = ' '
				i++
			}
		case c == '"' || c == '\'':
			q := string(c)
			if i+2 < len(b) && b[i+1] == c && b[i+2] == c {
				q = strings.Repeat(q, 3)
			}
			j := i + len(q)
			for j < len(b) {
				if b[j] == '\\' {
					j += 2
					continue
				}
				if strings.HasPrefix(string(b[j:min(j+len(q), len(b))]), q) {
					break
				}
				if len(q) == 1 && b[j] == '\n' {
					break
				}
				j++
			}
			end := min(j+len(q), len(b))
			for k := i; k < end; k++ {
				if b[k] != '\n' {
					b[k] = ' '
				}
			}
			i = end
		default:
			i++
		}
	}
	return string(b)
}
