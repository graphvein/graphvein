package entry

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// rsKey is one item of an attribute's argument list (`#[command(a, b = v,
// c(x))]`): Key the identifier, Form how it is written, Value the tokens
// after `=` or inside the parentheses.
type rsKey struct {
	Key   string
	Form  string
	Value []facts.RsToken
}

// Key forms.
const (
	rsKeyFlag   = "flag"   // `key`
	rsKeyAssign = "assign" // `key = value`
	rsKeyCall   = "call"   // `key(args)`
)

// rsKeys splits an attribute's tokens into its items; ok is false for a
// form the rows do not read (a list that is not `key`, `key = value` or
// `key(..)` items, a token tree the capture could not align).
func rsKeys(a facts.RsAttr) ([]rsKey, bool) {
	if a.Value != nil {
		return nil, false
	}
	if a.Delim == "" && len(a.Args) == 0 {
		return nil, true
	}
	if a.Delim != "(" {
		return nil, false
	}
	return rsKeyList(a.Args)
}

// rsKeyList splits a token list at its top-level commas into key items.
func rsKeyList(tokens []facts.RsToken) ([]rsKey, bool) {
	var out []rsKey
	var cur []facts.RsToken
	flush := func() bool {
		if len(cur) == 0 {
			return true
		}
		defer func() { cur = nil }()
		if cur[0].Kind != facts.RsTokIdent {
			return false
		}
		k := rsKey{Key: strings.TrimPrefix(cur[0].Text, "r#")}
		switch {
		case len(cur) == 1:
			k.Form = rsKeyFlag
		case cur[1].Kind == facts.RsTokPunct && cur[1].Text == "=" && len(cur) > 2:
			k.Form, k.Value = rsKeyAssign, cur[2:]
		case len(cur) == 2 && cur[1].Kind == facts.RsTokTree && cur[1].Text == "(":
			k.Form, k.Value = rsKeyCall, cur[1].Tokens
		default:
			return false
		}
		out = append(out, k)
		return true
	}
	for _, t := range tokens {
		if t.Kind == facts.RsTokUnaligned || t.Kind == facts.RsTokRep || t.Kind == facts.RsTokMeta {
			return nil, false
		}
		if t.Kind == facts.RsTokPunct && t.Text == "," {
			if !flush() {
				return nil, false
			}
			continue
		}
		cur = append(cur, t)
	}
	if !flush() {
		return nil, false
	}
	return out, true
}

// rsTokString returns the value of tokens that are one plain string
// literal.
func rsTokString(v []facts.RsToken) (string, bool) {
	if len(v) != 1 {
		return "", false
	}
	return rsStringLitValue(v[0])
}

// rsStringLitValue reports a string literal token (plain or raw) and its
// decoded value.
func rsStringLitValue(t facts.RsToken) (string, bool) {
	if t.Kind != facts.RsTokLit {
		return "", false
	}
	if strings.HasPrefix(t.Text, "\"") || strings.HasPrefix(t.Text, "r\"") || strings.HasPrefix(t.Text, "r#") {
		return t.Value, true
	}
	return "", false
}

// rsTokBool returns the value of tokens that are one `true` or `false`.
func rsTokBool(v []facts.RsToken) (bool, bool) {
	if len(v) != 1 || v[0].Kind != facts.RsTokIdent && v[0].Kind != facts.RsTokLit {
		return false, false
	}
	switch v[0].Text {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// rsTokNone reports tokens that are one `None`.
func rsTokNone(v []facts.RsToken) bool {
	return len(v) == 1 && v[0].Kind == facts.RsTokIdent && v[0].Text == "None"
}

// rsTokStrings returns the values of an array or slice of string literals
// (`["a", "b"]`, `&["a"]`).
func rsTokStrings(v []facts.RsToken) ([]string, bool) {
	if len(v) == 2 && v[0].Kind == facts.RsTokPunct && v[0].Text == "&" {
		v = v[1:]
	}
	if len(v) != 1 || v[0].Kind != facts.RsTokTree || v[0].Text != "[" {
		return nil, false
	}
	out := []string{}
	expectComma := false
	for _, t := range v[0].Tokens {
		if expectComma {
			if t.Kind != facts.RsTokPunct || t.Text != "," {
				return nil, false
			}
			expectComma = false
			continue
		}
		s, ok := rsStringLitValue(t)
		if !ok {
			return nil, false
		}
		out = append(out, s)
		expectComma = true
	}
	return out, true
}

// ---- heck casing (clap_derive's rename_all, heck 0.5) ----

func rsASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func rsLower(c byte) bool { return c >= 'a' && c <= 'z' }
func rsUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func rsAlnum(c byte) bool { return rsLower(c) || rsUpper(c) || c >= '0' && c <= '9' }

// rsHeckWords splits an ASCII identifier into words as heck's transform
// does (a lowercase letter followed by an uppercase one ends a word; in a
// run of uppercase letters the last one before a lowercase letter starts
// the next word; every character that is no letter or digit separates).
func rsHeckWords(s string) []string {
	var words []string
	for _, word := range strings.FieldsFunc(s, func(r rune) bool { return r > 0x7f || !rsAlnum(byte(r)) }) {
		const boundary, lower, upper = 0, 1, 2
		init, mode := 0, boundary
		for i := 0; i < len(word); i++ {
			c := word[i]
			if i+1 >= len(word) {
				words = append(words, word[init:])
				break
			}
			next := word[i+1]
			nextMode := mode
			if rsLower(c) {
				nextMode = lower
			} else if rsUpper(c) {
				nextMode = upper
			}
			switch {
			case nextMode == lower && rsUpper(next):
				words = append(words, word[init:i+1])
				init, mode = i+1, boundary
			case mode == upper && rsUpper(c) && rsLower(next):
				words = append(words, word[init:i])
				init, mode = i, boundary
			default:
				mode = nextMode
			}
		}
	}
	return words
}

func rsCapitalize(w string) string {
	if w == "" {
		return w
	}
	return strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
}

func rsMapWords(words []string, f func(string) string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = f(w)
	}
	return out
}

// rsCasing translates a variant identifier as clap_derive's
// Name::translate does for a rename_all value (CasingStyle::from_lit); ok
// is false for a value clap rejects or a non-ASCII identifier (row
// ECL-R1).
func rsCasing(ident, style string) (string, bool) {
	ident = strings.TrimPrefix(ident, "r#")
	if !rsASCII(ident) || !rsASCII(style) || ident == "" {
		return "", false
	}
	norm := strings.ToLower(strings.Join(rsMapWords(rsHeckWords(style), rsCapitalize), ""))
	words := rsHeckWords(ident)
	switch norm {
	case "kebab", "kebabcase":
		return strings.Join(rsMapWords(words, strings.ToLower), "-"), true
	case "snake", "snakecase":
		return strings.Join(rsMapWords(words, strings.ToLower), "_"), true
	case "screamingsnake", "screamingsnakecase":
		return strings.Join(rsMapWords(words, strings.ToUpper), "_"), true
	case "pascal", "pascalcase":
		return strings.Join(rsMapWords(words, rsCapitalize), ""), true
	case "camel", "camelcase":
		out := rsMapWords(words, rsCapitalize)
		if len(out) > 0 {
			out[0] = strings.ToLower(out[0])
		}
		return strings.Join(out, ""), true
	case "lower", "lowercase":
		return strings.Join(rsMapWords(words, strings.ToLower), ""), true
	case "upper", "uppercase":
		return strings.Join(rsMapWords(words, strings.ToUpper), ""), true
	case "verbatim", "verbatimcase":
		return ident, true
	}
	return "", false
}
