package routes

import (
	"regexp"
	"strings"
)

// This file decides a Spring Security expression for a request without a
// login (rows LC-15 and LC-16 of docs/contract/claims/login-checks.md).

// springTruth is what an expression is for a visitor.
type springTruth int

const (
	springUnknown springTruth = iota
	springFalse
	springTrue
)

// springDecision is a decided expression: beans are the calls of the
// application's own beans it rests on, taken as false.
type springDecision struct {
	value springTruth
	beans []springBeanCall
}

type springBeanCall struct{ bean, method string }

var springToken = regexp.MustCompile(`^\s*(?:(&&|\|\||!|\(|\)|,)|@([A-Za-z_][\w.]*?)\.(\w+)\s*\(|([A-Za-z_][\w.]*)(\s*\()?|('(?:[^']|'')*')|(\S))`)

// springExpression parses `or`, `and`, `!`, parentheses and calls; any
// other form makes its part unknown.
func springExpression(text string) springDecision {
	p := &springParser{text: text}
	d := p.or(0)
	if strings.TrimSpace(p.text) != "" {
		return springDecision{}
	}
	return d
}

type springParser struct{ text string }

func (p *springParser) word(words ...string) bool {
	m := springToken.FindStringSubmatchIndex(p.text)
	if m == nil {
		return false
	}
	token := strings.ToLower(strings.TrimSpace(p.text[m[0]:m[1]]))
	for _, w := range words {
		if token == w {
			p.text = p.text[m[1]:]
			return true
		}
	}
	return false
}

func (p *springParser) or(depth int) springDecision {
	d := p.and(depth)
	for p.word("or", "||") {
		e := p.and(depth)
		switch {
		case d.value == springTrue || e.value == springTrue:
			d = springDecision{value: springTrue}
		case d.value == springFalse && e.value == springFalse:
			d.beans = append(d.beans, e.beans...)
		default:
			d = springDecision{}
		}
	}
	return d
}

func (p *springParser) and(depth int) springDecision {
	d := p.unary(depth)
	for p.word("and", "&&") {
		e := p.unary(depth)
		switch {
		case d.value == springFalse && len(d.beans) == 0:
		case e.value == springFalse && (len(e.beans) == 0 || d.value != springFalse):
			d = e
		case d.value == springFalse:
		case d.value == springTrue && e.value == springTrue:
		default:
			d = springDecision{}
		}
	}
	return d
}

func (p *springParser) unary(depth int) springDecision {
	if depth > 32 {
		p.text = "?"
		return springDecision{}
	}
	if p.word("!", "not") {
		d := p.unary(depth + 1)
		if len(d.beans) > 0 {
			return springDecision{}
		}
		return springDecision{value: map[springTruth]springTruth{springFalse: springTrue, springTrue: springFalse}[d.value]}
	}
	if p.word("(") {
		d := p.or(depth + 1)
		if !p.word(")") {
			p.text = "?"
		}
		return d
	}
	m := springToken.FindStringSubmatch(p.text)
	if m == nil {
		return springDecision{}
	}
	p.text = p.text[len(m[0]):]
	d := springDecision{}
	switch {
	case m[2] != "":
		p.arguments()
		d = springDecision{value: springFalse, beans: []springBeanCall{{m[2], m[3]}}}
	case m[4] != "":
		args := ""
		if m[5] != "" {
			args = p.arguments()
		}
		switch m[4] {
		case "hasRole", "hasAnyRole", "hasAuthority", "hasAnyAuthority", "hasAllRoles", "hasAllAuthorities":
			if m[5] != "" && !strings.Contains(strings.ToUpper(args), "ANONYMOUS") && !strings.ContainsAny(args, "#{}") {
				d.value = springFalse
			}
		case "isAuthenticated", "isFullyAuthenticated", "isRememberMe", "denyAll", "false":
			d.value = springFalse
			if m[4] == "denyAll" {
				d.value = springUnknown // nobody passes: no login check
			}
		case "permitAll", "isAnonymous", "true":
			d.value = springTrue
		}
	}
	// A comparison or a call on the result: not read.
	if next := strings.TrimSpace(p.text); next != "" && !strings.HasPrefix(next, ")") && !strings.HasPrefix(next, ",") {
		if low := strings.ToLower(next); !strings.HasPrefix(low, "or ") && !strings.HasPrefix(low, "and ") && !strings.HasPrefix(low, "||") && !strings.HasPrefix(low, "&&") && !strings.HasPrefix(low, "or(") && !strings.HasPrefix(low, "and(") {
			p.skip()
			return springDecision{}
		}
	}
	return d
}

// skip passes over an unread comparison up to the next and, or, or closing
// parenthesis.
func (p *springParser) skip() {
	for {
		next := strings.TrimSpace(p.text)
		low := strings.ToLower(next)
		if next == "" || next[0] == ')' || strings.HasPrefix(low, "or ") || strings.HasPrefix(low, "and ") || strings.HasPrefix(low, "||") || strings.HasPrefix(low, "&&") {
			return
		}
		m := springToken.FindStringSubmatch(p.text)
		if m == nil {
			p.text = ""
			return
		}
		p.text = p.text[len(m[0]):]
		if m[1] == "(" || m[2] != "" || m[5] != "" {
			p.arguments()
		}
	}
}

// arguments passes over a call's arguments and gives their text.
func (p *springParser) arguments() string {
	depth, quote := 1, false
	for i := 0; i < len(p.text); i++ {
		switch c := p.text[i]; {
		case c == '\'':
			quote = !quote
		case quote:
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth == 0 {
				args := p.text[:i]
				p.text = p.text[i+1:]
				return args
			}
		}
	}
	p.text = "?"
	return ""
}
