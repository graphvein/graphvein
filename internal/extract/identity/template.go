package identity

import (
	"errors"
	"regexp"
	"strings"
)

// interpolationPattern is Compose's interpolation syntax (compose-go
// v2.16.2 `template`, rows CE-13 and CE-16): `$$` (a literal dollar),
// `$NAME`, `${NAME}` and `${NAME<op>rest}` with op one of `:-`, `-`, `:+`,
// `+`, `:?`, `?`; names are case-insensitive `[_a-z][_a-z0-9]*`.
var interpolationPattern = regexp.MustCompile(`\$(?i:(?P<escaped>\$)|(?P<named>[_a-z][_a-z0-9]*)|{(?:(?P<braced>[_a-z][_a-z0-9]*(?::?[-+?](.*))?)}|(?P<invalid>)))`)

// errInvalidTemplate is a `${` Compose cannot read; errRequired a `?`
// form whose variable is missing. Both fail Compose.
var (
	errInvalidTemplate = errors.New("invalid interpolation")
	errRequired        = errors.New("required variable is missing")
)

// lookupFunc returns a variable's value and whether it is set.
type lookupFunc func(string) (string, bool)

// substitute interpolates s as Compose does: an unset variable reads as
// the empty string, a default applies by its operator, a `?` form with
// its variable missing is an error.
func substitute(s string, lookup lookupFunc) (string, error) {
	var firstErr error
	out := interpolationPattern.ReplaceAllStringFunc(s, func(m string) string {
		v, err := replacement(m, lookup)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		return v
	})
	return out, firstErr
}

// replacement interpolates one match. A braced match may run past its own
// closing brace (the default's `(.*)` is greedy); the part after the
// first balanced brace is interpolated on its own and appended.
func replacement(m string, lookup lookupFunc) (string, error) {
	rest := ""
	if close := closingBrace(m); close > -1 {
		rest = m[close+1:]
		m = m[:close+1]
	}
	groups := interpolationPattern.FindStringSubmatch(m)
	if groups == nil {
		return "", errInvalidTemplate
	}
	escaped, named, braced := groups[1], groups[2], groups[3]
	if escaped != "" {
		return escaped, nil
	}
	name := named
	if name == "" {
		name = braced
		if name == "" {
			return "", errInvalidTemplate
		}
		if v, applied, err := operator(name, lookup); err != nil {
			return "", err
		} else if applied {
			tail, err := substitute(rest, lookup)
			if err != nil {
				return "", err
			}
			return v + tail, nil
		}
	}
	v, _ := lookup(name)
	return v, nil
}

// closingBrace is the index of the brace that closes the first `${`, or
// -1.
func closingBrace(s string) int {
	open := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '}' {
			open--
			if open == 0 {
				return i
			}
		}
		if s[i] == '{' {
			open++
			i++
		}
	}
	return -1
}

// operators in the order compose-go tries them when two start at the
// same place (`:-` before `-`).
var operators = []string{":?", "?", ":-", "-", ":+", "+"}

// operator applies the first operator of a braced substitution (the one
// whose text appears earliest in the whole match, as compose-go sorts
// them), and reports whether one applied.
func operator(sub string, lookup lookupFunc) (string, bool, error) {
	best, bestAt := "", -1
	for _, op := range operators {
		at := strings.Index("${"+sub+"}", op)
		if at < 0 {
			continue
		}
		if bestAt < 0 || at < bestAt {
			best, bestAt = op, at
		}
	}
	if best == "" {
		return "", false, nil
	}
	tag("CE-16")
	name, arg, _ := strings.Cut(sub, best)
	value, set := lookup(name)
	switch best {
	case ":-", "-":
		if !set || (best == ":-" && value == "") {
			d, err := substitute(arg, lookup)
			return d, true, err
		}
		return value, true, nil
	case ":+", "+":
		if set && (best == "+" || value != "") {
			d, err := substitute(arg, lookup)
			return d, true, err
		}
		return value, true, nil
	default:
		if !set || (best == ":?" && value == "") {
			return "", true, errRequired
		}
		return value, true, nil
	}
}
