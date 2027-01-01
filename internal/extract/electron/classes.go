package electron

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

type fieldKind int

const (
	// fieldUnknown is a member with more than one value.
	fieldUnknown fieldKind = iota
	// fieldAbsent is one the class itself does not have.
	fieldAbsent
	fieldMethod
	// fieldValue is a field whose one value is the expression at node.
	fieldValue
	// fieldParameter is a parameter property of the constructor.
	fieldParameter
)

type field struct {
	kind  fieldKind
	node  loc
	index int
}

type fieldKey struct {
	class loc
	name  string
}

func constructorOf(class *parse.Node) *parse.Node {
	for _, m := range children(class.Fields["body"]) {
		if m.Kind == "method_definition" && keyOf(m.Fields["name"]) == "constructor" {
			return m
		}
	}
	return nil
}

// superOf is the expression a class extends.
func superOf(class *parse.Node) *parse.Node {
	for _, c := range children(class) {
		if c.Kind != "class_heritage" {
			continue
		}
		for _, h := range children(c) {
			switch h.Kind {
			case "extends_clause":
				return h.Fields["value"]
			case "implements_clause":
			default:
				return h
			}
		}
	}
	return nil
}

func memberKey(m *parse.Node) string {
	if m.Kind == "field_definition" {
		return keyOf(m.Fields["property"])
	}
	return keyOf(m.Fields["name"])
}

// field finds what a class says about a member: it has a value only when no
// other statement and no class that extends this one may give it another (row
// EL-M3).
func (l *linker) field(at loc, name string) field {
	key := fieldKey{at, name}
	if f, ok := l.fields[key]; ok {
		return f
	}
	l.fields[key] = field{}
	f := l.fieldOf(at, name)
	if f.kind != fieldAbsent && f.kind != fieldUnknown && !strings.HasPrefix(name, "#") && l.overridden(at, name, map[loc]bool{}) {
		f = field{}
	}
	l.fields[key] = f
	return f
}

func (l *linker) fieldOf(at loc, name string) field {
	u, n := l.node(at)
	if n == nil {
		return field{}
	}
	f := field{kind: fieldAbsent}
	declared := false
	for _, m := range children(n.Fields["body"]) {
		if memberKey(m) != name {
			continue
		}
		if f.kind != fieldAbsent {
			return field{}
		}
		switch m.Kind {
		case "method_definition":
			if hasToken(m, "get") || hasToken(m, "set") {
				return field{}
			}
			f = field{kind: fieldMethod, node: u.at(m)}
		case "public_field_definition", "field_definition":
			declared = true
			if v := m.Fields["value"]; v != nil && v.Kind != "null" && v.Text != "undefined" {
				f = field{kind: fieldValue, node: u.at(v)}
			}
		case "method_signature":
			// An overload.
		default:
			return field{}
		}
	}
	constructor := constructorOf(n)
	if constructor != nil {
		for i, p := range parameters(constructor) {
			if (hasToken(p, "readonly") || len(p.Children) > 0 && p.Children[0].Kind == "accessibility_modifier") && p.Fields["pattern"] != nil && p.Fields["pattern"].Text == name {
				if f.kind != fieldAbsent {
					return field{}
				}
				f = field{kind: fieldParameter, node: u.at(constructor), index: i}
			}
		}
	}
	given, open := l.assignments(u, n, constructor, name)
	switch {
	case open || len(given) > 1:
		return field{}
	case len(given) == 1:
		if given[0] == nil || f.kind == fieldMethod || f.kind == fieldParameter {
			return field{}
		}
		f = field{kind: fieldValue, node: u.at(given[0])}
	}
	if f.kind == fieldAbsent && declared {
		return field{}
	}
	if f.kind == fieldValue && l.setOutside(u, n, name) {
		return field{}
	}
	if (f.kind == fieldValue || f.kind == fieldParameter) && !l.closed(at, name) {
		tag("EL-N9")
		return field{}
	}
	return f
}

// assignments are the values that the statements of a class give to
// this.name: nil for one that is no plain statement of the constructor. open
// says that a statement may give any member a value.
func (l *linker) assignments(u *unit, n, constructor *parse.Node, name string) (given []*parse.Node, open bool) {
	own := func(x *parse.Node) bool {
		x = plain(x)
		return x != nil && x.Kind == "member_expression" && x.Fields["object"].Kind == "this" && nameOf(x) == name
	}
	var visit func(*parse.Node)
	visit = func(x *parse.Node) {
		switch x.Kind {
		case "assignment_expression":
			left := plain(x.Fields["left"])
			switch {
			case own(left):
				right := plain(x.Fields["right"])
				if right != nil && (right.Kind == "null" || right.Text == "undefined") {
					break
				}
				s := u.parents[x]
				if constructor == nil || s.Kind != "expression_statement" || u.parents[s] != constructor.Fields["body"] {
					right = nil
				}
				given = append(given, right)
			case left != nil && left.Kind == "subscript_expression" && left.Fields["object"].Kind == "this":
				if key, ok := literal(left.Fields["index"]); !ok || key == name {
					open = true
				}
			case left != nil && (left.Kind == "object_pattern" || left.Kind == "array_pattern") && strings.Contains(left.Text, "this."+name):
				open = true
			}
		case "augmented_assignment_expression":
			if own(x.Fields["left"]) {
				open = true
			}
		case "update_expression":
			if own(x.Fields["argument"]) {
				open = true
			}
		case "call_expression":
			c := calleeOf(x)
			if args := argumentsOf(x); c != nil && c.Kind == "member_expression" && len(args) > 0 && args[0].Kind == "this" && c.Fields["object"].Text == "Object" && (nameOf(c) == "assign" || strings.HasPrefix(nameOf(c), "define")) {
				open = true
			}
			// this.list.push(...)
			if c != nil && c.Kind == "member_expression" && fills[nameOf(c)] && own(c.Fields["object"]) {
				open = open || l.listField(n, name)
			}
		}
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit(n.Fields["body"])
	return given, open
}

// listField reports a field that starts as a list, a Set or an object.
func (l *linker) listField(class *parse.Node, name string) bool {
	for _, m := range children(class.Fields["body"]) {
		if memberKey(m) == name && m.Fields["value"] != nil {
			v := plain(m.Fields["value"])
			return v.Kind == "array" || v.Kind == "new_expression"
		}
	}
	return true
}

// setOutside reports a statement `x.name = ...` in the class's file or one
// that imports the class.
func (l *linker) setOutside(u *unit, n *parse.Node, name string) bool {
	if strings.HasPrefix(name, "#") {
		return false
	}
	files := append([]string{u.file}, l.importersOf(u.file, l.rootName(u, n))...)
	for _, file := range files {
		if setsMember(l.in.Sources[file], name) {
			return true
		}
	}
	return false
}

var extending = regexp.MustCompile(`\bextends\s+(?:[\w$]+\s*\.\s*)*([\w$]+)`)

// overridden reports a class of the repository that extends this one and has a
// member of the same name.
func (l *linker) overridden(at loc, name string, seen map[loc]bool) bool {
	if seen[at] {
		return false
	}
	seen[at] = true
	for _, sub := range l.extendedBy(at) {
		u, n := l.node(sub)
		if n == nil {
			continue
		}
		for _, m := range children(n.Fields["body"]) {
			if memberKey(m) == name && !strings.HasPrefix(m.Kind, "abstract") {
				return true
			}
		}
		if given, open := l.assignments(u, n, nil, name); open || len(given) > 0 {
			return true
		}
		if l.overridden(sub, name, seen) {
			return true
		}
	}
	return false
}

// extendedBy are the classes that extend a class.
func (l *linker) extendedBy(at loc) []loc {
	if out, ok := l.subclasses[at]; ok {
		return out
	}
	l.subclasses[at] = nil
	if l.extends == nil {
		l.extends = map[string][]string{}
		for file, source := range l.in.Sources {
			if !scriptFile(file) || l.test(file) || !bytes.Contains(source, []byte("extends")) {
				continue
			}
			l.extends[""] = append(l.extends[""], file)
			for _, m := range extending.FindAllSubmatch(source, -1) {
				l.extends[string(m[1])] = append(l.extends[string(m[1])], file)
			}
		}
	}
	u, n := l.node(at)
	if n == nil {
		return nil
	}
	root := l.rootName(u, n)
	files := []string{u.file}
	if name := n.Fields["name"]; name != nil {
		files = append(files, l.extends[name.Text]...)
	}
	files = append(files, l.extends[root]...)
	for _, file := range files {
		l.rests(file)
	}
	for _, file := range l.importersOf(u.file, root) {
		if slices.Contains(l.extends[""], file) {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	var out []loc
	for _, file := range slices.Compact(files) {
		su := l.unit(file)
		if su == nil {
			continue
		}
		for _, c := range su.classes {
			if s := superOf(c); s != nil && su.at(c) != at {
				if got := l.known(l.fresh(su, s)); slices.ContainsFunc(got, func(v value) bool { return v.kind == class && v.at == at }) {
					out = append(out, su.at(c))
				}
			}
		}
	}
	l.subclasses[at] = out
	return out
}

// fresh reads an expression with a budget of its own, inside another reading.
func (l *linker) fresh(u *unit, n *parse.Node) []value {
	near, steps := l.near, l.steps
	l.near, l.steps = false, 0
	out := l.eval(u, n, nil, 0)
	l.near, l.steps = near, steps
	return out
}

// making is the call that runs a constructor: `new X()` or `super()`.
type making struct {
	at   loc
	args *env
}

// classMember reads a method, or a field with one value: its initializer, a
// statement of the constructor or a parameter property, of the class or of one
// it extends.
func (l *linker) classMember(v value, name string, depth int) []value {
	c, ok := l.classOf(v, depth)
	if !ok {
		return nothing
	}
	var by *making
	e := v.env
	if v.kind == instance {
		by = &making{v.at, v.env}
		e = within(c.env, v.env)
	}
	return l.memberOf(c.at, e, by, name, depth, 0)
}

func (l *linker) memberOf(at loc, e *env, by *making, name string, depth, level int) []value {
	u, n := l.node(at)
	if n == nil || level > 5 {
		return nothing
	}
	constructor := constructorOf(n)
	if by != nil && constructor != nil {
		e = &env{parent: e, key: u.at(constructor), call: by.at, args: by.args}
	}
	f := l.field(at, name)
	switch f.kind {
	case fieldMethod:
		return one(value{kind: function, at: f.node, env: e})
	case fieldValue:
		fu, fn := l.node(f.node)
		return l.eval(fu, fn, e, depth)
	case fieldParameter:
		fallback := (*parse.Node)(nil)
		if p := parameters(constructor); f.index < len(p) {
			fallback = p[f.index].Fields["value"]
		}
		return l.parameter(u, &decl{kind: declParameter, name: name, node: constructor, index: f.index, fallback: fallback}, e, depth)
	case fieldAbsent:
		from := superOf(n)
		if from == nil {
			return nothing
		}
		got := l.eval(u, from, e, depth)
		if len(got) != 1 || got[0].kind != class || got[0].at == at {
			return nothing
		}
		next := by
		if constructor != nil {
			next = nil
			if call := superCall(u, constructor); call != nil {
				next = &making{u.at(call), e}
			}
		}
		return l.memberOf(got[0].at, within(got[0].env, e), next, name, depth, level+1)
	}
	return nothing
}

func superCall(u *unit, constructor *parse.Node) *parse.Node {
	for _, c := range u.calls {
		if f := c.Fields["function"]; f != nil && f.Kind == "super" && u.inside(c, constructor) {
			return c
		}
	}
	return nil
}

// constructorsOf are the constructors that `new` of a class runs first.
func (l *linker) constructorsOf(v value, level int) []value {
	u, n := l.node(v.at)
	if n == nil || level > 5 {
		return nil
	}
	if c := constructorOf(n); c != nil {
		return one(value{kind: function, at: u.at(c), env: v.env})
	}
	var out []value
	if from := superOf(n); from != nil {
		for _, s := range l.read(u, from, v.env) {
			if s.kind == class && s.at != v.at {
				out = append(out, l.constructorsOf(s, level+1)...)
			}
		}
	}
	return out
}

// typed is an instance of the class that a parameter's type names, when no
// call that was read gives the parameter and the class is constructed once or
// by a container.
func (l *linker) typed(v value) (value, bool) {
	key := parameterKey(v.at, v.index, nil)
	if t, ok := l.types[key]; ok {
		return t, t.kind == self
	}
	l.types[key] = value{}
	u, n := l.node(v.at)
	if n == nil {
		return value{}, false
	}
	params := parameters(n)
	if v.index >= len(params) || params[v.index].Fields["type"] == nil {
		return value{}, false
	}
	m := typeName.FindStringSubmatch(params[v.index].Fields["type"].Text)
	if m == nil {
		return value{}, false
	}
	near, steps := l.near, l.steps
	l.near, l.steps = false, 0
	defer func() { l.near, l.steps = near, steps }()
	d := u.lookup(u.root, m[1])
	if d == nil {
		return value{}, false
	}
	var got []value
	switch d.kind {
	case declClass:
		got = l.declared(u, d, nil, 0)
	case declImport:
		target, ok := l.module(u.file, d.module)
		if !ok || !l.naming(target) {
			return value{}, false
		}
		got = l.exported(target, d.export, 0, map[string]bool{})
	}
	if len(got) != 1 || got[0].kind != class {
		return value{}, false
	}
	cu, c := l.node(got[0].at)
	made := regexp.MustCompile(`\bnew\s+` + regexp.QuoteMeta(m[1]) + `\b`)
	count := 0
	files := append(l.importersOf(cu.file, l.rootName(cu, c)), cu.file)
	slices.Sort(files)
	for _, file := range slices.Compact(files) {
		if !l.test(file) {
			count += len(made.FindAllIndex(l.in.Sources[file], -1))
		}
	}
	if count > 1 {
		return value{}, false
	}
	t := value{kind: self, at: got[0].at}
	l.types[key] = t
	return t, true
}

var typeName = regexp.MustCompile(`^:\s*([A-Za-z_$][\w$]*)$`)

// changed reports a constant object or list that a statement changes: in its
// own file, in one that imports it, or in a function it is given to (row
// EL-N2).
func (l *linker) changed(u *unit, d *decl, values []value) change {
	at := u.at(d.node)
	at.kind += " " + d.name
	if c, ok := l.changes[at]; ok {
		return c
	}
	l.changes[at] = change{}
	near, steps := l.near, l.steps
	l.near, l.steps = false, 0
	c := change{all: l.alters(u, d, values)}
	if !c.all {
		members, ok := l.readOnly(u, d, values, "")
		c = change{all: !ok, members: members}
	}
	if c.all || len(c.members) > 0 {
		tag("EL-N9")
	}
	l.near, l.steps = near, steps
	l.changes[at] = c
	return c
}

// change says that an object may be changed, or some of its members alone.
type change struct {
	all     bool
	members []string
}

// alters reports that the file's statements change the value of a name.
func (l *linker) alters(u *unit, d *decl, values []value) bool {
	u.writes()
	if u.written[d] {
		return true
	}
	for _, on := range u.filled[d] {
		var way []string
		for n := on; n != nil && n.Kind != "identifier"; n = plain(n.Fields["object"]) {
			way = append([]string{nameOf(n)}, way...)
		}
		if slices.Contains(way, "") || slices.ContainsFunc(l.follow(values, way, 0), func(v value) bool { return v.kind == array || v.kind == entries }) {
			return true
		}
	}
	return false
}

// exportedList is a member of module.exports, unknown when a statement of
// another file changes it.
func (l *linker) exportedList(file, name string, values []value) []value {
	if l.near || !slices.ContainsFunc(values, func(v value) bool { return v.kind == object || v.kind == array }) {
		return values
	}
	at := loc{file: file, kind: "exports." + name}
	c, ok := l.changes[at]
	yes := c.all
	if !ok {
		l.changes[at] = change{}
		near, steps := l.near, l.steps
		l.near, l.steps = false, 0
		yes = l.changedElsewhere(file, name, values)
		l.near, l.steps = near, steps
		l.changes[at] = change{all: yes}
	}
	if yes {
		return nothing
	}
	return values
}

func (l *linker) changedElsewhere(from, name string, values []value) bool {
	files := l.importersOf(from, name)
	slices.Sort(files)
	for _, file := range slices.Compact(files) {
		if file == from || l.test(file) || !changing.Match(l.in.Sources[file]) {
			continue
		}
		iu := l.unit(file)
		if iu == nil {
			continue
		}
		iu.writes()
		for _, x := range iu.scope(iu.root) {
			kind := l.imports(iu, x, from, name)
			if kind == importsNothing {
				continue
			}
			if kind == importsName {
				if l.alters(iu, x, values) {
					return true
				}
				continue
			}
			if iu.written[x] {
				return true
			}
			for _, on := range iu.filled[x] {
				if strings.HasPrefix(on.Text, x.name+"."+name) {
					return true
				}
			}
		}
	}
	return false
}

var changing = regexp.MustCompile(`[\w$\])]\s*=[^=>]|\.(?:push|unshift|splice|add|set|fill|pop|shift|delete|clear|reverse|sort|assign|defineProperty)\s*\(|\bdelete\b`)

func place(at loc, row uint32) string { return at.file + ":" + strconv.Itoa(int(row)+1) }
