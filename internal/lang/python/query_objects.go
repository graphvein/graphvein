package python

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file records where the object of a session call comes from (payload
// version 5, docs/lang/python-models.md, "Objects of session calls"): for
// session.add(item), every value that item may hold at the call, the
// attributes written on it before, and the first function it was handed to.
// It follows one name through one function. A name it cannot follow in full
// has the one source "other", which no row claims.

// originDepth bounds a source: a result, its statement and the statement's
// own assignments are three names deep.
const originDepth = 14

// objectMethods are the session methods whose object is followed.
var objectMethods = setOf("add", "delete", "merge", "refresh")

// saveMethods send the changes of a session's objects to the database,
// dropMethods throw them away.
var (
	saveMethods = setOf("commit", "flush")
	dropMethods = setOf("rollback", "expire", "expire_all", "expunge_all")
)

// resultMethods are read on a local that holds a result, a statement or a
// query; the local's own values are kept with them.
var resultMethods = setOf("first", "one", "one_or_none", "all", "unique", "scalars", "scalar", "scalar_one", "scalar_one_or_none",
	"first_or_404", "one_or_404", "get", "get_or_404",
	"filter", "where", "filter_by", "order_by", "group_by", "having", "distinct", "limit", "offset", "with_for_update", "populate_existing",
	"execution_options", "options", "join", "outerjoin", "select_from")

// loadMethods are the calls that read an object through a session.
var loadMethods = setOf("get", "get_one", "exec", "execute", "scalar", "scalars", "first", "one", "one_or_none", "all", "first_or_404", "one_or_404", "get_or_404")

// argumentCallees are the calls whose first argument a source keeps by
// value: a statement, a class.
var argumentCallees = setOf("select", "query", "get", "get_one", "exec", "execute", "scalar", "scalars", "get_or_404")

// readingCallees neither change nor keep an object they are given.
var readingCallees = setOf("isinstance", "print", "len", "bool", "str", "repr", "hasattr", "getattr", "setattr", "type", "vars", "dict", "id")

// readingMethods are methods that neither change nor keep it.
var readingMethods = setOf("add", "merge", "refresh", "model_validate", "from_orm", "debug", "info", "warning", "error", "exception")

// savedCall is one <receiver>.commit() or .flush(), or with drops one call
// that throws changes away.
type savedCall struct {
	node     *parse.Node
	scope    int
	receiver string
	drops    bool
}

// returned is one function with a return annotation.
type returned struct {
	scope int
	async bool
	typ   *parse.Node
}

// function keeps the return annotation of an undecorated function, or of a
// static or class method, that is no generator.
func (q *queryCapture) function(n *parse.Node, scope int, decorators []*parse.Node) {
	for _, d := range decorators {
		if name := decoratorExpr(d).Name; name != "staticmethod" && name != "classmethod" {
			return
		}
	}
	typ := n.Fields["return_type"]
	if typ == nil || holds(n.Fields["body"], "yield") {
		return
	}
	q.returns = append(q.returns, returned{scope: scope, async: slices.Contains(n.Tokens, "async"), typ: typ})
}

// holds reports a node of a kind in a function's own body.
func holds(n *parse.Node, kind string) bool {
	if n == nil {
		return false
	}
	if n.Kind == kind {
		return true
	}
	if n.Kind == "function_definition" || n.Kind == "class_definition" || n.Kind == "lambda" {
		return false
	}
	for _, c := range n.Children {
		if holds(c, kind) {
			return true
		}
	}
	return false
}

// save records a commit() or flush(), and a rollback().
func (q *queryCapture) save(n *parse.Node, scope int) {
	callee := unwrapModel(n.Fields["function"])
	if callee == nil || callee.Kind != "attribute" {
		return
	}
	method := facts.Text(callee.Fields["attribute"])
	if !saveMethods[method] && !dropMethods[method] {
		return
	}
	if receiver := dottedModel(callee.Fields["object"]); receiver != "" {
		q.saves = append(q.saves, savedCall{n, scope, receiver, dropMethods[method]})
	}
}

// dropped reports a rollback between a change and a later node.
func (o *objectReader) dropped(scope int, change, u *parse.Node) bool {
	for _, s := range o.q.saves {
		if s.drops && s.scope == scope && o.arrives(change, s.node) && o.arrives(s.node, u) {
			return true
		}
	}
	return false
}

// binding is one place that sets a local name. value is the expression it is
// set to; each marks a loop variable, whose value is one element of it. A nil
// value is one that is not read. parameter marks the parameter itself.
type binding struct {
	at        *parse.Node // the name
	statement *parse.Node // the statement, whose end is where the name is set
	value     *parse.Node
	each      bool
	parameter bool
}

// localName is a name of one function with everything the function does with
// it. known is false when some binding of it is not understood.
type localName struct {
	bindings []*binding
	uses     []*parse.Node
	known    bool
}

// objectReader follows local names of one file.
type objectReader struct {
	q       *queryCapture
	scopes  []facts.PythonScope
	parents map[*parse.Node]*parse.Node
	names   map[heldName]*localName
	byName  map[string][]identifierAt
	outer   map[heldName]bool // names a global or nonlocal statement lists, in their scope and the ones around it
}

func (q *queryCapture) newObjectReader(parents map[*parse.Node]*parse.Node, scopes []facts.PythonScope) *objectReader {
	o := &objectReader{q: q, scopes: scopes, parents: parents, names: map[heldName]*localName{}, byName: map[string][]identifierAt{}, outer: map[heldName]bool{}}
	for _, at := range q.names {
		o.byName[at.node.Text] = append(o.byName[at.node.Text], at)
		if p := parents[at.node]; p != nil && (p.Kind == "global_statement" || p.Kind == "nonlocal_statement") {
			for s := at.scope; s > 0 && s < len(scopes); s = scopes[s].Parent {
				o.outer[heldName{s, identifier(at.node.Text)}] = true
			}
		}
	}
	return o
}

// local collects the bindings and uses of a function's own name. It counts
// the bindings against the scope's count, so a form this function does not
// know makes the name unknown.
func (o *objectReader) local(scope int, name string) *localName {
	key := heldName{scope, name}
	if l, ok := o.names[key]; ok {
		return l
	}
	l := &localName{known: true}
	o.names[key] = l
	if scope <= 0 || o.scopes[scope].Class || o.outer[key] {
		l.known = false
		return l
	}
	counted := 0
	if slices.Contains(o.scopes[scope].Parameters, name) {
		l.bindings = append(l.bindings, &binding{parameter: true})
		counted++
	}
	for _, at := range o.byName[name] {
		if at.scope != scope {
			continue
		}
		b, bound, ok := o.bound(at.node)
		switch {
		case !ok:
			l.known = false
		case b != nil:
			l.bindings = append(l.bindings, b)
			counted++
		case bound:
			counted++
		default:
			l.uses = append(l.uses, at.node)
		}
	}
	l.known = l.known && counted == o.scopes[scope].Bindings[name].Count
	return l
}

// bound classifies one mention of a name. b is set when it gives the name a
// value; bound without b is a mention the scope counts that sets nothing here
// (an annotation without a value, the variable of a comprehension).
func (o *objectReader) bound(n *parse.Node) (b *binding, bound, ok bool) {
	p := o.parents[n]
	at := n
	pattern := false
	for p != nil && (p.Kind == "pattern_list" || p.Kind == "tuple_pattern" || p.Kind == "list_pattern" || p.Kind == "list_splat_pattern" || p.Kind == "as_pattern_target" ||
		(p.Kind == "tuple" || p.Kind == "list" || p.Kind == "parenthesized_expression") && o.targetOf(p)) {
		pattern = pattern || p.Kind != "as_pattern_target" && p.Kind != "parenthesized_expression"
		at, p = p, o.parents[p]
	}
	if p == nil {
		return nil, false, true
	}
	switch p.Kind {
	case "assignment":
		if p.Fields["left"] != at {
			return nil, false, true
		}
		value := p.Fields["right"]
		if value == nil {
			return nil, true, true
		}
		for value.Kind == "assignment" && value.Fields["right"] != nil {
			value = value.Fields["right"]
		}
		if pattern {
			value = nil
		}
		return &binding{at: n, statement: o.statement(p), value: value}, true, true
	case "augmented_assignment":
		if p.Fields["left"] == at {
			return &binding{at: n, statement: o.statement(p)}, true, true
		}
	case "named_expression":
		if p.Fields["name"] == at {
			return &binding{at: n, statement: p, value: p.Fields["value"]}, true, true
		}
	case "for_statement":
		if p.Fields["left"] == at {
			b := &binding{at: n, statement: p, value: p.Fields["right"], each: true}
			if pattern {
				b.value = nil
			}
			return b, true, true
		}
	case "for_in_clause":
		if p.Fields["left"] == at {
			return nil, true, true
		}
	case "as_pattern":
		if p.Fields["alias"] == at {
			return &binding{at: n, statement: p}, true, true
		}
	}
	for q := p; q != nil && q.Kind != "block" && q.Kind != "module"; q = o.parents[q] {
		if q.Kind == "case_pattern" {
			return nil, false, false
		}
	}
	return nil, false, true
}

// targetOf reports a tuple, list or parenthesis that is written to.
func (o *objectReader) targetOf(n *parse.Node) bool {
	for p := o.parents[n]; p != nil; n, p = p, o.parents[p] {
		switch p.Kind {
		case "tuple", "list", "parenthesized_expression", "pattern_list", "tuple_pattern", "list_pattern":
			continue
		case "assignment", "for_statement", "for_in_clause", "augmented_assignment":
			return p.Fields["left"] == n
		}
		return false
	}
	return false
}

// statement is the statement an expression is in: the child of a block.
func (o *objectReader) statement(n *parse.Node) *parse.Node {
	for p := o.parents[n]; p != nil && p.Kind != "block" && p.Kind != "module"; p = o.parents[p] {
		n = p
	}
	return n
}

func within(outer, inner *parse.Node) bool {
	return outer != nil && outer.Start <= inner.Start && inner.End <= outer.End
}

// loops lists the loops of the function that hold both nodes, whose bodies
// run them in turn.
func (o *objectReader) loops(a, b *parse.Node) []*parse.Node {
	var out []*parse.Node
	for p := o.parents[b]; p != nil && p.Kind != "function_definition"; p = o.parents[p] {
		if (p.Kind == "for_statement" || p.Kind == "while_statement") && within(p, a) {
			out = append(out, p)
		}
	}
	return out
}

// dominates reports that every way to u passes b after the last other
// binding before b.
func (o *objectReader) dominates(b *binding, u *parse.Node) bool {
	s := b.statement
	switch {
	case b.parameter:
		return false
	case s.Kind == "for_statement":
		return within(s.Fields["body"], u)
	case s.Kind == "as_pattern":
		// with x as name, except E as name: the block beside it.
		for p := o.parents[s]; p != nil; p = o.parents[p] {
			if p.Kind == "with_statement" || p.Kind == "except_clause" || p.Kind == "except_group_clause" {
				for _, c := range p.Children {
					if c.Kind == "block" && within(c, u) {
						return true
					}
				}
				return false
			}
			if p.Kind == "block" {
				return false
			}
		}
		return false
	case s.Kind == "named_expression":
		if s.End > u.Start {
			return false
		}
		child := s
		for p := o.parents[s]; p != nil; child, p = p, o.parents[p] {
			switch p.Kind {
			case "block", "module":
				return within(p, u)
			case "boolean_operator", "conditional_expression", "lambda", "elif_clause", "while_statement", "for_in_clause", "if_clause",
				"list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression", "assert_statement":
				return false
			case "if_statement":
				if p.Fields["condition"] != child {
					return false
				}
			}
		}
		return false
	}
	return s.End <= u.Start && within(o.parents[s], u)
}

// arrives reports that code may run a and later u without going round a
// loop: a stands before u, not in another branch, and no return or raise of
// its block stands between.
func (o *objectReader) arrives(a, u *parse.Node) bool {
	if a.End > u.Start {
		return false
	}
	child := a
	for p := o.parents[a]; p != nil; child, p = p, o.parents[p] {
		if !within(p, u) {
			if p.Kind == "block" && o.leaves(p, child, u) {
				return false
			}
			continue
		}
		if child.Kind == "except_clause" || child.Kind == "except_group_clause" || child.Kind == "elif_clause" || child.Kind == "else_clause" || child.Kind == "case_clause" || child.Kind == "block" {
			return !o.otherBranch(p, child, a, u)
		}
		return true
	}
	return true
}

// otherBranch reports that u is in another branch of p than child, which
// holds a.
func (o *objectReader) otherBranch(p, child, a, u *parse.Node) bool {
	if child.Kind == "elif_clause" && within(child.Fields["condition"], a) {
		return false
	}
	other := ""
	for _, c := range p.Children {
		if c != child && within(c, u) {
			other = c.Kind
		}
	}
	switch p.Kind {
	case "if_statement":
		return other == "elif_clause" || other == "else_clause" || other == "block"
	case "try_statement":
		handler := func(kind string) bool { return kind == "except_clause" || kind == "except_group_clause" }
		return handler(child.Kind) && (handler(other) || other == "else_clause") || child.Kind == "else_clause" && handler(other)
	case "block", "match_statement":
		return child.Kind == "case_clause" && other == "case_clause"
	}
	return false
}

// leaves reports that block, which holds from and not u, ends the function.
func (o *objectReader) leaves(block, from, u *parse.Node) bool {
	var last *parse.Node
	for _, c := range block.Children {
		if c.Kind != "comment" {
			last = c
		}
	}
	if last == nil || last.Start < from.Start || last.Kind != "return_statement" && last.Kind != "raise_statement" || holds(block, "break_statement") || holds(block, "continue_statement") {
		return false
	}
	for p := o.parents[block]; p != nil && p.Kind != "function_definition"; p = o.parents[p] {
		switch p.Kind {
		case "try_statement":
			if last.Kind == "raise_statement" || within(p, u) {
				return false
			}
		case "with_statement":
			if last.Kind == "raise_statement" && !within(p, u) && strings.Contains(strings.SplitN(p.Text, ":", 2)[0], "suppress") {
				return false
			}
		}
	}
	return true
}

// reaching lists the bindings whose value the name may hold at u.
func (o *objectReader) reaching(l *localName, u *parse.Node) []*binding {
	var last *binding
	for _, b := range l.bindings {
		if o.dominates(b, u) && (last == nil || b.at.Start > last.at.Start) {
			last = b
		}
	}
	var out []*binding
	for _, b := range l.bindings {
		switch {
		case b == last:
			out = append(out, b)
			continue
		case b.parameter:
			if last == nil {
				out = append(out, b)
			}
			continue
		}
		keep := false
		for _, loop := range o.loops(b.at, u) {
			keep = keep || last == nil || !within(loop, last.at)
		}
		if keep || (last == nil || b.at.Start > last.at.Start) && o.set(b, u) {
			out = append(out, b)
		}
	}
	return out
}

// set reports that u may run after b has set the name, loops aside.
func (o *objectReader) set(b *binding, u *parse.Node) bool {
	if b.statement.Kind == "for_statement" || b.statement.Kind == "as_pattern" {
		return o.arrives(b.at, u)
	}
	return o.arrives(b.statement, u)
}

// shadowed reports a mention inside a comprehension or lambda whose own
// variable has the name.
func (o *objectReader) shadowed(u *parse.Node) bool {
	for p := o.parents[u]; p != nil && p.Kind != "function_definition" && p.Kind != "block"; p = o.parents[p] {
		for _, c := range p.Children {
			if c.Kind == "for_in_clause" && slices.Contains(bindingNames(c.Fields["left"]), identifier(u.Text)) {
				return true
			}
		}
	}
	return slices.Contains(lambdaParameters(u, o.parents), u.Text)
}

// unreadSource is a value that is not followed.
var unreadSource = facts.PythonModelExpr{Kind: "other"}

// sources reduces the values the name at u may hold. seen are the bindings
// being read: one that sets the name from itself adds nothing new.
func (o *objectReader) sources(scope int, u *parse.Node, depth int, seen map[*binding]bool) []facts.PythonModelExpr {
	l := o.local(scope, identifier(u.Text))
	if !l.known || depth > originDepth || o.shadowed(u) {
		return []facts.PythonModelExpr{unreadSource}
	}
	var out []facts.PythonModelExpr
	for _, b := range o.reaching(l, u) {
		switch {
		case b.parameter:
			out = append(out, facts.PythonModelExpr{Kind: "name", Name: identifier(u.Text)})
		case b.value == nil:
			out = append(out, unreadSource)
		case !seen[b]:
			seen[b] = true
			e := o.origin(scope, b.value, depth+1, seen)
			delete(seen, b)
			if b.each {
				e = facts.PythonModelExpr{Kind: "each", Args: []facts.PythonModelExpr{e}}
			}
			out = append(out, e)
		}
	}
	return out
}

// origin reduces one source. A local that holds a result, a statement or a
// query is kept as kind held, with its own sources in Args.
func (o *objectReader) origin(scope int, n *parse.Node, depth int, seen map[*binding]bool) facts.PythonModelExpr {
	n = unwrapModel(n)
	if n == nil || depth > originDepth {
		return unreadSource
	}
	switch n.Kind {
	case "none":
		return facts.PythonModelExpr{Kind: "literal", LitKind: "none"}
	case "await":
		return facts.PythonModelExpr{Kind: "await", Args: []facts.PythonModelExpr{o.origin(scope, firstNamed(n), depth+1, seen)}}
	case "conditional_expression":
		var parts []*parse.Node
		for _, c := range n.Children {
			if c.Kind != "comment" {
				parts = append(parts, c)
			}
		}
		if len(parts) != 3 {
			return unreadSource
		}
		return facts.PythonModelExpr{Kind: "either", Args: []facts.PythonModelExpr{o.origin(scope, parts[0], depth+1, seen), o.origin(scope, parts[2], depth+1, seen)}}
	case "identifier":
		if o.isLocal(scope, n.Text) {
			return o.held(scope, n, depth, seen)
		}
		return facts.PythonModelExpr{Kind: "name", Name: n.Text}
	case "attribute":
		if name := dottedModel(n); name != "" {
			return facts.PythonModelExpr{Kind: "name", Name: name}
		}
	case "call":
		return o.originCall(scope, n, depth, seen)
	}
	return unreadSource
}

func (o *objectReader) isLocal(scope int, name string) bool {
	return scope > 0 && scope < len(o.scopes) && !o.scopes[scope].Class && o.scopes[scope].Bindings[identifier(name)].Count > 0
}

func (o *objectReader) held(scope int, n *parse.Node, depth int, seen map[*binding]bool) facts.PythonModelExpr {
	return facts.PythonModelExpr{Kind: "held", Name: identifier(n.Text), Args: o.sources(scope, n, depth+1, seen)}
}

func (o *objectReader) originCall(scope int, n *parse.Node, depth int, seen map[*binding]bool) facts.PythonModelExpr {
	callee := unwrapModel(n.Fields["function"])
	if callee == nil {
		return unreadSource
	}
	e := facts.PythonModelExpr{Kind: "call", Name: dottedModel(callee)}
	method := lastSegment(e.Name)
	args := callArgs(n)
	if callee.Kind == "attribute" {
		method = facts.Text(callee.Fields["attribute"])
		object := unwrapModel(callee.Fields["object"])
		// session.scalars(statement) is the session's method, result.scalars()
		// the result's.
		sessionCall := len(args) > 0 && (method == "get" || method == "scalars" || method == "scalar") && object != nil && !o.holdsQuery(scope, object)
		switch {
		case e.Name == "":
			held := o.origin(scope, object, depth, seen)
			e.Name, e.Object = method, &held
		case object.Kind == "identifier" && resultMethods[method] && !sessionCall && o.isLocal(scope, object.Text):
			held := o.held(scope, object, depth, seen)
			e.Name, e.Object = method, &held
		}
	}
	if !argumentCallees[method] {
		return e
	}
	for i, a := range args {
		switch {
		case a.Kind == "keyword_argument":
		case a.Kind == "list_splat" || a.Kind == "dictionary_splat":
			e.Args = append(e.Args, unreadSource)
		case i == 0:
			e.Args = append(e.Args, o.origin(scope, a, depth+1, seen))
		case method == "select" || method == "query":
			// More than one entity gives rows, not objects.
			e.Args = append(e.Args, unreadSource)
		}
	}
	return e
}

// holdsQuery reports a local set from a legacy query: query.get(1) is a
// method of the query.
func (o *objectReader) holdsQuery(scope int, object *parse.Node) bool {
	if object.Kind != "identifier" || !o.isLocal(scope, object.Text) {
		return false
	}
	for _, b := range o.local(scope, identifier(object.Text)).bindings {
		if b.value == nil {
			continue
		}
		for _, l := range chainLinks(unwrapModel(b.value)) {
			if legacyLink(l) {
				return true
			}
		}
	}
	return false
}

// written returns the attribute a mention of an object writes: a dotted
// assignment, "*" for setattr(o, name, value) and o.sqlmodel_update(...).
func (o *objectReader) written(u *parse.Node) (attribute string, at *parse.Node) {
	p := o.parents[u]
	switch {
	case p == nil:
		return "", nil
	case p.Kind == "attribute" && p.Fields["object"] == u:
		name := facts.Text(p.Fields["attribute"])
		up := o.parents[p]
		if up == nil {
			return "", nil
		}
		if (up.Kind == "assignment" && up.Fields["right"] != nil || up.Kind == "augmented_assignment") && up.Fields["left"] == p {
			return name, up
		}
		if up.Kind == "call" && up.Fields["function"] == p && name == "sqlmodel_update" {
			return "*", up
		}
	case p.Kind == "argument_list":
		call := o.parents[p]
		if call != nil && call.Kind == "call" && dottedModel(call.Fields["function"]) == "setattr" {
			if args := callArgs(call); len(args) == 3 && args[0] == u {
				return "*", call
			}
		}
	}
	return "", nil
}

// handed returns who is given the object at a mention that may change it or
// keep it: a function, another name, a container.
func (o *objectReader) handed(u *parse.Node) string {
	n, p := u, o.parents[u]
	for p != nil && (p.Kind == "parenthesized_expression" || p.Kind == "await" || p.Kind == "conditional_expression" || p.Kind == "keyword_argument" && p.Fields["value"] == n) {
		n, p = p, o.parents[p]
	}
	if p == nil {
		return ""
	}
	switch p.Kind {
	case "argument_list":
		call := o.parents[p]
		if call == nil || call.Kind != "call" {
			return "a call"
		}
		callee := unwrapModel(call.Fields["function"])
		name := dottedModel(callee)
		if name == "" && callee != nil && callee.Kind == "attribute" {
			name = facts.Text(callee.Fields["attribute"])
		}
		if !strings.Contains(name, ".") && readingCallees[name] || strings.Contains(name, ".") && readingMethods[lastSegment(name)] {
			return ""
		}
		if name == "" {
			return "a call"
		}
		return name + "()"
	case "assignment", "named_expression", "augmented_assignment":
		return "another name"
	case "list", "tuple", "set", "dictionary", "pair", "list_splat", "dictionary_splat", "expression_list":
		return "a collection"
	case "yield":
		return "the caller"
	}
	return ""
}

// object describes the object that u names. until is the node up to which
// other code may have been given it. The nodes of the counted changes are
// returned with it.
func (o *objectReader) object(scope int, u, until *parse.Node) (facts.PythonModelObject, []*parse.Node) {
	name := identifier(u.Text)
	out := facts.PythonModelObject{Sources: o.sources(scope, u, 1, map[*binding]bool{})}
	l := o.local(scope, name)
	if !l.known || o.shadowed(u) {
		return out, nil
	}
	now := o.reaching(l, u)
	var changes []*parse.Node
	for _, use := range l.uses {
		if use == u || o.shadowed(use) {
			continue
		}
		held := o.reaching(l, use)
		same, some := len(held) > 0, false
		for _, b := range held {
			in := slices.Contains(now, b)
			same, some = same && in, some || in
		}
		if attribute, at := o.written(use); attribute != "" {
			if same && o.arrives(at, u) && !o.dropped(scope, at, u) {
				out.Changed = append(out.Changed, facts.PythonModelChange{Attribute: attribute, Span: facts.Span(at)})
				changes = append(changes, at)
			}
			continue
		}
		if some && out.Given == "" && o.arrives(use, until) {
			out.Given = o.handed(use)
		}
	}
	return out, changes
}

// objects sets the object of every session call on a local name and lists
// the changes that a commit saves without such a call.
func (q *queryCapture) objects(parents map[*parse.Node]*parse.Node, scopes []facts.PythonScope) []facts.PythonModelUpdate {
	o := q.newObjectReader(parents, scopes)
	added := map[*parse.Node]bool{}
	for i := range q.candidates {
		c := &q.candidates[i]
		if c.node.Kind != "call" {
			continue
		}
		callee := unwrapModel(c.node.Fields["function"])
		args := callArgs(c.node)
		if callee == nil || callee.Kind != "attribute" || !objectMethods[facts.Text(callee.Fields["attribute"])] || len(args) == 0 {
			continue
		}
		at := unwrapModel(args[0])
		if at.Kind != "identifier" || !o.isLocal(c.query.Scope, at.Text) {
			continue
		}
		object, changes := o.object(c.query.Scope, at, at)
		c.query.Object = &object
		sourceNames(object.Sources, c.names)
		if method := facts.Text(callee.Fields["attribute"]); method == "add" || method == "merge" {
			for _, n := range changes {
				added[n] = true
			}
		}
	}
	return o.updates(added)
}

// updates lists the objects that a session read, that the function changes
// and whose session it then commits or flushes, without adding them.
func (o *objectReader) updates(added map[*parse.Node]bool) []facts.PythonModelUpdate {
	type group struct {
		name     heldName
		bindings []*binding
		index    int
	}
	var out []facts.PythonModelUpdate
	var groups []group
	for _, at := range o.q.names {
		attribute, change := o.written(at.node)
		if attribute == "" || added[change] || at.scope <= 0 || !o.isLocal(at.scope, at.node.Text) {
			continue
		}
		name := heldName{at.scope, identifier(at.node.Text)}
		l := o.local(name.scope, name.name)
		if !l.known || o.shadowed(at.node) {
			continue
		}
		saved, until := o.saved(at.scope, change)
		if len(saved) == 0 {
			continue
		}
		held := o.reaching(l, at.node)
		k := slices.IndexFunc(groups, func(g group) bool { return g.name == name && slices.Equal(g.bindings, held) })
		if k < 0 {
			object, _ := o.object(at.scope, at.node, until)
			object.Changed = nil
			index := -1
			if loadsObject(object.Sources) {
				index = len(out)
				out = append(out, facts.PythonModelUpdate{Name: name.name, Scope: at.scope, Owner: at.owner, Object: object})
			}
			k = len(groups)
			groups = append(groups, group{name, held, index})
		}
		if i := groups[k].index; i >= 0 {
			out[i].Object.Changed = append(out[i].Object.Changed, facts.PythonModelChange{Attribute: attribute, Span: facts.Span(change)})
			for _, r := range saved {
				if !slices.Contains(out[i].Saved, r) {
					out[i].Saved = append(out[i].Saved, r)
				}
			}
		}
	}
	return out
}

// saved lists the receivers of the commit() and flush() calls that run after
// a change, and of the r.begin() blocks around it; until is the last of them.
func (o *objectReader) saved(scope int, change *parse.Node) (receivers []string, until *parse.Node) {
	until = change
	for _, s := range o.q.saves {
		if !s.drops && s.scope == scope && o.arrives(change, s.node) && !o.dropped(scope, change, s.node) {
			receivers = append(receivers, s.receiver)
			if s.node.Start > until.Start {
				until = s.node
			}
		}
	}
	for p := o.parents[change]; p != nil && p.Kind != "function_definition"; p = o.parents[p] {
		if p.Kind != "with_statement" {
			continue
		}
		for _, clause := range p.Children {
			if clause.Kind != "with_clause" {
				continue
			}
			for _, item := range clause.Children {
				call := unwrapModel(item.Fields["value"])
				if call != nil && call.Kind == "call" {
					if r, ok := strings.CutSuffix(dottedModel(call.Fields["function"]), ".begin"); ok {
						receivers = append(receivers, r)
					}
				}
			}
		}
	}
	return receivers, until
}

// loadsObject reports a source that a session method may have read.
func loadsObject(list []facts.PythonModelExpr) bool {
	for _, e := range list {
		if e.Kind == "call" && loadMethods[lastSegment(e.Name)] || loadsObject(e.Args) || e.Object != nil && loadsObject([]facts.PythonModelExpr{*e.Object}) {
			return true
		}
	}
	return false
}

// sourceNames adds the first segments a source names, whose parameters'
// annotations the link step reads.
func sourceNames(list []facts.PythonModelExpr, names map[string]bool) {
	for _, e := range list {
		if e.Name != "" {
			names[strings.SplitN(e.Name, ".", 2)[0]] = true
		}
		sourceNames(e.Args, names)
		if e.Object != nil {
			sourceNames([]facts.PythonModelExpr{*e.Object}, names)
		}
	}
}

// returnAnnotations reduces the kept return annotations that can name a
// class: a name, Optional[...] or a union.
func (q *queryCapture) returnAnnotations() []facts.PythonModelReturn {
	var out []facts.PythonModelReturn
	// A nested function ends before the one around it.
	slices.SortFunc(q.returns, func(a, b returned) int { return a.scope - b.scope })
	for _, r := range q.returns {
		e := reduceModel(r.typ, 1, modelAnnotationDepth)
		if e.Kind != "union" && !(e.Kind == "name" && classSpelled(lastSegment(e.Name))) && !(e.Kind == "subscript" && lastSegment(e.Name) == "Optional") {
			continue
		}
		out = append(out, facts.PythonModelReturn{Scope: r.scope, Async: r.async, Type: e})
	}
	return out
}
