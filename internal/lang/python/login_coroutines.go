package python

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// coroutines says for every call in a function whether its coroutine is awaited
// (row LC-51): a coroutine that nothing waits for never runs.
type coroutines struct {
	calls map[*parse.Node]int
	used  map[string]int
	known bool
	// guarded, taken and at are those of the TypeScript reader: the body of a try,
	// the names that are awaited in time, and the statement that is walked.
	guarded bool
	taken   map[*parse.Node]map[string]bool
	at      *parse.Node
}

// awaitsArguments are the functions that run the coroutines they are given.
func awaitsArguments(name string) (runs, passes bool) {
	switch name[strings.LastIndexByte(name, '.')+1:] {
	case "run", "run_until_complete", "async_to_sync", "run_coroutine_threadsafe":
		return true, false
	case "gather", "wait_for", "shield", "create_task", "ensure_future":
		return false, true
	}
	return false, false
}

func readCoroutines(fn *parse.Node) map[*parse.Node]int {
	c := &coroutines{calls: map[*parse.Node]int{}, used: map[string]int{}, taken: map[*parse.Node]map[string]bool{}}
	c.walk(fn.Fields["body"], facts.LoginLoose)
	c.known = true
	c.walk(fn.Fields["body"], facts.LoginLoose)
	return c.calls
}

func (c *coroutines) children(n *parse.Node, mode int) {
	if n == nil {
		return
	}
	for _, ch := range n.Children {
		c.walk(ch, mode)
	}
}

// name is the mode of what the current statement gives a name (row LC-51): awaited
// only when a later statement of the block awaits it before anything else happens.
func (c *coroutines) name(name string) int {
	const loose, handed = 1 << facts.LoginLoose, 1 << facts.LoginHanded
	switch used := c.used[name]; {
	case !c.known:
		return facts.LoginGiven
	case c.taken[c.at][name]:
		if used == handed {
			return facts.LoginHanded
		}
		return facts.LoginAwaited
	case used == 0 || used == loose:
		return facts.LoginLoose
	}
	return facts.LoginGiven
}

func (c *coroutines) block(list []*parse.Node) {
	for i, s := range list {
		a := assignmentOf(s)
		if a == nil || a.Fields["left"] == nil || a.Fields["left"].Kind != "identifier" {
			continue
		}
		name := identifier(a.Fields["left"].Text)
		for _, next := range list[i+1:] {
			if !mentionsName(next, name) {
				if quietStatement(next) {
					continue
				}
				break
			}
			again, ok := awaitsName(next, name)
			if ok && (again || c.used[name] == 1<<facts.LoginAwaited || c.used[name] == 1<<facts.LoginHanded && next.Kind == "return_statement" && !c.guarded) {
				c.taken[s] = map[string]bool{name: true}
			}
			break
		}
	}
}

func assignmentOf(s *parse.Node) *parse.Node {
	if s.Kind == "expression_statement" {
		s = firstNamed(s)
	}
	if s == nil || s.Kind != "assignment" {
		return nil
	}
	return s
}

func mentionsName(n *parse.Node, name string) bool {
	if n.Kind == "identifier" && identifier(n.Text) == name {
		return true
	}
	for _, ch := range n.Children {
		if mentionsName(ch, name) {
			return true
		}
	}
	return false
}

var answersWord = regexp.MustCompile(`\b(?:call_next|next|response|resp)\s*(?:\.|\()`)

func quietStatement(s *parse.Node) bool {
	if s.Kind == "comment" || s.Kind == "pass_statement" {
		return true
	}
	if answersWord.MatchString(s.Text) || s.Kind != "expression_statement" && s.Kind != "assignment" {
		return false
	}
	x := firstNamed(s)
	return assignmentOf(s) != nil || x != nil && x.Kind == "await"
}

func awaitsName(s *parse.Node, name string) (again, ok bool) {
	is := func(n *parse.Node) bool { return n != nil && n.Kind == "identifier" && identifier(n.Text) == name }
	if a := assignmentOf(s); a != nil && is(a.Fields["left"]) {
		w := a.Fields["right"]
		return true, w != nil && w.Kind == "await" && is(firstNamed(w))
	}
	if s.Kind == "return_statement" && is(firstNamed(s)) {
		return false, true
	}
	var find func(n *parse.Node) bool
	find = func(n *parse.Node) bool {
		if n == nil || n.Kind == "block" || n.Kind == "function_definition" || n.Kind == "lambda" || n.Kind == "try_statement" || n.Kind == "with_statement" {
			return false
		}
		if n.Kind == "await" {
			x := firstNamed(n)
			if is(x) {
				return true
			}
			if x != nil && x.Kind == "call" && passesErrors(x) {
				for _, a := range callArgs(x) {
					if is(a) || a.Kind == "list_splat" && is(firstNamed(a)) {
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
	case "for_statement", "while_statement":
		return false, false
	case "if_statement":
		return false, find(s.Fields["condition"])
	}
	return false, find(s)
}

// passesErrors reports a call that hands on every error of the coroutines it is
// given: gather with return_exceptions gives them back as values.
func passesErrors(call *parse.Node) bool {
	fn := call.Fields["function"]
	if fn == nil {
		return false
	}
	if _, passes := awaitsArguments(compactText(fn.Text)); !passes {
		return false
	}
	for _, a := range callArgs(call) {
		if a.Kind == "dictionary_splat" || a.Kind == "keyword_argument" && facts.Text(a.Fields["name"]) == "return_exceptions" && facts.Text(a.Fields["value"]) != "False" {
			return false
		}
	}
	return true
}

func (c *coroutines) statement(s *parse.Node) {
	outer := c.at
	c.at = s
	c.walk(s, facts.LoginLoose)
	c.at = outer
}

func (c *coroutines) walk(n *parse.Node, mode int) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "identifier":
		if !c.known {
			c.used[identifier(n.Text)] |= 1 << mode
		}
	case "await", "with_item", "with_clause", "raise_statement":
		c.children(n, facts.LoginAwaited)
	case "return_statement", "yield":
		if c.guarded {
			c.children(n, facts.LoginGiven)
			return
		}
		c.children(n, facts.LoginHanded)
	case "block":
		if !c.known {
			c.children(n, facts.LoginLoose)
			return
		}
		c.block(n.Children)
		for _, s := range n.Children {
			c.statement(s)
		}
	case "try_statement":
		outer := c.guarded
		c.guarded = true
		c.walk(n.Fields["body"], facts.LoginLoose)
		c.guarded = outer
		for _, ch := range n.Children {
			if ch != n.Fields["body"] {
				c.walk(ch, facts.LoginLoose)
			}
		}
	case "list_splat":
		c.children(n, mode)
	case "parenthesized_expression":
		c.children(n, mode)
	case "assignment", "named_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		if n.Kind == "named_expression" {
			left, right = n.Fields["name"], n.Fields["value"]
		}
		m := facts.LoginLoose
		switch {
		case left == nil:
		case left.Kind == "identifier":
			m = c.name(identifier(left.Text))
			if n.Kind == "named_expression" && mode == facts.LoginLoose && m == facts.LoginAwaited {
				m = facts.LoginGiven
			}
		case left.Kind == "attribute" || left.Kind == "subscript":
			m = facts.LoginGiven
			c.walk(left, facts.LoginLoose)
		}
		if right != nil && right.Kind == "list" && m == facts.LoginAwaited {
			c.children(right, m)
			return
		}
		c.walk(right, m)
	case "boolean_operator":
		left := facts.LoginLoose
		if mode == facts.LoginAwaited {
			left = mode
		}
		c.walk(n.Fields["left"], left)
		c.walk(n.Fields["right"], mode)
	case "conditional_expression":
		if kids := namedChildren(n); len(kids) == 3 {
			c.walk(kids[0], mode)
			c.walk(kids[1], facts.LoginLoose)
			c.walk(kids[2], mode)
		}
	case "call":
		if c.known && mode != facts.LoginAwaited {
			c.calls[n] = mode
		}
		fn := n.Fields["function"]
		if fn != nil && fn.Kind == "attribute" {
			c.walk(fn.Fields["object"], facts.LoginLoose)
		} else {
			c.walk(fn, facts.LoginLoose)
		}
		m := facts.LoginGiven
		if fn != nil {
			switch runs, passes := awaitsArguments(compactText(fn.Text)); {
			case runs:
				m = facts.LoginAwaited
			case passes && passesErrors(n):
				m = mode
			}
		}
		for _, a := range callArgs(n) {
			if a.Kind == "keyword_argument" {
				a = a.Fields["value"]
			}
			c.walk(a, m)
		}
	case "for_statement", "for_in_clause":
		m := facts.LoginLoose
		if hasToken(n, "async") {
			m = facts.LoginAwaited
		}
		c.walk(n.Fields["right"], m)
		c.walk(n.Fields["body"], facts.LoginLoose)
		c.walk(n.Fields["alternative"], facts.LoginLoose)
	case "function_definition":
		outer := c.guarded
		c.guarded = false
		c.walk(n.Fields["body"], facts.LoginLoose)
		c.guarded = outer
	case "list", "tuple", "set", "dictionary", "pair", "expression_list":
		c.children(n, facts.LoginGiven)
	case "lambda":
		c.walk(n.Fields["body"], facts.LoginHanded)
	case "type", "comment", "string":
	default:
		c.children(n, facts.LoginLoose)
	}
}

// loginAsync says how a function runs: nothing of a coroutine runs before
// something waits for it. A generator is run by what iterates it.
func loginAsync(n *parse.Node) int {
	if !hasToken(n, "async") {
		return facts.LoginPlain
	}
	var yields func(*parse.Node) bool
	yields = func(m *parse.Node) bool {
		if m == nil || m.Kind == "function_definition" || m.Kind == "lambda" {
			return false
		}
		if m.Kind == "yield" {
			return true
		}
		for _, ch := range m.Children {
			if yields(ch) {
				return true
			}
		}
		return false
	}
	if yields(n.Fields["body"]) {
		return facts.LoginPlain
	}
	return facts.LoginCoroutine
}
