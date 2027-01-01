package typescript

import (
	"regexp"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// promises says for every call in a function whether its promise is awaited
// (row LC-51): a call of an async function that nothing waits for refuses no
// request, and its value is a promise, which is always there.
type promises struct {
	calls map[*parse.Node]int
	// used are the places a name is used in, as bits of 1<<mode.
	used map[string]int
	// known is set once used is complete.
	known bool
	// guarded is set in the body of a try: a promise that is returned there is
	// awaited outside of it, so its catch gets no error.
	guarded bool
	// taken are the names whose promise is awaited before anything else can
	// happen to it, by the statement that gives it to them.
	taken map[*parse.Node]map[string]bool
	// at is the statement that is walked.
	at *parse.Node
}

// passesOn are the functions of Promise that hand on every error of their
// arguments. race and any may go on without one.
var passesOn = map[string]bool{"Promise.all": true, "Promise.resolve": true}

func readPromises(fn *parse.Node) map[*parse.Node]int {
	p := &promises{calls: map[*parse.Node]int{}, used: map[string]int{}, taken: map[*parse.Node]map[string]bool{}}
	p.function(fn)
	p.known = true
	p.function(fn)
	return p.calls
}

func (p *promises) function(n *parse.Node) {
	outer := p.guarded
	p.guarded = false
	defer func() { p.guarded = outer }()
	if ps := n.Fields["parameters"]; ps != nil {
		p.children(ps, facts.LoginLoose)
	}
	body := n.Fields["body"]
	if body == nil {
		return
	}
	if body.Kind == "statement_block" {
		p.walk(body, facts.LoginLoose)
		return
	}
	p.walk(body, facts.LoginHanded)
}

func (p *promises) children(n *parse.Node, mode int) {
	for _, ch := range n.Children {
		p.walk(ch, mode)
	}
}

// name is the mode of what the statement at gives a name. The forms that count as
// awaited are a closed list: the promise is awaited by a later statement of the
// same block, and those between them only take further values. Everything else
// that is done with it is not known.
func (p *promises) name(at *parse.Node, name string) int {
	const loose, handed = 1 << facts.LoginLoose, 1 << facts.LoginHanded
	switch used := p.used[name]; {
	case !p.known:
		return facts.LoginGiven
	case p.taken[at][name]:
		if used == handed {
			return facts.LoginHanded
		}
		return facts.LoginAwaited
	case used == 0 || used == loose:
		return facts.LoginLoose
	}
	return facts.LoginGiven
}

// block looks for the names of its statements whose promise is awaited in time.
func (p *promises) block(list []*parse.Node) {
	for i, s := range list {
		for _, name := range givenNames(s) {
			for _, next := range list[i+1:] {
				if !mentionsName(next, name) {
					if quietStatement(next) {
						continue
					}
					break
				}
				again, ok := awaitsName(next, name)
				const awaited = 1 << facts.LoginAwaited
				if ok && (again || p.used[name] == awaited || p.used[name] == 1<<facts.LoginHanded && next.Kind == "return_statement" && !p.guarded) {
					if p.taken[s] == nil {
						p.taken[s] = map[string]bool{}
					}
					p.taken[s][name] = true
				}
				break
			}
		}
	}
}

// givenNames are the names that a statement gives a value.
func givenNames(s *parse.Node) []string {
	var out []string
	switch s.Kind {
	case "lexical_declaration", "variable_declaration":
		for _, d := range s.Children {
			if n := d.Fields["name"]; d.Kind == "variable_declarator" && n != nil && n.Kind == "identifier" && d.Fields["value"] != nil {
				out = append(out, n.Text)
			}
		}
	case "expression_statement":
		if a := firstNamedNode(s); a != nil && a.Kind == "assignment_expression" {
			if n := a.Fields["left"]; n != nil && n.Kind == "identifier" {
				out = append(out, n.Text)
			}
		}
	}
	return out
}

func mentionsName(n *parse.Node, name string) bool {
	if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier") && n.Text == name {
		return true
	}
	for _, ch := range n.Children {
		if mentionsName(ch, name) {
			return true
		}
	}
	return false
}

// answersWord matches code that may answer the request or pass it on.
var answersWord = regexp.MustCompile(`\b(?:next|res|response|reply|resolve|ctx|c|h)\s*(?:\.|\()`)

// quietStatement reports a statement that takes further values and does nothing
// else that a request notices.
func quietStatement(s *parse.Node) bool {
	switch s.Kind {
	case "comment", "empty_statement":
		return true
	case "lexical_declaration", "variable_declaration":
		return !answersWord.MatchString(s.Text)
	case "expression_statement":
		x := firstNamedNode(s)
		return x != nil && (x.Kind == "await_expression" || x.Kind == "assignment_expression") && !answersWord.MatchString(s.Text)
	}
	return false
}

// awaitsName reports a statement that first of all awaits the name, or
// Promise.all of it, or returns it. again says that it gives the name the result:
// what stands behind it uses that.
func awaitsName(s *parse.Node, name string) (again, ok bool) {
	is := func(n *parse.Node) bool { return n != nil && n.Kind == "identifier" && n.Text == name }
	if s.Kind == "expression_statement" {
		if a := firstNamedNode(s); a != nil && a.Kind == "assignment_expression" && is(a.Fields["left"]) {
			w := a.Fields["right"]
			return true, w != nil && w.Kind == "await_expression" && is(firstNamedNode(w))
		}
	}
	if s.Kind == "return_statement" && is(firstNamedNode(s)) {
		return false, true
	}
	var find func(n *parse.Node) bool
	find = func(n *parse.Node) bool {
		switch {
		case n == nil || n.Kind == "statement_block" || n.Kind == "try_statement" || shapeFunctionKinds[n.Kind]:
			return false
		case n.Kind == "await_expression":
			x := firstNamedNode(n)
			if is(x) {
				return true
			}
			if x != nil && x.Kind == "call_expression" && text(x.Fields["function"]) == "Promise.all" {
				for _, a := range x.Fields["arguments"].Children {
					if is(a) {
						return true
					}
				}
			}
		}
		for _, ch := range n.Children {
			if find(ch) {
				return true
			}
		}
		return false
	}
	switch s.Kind {
	case "for_statement", "while_statement", "do_statement", "for_in_statement":
		return false, false
	case "if_statement":
		return false, find(s.Fields["condition"])
	}
	return false, find(s)
}

// statement walks a statement of a block, which names in it belong to.
func (p *promises) statement(s *parse.Node) {
	outer := p.at
	p.at = s
	p.walk(s, facts.LoginLoose)
	p.at = outer
}

// given walks what a name gets: the elements of a list go the way of the list.
func (p *promises) given(v *parse.Node, mode int) {
	if v != nil && v.Kind == "array" && mode == facts.LoginAwaited {
		p.children(v, mode)
		return
	}
	p.walk(v, mode)
}

func (p *promises) walk(n *parse.Node, mode int) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "identifier", "shorthand_property_identifier":
		if n.Kind != "identifier" {
			mode = facts.LoginGiven
		}
		if !p.known {
			p.used[n.Text] |= 1 << mode
		}
	case "arrow_function", "function_expression", "function", "function_declaration", "method_definition", "generator_function", "generator_function_declaration":
		p.function(n)
	case "await_expression", "yield_expression", "throw_statement":
		p.children(n, facts.LoginAwaited)
	case "return_statement":
		if p.guarded {
			p.children(n, facts.LoginGiven)
			return
		}
		p.children(n, facts.LoginHanded)
	case "statement_block":
		if !p.known {
			p.children(n, mode)
			return
		}
		p.block(n.Children)
		for _, s := range n.Children {
			p.statement(s)
		}
	case "try_statement":
		outer := p.guarded
		p.guarded = true
		p.walk(n.Fields["body"], facts.LoginLoose)
		p.guarded = outer
		p.walk(n.Fields["handler"], facts.LoginLoose)
		p.walk(n.Fields["finalizer"], facts.LoginLoose)
	case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "type_assertion":
		p.children(n, mode)
	case "ternary_expression":
		p.walk(n.Fields["condition"], facts.LoginLoose)
		p.walk(n.Fields["consequence"], mode)
		p.walk(n.Fields["alternative"], mode)
	case "binary_expression":
		switch loginOperator(n) {
		case "&&", "||", "??":
			left := facts.LoginLoose
			if mode == facts.LoginAwaited {
				left = mode
			}
			p.walk(n.Fields["left"], left)
			p.walk(n.Fields["right"], mode)
			return
		}
		p.children(n, facts.LoginLoose)
	case "sequence_expression":
		for i, ch := range n.Children {
			m := facts.LoginLoose
			if i == len(n.Children)-1 {
				m = mode
			}
			p.walk(ch, m)
		}
	case "variable_declarator":
		if v, name := n.Fields["value"], n.Fields["name"]; v != nil {
			m := facts.LoginLoose
			if name != nil && name.Kind == "identifier" {
				m = p.name(p.at, name.Text)
			}
			p.given(v, m)
		}
	case "assignment_expression":
		m := facts.LoginGiven
		if left := n.Fields["left"]; left != nil && left.Kind == "identifier" {
			m = p.name(p.at, left.Text)
		} else {
			p.walk(left, facts.LoginLoose)
		}
		p.given(n.Fields["right"], m)
	case "call_expression", "new_expression":
		if p.known && mode != facts.LoginAwaited {
			p.calls[n] = mode
		}
		fn := n.Fields["function"]
		if fn == nil {
			fn = n.Fields["constructor"]
		}
		if fn != nil && fn.Kind == "member_expression" {
			inner := facts.LoginLoose
			switch text(fn.Fields["property"]) {
			case "then", "catch", "finally":
				// The chain is what is awaited or not.
				inner = facts.LoginAwaited
			}
			p.walk(fn.Fields["object"], inner)
		} else {
			p.walk(fn, facts.LoginLoose)
		}
		args := n.Fields["arguments"]
		if args == nil {
			return
		}
		if !passesOn[text(fn)] {
			p.children(args, facts.LoginGiven)
			return
		}
		for _, a := range args.Children {
			if a.Kind == "array" {
				p.children(a, mode)
			} else {
				p.walk(a, mode)
			}
		}
	case "for_in_statement":
		m := facts.LoginLoose
		if hasToken(n, "await") {
			m = facts.LoginAwaited
		}
		p.walk(n.Fields["right"], m)
		p.walk(n.Fields["body"], facts.LoginLoose)
	case "array", "object", "pair", "spread_element", "jsx_expression", "jsx_attribute":
		p.children(n, facts.LoginGiven)
	case "type_annotation", "type_arguments", "type_parameters", "comment", "string", "number", "property_identifier":
	default:
		p.children(n, facts.LoginLoose)
	}
}

// loginAsync says how a function runs: its errors are those of a promise when it
// is async, and it may go on after its caller when it waits for something.
func loginAsync(n *parse.Node) int {
	if !hasToken(n, "async") || hasToken(n, "*") || n.Kind == "generator_function" || n.Kind == "generator_function_declaration" {
		return facts.LoginPlain
	}
	var waits func(*parse.Node) bool
	waits = func(m *parse.Node) bool {
		if m == nil {
			return false
		}
		if m.Kind == "await_expression" || m.Kind == "for_in_statement" && hasToken(m, "await") {
			return true
		}
		if shapeFunctionKinds[m.Kind] {
			return false
		}
		for _, ch := range m.Children {
			if waits(ch) {
				return true
			}
		}
		return false
	}
	if waits(n.Fields["body"]) {
		return facts.LoginWaits
	}
	return facts.LoginAsync
}
