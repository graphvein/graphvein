package python

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file captures the query sites that code-to-table linking (T018h,
// ADR 0060) reads from Python: the outermost call of each call chain with a
// link in a closed list of names, reduced with its arguments, and the
// annotations of the parameters those chains name. It records syntax only;
// whether select is sqlalchemy's, a receiver is a session or an argument is
// a model class is decided at link time (docs/lang/python-models.md,
// "Query sites").

const (
	// queryDepth bounds the reduced arguments of a chain link: enough for
	// select(func.count(col(M.id))) and add_all([M(...), N(...)]).
	queryDepth = 4
	// statementDepth is the same for a chain whose predicates are read
	// (statements and legacy queries).
	statementDepth = 8
)

var (
	// queryFunctions are the statement constructors (CT-P1, P2, P5): the
	// link's callee must be a dotted name, a bare name or a path whose root
	// an import of the file binds (sa.select).
	queryFunctions = setOf("select", "insert", "update", "delete", "text")
	// queryMethods are the session methods (CT-P3, P4): the link is a method
	// call whose first positional argument is not a literal. get and get_one
	// also need a dotted name there (the model class).
	queryMethods = setOf("get", "get_one", "add", "add_all", "delete", "merge", "refresh")
	// legacyMethods are the session methods that start a legacy query
	// (CT-P6): session.query(M, ...).
	legacyMethods = setOf("query")
	// gateMethods are the methods of gate GQ: every session method.
	gateMethods = queryMethods
)

// queryCandidate is a captured chain before the file gate is known.
type queryCandidate struct {
	query facts.PythonModelQuery
	names map[string]bool // first segments of the dotted names the chain holds
	gq    bool            // a link passes gate GQ by its receiver's name
	// receivers are the first segments of the session-method receivers,
	// for gate GQ's annotation test in finish.
	receivers []string
	node      *parse.Node
}

// litKinds are the literal kinds of the payload by node kind.
var litKinds = map[string]string{"string": "str", "concatenated_string": "str", "integer": "int", "float": "float", "true": "bool", "false": "bool", "none": "none"}

// identifierAt is a name read somewhere in a function or module.
type identifierAt struct {
	node  *parse.Node
	scope int
	owner string
}

// annotated is one annotated parameter of a function scope.
type annotated struct {
	scope int
	name  string
	node  *parse.Node
}

// queryCapture collects chains and parameter annotations during the syntax
// walk of every Python file; finish keeps them only for G1 ∪ GQ files.
type queryCapture struct {
	// imported maps a name an import binds to the imported name's last
	// segment (insert as pg_insert: pg_insert -> insert).
	imported   map[string]string
	links      map[*parse.Node]bool // calls that are a link of an outer chain
	inner      map[*parse.Node]bool // attributes that are part of a longer one, or an assignment target
	candidates []queryCandidate
	params     []annotated
	names      []identifierAt
	saves      []savedCall
	returns    []returned
}

func newQueryCapture(imports []facts.Import) *queryCapture {
	q := &queryCapture{imported: map[string]string{}, links: map[*parse.Node]bool{}, inner: map[*parse.Node]bool{}}
	for _, imp := range imports {
		for local, name := range imp.Bindings {
			if !strings.Contains(local, ".") {
				q.imported[local] = lastSegment(name)
			} else if first := strings.SplitN(local, ".", 2)[0]; q.imported[first] == "" {
				q.imported[first] = first
			}
		}
	}
	return q
}

// parameter records an annotated parameter of a function scope.
func (q *queryCapture) parameter(scope int, c *parse.Node) {
	if c.Kind != "typed_parameter" && c.Kind != "typed_default_parameter" {
		return
	}
	name, typ := c.Fields["name"], c.Fields["type"]
	if name == nil {
		for _, v := range c.Children {
			if v.Kind == "identifier" {
				name = v
				break
			}
		}
	}
	if name != nil && name.Kind == "identifier" && typ != nil {
		q.params = append(q.params, annotated{scope: scope, name: name.Text, node: typ})
	}
}

// chainLinks lists the calls of the chain whose outermost call is n, from
// the outermost inwards: select(M).join(N) gives join, select.
func chainLinks(n *parse.Node) []*parse.Node {
	var links []*parse.Node
	for n != nil && n.Kind == "call" {
		links = append(links, n)
		callee := unwrapModel(n.Fields["function"])
		if callee == nil || callee.Kind != "attribute" {
			break
		}
		n = unwrapModel(callee.Fields["object"])
	}
	return links
}

// call examines a call the walk reaches. A call that is a link of an outer
// chain was examined with that chain.
func (q *queryCapture) call(n *parse.Node, scope int, owner string) {
	q.save(n, scope)
	if q.links[n] {
		return
	}
	links := chainLinks(n)
	for _, l := range links[1:] {
		q.links[l] = true
	}
	legacy := q.legacyChain(links)
	statement := legacy || q.statementLink(links[len(links)-1])
	keep, gq := legacy, legacy && modelQueryName(dottedModel(links[len(links)-1].Fields["function"]))
	var receivers []string
	for _, l := range links {
		k, g, r := q.link(l)
		keep, gq = keep || k, gq || g
		if r != "" {
			receivers = append(receivers, r)
		}
	}
	if !keep {
		return
	}
	expr := reduceQueryWith(n, 1, statement)
	names := map[string]bool{}
	queryNames(expr, names)
	q.candidates = append(q.candidates, queryCandidate{query: facts.PythonModelQuery{Span: facts.Span(n), Scope: scope, Owner: owner, Expression: expr}, names: names, gq: gq, receivers: receivers, node: n})
}

// statementLink reports a chain's first link that is spelled as a
// statement constructor other than text (select, insert, update, delete).
func (q *queryCapture) statementLink(n *parse.Node) bool {
	dotted := dottedModel(n.Fields["function"])
	name := lastSegment(dotted)
	if !strings.Contains(dotted, ".") && q.imported[dotted] != "" {
		name = q.imported[dotted]
	}
	return name != "text" && queryFunctions[name]
}

// identifier records a name the walk reaches, for the uses of held queries.
func (q *queryCapture) identifier(n *parse.Node, scope int, owner string) {
	q.names = append(q.names, identifierAt{n, scope, owner})
}

// legacyChain reports a chain on a legacy query (CT-P6): its first link is
// <session>.query(...) or a method of a class's query attribute
// (User.query.filter(...)). Later links of another query are no concern:
// only the first link starts one.
func (q *queryCapture) legacyChain(links []*parse.Node) bool {
	for _, l := range links {
		if legacyLink(l) {
			return true
		}
	}
	return false
}

// literalKinds are the argument kinds that name no class.
var literalKinds = setOf("string", "concatenated_string", "integer", "float", "true", "false", "none")

func legacyLink(n *parse.Node) bool {
	callee := unwrapModel(n.Fields["function"])
	if callee == nil || callee.Kind != "attribute" {
		return false
	}
	if legacyMethods[facts.Text(callee.Fields["attribute"])] {
		args := callArgs(n)
		return len(args) > 0 && !literalKinds[args[0].Kind]
	}
	return modelQueryName(dottedModel(callee))
}

// modelQueryName is the spelling test of a class's query attribute inside
// a dotted name: <Class>.query or <Class>.query.<method>, the class
// spelled with a capital first letter, or cls.
func modelQueryName(dotted string) bool {
	parts := strings.Split(dotted, ".")
	n := len(parts)
	return n > 1 && parts[n-1] == "query" && classSpelled(parts[n-2]) ||
		n > 2 && parts[n-2] == "query" && classSpelled(parts[n-3])
}

func classSpelled(s string) bool {
	return s == "cls" || s != "" && s[0] >= 'A' && s[0] <= 'Z'
}

// attribute captures a class's query attribute used without a call on it
// (users = User.query, for u in User.query). The walk reaches an outer
// attribute before its object, so a longer chain claims the inner ones.
func (q *queryCapture) attribute(n *parse.Node, scope int, owner string) {
	if object := unwrapModel(n.Fields["object"]); object != nil {
		q.inner[object] = true
	}
	name := dottedModel(n)
	if q.inner[n] || !strings.HasSuffix(name, ".query") || !modelQueryName(name) {
		return
	}
	first := strings.SplitN(name, ".", 2)[0]
	q.candidates = append(q.candidates, queryCandidate{query: facts.PythonModelQuery{Span: facts.Span(n), Scope: scope, Owner: owner, Expression: facts.PythonModelExpr{Kind: "name", Name: name}}, names: map[string]bool{first: true}, gq: true, node: n})
}

// target marks an assignment target, which reads no query.
func (q *queryCapture) target(n *parse.Node) {
	if n != nil {
		q.inner[unwrapModel(n)] = true
	}
}

// link applies the capture filter of one chain link and gate GQ's
// receiver-name test; it also returns the first segment of a passing session
// method's dotted receiver, for GQ's annotation test.
func (q *queryCapture) link(n *parse.Node) (keep, gq bool, receiver string) {
	callee := unwrapModel(n.Fields["function"])
	if callee == nil {
		return false, false, ""
	}
	dotted := dottedModel(callee)
	name := lastSegment(dotted)
	if callee.Kind == "attribute" {
		name = facts.Text(callee.Fields["attribute"])
	}
	if callee.Kind == "identifier" && q.imported[dotted] != "" {
		// An import alias names the imported function (insert as pg_insert).
		if queryFunctions[q.imported[dotted]] {
			keep = true
		}
	} else if queryFunctions[name] && dotted != "" && (!strings.Contains(dotted, ".") || q.imported[strings.SplitN(dotted, ".", 2)[0]] != "") {
		keep = true
	}
	if !queryMethods[name] && !legacyMethods[name] || callee.Kind != "attribute" {
		return keep, false, ""
	}
	var first *parse.Node
	for _, a := range callArgs(n) {
		if a.Kind != "keyword_argument" && a.Kind != "dictionary_splat" {
			first = unwrapModel(a)
			break
		}
	}
	if first == nil || first.Kind == "list_splat" {
		return keep, false, ""
	}
	switch first.Kind {
	case "string", "concatenated_string", "integer", "float", "true", "false", "none":
		return keep, false, ""
	}
	if (name == "get" || name == "get_one") && dottedModel(first) == "" {
		return keep, false, ""
	}
	object := dottedModel(callee.Fields["object"])
	if object == "" {
		return true, false, ""
	}
	return true, (gateMethods[name] || legacyMethods[name]) && sessionNamed(lastSegment(object)), strings.SplitN(object, ".", 2)[0]
}

// sessionNamed is gate GQ's spelling test.
func sessionNamed(s string) bool {
	return strings.Contains(strings.ToLower(s), "session")
}

// reduceQueryWith reduces a chain link and its arguments. Links of one chain
// share a depth; arguments go one level deeper, up to queryDepth. Keyword
// values are not read and keep their names only.
//
// With names (a chain that is a statement or a legacy query, version 4)
// operators, comparisons and keyword values are read too, up to
// statementDepth, and an unread part keeps the dotted names it holds: the
// tables a condition adds to the statement come from them.
func reduceQueryWith(n *parse.Node, depth int, names bool) facts.PythonModelExpr {
	n = unwrapModel(n)
	unread := func(n *parse.Node) facts.PythonModelExpr {
		e := facts.PythonModelExpr{Kind: "other"}
		if names {
			e.Args = heldNames(n)
		}
		return e
	}
	limit := queryDepth
	if names {
		limit = statementDepth
	}
	if n == nil || depth > limit {
		return unread(n)
	}
	switch n.Kind {
	case "comparison_operator", "binary_operator", "boolean_operator", "not_operator", "unary_operator":
		if !names {
			return unread(n)
		}
		e := facts.PythonModelExpr{Kind: "operator"}
		var parts []*parse.Node
		for _, c := range n.Children {
			if c.Kind != "comment" {
				parts = append(parts, c)
				e.Args = append(e.Args, reduceQueryWith(c, depth+1, names))
			}
		}
		if n.Kind == "comparison_operator" && len(parts) == 2 && parts[1].Start >= parts[0].End && int(parts[1].Start-n.Start) <= len(n.Text) {
			if op := strings.TrimSpace(n.Text[parts[0].End-n.Start : parts[1].Start-n.Start]); op == "==" || op == "!=" {
				e.Kind, e.Name = "compare", op
			}
		}
		return e
	case "call":
		e := facts.PythonModelExpr{Kind: "call"}
		callee := unwrapModel(n.Fields["function"])
		if dotted := dottedModel(callee); dotted != "" {
			e.Name = dotted
		} else if callee != nil && callee.Kind == "attribute" {
			e.Name = facts.Text(callee.Fields["attribute"])
			object := reduceQueryWith(callee.Fields["object"], depth, names)
			e.Object = &object
		}
		for _, a := range callArgs(n) {
			switch a.Kind {
			case "keyword_argument":
				value := unread(a.Fields["value"])
				if names {
					value = reduceQueryWith(a.Fields["value"], depth+1, names)
				}
				e.Keywords = append(e.Keywords, facts.PythonModelKeyword{Name: facts.Text(a.Fields["name"]), Value: value})
			case "dictionary_splat":
				e.Keywords = append(e.Keywords, facts.PythonModelKeyword{Value: unread(a)})
			case "list_splat":
				e.Args = append(e.Args, unread(a))
			default:
				e.Args = append(e.Args, reduceQueryWith(a, depth+1, names))
			}
		}
		return e
	case "identifier", "attribute":
		if name := dottedModel(n); name != "" {
			return facts.PythonModelExpr{Kind: "name", Name: name}
		}
	case "list", "tuple":
		kind := "tuple"
		if n.Kind == "list" {
			kind = "list"
		}
		e := facts.PythonModelExpr{Kind: kind}
		for _, c := range n.Children {
			if c.Kind != "comment" {
				e.Args = append(e.Args, reduceQueryWith(c, depth+1, names))
			}
		}
		return e
	case "string", "concatenated_string", "integer", "float", "true", "false", "none":
		if names {
			// The text of a compared or written value is not kept.
			return facts.PythonModelExpr{Kind: "literal", LitKind: litKinds[n.Kind]}
		}
		// Literals as the model payload decodes them; an f-string with an
		// interpolation, %-formatting or a .format call is kind other.
		return reduceModel(n, depth, depth)
	}
	return unread(n)
}

// heldNames lists the distinct dotted names an expression holds, in source
// order, as kind name. A nested statement (select(...), session.query(...),
// User.query...) is a site of its own and is left out; a nested function's
// names are kept (a lambda predicate names the model it filters).
func heldNames(n *parse.Node) []facts.PythonModelExpr {
	var out []facts.PythonModelExpr
	seen := map[string]bool{}
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "identifier", "attribute":
			if name := dottedModel(n); name != "" {
				if !seen[name] {
					seen[name] = true
					out = append(out, facts.PythonModelExpr{Kind: "name", Name: name})
				}
				return
			}
		case "keyword_argument":
			walk(n.Fields["value"])
			return
		case "call":
			for _, l := range chainLinks(n) {
				if legacyLink(l) || queryFunctions[lastSegment(dottedModel(l.Fields["function"]))] {
					return
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(n)
	return out
}

// queryNames collects the first segment of every dotted name and callee in
// a reduced chain: the names a parameter annotation can prove.
func queryNames(e facts.PythonModelExpr, names map[string]bool) {
	if e.Name != "" && (e.Kind == "name" || e.Kind == "call" && e.Object == nil) {
		names[strings.SplitN(e.Name, ".", 2)[0]] = true
	}
	if e.Object != nil {
		queryNames(*e.Object, names)
	}
	for _, a := range e.Args {
		queryNames(a, names)
	}
}

// finish adds the chains, their objects and annotations of a file in gate G1
// or GQ to its payload m (nil when the file has none so far), and returns m
// as it is for any other file.
func (q *queryCapture) finish(root *parse.Node, g1 bool, scopes []facts.PythonScope, m *facts.PythonModels) *facts.PythonModels {
	// Gate GQ: a session method whose receiver is session-named, or is a
	// parameter of an enclosing function annotated with a session-named type
	// (db: DbSession, db: AsyncSession).
	sessionParams := map[int]map[string]bool{}
	for _, p := range q.params {
		if sessionNamed(p.node.Text) {
			if sessionParams[p.scope] == nil {
				sessionParams[p.scope] = map[string]bool{}
			}
			sessionParams[p.scope][p.name] = true
		}
	}
	gq := false
	for _, c := range q.candidates {
		gq = gq || c.gq
		for _, r := range c.receivers {
			for s := c.query.Scope; !gq && s > 0 && s < len(scopes); s = scopes[s].Parent {
				gq = sessionParams[s][r]
			}
		}
	}
	if !g1 && !gq {
		return m
	}
	parents := parentsOf(root)
	for i := range q.candidates {
		c := &q.candidates[i]
		c.query.PythonModelContext = contextOf(c.node, parents)
		c.query.Shadowed = lambdaParameters(c.node, parents)
	}
	updates := q.objects(parents, scopes)
	uses := q.uses(parents, scopes)
	var queries []facts.PythonModelQuery
	wanted := map[int]map[string]bool{} // function scope -> parameter names named by a chain in it or below
	want := func(scope int, names map[string]bool) {
		for s := scope; s > 0 && s < len(scopes); s = scopes[s].Parent {
			if scopes[s].Class {
				continue
			}
			if wanted[s] == nil {
				wanted[s] = map[string]bool{}
			}
			for name := range names {
				wanted[s][name] = true
			}
		}
	}
	for _, c := range q.candidates {
		queries = append(queries, c.query)
		want(c.query.Scope, c.names)
	}
	for _, u := range updates {
		names := map[string]bool{}
		sourceNames(u.Object.Sources, names)
		want(u.Scope, names)
	}
	byScope := map[int]map[string]facts.PythonModelExpr{}
	for _, p := range q.params {
		if !wanted[p.scope][p.name] {
			continue
		}
		if byScope[p.scope] == nil {
			byScope[p.scope] = map[string]facts.PythonModelExpr{}
		}
		byScope[p.scope][p.name] = reduceModel(p.node, 1, modelAnnotationDepth)
	}
	var annotations []facts.PythonModelAnnotations
	for scope, params := range byScope {
		annotations = append(annotations, facts.PythonModelAnnotations{Scope: scope, Parameters: params})
	}
	sort.Slice(annotations, func(i, j int) bool { return annotations[i].Scope < annotations[j].Scope })
	if m == nil {
		m = &facts.PythonModels{Version: facts.PythonModelsVersion}
	}
	m.Queries, m.Annotations, m.Uses, m.Updates, m.Returns = queries, annotations, uses, updates, q.returnAnnotations()
	return m
}
