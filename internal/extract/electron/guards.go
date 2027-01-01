package electron

import (
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// guard is a condition on the way to a call: the call runs when cond is want.
type guard struct {
	u    *unit
	cond *parse.Node
	want bool
	// as and env read a condition inside a function that is called first and
	// throws: the name of its parameter there.
	as  string
	env *env
	// exits are the statements behind an `if` that leaves.
	exits []*parse.Node
	// body is what stands under the condition with the call.
	body *parse.Node
	// first marks a call that may throw before.
	first bool
	// throws marks an `if` that ends in an error: the app is not meant to go
	// that way.
	throws bool
	// branch is the case that holds the call when cond is a switch.
	branch *parse.Node
}

// leaves reports a statement after which nothing else of its block runs.
func leaves(n *parse.Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "return_statement", "throw_statement", "continue_statement", "break_statement":
		return true
	case "statement_block":
		list := children(n)
		return len(list) > 0 && leaves(list[len(list)-1])
	case "else_clause":
		list := children(n)
		return len(list) == 1 && leaves(list[0])
	case "if_statement":
		return n.Fields["alternative"] != nil && leaves(n.Fields["consequence"]) && leaves(n.Fields["alternative"])
	}
	return false
}

func throws(n *parse.Node) bool {
	for n != nil && (n.Kind == "statement_block" || n.Kind == "else_clause") {
		list := children(n)
		if len(list) == 0 {
			return false
		}
		n = list[len(list)-1]
	}
	return n != nil && n.Kind == "throw_statement"
}

// guards are the conditions between a call and the node until around it, nil
// for the whole file.
func (l *linker) guards(u *unit, n, until *parse.Node) []guard {
	var out []guard
	for x, p := n, u.parents[n]; p != nil && x != until; x, p = p, u.parents[p] {
		switch p.Kind {
		case "if_statement", "ternary_expression":
			if x == p.Fields["consequence"] {
				out = append(out, guard{u: u, cond: p.Fields["condition"], want: true, body: x})
			} else if x == p.Fields["alternative"] {
				out = append(out, guard{u: u, cond: p.Fields["condition"], body: x})
			}
		case "binary_expression":
			if x == p.Fields["right"] && (hasToken(p, "&&") || hasToken(p, "||")) {
				out = append(out, guard{u: u, cond: p.Fields["left"], want: hasToken(p, "&&"), body: x})
			}
		case "switch_case", "switch_default":
			out = append(out, guard{u: u, cond: u.parents[u.parents[p]], branch: p, want: true, body: x})
		case "while_statement", "catch_clause":
			out = append(out, guard{u: u, cond: p, want: true, body: x})
		case "statement_block", "program":
			list := children(p)
			for i, s := range list {
				if s == x {
					break
				}
				switch s.Kind {
				case "if_statement":
					yes, no := leaves(s.Fields["consequence"]), leaves(s.Fields["alternative"])
					if yes != no {
						out = append(out, guard{u: u, cond: s.Fields["condition"], want: no, exits: list[i+1:], throws: throws(s.Fields["consequence"]) || throws(s.Fields["alternative"])})
					}
				case "expression_statement":
					if c := plain(children(s)[0]); c != nil {
						if c.Kind == "await_expression" && len(children(c)) == 1 {
							c = plain(children(c)[0])
						}
						if c.Kind == "call_expression" {
							out = append(out, l.throwing(u, c)...)
						}
					}
				}
			}
		}
	}
	return out
}

// throwing are the conditions of a function of the project that is called
// first and may throw: `check(channel)`.
func (l *linker) throwing(u *unit, call *parse.Node) []guard {
	args := argumentsOf(call)
	if len(args) == 0 {
		return nil
	}
	var out []guard
	for _, f := range l.read(u, calleeOf(call), nil) {
		fu, fn := l.node(f.at)
		if f.kind != function || fn == nil || !strings.Contains(fn.Text, "throw") {
			continue
		}
		as := onlyParameter(fn)
		read := false
		if as != "" && len(args) == 1 {
			for _, s := range children(fn.Fields["body"]) {
				if s.Kind == "if_statement" && s.Fields["alternative"] == nil && leaves(s.Fields["consequence"]) && strings.Contains(s.Fields["consequence"].Text, "throw") {
					read = true
					out = append(out, guard{u: fu, cond: s.Fields["condition"], as: as, env: f.env, body: args[0], first: true})
				}
			}
		}
		if !read {
			out = append(out, guard{u: u, cond: call, want: true, body: call, first: true})
		}
	}
	return out
}

// once reports a condition that only keeps code from running twice:
// `if (started) return; started = true` with a flag that starts empty and is
// set nowhere else, or `if (names.has(x)) return; names.add(x)`.
func (l *linker) once(g guard) bool {
	c := plain(g.cond)
	if c == nil {
		return false
	}
	want := g.want
	for c.Kind == "unary_expression" && hasToken(c, "!") {
		c, want = plain(c.Fields["argument"]), !want
		if c == nil {
			return false
		}
	}
	if want {
		return false
	}
	var word *regexp.Regexp
	switch c.Kind {
	case "identifier", "member_expression":
		if !g.u.onlySet(c) {
			return false
		}
		word = regexp.MustCompile(`(?:^|[^\w$.])` + regexp.QuoteMeta(c.Text) + `\s*=\s*(?:true|1\b)`)
	case "call_expression":
		f := calleeOf(c)
		if f == nil || f.Kind != "member_expression" || nameOf(f) != "has" && nameOf(f) != "includes" {
			return false
		}
		word = regexp.MustCompile(regexp.QuoteMeta(f.Fields["object"].Text) + `\s*\.\s*(?:add|set|push)\(`)
	default:
		return false
	}
	after := g.exits
	if g.body != nil {
		after = []*parse.Node{g.body}
	}
	return slices.ContainsFunc(after, func(n *parse.Node) bool { return word.MatchString(n.Text) })
}

// onlySet reports a flag that starts empty and is set to true in one place.
func (u *unit) onlySet(flag *parse.Node) bool {
	var first *parse.Node
	scope := u.root
	switch {
	case flag.Kind == "identifier":
		d := u.lookup(flag, flag.Text)
		if d == nil || d.kind != declVariable || len(d.path) > 0 {
			return false
		}
		first = plain(d.value)
	case flag.Fields["object"].Kind == "this":
		for c := u.parents[flag]; c != nil && first == nil; c = u.parents[c] {
			for _, m := range children(c.Fields["body"]) {
				if (m.Kind == "public_field_definition" || m.Kind == "field_definition") && memberKey(m) == nameOf(flag) {
					scope = c
					if first = plain(m.Fields["value"]); first == nil {
						first = m
					}
				}
			}
		}
		if first == nil {
			return false
		}
	default:
		return false
	}
	if first != nil && first.Text != "false" && first.Text != "undefined" && first.Text != "null" && first.Fields["value"] == nil && !strings.HasSuffix(first.Kind, "field_definition") {
		return false
	}
	sets := regexp.MustCompile(`(?:^|[^\w$.])` + regexp.QuoteMeta(flag.Text) + `\s*(?:\?\?|\|\||&&|[-+*/|&])?=(?:[^=>]|$)`)
	n := len(sets.FindAllStringIndex(scope.Text, -1))
	if first != nil && flag.Kind == "identifier" {
		// Its declaration is one of them.
		n--
	}
	return n == 1
}

// mentions reports that a condition names one of the names, itself or
// through a constant.
func (g guard) mentions(name string) bool {
	word := regexp.MustCompile(`(?:^|[^\w$.])` + regexp.QuoteMeta(name) + `(?:[^\w$]|$)`)
	var visit func(n *parse.Node, depth int) bool
	visit = func(n *parse.Node, depth int) bool {
		if n == nil || depth > 3 {
			return false
		}
		if word.MatchString(n.Text) {
			return true
		}
		var names func(*parse.Node) bool
		names = func(x *parse.Node) bool {
			if x.Kind == "identifier" {
				if d := g.u.lookup(x, x.Text); d != nil && d.kind == declVariable && d.value != nil && g.u.function(d.node) != nil && !isFunction(plain(d.value)) {
					return visit(d.value, depth+1)
				}
			}
			return slices.ContainsFunc(x.Children, names)
		}
		return names(n)
	}
	if g.as != "" {
		return word.MatchString(g.body.Text)
	}
	if g.branch != nil {
		return visit(g.cond.Fields["value"], 0)
	}
	return visit(g.cond, 0)
}

// check is one step on the way from a call of Electron to the channel: from is
// the call, stop the function or loop that gives the channel's name.
type check struct {
	from, stop loc
	need       value
}

type verdict int

const (
	passes verdict = iota
	refuses
	unsure
)

// names are the texts by which the code inside a function or loop calls what
// a check asks for, with what reads the values of each.
func (l *linker) checkNames(c check, e *env) map[string]func() []value {
	u, n := l.node(c.stop)
	if n == nil {
		return nil
	}
	loop := c.need.kind == turn
	if loop && n.Kind == "call_expression" {
		if args := argumentsOf(n); len(args) > 0 {
			n = plain(args[0])
		}
	}
	out := map[string]func() []value{}
	for name, d := range u.scope(n) {
		if d.kind != declParameter && d.kind != declLoop {
			continue
		}
		var more []string
		if !loop {
			if d.index != c.need.index || len(d.path) > len(c.need.path) || !slices.Equal(d.path, c.need.path[:len(d.path)]) {
				continue
			}
			more = c.need.path[len(d.path):]
		} else if d.kind == declParameter && d.index != 0 {
			continue
		}
		out[strings.Join(append([]string{name}, more...), ".")] = func() []value {
			l.steps = 0
			return l.follow(l.declared(u, d, e, 0), more, 0)
		}
	}
	return out
}

// allowed reads the conditions about the channel, or the element of the loop,
// between a call and what gives it.
func (l *linker) allowed(c check, e *env) (verdict, loc) {
	u, n := l.node(c.from)
	_, stop := l.node(c.stop)
	if n == nil || stop == nil || c.from.file != c.stop.file || !u.inside(n, stop) {
		return passes, loc{}
	}
	out, at := passes, loc{}
	guards := l.guards(u, n, stop)
	if len(guards) == 0 {
		return out, at
	}
	names := l.checkNames(c, e)
	for _, g := range guards {
		if l.once(g) {
			continue
		}
		for name, values := range names {
			if !g.mentions(name) {
				continue
			}
			switch yes, ok := l.answers(g, name, values(), e); {
			case ok && yes == g.want:
			case ok:
				return refuses, g.u.at(g.cond)
			default:
				out, at = unsure, g.u.at(g.cond)
			}
		}
	}
	return out, at
}

// passed are the conditions between a call and what gives its channel that
// were read and let the channel through.
func (l *linker) passed(c check, e *env) []loc {
	u, n := l.node(c.from)
	_, stop := l.node(c.stop)
	if n == nil || stop == nil || c.from.file != c.stop.file || !u.inside(n, stop) {
		return nil
	}
	var out []loc
	names := l.checkNames(c, e)
	for _, g := range l.guards(u, n, stop) {
		for name, values := range names {
			if !g.mentions(name) {
				continue
			}
			if yes, ok := l.answers(g, name, values(), e); ok && yes == g.want {
				out = append(out, g.u.at(g.cond))
			}
		}
	}
	return out
}

// answers reads a condition for the values a name has.
func (l *linker) answers(g guard, name string, values []value, e *env) (yes, ok bool) {
	if g.as != "" {
		name, e = g.as, g.env
	}
	if len(values) == 0 {
		return false, false
	}
	for i, v := range values {
		l.steps = 0
		var one, known bool
		if g.branch != nil {
			one, known = l.branches(g, name, v)
		} else if v.kind == text {
			one, known = l.accepts(g.u, g.cond, name, v.text, e, 0)
		}
		if !known && g.branch == nil {
			one, known = truth(g.cond, name, v)
		}
		if !known || i > 0 && one != yes {
			return false, false
		}
		yes = one
	}
	return yes, true
}

// branches reads `switch (x) { case "a": ... }` for a text: whether it comes
// to the branch of the guard, itself or from a case above that does not leave.
func (l *linker) branches(g guard, name string, v value) (yes, ok bool) {
	of := plain(g.cond.Fields["value"])
	if v.kind != text || of == nil || of.Text != name {
		return false, false
	}
	list := children(g.cond.Fields["body"])
	start := -1
	for i, c := range list {
		if c.Kind != "switch_case" {
			if c.Kind == "switch_default" && start < 0 {
				start = i
			}
			continue
		}
		got := l.fresh(g.u, c.Fields["value"])
		if len(got) != 1 || got[0].kind != text {
			return false, false
		}
		if got[0].text == v.text {
			start = i
			break
		}
	}
	for i := start; i >= 0 && i < len(list); i++ {
		if list[i] == g.branch {
			return true, true
		}
		if inner := children(list[i]); len(inner) > 0 && leaves(inner[len(inner)-1]) {
			break
		}
	}
	return false, true
}

// truth reads `x`, `!x` and `typeof x === "function"`.
func truth(n *parse.Node, name string, v value) (yes, ok bool) {
	n = plain(n)
	if n == nil || v.kind == unknown || v.kind == parameter || v.kind == turn || v.kind == global {
		return false, false
	}
	switch {
	case n.Text == name:
		return v.kind != absent && (v.kind != text || v.text != ""), true
	case n.Kind == "unary_expression" && hasToken(n, "!"):
		yes, ok = truth(n.Fields["argument"], name, v)
		return !yes, ok
	case n.Kind == "binary_expression" && v.kind == function:
		left, right := plain(n.Fields["left"]), plain(n.Fields["right"])
		if kind, isText := literal(right); isText && left != nil && strings.Join(strings.Fields(left.Text), " ") == "typeof "+name {
			if hasToken(n, "===") || hasToken(n, "==") {
				return kind == "function", true
			}
			if hasToken(n, "!==") || hasToken(n, "!=") {
				return kind != "function", true
			}
		}
	}
	return false, false
}

// condition finds one that a registration stands under and that names nothing
// the checks have read (row EL-L10).
func (l *linker) condition(froms []loc, checks []check, e *env) (loc, bool) {
	names := map[loc][]string{}
	for _, c := range checks {
		for name := range l.checkNames(c, e) {
			names[c.from] = append(names[c.from], name)
		}
	}
	for _, from := range froms {
		u, n := l.node(from)
		if n == nil {
			continue
		}
		until := u.function(n)
		for until != nil && turning(u, until) {
			until = u.function(until)
		}
		for _, g := range l.guards(u, n, until) {
			if l.once(g) || g.first || g.throws || g.cond == nil {
				continue
			}
			if slices.ContainsFunc(names[from], g.mentions) {
				continue
			}
			return u.at(g.cond), true
		}
	}
	return loc{}, false
}

// turning reports the function given to forEach or map.
func turning(u *unit, fn *parse.Node) bool {
	args := u.parents[fn]
	if args == nil || args.Kind != "arguments" {
		return false
	}
	c := calleeOf(u.parents[args])
	return c != nil && c.Kind == "member_expression" && (nameOf(c) == "forEach" || nameOf(c) == "map")
}

// exclusive reports two places of one file of which only one runs: the
// branches of an `if` or `? :`, or code behind an `if` that leaves.
func (l *linker) exclusive(a, b loc) bool {
	if a.file != b.file {
		return false
	}
	if a.start > b.start {
		a, b = b, a
	}
	u, x := l.node(a)
	_, y := l.node(b)
	if x == nil || y == nil {
		return false
	}
	for p := u.parents[x]; p != nil; x, p = p, u.parents[p] {
		inside := u.inside(y, p)
		switch p.Kind {
		case "if_statement", "ternary_expression":
			if inside {
				return x == p.Fields["consequence"] && u.inside(y, p.Fields["alternative"])
			}
			if x == p.Fields["consequence"] && leaves(x) {
				if o := u.parents[p]; u.inside(y, o) && (o.Kind == "statement_block" || o.Kind == "program") {
					return true
				}
			}
		case "switch_case":
			if !inside && u.inside(y, u.parents[p]) {
				return true
			}
		}
		if inside {
			return false
		}
	}
	return false
}

// sending reads the conditions about a function's parameters between a call
// inside it and its start, under the arguments that e gives: whether the call
// runs, and whether an unread condition chooses it by a text.
func (l *linker) sending(from, fn loc, e *env) (runs, chosen bool) {
	u, n := l.node(from)
	_, f := l.node(fn)
	if n == nil || f == nil || from.file != fn.file || !u.inside(n, f) {
		return true, false
	}
	runs = true
	names := map[string][]value{}
	for name, d := range u.scope(f) {
		if d.kind == declParameter {
			l.steps = 0
			names[name] = l.declared(u, d, e, 0)
		}
	}
	for _, g := range l.guards(u, n, f) {
		for name, values := range names {
			if !g.mentions(name) {
				continue
			}
			if yes, ok := l.answers(g, name, values, e); ok {
				runs = runs && yes == g.want
			} else if picks.MatchString(g.cond.Text) {
				chosen = true
			}
		}
	}
	return runs, chosen
}

var picks = regexp.MustCompile("[=!]==?\\s*[\"'`]|[\"'`]\\s*[=!]==?|\\.(?:has|includes)\\(|^case\\b")
