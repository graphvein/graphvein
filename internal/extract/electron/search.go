package electron

import (
	"bytes"
	"regexp"
	"sort"
	"strings"
)

// The searches of this file ask for a name in the text of many files. Each
// looks for the name first and reads only what stands around it: a pattern
// that starts with any word costs a hundred times more. The patterns they
// stand for are in search_test.go, which compares the two.

func wordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func spaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// before skips white space to the left of at.
func before(source []byte, at int) int {
	for at > 0 && spaceByte(source[at-1]) {
		at--
	}
	return at
}

func after(source []byte, at int) int {
	for at < len(source) && spaceByte(source[at]) {
		at++
	}
	return at
}

// places calls visit with every place of name until it returns true.
func places(source []byte, name string, visit func(at int) bool) bool {
	text := []byte(name)
	for from := 0; name != ""; {
		i := bytes.Index(source[from:], text)
		if i < 0 {
			break
		}
		if visit(from + i) {
			return true
		}
		from += i + 1
	}
	return false
}

// holder is what stands left of at: a name, or the last byte of another
// expression when it is one of ends; "" for neither.
func holder(source []byte, at int, ends string) string {
	at = before(source, at)
	from := at
	for from > 0 && (wordByte(source[from-1]) || source[from-1] == '$') {
		from--
	}
	if from == at && at > 0 && strings.IndexByte(ends, source[at-1]) >= 0 {
		from--
	}
	return string(source[from:at])
}

// setsMember reports `x.name = ...` of any x but `this`.
func setsMember(source []byte, name string) bool {
	return places(source, "."+name, func(at int) bool {
		end := after(source, at+1+len(name))
		for _, op := range []string{"??", "||", "&&", "+"} {
			if bytes.HasPrefix(source[end:], []byte(op+"=")) {
				end += len(op)
				break
			}
		}
		if end >= len(source) || source[end] != '=' || end+1 < len(source) && (source[end+1] == '=' || source[end+1] == '>') {
			return false
		}
		if at > 0 && source[at-1] == '?' {
			at--
		}
		of := holder(source, at, ")]!")
		return of != "" && of != "this"
	})
}

// namesMember reports `x.name` of any x but `this`.
func namesMember(source []byte, name string) bool {
	return places(source, name, func(at int) bool {
		end := at + len(name)
		if wordByte(source[end-1]) == (end < len(source) && wordByte(source[end])) {
			return false
		}
		dot := before(source, at)
		if dot == 0 || source[dot-1] != '.' {
			return false
		}
		of := holder(source, dot-1, ")]!?")
		return of != "" && of != "this"
	})
}

// importsAtRun reports a module that a file names only in import() or
// require(): these are no imports of its top level by themselves.
func importsAtRun(source []byte, module string) bool {
	endsWith := func(at int, words ...string) bool {
		for _, w := range words {
			if bytes.HasSuffix(source[:at], []byte(w)) && (at == len(w) || !wordByte(source[at-len(w)-1])) {
				return true
			}
		}
		return false
	}
	quote := func(i int) bool { return i >= 0 && i < len(source) && (source[i] == '"' || source[i] == '\'') }
	run, top := false, false
	places(source, module, func(at int) bool {
		if !quote(at-1) || !quote(at+len(module)) {
			return false
		}
		left := before(source, at-1)
		if left > 0 && source[left-1] == '(' {
			run = run || endsWith(before(source, left-1), "import", "require")
		}
		top = top || endsWith(left, "from", "import")
		return top
	})
	return run && !top
}

// dynamicLoads are the texts in import("...") and require("...").
func dynamicLoads(source []byte) []string {
	type load struct {
		at     int
		module string
	}
	var found []load
	for _, word := range []string{"import", "require"} {
		places(source, word+"(", func(at int) bool {
			if at > 0 && wordByte(source[at-1]) {
				return false
			}
			i := after(source, at+len(word)+1)
			if i >= len(source) || source[i] != '"' && source[i] != '\'' {
				return false
			}
			end := bytes.IndexAny(source[i+1:], "\"'\n")
			if end <= 0 || source[i+1+end] == '\n' {
				return false
			}
			if close := after(source, i+end+2); close < len(source) && source[close] == ')' {
				found = append(found, load{at, string(source[i+1 : i+1+end])})
			}
			return false
		})
	}
	sort.Slice(found, func(i, j int) bool { return found[i].at < found[j].at })
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.module
	}
	return out
}

// hasWord reports a name that stands alone.
func hasWord(source []byte, name string) bool {
	return places(source, name, func(at int) bool {
		end := at + len(name)
		left, right := at > 0 && wordByte(source[at-1]), end < len(source) && wordByte(source[end])
		return left != wordByte(name[0]) && right != wordByte(name[len(name)-1])
	})
}

// windowNames finds the files that may use a name of window: window.api,
// (window as any).api, { api } = window, and api.x where the name stands
// alone.
type windowNames struct {
	names       []string
	given, left *regexp.Regexp
}

// How far from a name of window `window` may stand: 60 or 80 characters of up
// to four bytes, and what is around them.
const farLeft, farRight = 60*4 + 40, 80*4 + 8

const (
	givenWindow = `\b(?:window|globalThis|self)\b[^;]{0,60}?[^\w$]NAME(?:[^\w$]|$)`
	aloneWindow = `(?:^|[^\w$.'"/@-])NAME\s*[?!]?\.\s*[\w$]`
	leftWindow  = `(?:^|[^\w$])NAME(?:[^\w$;][^;]{0,80})?=\s*(?:window|globalThis)\b`
)

// windowPattern is the whole search as one pattern, for the text of a file
// that changes later (memo.Patterns).
func windowPattern(names []string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(givenWindow+"|"+aloneWindow+"|"+leftWindow, "NAME", anyOf(names)))
}

func anyOf(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = regexp.QuoteMeta(n)
	}
	return "(?:" + strings.Join(out, "|") + ")"
}

func newWindowNames(names []string) *windowNames {
	of := func(pattern string) *regexp.Regexp {
		return regexp.MustCompile(strings.ReplaceAll(pattern, "NAME", anyOf(names)))
	}
	return &windowNames{names: names, given: of(givenWindow), left: of(leftWindow)}
}

func (w *windowNames) in(source []byte) bool {
	hasWindow := false
	for _, word := range []string{"window", "globalThis", "self"} {
		hasWindow = hasWindow || bytes.Contains(source, []byte(word))
	}
	for _, name := range w.names {
		if places(source, name, func(at int) bool {
			end := at + len(name)
			if at > 0 && (wordByte(source[at-1]) || source[at-1] == '$') {
				return false
			}
			if at == 0 || strings.IndexByte(`.'"/@-`, source[at-1]) < 0 {
				i := after(source, end)
				if i < len(source) && (source[i] == '?' || source[i] == '!') {
					i++
				}
				if i < len(source) && source[i] == '.' {
					if i = after(source, i+1); i < len(source) && (wordByte(source[i]) || source[i] == '$') {
						return true
					}
				}
			}
			if !hasWindow || end < len(source) && (wordByte(source[end]) || source[end] == '$') {
				return false
			}
			from := max(0, at-farLeft)
			if w.given.Match(source[from:min(len(source), end+4)]) {
				return true
			}
			to := min(len(source), end+farRight)
			for to < len(source) && (spaceByte(source[to-1]) || source[to-1] == '=') {
				to++
			}
			to = min(len(source), to+12)
			return bytes.IndexByte(source[end:to], '=') >= 0 && w.left.Match(source[max(0, at-4):to])
		}) {
			return true
		}
	}
	return false
}
