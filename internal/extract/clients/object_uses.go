package clients

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Whether code may write an entry of an object the handed path rows read
// (HP-1, HP-U of docs/extract/clients.md). Every reference of the name that
// holds the object is looked at in the syntax tree. The list of uses that
// write nothing is closed: a use no case names counts as a write of every
// entry below it.

// objectName is a name that holds an object: at is where the function whose
// parameter it is starts, or where the declarator of the constant does; with
// value set, for a name of a constant pattern, where what it is given starts.
type objectName struct {
	file string
	at   int
	name string

	value bool
}

// objectEntryOf is an entry of the object a name holds.
type objectEntryOf struct {
	object objectName
	path   []string
}

const (
	// maxObjectBytes bounds the text whose trees are loaded for this.
	maxObjectBytes = 24 << 20
	// maxObjectFlow bounds the names and functions an object is followed to.
	maxObjectFlow = 8
	// maxObjectSteps bounds the uses looked at for one entry.
	maxObjectSteps = 2000
	// anyKey is a key that is not read.
	anyKey = "*"
)

// objectTree is the syntax tree of a file, nil when it is not read whole.
func (r *resolver) objectTree(file string) *syntax {
	if _, ok := r.sources[file]; !ok || r.unparsed[file] || !auditedJS(file) {
		return nil
	}
	s := r.source(file)
	if r.syntax.file != file {
		if r.objectBytes += len(s.src); r.objectBytes > maxObjectBytes {
			return nil
		}
	}
	r.syntax.load(file, s.src, s.text())
	if r.syntax.tree == nil || r.syntax.tree.broken {
		return nil
	}
	return r.syntax.tree
}

// entryWritten reports whether some code may write the entry.
func (r *resolver) entryWritten(e objectEntryOf) bool {
	key := e.object.file + "\x00" + strconv.Itoa(e.object.at) + strconv.FormatBool(e.object.value) + "\x00" + e.object.name + "\x00" + strings.Join(e.path, "\x00")
	if out, ok := r.writtenEntries[key]; ok {
		return out
	}
	if r.writtenEntries == nil {
		r.writtenEntries = map[string]bool{}
	}
	out := true
	if t := r.objectTree(e.object.file); t != nil {
		if scope := t.scopeOfName(e.object); scope != nil {
			u := objectUses{r: r, open: map[string]bool{}}
			out = u.written(heldObject{t: t, file: e.object.file, scope: scope, name: e.object.name}, e.path, 0)
		}
	}
	r.writtenEntries[key] = out
	return out
}

// scopeOfName is the function or block a name is visible in.
func (t *syntax) scopeOfName(o objectName) *parse.Node {
	n := t.root
	if o.value {
		var declarator *parse.Node
		for n != nil {
			if n.Kind == "variable_declarator" {
				declarator = n
			}
			n = childAt(n, o.at)
		}
		if declarator == nil {
			return nil
		}
		return t.blockOf(declarator)
	}
	for n != nil {
		if int(n.Start) == o.at && (functionLike(n) || n.Kind == "variable_declarator") {
			break
		}
		n = childAt(n, o.at)
	}
	if n == nil || functionLike(n) {
		return n
	}
	return t.blockOf(n)
}

// childAt is the child of a node that holds an offset.
func childAt(n *parse.Node, at int) *parse.Node {
	var out *parse.Node
	for _, c := range n.Children {
		if int(c.Start) <= at && at < int(c.End) {
			out = c
		}
	}
	return out
}

// blockOf is the scope a declarator binds its names in: the block, and for
// `var` the function.
func (t *syntax) blockOf(declarator *parse.Node) *parse.Node {
	p := t.parents[declarator]
	if p != nil && p.Kind == "variable_declaration" {
		for ; p != nil; p = t.parents[p] {
			if functionLike(p) || p.Kind == "generator_function_declaration" || p.Kind == "class_static_block" || p.Kind == "program" {
				return p
			}
		}
	}
	for ; p != nil; p = t.parents[p] {
		switch p.Kind {
		case "statement_block", "program", "for_statement", "for_in_statement", "switch_body", "class_static_block":
			return p
		}
	}
	return nil
}

// heldObject is a name with the part of the tree it is visible in.
type heldObject struct {
	t     *syntax
	file  string
	scope *parse.Node
	name  string
	// returned collects the entries that the function around the name returns
	// the object with, nil where its callers are not looked at.
	returned *[][]string
	function *parse.Node
}

type objectUses struct {
	r *resolver
	// open are the names being looked at, steps the uses looked at so far.
	open  map[string]bool
	steps int
}

// written reports whether a use of the name may write the entry at path.
func (u *objectUses) written(o heldObject, path []string, depth int) bool {
	if depth > maxObjectFlow {
		return true
	}
	key := o.file + "\x00" + strconv.Itoa(int(o.scope.Start)) + "\x00" + o.name + "\x00" + strings.Join(path, "\x00")
	if u.open[key] {
		return false
	}
	u.open[key] = true
	defer delete(u.open, key)
	var visit func(n *parse.Node) bool
	visit = func(n *parse.Node) bool {
		switch n.Kind {
		case "type_annotation", "type_arguments", "type_parameters", "type_query", "interface_declaration", "type_alias_declaration", "import_statement":
			return false
		case "identifier", "shorthand_property_identifier":
			if n.Text == "arguments" && functionLike(o.scope) {
				return true
			}
			return n.Text == o.name && u.use(o, n, path, depth)
		case "shorthand_property_identifier_pattern":
			return n.Text == o.name && o.t.assignedPattern(n)
		}
		if n != o.scope && redeclares(n, o.name) {
			return false
		}
		return slices.ContainsFunc(n.Children, visit)
	}
	return visit(o.scope)
}

// redeclares reports a function or block with another binding of the name.
func redeclares(n *parse.Node, name string) bool {
	switch {
	case functionLike(n) || n.Kind == "generator_function_declaration":
		if own := n.Fields["name"]; n.Kind == "function_expression" && own != nil && own.Text == name {
			return true
		}
		for _, field := range []string{"parameters", "parameter"} {
			if bindsName(n.Fields[field], name) {
				return true
			}
		}
	case n.Kind == "catch_clause":
		return bindsName(n.Fields["parameter"], name)
	case n.Kind == "for_in_statement":
		return loopDeclares(n) && bindsName(n.Fields["left"], name)
	case n.Kind == "statement_block" || n.Kind == "for_statement" || n.Kind == "switch_body" || n.Kind == "switch_case":
		for _, c := range n.Children {
			switch c.Kind {
			case "lexical_declaration":
				for _, d := range c.Children {
					if d.Kind == "variable_declarator" && bindsName(d.Fields["name"], name) {
						return true
					}
				}
			case "function_declaration", "class_declaration", "generator_function_declaration":
				if own := c.Fields["name"]; own != nil && own.Text == name {
					return true
				}
			case "switch_case", "switch_default":
				if redeclares(c, name) {
					return true
				}
			}
		}
	}
	return false
}

// loopDeclares reports a for-in or for-of loop that declares its variable.
func loopDeclares(n *parse.Node) bool {
	return n.Fields["kind"] != nil || slices.ContainsFunc(n.Tokens, func(t string) bool { return t == "const" || t == "let" || t == "var" })
}

// bindsName reports a parameter list or pattern that binds the name.
func bindsName(p *parse.Node, name string) bool {
	if p == nil {
		return false
	}
	switch p.Kind {
	case "identifier", "shorthand_property_identifier_pattern":
		return p.Text == name
	case "type_annotation", "property_identifier", "computed_property_name":
		return false
	case "required_parameter", "optional_parameter":
		return bindsName(p.Fields["pattern"], name)
	case "assignment_pattern", "object_assignment_pattern":
		return bindsName(p.Fields["left"], name)
	case "pair_pattern":
		return bindsName(p.Fields["value"], name)
	}
	return slices.ContainsFunc(p.Children, func(c *parse.Node) bool { return bindsName(c, name) })
}

// assignedPattern reports a name in a pattern that an assignment or a loop
// writes, not one that declares it.
func (t *syntax) assignedPattern(n *parse.Node) bool {
	for p := t.parents[n]; p != nil; p = t.parents[p] {
		switch p.Kind {
		case "object_pattern", "array_pattern", "pair_pattern", "rest_pattern", "object_assignment_pattern", "assignment_pattern":
			continue
		case "assignment_expression", "augmented_assignment_expression":
			return true
		case "for_in_statement":
			return !loopDeclares(p)
		}
		return false
	}
	return false
}

// declared reports the place a name is bound at.
func (t *syntax) declared(n *parse.Node) bool {
	p := t.parents[n]
	if p == nil {
		return false
	}
	switch p.Kind {
	case "required_parameter", "optional_parameter":
		return p.Fields["pattern"] == n
	case "formal_parameters", "rest_pattern", "array_pattern", "object_pattern":
		return true
	case "variable_declarator", "function_declaration", "generator_function_declaration", "function_expression", "class_declaration":
		return p.Fields["name"] == n
	case "arrow_function", "catch_clause":
		return p.Fields["parameter"] == n
	case "pair_pattern":
		return p.Fields["value"] == n
	case "assignment_pattern":
		return p.Fields["left"] == n
	case "export_specifier":
		return false
	}
	return false
}

// use reports whether one reference may write the entry at path.
func (u *objectUses) use(o heldObject, n *parse.Node, path []string, depth int) bool {
	if u.steps++; u.steps > maxObjectSteps {
		return true
	}
	t := o.t
	if t.declared(n) {
		return t.assignedPattern(n)
	}
	if n.Kind == "shorthand_property_identifier" {
		return u.flow(o, t.parents[n], append([]string{n.Text}, path...), depth)
	}
	// The members read from the name on: `o.init.method`.
	at := t.same(n)
	var read []string
	for p := t.parents[at]; p != nil; p = t.parents[at] {
		key := anyKey
		switch {
		case p.Kind == "member_expression" && p.Fields["object"] == at:
			key = text(p.Fields["property"])
		case p.Kind == "subscript_expression" && p.Fields["object"] == at:
			if index := p.Fields["index"]; index != nil && index.Kind == "string" {
				key = strings.Trim(index.Text, "'\"")
			}
		default:
			p = nil
		}
		if p == nil {
			break
		}
		read, at = append(read, key), t.same(p)
	}
	if p := t.parents[at]; len(read) > 0 && p != nil && p.Kind == "call_expression" && p.Fields["function"] == at {
		// A method may write the object it is called on.
		on := read[:len(read)-1]
		return len(on) < len(path) && along(on, path)
	}
	if !along(read, path) {
		return false
	}
	if t.written(at) {
		return true
	}
	if len(read) >= len(path) {
		return false
	}
	return u.flow(o, at, path[len(read):], depth)
}

// along reports two paths of which one starts with the other.
func along(a, b []string) bool {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] && a[i] != anyKey && b[i] != anyKey {
			return false
		}
	}
	return true
}

// flow reports whether the place the expression n stands in may write the
// entry at path of its value.
func (u *objectUses) flow(o heldObject, n *parse.Node, path []string, depth int) bool {
	t := o.t
	n = t.same(n)
	p := t.parents[n]
	if len(path) == 0 {
		return false
	}
	if p == nil {
		return true
	}
	switch p.Kind {
	case "expression_statement", "unary_expression", "update_expression", "template_substitution", "if_statement", "while_statement", "do_statement", "switch_statement", "switch_case":
		return false
	case "parenthesized_expression":
		// The condition of a statement.
		return false
	case "subscript_expression":
		return p.Fields["index"] != n
	case "await_expression":
		return u.flow(o, p, path, depth)
	case "return_statement", "arrow_function":
		if o.returned == nil || t.functionOf(p) != o.function {
			return true
		}
		*o.returned = append(*o.returned, path)
		return false
	case "binary_expression":
		switch operator(p) {
		case "&&", "||", "??":
			return u.flow(o, p, path, depth)
		}
		return false
	case "ternary_expression":
		return p.Fields["condition"] != n && u.flow(o, p, path, depth)
	case "for_in_statement":
		return p.Fields["right"] != n || !slices.Contains(p.Tokens, "in") && text(p.Fields["operator"]) != "in"
	case "pair":
		key := p.Fields["key"]
		if p.Fields["value"] != n {
			return false
		}
		name := anyKey
		if key != nil && key.Kind == "property_identifier" {
			name = key.Text
		} else if key != nil && key.Kind == "string" {
			name = strings.Trim(key.Text, "'\"")
		}
		return u.flow(o, t.parents[p], append([]string{name}, path...), depth)
	case "spread_element":
		// The entries are copied; the objects they hold are shared.
		g := t.parents[p]
		switch {
		case len(path) == 1 && g != nil && (g.Kind == "object" || g.Kind == "jsx_expression"):
			return false
		case g != nil && g.Kind == "object":
			return u.flow(o, g, path, depth)
		}
		return true
	case "variable_declarator":
		if p.Fields["value"] != n {
			return true
		}
		return u.bound(o, t.blockOf(p), p.Fields["name"], path, depth)
	case "arguments":
		return u.argument(o, p, n, path, depth)
	case "array":
		// The dependencies of a React hook are only compared.
		list := t.parents[p]
		if list == nil || list.Kind != "arguments" || t.parents[list].Kind != "call_expression" {
			return true
		}
		args := uncommented(list)
		return len(args) < 2 || args[0] == p || !u.r.reactCall(o.file, t.parents[list], "useEffect", "useLayoutEffect", "useInsertionEffect", "useMemo", "useCallback", "useImperativeHandle")
	case "jsx_expression":
		// The attribute of an element of the page (`style={o.style}`).
		a := t.parents[p]
		if a == nil || a.Kind != "jsx_attribute" {
			return true
		}
		name := t.parents[a].Fields["name"]
		return name == nil || name.Kind != "identifier" || name.Text == "" || name.Text[0] < 'a' || name.Text[0] > 'z'
	}
	return true
}

// bound follows the object into a name or a pattern that is bound to it.
func (u *objectUses) bound(o heldObject, scope, target *parse.Node, path []string, depth int) bool {
	if scope == nil || target == nil {
		return true
	}
	to := func(name string, path []string) bool {
		return len(path) > 0 && u.written(heldObject{o.t, o.file, scope, name, o.returned, o.function}, path, depth+1)
	}
	switch target.Kind {
	case "required_parameter", "optional_parameter":
		return u.bound(o, scope, target.Fields["pattern"], path, depth)
	case "assignment_pattern":
		return u.bound(o, scope, target.Fields["left"], path, depth)
	case "identifier":
		return to(target.Text, path)
	case "object_pattern":
	default:
		return true
	}
	taken := map[string]bool{}
	for _, c := range target.Children {
		key, value := "", c
		switch c.Kind {
		case "comment":
			continue
		case "shorthand_property_identifier_pattern":
			key = c.Text
		case "object_assignment_pattern":
			value = c.Fields["left"]
			key = text(value)
		case "pair_pattern":
			if k := c.Fields["key"]; k == nil || k.Kind != "property_identifier" {
				return true
			}
			key, value = c.Fields["key"].Text, c.Fields["value"]
			if value != nil && value.Kind == "assignment_pattern" {
				value = value.Fields["left"]
			}
		case "rest_pattern":
			if len(c.Children) != 1 || c.Children[0].Kind != "identifier" {
				return true
			}
			// The rest is a copy; the objects it holds are shared.
			if !taken[path[0]] && len(path) > 1 && to(c.Children[0].Text, path) {
				return true
			}
			continue
		default:
			return true
		}
		taken[key] = true
		if key != path[0] && path[0] != anyKey || len(path) == 1 {
			continue
		}
		if value == nil || value.Kind != "identifier" && value.Kind != "shorthand_property_identifier_pattern" {
			return true
		}
		if to(value.Text, path[1:]) {
			return true
		}
	}
	return false
}

// argument reports whether the function an object is handed to may write the
// entry, or give the object to code that may.
func (u *objectUses) argument(o heldObject, list, n *parse.Node, path []string, depth int) bool {
	r, call := u.r, o.t.parents[list]
	index := -1
	for i, a := range uncommented(list) {
		if a.Kind == "spread_element" {
			return true
		}
		if a == n {
			index = i
			break
		}
	}
	if index < 0 || call == nil || call.Kind != "call_expression" {
		return true
	}
	c, ok := r.clientAt(o.file, call)
	if !ok || c.Expression.Object == nil {
		return true
	}
	callee := *c.Expression.Object
	if callee.Kind == "member_expression" && callee.Object != nil && (callee.Name == "create" || instanceMembers[callee.Name]) && isAxios(r.resolve(o.file, c.Scope, *callee.Object, 0, nil)) || isAxios(r.resolve(o.file, c.Scope, callee, 0, nil)) {
		return false
	}
	if v := r.resolve(o.file, c.Scope, callee, 0, nil); v.kind == "external" && swrHooks[v.file][v.name] {
		return false
	}
	if r.readsOnly(o.file, c.Scope, callee) {
		switch callee.Name {
		case "freeze":
			// The object itself is given back.
			return u.flow(o, call, path, depth+1)
		case "values", "entries":
			// A list of what the entries hold.
			return len(path) > 1
		}
		return false
	}
	target := r.classTargets[siteKey(o.file, c.Span)]
	if target == "" {
		target = r.moduleTarget(o.file, c.Scope, callee)
	}
	_, file, _, err := contract.ParseIdentity(target)
	if err != nil || r.files[file].Routes == nil {
		return true
	}
	d := r.files[file].Routes
	at, known := d.ParameterScopes[target]
	if !known || at >= len(d.Scopes) {
		return true
	}
	t := r.objectTree(file)
	if t == nil {
		return true
	}
	f := t.functionAt(d.Scopes[at].Start)
	if f == nil {
		return true
	}
	params := uncommented(f.Fields["parameters"])
	if single := f.Fields["parameter"]; single != nil {
		params = []*parse.Node{single}
	}
	if index >= len(params) || params[0].Kind == "required_parameter" && text(params[0].Fields["pattern"]) == "this" {
		return true
	}
	var returned [][]string
	if u.bound(heldObject{t: t, file: file, returned: &returned, function: f}, f, params[index], path, depth+1) {
		return true
	}
	// What the function returns of the object goes where the call stands.
	return slices.ContainsFunc(returned, func(path []string) bool { return u.flow(o, call, path, depth+1) })
}

// functionOf is the innermost function around n, n itself included.
func (t *syntax) functionOf(n *parse.Node) *parse.Node {
	for ; n != nil && !functionLike(n); n = t.parents[n] {
	}
	return n
}

// functionAt is the function that starts at an offset.
func (t *syntax) functionAt(start int) *parse.Node {
	n := t.scopeOfName(objectName{at: start})
	if n == nil || !functionLike(n) {
		return nil
	}
	return n
}

// clientAt is the recorded call of a call expression.
func (r *resolver) clientAt(file string, call *parse.Node) (facts.ClientCall, bool) {
	if r.callsAt == nil {
		r.callsAt = map[string]map[[2]int]int{}
	}
	d := r.files[file].Routes
	index, ok := r.callsAt[file]
	if !ok {
		index = map[[2]int]int{}
		for i, c := range d.Clients {
			if c.Expression.Kind == "call_expression" {
				index[[2]int{c.Expression.Offset, c.Expression.Offset + len(c.Expression.Text)}] = i
			}
		}
		r.callsAt[file] = index
	}
	i, ok := index[[2]int{int(call.Start), int(call.End)}]
	if !ok {
		return facts.ClientCall{}, false
	}
	return d.Clients[i], true
}

// reactCall reports a call of one of React's functions.
func (r *resolver) reactCall(file string, call *parse.Node, names ...string) bool {
	c, ok := r.clientAt(file, call)
	if !ok || c.Expression.Object == nil {
		return false
	}
	callee := *c.Expression.Object
	name := callee.Name
	if callee.Kind == "member_expression" && callee.Object != nil && callee.Object.Kind == "identifier" {
		callee = *callee.Object
	}
	if callee.Kind != "identifier" || !slices.Contains(names, name) {
		return false
	}
	b, _, bound := r.binding(file, c.Scope, callee.Name)
	return bound && b.Module == "react" && (b.Export == name || b.Export == "default" || b.Export == "*")
}

// ownName reports a function that the name it is known by is bound to: a
// declaration, the value of a constant, an entry or a field, or one of these
// inside a function of React that calls it as it is. Any other function
// around it (`const Box = withTheme(function Box() {…})`) may call it with
// other arguments, or not at all.
func (r *resolver) ownName(file string, start int) bool {
	t := r.objectTree(file)
	if t == nil {
		return false
	}
	n := t.functionAt(start)
	if n == nil {
		return false
	}
	if n.Kind == "function_declaration" {
		return !t.assignedAgain(n)
	}
	if n.Kind == "method_definition" {
		return true
	}
	for range maxObjectFlow {
		n = t.same(n)
		p := t.parents[n]
		if p == nil {
			return false
		}
		switch p.Kind {
		case "variable_declarator", "export_statement", "pair", "public_field_definition", "field_definition":
			return true
		case "arguments":
			call := t.parents[p]
			if uncommented(p)[0] != n || !r.reactCall(file, call, "memo", "forwardRef", "lazy", "useCallback") {
				return false
			}
			n = call
		default:
			return false
		}
	}
	return false
}

// assignedAgain reports a function declaration whose name some code gives
// another value.
func (t *syntax) assignedAgain(f *parse.Node) bool {
	name := text(f.Fields["name"])
	scope := t.parents[f]
	for scope != nil && scope.Kind != "statement_block" && scope.Kind != "program" {
		scope = t.parents[scope]
	}
	if name == "" || scope == nil {
		return false
	}
	var visit func(n *parse.Node) bool
	visit = func(n *parse.Node) bool {
		switch n.Kind {
		case "identifier":
			return n.Text == name && t.written(n)
		case "shorthand_property_identifier_pattern":
			return n.Text == name && t.assignedPattern(n)
		}
		if n != scope && redeclares(n, name) {
			return false
		}
		return slices.ContainsFunc(n.Children, visit)
	}
	return visit(scope)
}

// assignedTargets lists the call sites whose target is a function declaration
// whose name is assigned again: another function may run there.
func (r *resolver) assignedTargets(targets map[string]string) map[string]bool {
	again := map[string]bool{}
	for _, target := range targets {
		again[target] = false
	}
	// The trees read here do not count for the bound of the objects.
	bytes := r.objectBytes
	for _, target := range slices.Sorted(maps.Keys(again)) {
		again[target] = r.functionAssigned(target)
	}
	r.objectBytes = bytes
	out := map[string]bool{}
	for site, target := range targets {
		if again[target] {
			out[site] = true
		}
	}
	return out
}

// functionAssigned is assignedAgain for a stored function.
func (r *resolver) functionAssigned(target string) bool {
	kind, file, name, err := contract.ParseIdentity(target)
	if err != nil || kind != "function" || r.files[file].Routes == nil {
		return false
	}
	d := r.files[file].Routes
	at, known := d.ParameterScopes[target]
	if !known || at >= len(d.Scopes) {
		return false
	}
	// Most names are never assigned: the text says so without a tree.
	name = name[strings.LastIndexByte(name, '.')+1:]
	src := string(r.source(file).src)
	if !strings.Contains(src, "function "+name) && !strings.Contains(src, "function* "+name) || !assignsName(src, name) {
		return false
	}
	t := r.objectTree(file)
	if t == nil {
		return false
	}
	f := t.functionAt(d.Scopes[at].Start)
	return f != nil && f.Kind == "function_declaration" && t.assignedAgain(f)
}

// assignsName reports a text that may hold an assignment of the name.
func assignsName(src, name string) bool {
	for at := 0; name != ""; {
		i := strings.Index(src[at:], name)
		if i < 0 {
			return false
		}
		start := at + i
		at = start + len(name)
		if start > 0 && (isIdentifierByte(src[start-1]) || src[start-1] == '.') || at < len(src) && isIdentifierByte(src[at]) {
			continue
		}
		rest := strings.TrimLeft(src[at:], " \t\r\n?|&,]})")
		if strings.HasPrefix(rest, "=") && !strings.HasPrefix(rest, "==") && !strings.HasPrefix(rest, "=>") {
			return true
		}
	}
	return false
}
