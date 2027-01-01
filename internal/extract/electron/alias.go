package electron

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// A member of an object has the value that is written only while nothing else
// can write it (row EL-N9): every place that names the object is followed, and
// ends in one of a closed list that only reads. Anything else, such as a
// second name that is written, a computed member, Object.assign or a function
// that is not read, leaves the members unknown.

// maxAliases bounds the places followed for one object.
const maxAliases = 400

type aliases struct {
	l    *linker
	want string
	left int
	seen map[loc]bool
	// flatOnly says that all members are texts or functions: what is read out of
	// the object leads to nothing that could be changed.
	flatOnly bool
	// tainted are the members whose own value may be changed by code that got
	// it: the others keep theirs. Only the constant itself has them.
	tainted map[string]bool
}

// past reports a value that was read out of the object followed.
func (a *aliases) past(hold int) bool { return hold < 0 && (a.want != "" || a.flatOnly) }

// readOnly reports that no name of a constant, here or in a file that imports
// it, may change its object. want is the member asked for, "" for any.
func (l *linker) readOnly(u *unit, d *decl, values []value, want string) (tainted []string, ok bool) {
	if fixed(d) || l.closedWhereWritten(values) {
		return nil, u.lookup(u.root, d.name) != d || !l.changedElsewhere(u.file, d.name, values)
	}
	near, steps := l.near, l.steps
	l.near = false
	defer func() { l.near, l.steps = near, steps }()
	a := &aliases{l: l, want: want, left: maxAliases, seen: map[loc]bool{}}
	a.flatOnly, a.tainted = a.plainMembers(values), map[string]bool{}
	ok = a.name(u, d, 0, 0)
	return slices.Sorted(maps.Keys(a.tainted)), ok
}

// fixed reports a constant that its own declaration closes: Object.freeze, or
// `as const`, whose members the compiler lets nobody write.
func fixed(d *decl) bool {
	if len(d.path) > 0 || d.value == nil {
		return false
	}
	n := d.value
	for n != nil && (n.Kind == "satisfies_expression" || n.Kind == "parenthesized_expression") {
		n = children(n)[0]
	}
	return n != nil && closes(n)
}

func closes(n *parse.Node) bool {
	if n.Kind == "as_expression" && asConst.MatchString(n.Text) {
		return true
	}
	c := calleeOf(n)
	return n.Kind == "call_expression" && c != nil && c.Text == "Object.freeze"
}

// closedWhereWritten reports values that are all lists or objects closed in
// that way where they are written: `const all = mac ? MAC : OTHER`.
func (l *linker) closedWhereWritten(values []value) bool {
	for _, v := range values {
		if v.kind != object && v.kind != array {
			return false
		}
		u, n := l.node(v.at)
		if n == nil {
			return false
		}
		p := u.parents[n]
		for p != nil && (p.Kind == "satisfies_expression" || p.Kind == "parenthesized_expression" || p.Kind == "arguments") {
			p = u.parents[p]
		}
		if p == nil || !closes(p) {
			return false
		}
	}
	return len(values) > 0
}

var asConst = regexp.MustCompile(`\bas\s+const\s*$`)

// name follows every use of a declared name. hold is how many members lead
// from it to the object: 0 for the object itself, 1 for a list that holds it.
func (a *aliases) name(u *unit, d *decl, hold, depth int) bool {
	at := u.at(d.node)
	at.kind += " " + d.name
	if a.seen[at] {
		return true
	}
	a.seen[at] = true
	if a.past(hold) {
		return true
	}
	if depth > 6 {
		return false
	}
	ok := true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if !ok || typeNodes[n.Kind] {
			return
		}
		if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier") && n.Text == d.name {
			if p := u.parents[n]; p != nil && (n.Kind != "identifier" || !declares(p, n)) && u.lookup(n, n.Text) == d {
				ok = a.use(u, n, hold, depth)
				return
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(u.root)
	if !ok || u.lookup(u.root, d.name) != d {
		return ok
	}
	for _, file := range slices.Compact(slices.Sorted(slices.Values(a.l.importersOf(u.file, d.name)))) {
		if file == u.file || a.l.test(file) {
			continue
		}
		iu := a.l.unit(file)
		if iu == nil {
			continue
		}
		for _, x := range iu.scope(iu.root) {
			switch a.l.imports(iu, x, u.file, d.name) {
			case importsName:
				if !a.name(iu, x, hold, depth+1) {
					return false
				}
			case importsModule:
				if !a.module(iu, x, d.name, hold, depth+1) {
					return false
				}
			}
		}
	}
	return true
}

// module follows the uses of ns.name for a module under a name.
func (a *aliases) module(u *unit, d *decl, name string, hold, depth int) bool {
	ok := true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if !ok || typeNodes[n.Kind] {
			return
		}
		if n.Kind == "member_expression" && nameOf(n) == name {
			if o := plain(n.Fields["object"]); o != nil && o.Kind == "identifier" && o.Text == d.name && u.lookup(o, o.Text) == d {
				ok = a.use(u, n, hold, depth)
				return
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(u.root)
	return ok
}

// reading are the functions that only read what they are given, iterating the
// methods of a list that hand its elements to a function.
var (
	reading   = regexp.MustCompile(`^(?:Object\.(?:keys|values|entries|freeze|seal|is|getOwnPropertyNames|hasOwn)|JSON\.stringify|console\.\w+|Array\.(?:isArray|from)|String|Boolean|Number|structuredClone|util\.inspect)$`)
	iterating = setOf("forEach", "map", "filter", "some", "every", "find", "findIndex", "flatMap", "includes", "indexOf", "join", "has", "get", "slice", "concat", "keys", "values", "entries", "at", "toString", "hasOwnProperty", "reduce")
	selfWrite = regexp.MustCompile(`\bthis\s*(?:\[|\.\s*[\w$]+\s*(?:[-+*/|&?]{0,2})=[^=]|\.\s*[\w$]+\s*=$)|\(\s*this\b|,\s*this\b|=\s*this\b`)
)

// use follows one expression that is the object, or holds it, outwards. A text
// or a function needs no following.
func (a *aliases) use(u *unit, n *parse.Node, hold, depth int) bool {
	return a.ends(u, n, hold, depth) || a.plainValue(u, n)
}

// member follows a member read out of the object itself. When it may be
// changed, that member alone is not known.
func (a *aliases) member(u *unit, n *parse.Node, depth int) bool {
	if a.ends(u, n, -1, depth) || a.plainValue(u, n) {
		return true
	}
	if a.tainted == nil || nameOf(n) == "" {
		return false
	}
	a.tainted[nameOf(n)] = true
	return true
}

func (a *aliases) ends(u *unit, n *parse.Node, hold, depth int) bool {
	if a.left--; a.left < 0 {
		return false
	}
	for step := 0; step < 20; step++ {
		p := outer(u, n)
		if p == nil {
			return true
		}
		is := func(field string) bool { return plain(p.Fields[field]) == n }
		switch p.Kind {
		case "member_expression":
			q := outer(u, p)
			if q == nil {
				return true
			}
			at := func(field string) bool { return plain(q.Fields[field]) == p }
			switch q.Kind {
			case "assignment_expression", "augmented_assignment_expression":
				if at("left") {
					return a.want != "" && nameOf(p) != a.want
				}
			case "update_expression":
				return a.want != "" && nameOf(p) != a.want
			case "unary_expression":
				if hasToken(q, "delete") {
					return a.want != "" && nameOf(p) != a.want
				}
			case "call_expression":
				if at("function") {
					return a.method(u, n, p, q, hold, depth)
				}
			}
			if hold == 0 && a.tainted != nil && !a.past(-1) {
				return a.member(u, p, depth)
			}
			n = p
			if a.flat(u, plain(p.Fields["object"])) {
				return true
			}
			if hold--; a.past(hold) || a.plainValue(u, n) {
				return true
			}
			continue
		case "subscript_expression":
			if is("index") {
				return true
			}
			q := outer(u, p)
			if q != nil && (q.Kind == "assignment_expression" || q.Kind == "augmented_assignment_expression") && plain(q.Fields["left"]) == p || q != nil && (q.Kind == "update_expression" || q.Kind == "unary_expression" && hasToken(q, "delete")) {
				return false
			}
			if q != nil && q.Kind == "call_expression" && plain(q.Fields["function"]) == p {
				return true
			}
			n = p
			if a.flat(u, plain(p.Fields["object"])) {
				return true
			}
			if hold--; a.past(hold) || a.plainValue(u, n) {
				return true
			}
			continue
		case "call_expression":
			// What is called is a function.
			return is("function")
		case "variable_declarator":
			if !is("value") {
				return true
			}
			return a.pattern(u, p.Fields["name"], p, hold, depth, false)
		case "for_in_statement":
			if !is("right") {
				return true
			}
			of := a.l.fresh(u, n)
			if a.plainItems(of) || onlyKeys(of, "keys") {
				return true
			}
			return a.pattern(u, p.Fields["left"], p.Fields["body"], hold-1, depth, onlyKeys(of, "entries"))
		case "arguments":
			return a.argument(u, u.parents[p], p, n, hold, depth)
		case "pair":
			if !is("value") {
				return true
			}
			n = u.parents[p]
			hold++
			continue
		case "object", "array":
			n = p
			hold++
			continue
		case "await_expression":
			n = p
			continue
		case "spread_element":
			// A copy: its members are texts, or are followed as what they are.
			return true
		case "ternary_expression":
			if is("condition") {
				return true
			}
			n = p
			continue
		case "binary_expression":
			if hasToken(p, "||") || hasToken(p, "??") || hasToken(p, "&&") {
				n = p
				continue
			}
			return true
		case "expression_statement", "if_statement", "unary_expression", "template_substitution", "export_statement", "export_specifier", "while_statement", "extends_clause", "class_heritage":
			return true
		case "assignment_expression":
			if !is("right") {
				return false
			}
			left := plain(p.Fields["left"])
			text := strings.TrimPrefix(left.Text, "module.")
			if text == "exports" || strings.HasPrefix(text, "exports.") {
				return true
			}
			if pageName.MatchString(left.Text) {
				// window.api = api, beside exposeInMainWorld: the page's calls of
				// it are read.
				return true
			}
			if left.Kind == "member_expression" && left.Fields["object"].Kind == "this" {
				return a.field(u, left, hold, depth)
			}
			if left.Kind == "identifier" {
				if d := u.lookup(left, left.Text); d != nil {
					return a.name(u, d, hold, depth+1)
				}
			}
			return false
		case "public_field_definition", "field_definition":
			return a.fieldNamed(u, p, memberKey(p), hold, depth)
		case "return_statement", "arrow_function":
			if p.Kind == "arrow_function" && !is("body") {
				return true
			}
			fn := p
			if p.Kind == "return_statement" {
				fn = u.function(p)
			}
			return fn != nil && a.returned(u, fn, hold, depth)
		}
		return false
	}
	return false
}

// flat reports an object of texts and functions only: a member that is read
// leads to nothing that could be changed.
func (a *aliases) flat(u *unit, n *parse.Node) bool {
	return a.plainMembers(a.l.fresh(u, n))
}

func (a *aliases) plainMembers(values []value) bool {
	got := slices.Clone(values)
	for i, v := range got {
		if v.kind == array || v.kind == entries {
			continue
		}
		if v.kind != object {
			return false
		}
		got[i].kind, got[i].text = entries, "entries"
	}
	return a.plainItems(got)
}

func isPlain(v value) bool {
	switch v.kind {
	case text, function, absent, method, token, external, class:
		return true
	}
	return false
}

var pageName = regexp.MustCompile(`^\(?(?:window|globalThis)(?:\s+as\s+\w+\))?\s*[.\[]`)

// plainItems reports lists of texts and functions, or of entries with them.
func (a *aliases) plainItems(lists []value) bool {
	if len(lists) == 0 {
		return false
	}
	near, steps := a.l.near, a.l.steps
	defer func() { a.l.near, a.l.steps = near, steps }()
	for _, v := range lists {
		a.l.near, a.l.steps = false, 0
		items, _, whole := a.l.items(v, 0)
		if !whole {
			return false
		}
		for _, i := range items {
			if i.kind == pair {
				a.l.steps = 0
				if slices.ContainsFunc(a.l.members(one(i), "#1", 0), func(m value) bool { return !isPlain(m) }) {
					return false
				}
			} else if !isPlain(i) {
				return false
			}
		}
	}
	return true
}

// plainValue reports a member that is a text, a function or nothing: nobody
// can change it through its value.
func (a *aliases) plainValue(u *unit, n *parse.Node) bool {
	got := a.l.fresh(u, n)
	return len(got) > 0 && !slices.ContainsFunc(got, func(v value) bool { return !isPlain(v) })
}

// returned follows the calls of a function that gives the object back.
func (a *aliases) returned(u *unit, fn *parse.Node, hold, depth int) bool {
	at := u.at(fn)
	if a.seen[at] {
		return true
	}
	a.seen[at] = true
	if depth > 4 {
		return false
	}
	callers := a.l.callers(at)
	if len(callers) == 0 {
		return false
	}
	for _, c := range callers {
		cu, n := a.l.node(c.at)
		if n == nil || !a.use(cu, n, hold, depth+1) {
			return false
		}
	}
	return true
}

// onlyKeys reports lists that Object.keys or Object.entries gives: a key is a
// text.
func onlyKeys(values []value, mode string) bool {
	return len(values) > 0 && !slices.ContainsFunc(values, func(v value) bool { return v.kind != entries || v.text != mode })
}

func (a *aliases) pattern(u *unit, pattern, from *parse.Node, hold, depth int, keys bool) bool {
	if pattern == nil || strings.Contains(pattern.Text, "...") {
		return false
	}
	ok := true
	bind(pattern, nil, nil, func(name string, _ []string, _ *parse.Node) {
		if !ok {
			return
		}
		d := u.lookup(from, name)
		if d == nil {
			ok = false
			return
		}
		if a.past(hold-len(d.path)) || keys && len(d.path) > 0 && d.path[0] == "#0" {
			return
		}
		if len(d.path) > 0 {
			a.l.steps = 0
			got := a.l.declaredOnce(u, d)
			if len(got) > 0 && !slices.ContainsFunc(got, func(v value) bool { return !isPlain(v) }) {
				return
			}
		}
		if ok = a.name(u, d, hold-len(d.path), depth+1); !ok && hold == 0 && len(d.path) > 0 && a.tainted != nil {
			a.tainted[d.path[0]] = true
			ok = true
		}
	})
	return ok
}

// method is a call o.name(...) of the object n.
func (a *aliases) method(u *unit, n, member, call *parse.Node, hold, depth int) bool {
	name := nameOf(member)
	if hold == 0 && a.want != "" {
		// What the methods of the instance write is read in the class.
		return true
	}
	got := a.l.fresh(u, n)
	if len(got) == 0 {
		return false
	}
	for _, v := range got {
		switch v.kind {
		case array, entries:
			if fills[name] || !iterating[name] {
				return false
			}
		case object:
			_, o := a.l.node(v.at)
			if o == nil || selfWrite.MatchString(o.Text) {
				return false
			}
		case instance, self:
			// What the methods write is read in the class.
		case token, method, external, function, text, absent:
			// Nothing of the project's.
		default:
			return false
		}
	}
	texts := a.plainItems(got) || onlyKeys(got, "keys")
	for i, arg := range argumentsOf(call) {
		if texts {
			break
		}
		if f := plain(arg); isFunction(f) {
			// It gets the elements.
			at := 0
			if name == "reduce" {
				at = 1
			}
			if i == 0 && !a.parameter(u, f, at, hold-1, depth, onlyKeys(got, "entries")) {
				return false
			}
		} else if i == 0 && iterating[name] && f != nil && f.Kind == "identifier" && (name == "forEach" || name == "map") {
			return false
		}
	}
	if name == "forEach" || name == "join" || name == "some" || name == "every" || name == "includes" || name == "has" || name == "indexOf" {
		return true
	}
	if slices.ContainsFunc(got, func(v value) bool { return v.kind == instance || v.kind == self || v.kind == object }) {
		return true
	}
	return a.use(u, call, hold, depth+1)
}

func (a *aliases) parameter(u *unit, fn *parse.Node, index, hold, depth int, keys bool) bool {
	at := u.at(fn)
	at.kind += " " + string(rune('0'+index))
	if a.seen[at] {
		return true
	}
	a.seen[at] = true
	if depth > 5 || fn == nil || argumentsWord.MatchString(fn.Text) {
		return false
	}
	for _, d := range u.scope(fn) {
		if d.kind != declParameter || d.index != index || keys && len(d.path) > 0 && d.path[0] == "#0" {
			continue
		}
		if slices.Contains(d.path, rest) || !a.name(u, d, hold, depth+1) {
			return false
		}
	}
	return true
}

func (a *aliases) argument(u *unit, call, list, n *parse.Node, hold, depth int) bool {
	c := calleeOf(call)
	if call.Kind == "new_expression" {
		c = plain(call.Fields["constructor"])
		if c != nil && (c.Text == "Set" || c.Text == "Map") {
			return true
		}
	}
	if c == nil {
		return false
	}
	if strings.HasSuffix(c.Text, "exposeInMainWorld") {
		// The page gets a copy.
		return true
	}
	if reading.MatchString(c.Text) {
		if strings.HasPrefix(c.Text, "Object.") && !strings.HasSuffix(c.Text, "keys") && call.Kind == "call_expression" {
			return a.use(u, call, hold, depth+1)
		}
		return true
	}
	if c.Kind == "member_expression" && (nameOf(c) == "includes" || nameOf(c) == "indexOf" || nameOf(c) == "has" || nameOf(c) == "get") {
		return true
	}
	index := slices.IndexFunc(children(list), func(x *parse.Node) bool { return x.Start <= n.Start && x.End >= n.End })
	callee := a.l.known(a.l.calleeValues(u, call))
	if len(callee) == 0 || index < 0 {
		return false
	}
	for _, f := range callee {
		if f.kind != function {
			return false
		}
		fu, fn := a.l.node(f.at)
		if fn == nil || !a.parameter(fu, fn, index, hold, depth+1, false) {
			return false
		}
	}
	return true
}

// field follows this.name of the class around an assignment.
func (a *aliases) field(u *unit, left *parse.Node, hold, depth int) bool {
	return a.fieldNamed(u, left, nameOf(left), hold, depth)
}

func (a *aliases) fieldNamed(u *unit, at *parse.Node, name string, hold, depth int) bool {
	var class *parse.Node
	for c := u.parents[at]; c != nil; c = u.parents[c] {
		if slices.Contains(u.classes, c) {
			class = c
			break
		}
	}
	if class == nil || depth > 5 {
		return false
	}
	key := u.at(class)
	key.kind += " ." + name
	if a.seen[key] {
		return true
	}
	a.seen[key] = true
	ok := true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if !ok || typeNodes[n.Kind] {
			return
		}
		if n.Kind == "member_expression" && n.Fields["object"].Kind == "this" && nameOf(n) == name {
			if p := outer(u, n); p != nil && p.Kind == "assignment_expression" && plain(p.Fields["left"]) == n {
				return
			}
			ok = a.use(u, n, hold, depth+1)
			return
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(class.Fields["body"])
	if !ok || strings.HasPrefix(name, "#") {
		return ok
	}
	// x.name of an instance elsewhere: followed no further.
	for _, file := range append([]string{u.file}, a.l.importersOf(u.file, a.l.rootName(u, class))...) {
		if namesMember(a.l.in.Sources[file], name) {
			return false
		}
	}
	return true
}

// closed reports that every instance of a class, and every `this` in it and in
// the classes that extend it, only runs methods and reads members.
func (l *linker) closed(at loc, want string) bool {
	key := fieldKey{at, want}
	if yes, ok := l.closedFor[key]; ok {
		return yes
	}
	if l.closedFor == nil {
		l.closedFor = map[fieldKey]bool{}
	}
	l.closedFor[key] = true
	near, steps := l.near, l.steps
	l.near = false
	a := &aliases{l: l, want: want, left: maxAliases, seen: map[loc]bool{}}
	yes := a.class(at, 0)
	l.near, l.steps = near, steps
	l.closedFor[key] = yes
	return yes
}

func (a *aliases) class(at loc, depth int) bool {
	u, n := a.l.node(at)
	if n == nil || depth > 5 {
		return false
	}
	ok := true
	var visit func(x *parse.Node)
	visit = func(x *parse.Node) {
		if !ok || typeNodes[x.Kind] {
			return
		}
		if x.Kind == "this" {
			if p := outer(u, x); p == nil || p.Kind != "member_expression" || plain(p.Fields["object"]) != x {
				ok = a.use(u, x, 0, depth)
			}
			return
		}
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit(n.Fields["body"])
	if !ok {
		return false
	}
	files := append([]string{u.file}, a.l.importersOf(u.file, a.l.rootName(u, n))...)
	slices.Sort(files)
	for _, file := range slices.Compact(files) {
		fu := a.l.unit(file)
		if fu == nil || a.l.test(file) {
			continue
		}
		for _, x := range fu.news {
			got := a.l.fresh(fu, x.Fields["constructor"])
			if slices.ContainsFunc(got, func(v value) bool { return v.kind == class && v.at == at }) && !a.use(fu, x, 0, depth+1) {
				return false
			}
		}
	}
	for _, sub := range a.l.extendedBy(at) {
		if !a.class(sub, depth+1) {
			return false
		}
	}
	return true
}

type importKind int

const (
	importsNothing importKind = iota
	importsName
	importsModule
)

// imports says how a name of a file stands for a name of the module from.
func (l *linker) imports(u *unit, x *decl, from, name string) importKind {
	leads := func(module string) bool {
		to, ok := l.module(u.file, module)
		return ok && (to == from || slices.Contains(l.passing[from], to))
	}
	switch {
	case x.kind == declImport:
		if x.typeOnly || !leads(x.module) {
			return importsNothing
		}
		if x.export == "*" || x.export == "default" {
			return importsModule
		}
		if x.export == name {
			return importsName
		}
		// export { name as other }
		for _, file := range append([]string{from}, l.passing[from]...) {
			for _, c := range l.in.TypeScript[file].ExportClauses {
				if c.Name == name && c.Alias == x.export {
					return importsName
				}
			}
		}
		return importsNothing
	case x.kind == declVariable && x.value != nil:
		c := plain(x.value)
		if c == nil || c.Kind != "call_expression" || calleeOf(c) == nil || calleeOf(c).Text != "require" || len(argumentsOf(c)) != 1 {
			return importsNothing
		}
		spec, _ := literal(argumentsOf(c)[0])
		if !leads(spec) {
			return importsNothing
		}
		if len(x.path) == 0 {
			return importsModule
		}
		if x.path[0] == name {
			return importsName
		}
	}
	return importsNothing
}

// declaredOnce reads a name with a budget of its own.
func (l *linker) declaredOnce(u *unit, d *decl) []value {
	near, steps := l.near, l.steps
	l.near, l.steps = false, 0
	out := l.declared(u, d, nil, 0)
	l.near, l.steps = near, steps
	return out
}
