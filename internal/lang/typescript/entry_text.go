package typescript

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/parse"
)

// Exact lexing of names and string values for the entry capture (grammar
// rows TSG-51, TSG-76, TSG-138, TSG-156): names compare by code points
// after Unicode escapes are decoded, string literals by their decoded
// value. No text outside the syntax tree is read.

// decodeIdentifier decodes the Unicode escapes of an identifier
// (`a`, `\u{61}`); any other text is returned as written.
func decodeIdentifier(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == 'u' {
			if r, n, ok := unicodeEscape(s[i+2:]); ok {
				b.WriteRune(r)
				i += 2 + n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// unicodeEscape reads the part of a \u escape after "\u": four hex digits
// or a braced code point; it returns the rune and the bytes read.
func unicodeEscape(s string) (rune, int, bool) {
	if strings.HasPrefix(s, "{") {
		end := strings.IndexByte(s, '}')
		if end < 2 {
			return 0, 0, false
		}
		v, err := strconv.ParseUint(s[1:end], 16, 32)
		if err != nil || v > utf8.MaxRune {
			return 0, 0, false
		}
		return rune(v), end + 1, true
	}
	if len(s) < 4 {
		return 0, 0, false
	}
	// Four hex digits: parsed as 16 bits, so the value fits a rune.
	v, err := strconv.ParseUint(s[:4], 16, 16)
	if err != nil || v > 0xFFFF {
		return 0, 0, false
	}
	return rune(v), 4, true
}

// decodeEscape decodes one escape_sequence node's text (`\n`, `\x61`,
// `\u{1F600}`, a line continuation, `\q` for q).
func decodeEscape(s string) string {
	if len(s) < 2 || s[0] != '\\' {
		return s
	}
	switch c := s[1]; c {
	case 'n':
		return "\n"
	case 't':
		return "\t"
	case 'r':
		return "\r"
	case 'b':
		return "\b"
	case 'f':
		return "\f"
	case 'v':
		return "\v"
	case '0':
		if len(s) == 2 {
			return "\x00"
		}
	case 'x':
		if v, err := strconv.ParseUint(s[2:], 16, 8); err == nil && len(s) == 4 {
			return string(rune(v))
		}
	case 'u':
		if r, n, ok := unicodeEscape(s[2:]); ok && 2+n == len(s) {
			return string(r)
		}
	case '\r', '\n':
		return ""
	}
	if strings.HasPrefix(s[1:], "\u2028") || strings.HasPrefix(s[1:], "\u2029") {
		return ""
	}
	return s[1:]
}

// entryString returns the decoded value of a string literal or of a
// template literal without substitutions; ok is false for any other node.
func entryString(n *parse.Node) (string, bool) {
	if n == nil || n.Kind != "string" && n.Kind != "template_string" {
		return "", false
	}
	var b strings.Builder
	for _, c := range n.Children {
		switch c.Kind {
		case "string_fragment":
			b.WriteString(c.Text)
		case "escape_sequence":
			b.WriteString(decodeEscape(c.Text))
		case "html_character_reference":
			b.WriteString(c.Text)
		default:
			// A template substitution: no literal value.
			return "", false
		}
	}
	return b.String(), true
}
