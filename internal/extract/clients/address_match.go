package clients

import (
	"regexp"
	regexpsyntax "regexp/syntax"
	"strings"
)

// Which addresses a condition of a request interceptor can hold for (row
// IW-3 of docs/extract/clients.md). An address is a template: written text
// and values that are not read. A value stands for one path segment, as in
// the templates routes are matched with; a leading one, which may be a base
// address, for any text.

type answer int

// maxMatchSteps bounds the walks of all conditions of one link.
const maxMatchSteps = 20_000_000

const (
	never answer = iota
	always
	unknownAnswer
)

func (a answer) not() answer {
	switch a {
	case never:
		return always
	case always:
		return never
	}
	return unknownAnswer
}

// addressTest is one condition on the address `p.url`: kind is "match" (a
// regular expression with its flags), "includes", "starts" or "ends" (a
// text), or "unknown" for anything else.
type addressTest struct {
	kind, text, flags string
	negated           bool
	// at is the number of writes of the interceptor before the address was
	// as the condition reads it.
	at int
}

// holds decides the test for an address.
// steps counts the work over a link; past maxMatchSteps nothing is decided.
func (t addressTest) holds(pieces []piece, steps *int) answer {
	out := unknownAnswer
	switch t.kind {
	case "match":
		out = matchAnswer(t.text, t.flags, pieces, steps)
	case "includes":
		out = matchAnswer(regexp.QuoteMeta(t.text), "", pieces, steps)
	case "starts":
		out = matchAnswer(`\A`+regexp.QuoteMeta(t.text), "", pieces, steps)
		if len(pieces) > 0 && pieces[0].literal {
			lead := leadingText(pieces)
			if strings.HasPrefix(lead, t.text) {
				out = always
			}
		}
	case "ends":
		out = matchAnswer(regexp.QuoteMeta(t.text)+`\z`, "", pieces, steps)
	}
	if t.negated {
		out = out.not()
	}
	return out
}

func leadingText(pieces []piece) string {
	text := ""
	for _, p := range pieces {
		if !p.literal {
			break
		}
		text += p.text
	}
	return text
}

// matchAnswer reports whether a JavaScript regular expression matches an
// address somewhere: decided by running it when the whole address is
// written; otherwise never when no value of the unread parts can match, and
// unknown when one can, or when Go does not read the expression.
func matchAnswer(pattern, flags string, pieces []piece, steps *int) answer {
	if *steps += len(pattern) + len(pieces); *steps > maxMatchSteps {
		return unknownAnswer
	}
	prefix := ""
	for _, f := range flags {
		switch f {
		case 'i', 's', 'm':
			prefix += string(f)
		case 'g', 'u', 'd', 'v':
		default:
			return unknownAnswer
		}
	}
	if prefix != "" {
		pattern = "(?" + prefix + ")" + pattern
	}
	if allLiteral(pieces) {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return unknownAnswer
		}
		text := leadingText(pieces)
		for _, c := range text {
			if c > 126 {
				return unknownAnswer
			}
		}
		if re.MatchString(text) {
			return always
		}
		return never
	}
	parsed, err := regexpsyntax.Parse(pattern, regexpsyntax.Perl)
	if err != nil {
		return unknownAnswer
	}
	program, err := regexpsyntax.Compile(parsed.Simplify())
	if err != nil || mayMatch(program, pieces, steps) {
		return unknownAnswer
	}
	return never
}

// addressItem is one written character, or a value that is not read.
type addressItem struct {
	char rune
	free bool
	// any marks a leading value: it may hold slashes.
	any bool
}

// mayMatch walks the expression's program and the address together: every
// pair of a place in the address and an instruction that can be reached. An
// assertion that is not decided counts as holding.
func mayMatch(program *regexpsyntax.Prog, pieces []piece, steps *int) bool {
	var items []addressItem
	for i, p := range pieces {
		if !p.literal {
			items = append(items, addressItem{free: true, any: i == 0})
			continue
		}
		for _, c := range p.text {
			items = append(items, addressItem{char: c})
		}
	}
	onlyFree := func(list []addressItem) bool {
		for _, i := range list {
			if !i.free {
				return false
			}
		}
		return true
	}
	type state struct {
		item int
		pc   uint32
	}
	seen := map[state]bool{}
	var pending []state
	add := func(item int, pc uint32) {
		if s := (state{item, pc}); !seen[s] {
			seen[s] = true
			pending = append(pending, s)
		}
	}
	for i := 0; i <= len(items); i++ {
		add(i, uint32(program.Start))
	}
	for len(pending) > 0 {
		s := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if *steps++; *steps > maxMatchSteps {
			return true
		}
		if s.item < len(items) && items[s.item].free {
			// The value may be empty.
			add(s.item+1, s.pc)
		}
		in := program.Inst[s.pc]
		switch in.Op {
		case regexpsyntax.InstMatch:
			return true
		case regexpsyntax.InstFail:
		case regexpsyntax.InstAlt, regexpsyntax.InstAltMatch:
			add(s.item, in.Out)
			add(s.item, in.Arg)
		case regexpsyntax.InstCapture, regexpsyntax.InstNop:
			add(s.item, in.Out)
		case regexpsyntax.InstEmptyWidth:
			op := regexpsyntax.EmptyOp(in.Arg)
			if op&regexpsyntax.EmptyBeginText != 0 && !onlyFree(items[:s.item]) || op&regexpsyntax.EmptyEndText != 0 && !onlyFree(items[s.item:]) {
				continue
			}
			add(s.item, in.Out)
		default:
			if s.item == len(items) {
				continue
			}
			item := items[s.item]
			if item.free {
				if item.any || matchesSegment(in) {
					add(s.item, in.Out)
				}
				continue
			}
			if in.MatchRune(item.char) {
				add(s.item+1, in.Out)
			}
		}
	}
	return false
}

// matchesSegment reports whether the instruction matches a character a
// path segment may hold.
func matchesSegment(in regexpsyntax.Inst) bool {
	for c := rune(0x21); c < 0x7f; c++ {
		if c != '/' && c != '?' && c != '#' && in.MatchRune(c) {
			return true
		}
	}
	return in.MatchRune(' ') || in.MatchRune('é')
}
