package electron

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// "No handler" and "no listener" are statements about all code of an app.
// They stand only when every use of ipcMain, or of what listens in a window,
// was read to its end (row EL-U1). This file counts the uses: each place that
// names the object, one of its methods, an object that holds it, or a function
// that takes a channel for it, is followed outwards until it ends in a call
// that was read, or in a place where nothing can happen to it. Any other end
// opens the app.

// The ways a handler may be registered for.
const (
	answersInvoke = 1 << iota
	answersMessage
	hearsWindow
)

var wayNames = map[int]string{answersInvoke: "invoke", answersMessage: "message", hearsWindow: "window"}

type opening struct {
	at   loc
	bits int
}

type uses struct {
	reached []string
	// takes are the functions whose callers give the channel of a handler or
	// listener; gives those that give such an object back.
	takes, gives map[loc]int
	classBits    map[loc]int
	moduleBits   map[string]int
	thisBits     map[fieldKey]int
	openings     []opening
	opened       map[loc]bool
	// exported says, by file, what a module with exports holds of them.
	exports map[string]int
	ended   map[loc]bool
	loose   map[string][]looseCall
	// pageNames are the names of window that a preload script sets, pageFiles
	// the files that use them.
	pageNames, pageFiles map[string]bool
}

func wayBits(side side, method string) int {
	switch {
	case side == listens:
		return hearsWindow
	case handleMethods[method]:
		return answersInvoke
	}
	return answersMessage
}

// holds says which registrations a value makes possible.
func (l *linker) holds(v value, depth int) int {
	if depth > 3 {
		return 0
	}
	switch v.kind {
	case token:
		switch v.text {
		case "electron":
			return answersInvoke | answersMessage | hearsWindow
		case "ipcMain":
			return answersInvoke | answersMessage
		case "ipcRenderer":
			return hearsWindow
		}
	case method:
		on, m, _ := strings.Cut(v.text, ".")
		switch {
		case on == "ipcMain" && handleMethods[m]:
			return answersInvoke
		case on == "ipcMain" && listenMethods[m]:
			return answersMessage
		case on == "ipcRenderer" && listenMethods[m]:
			return hearsWindow
		}
	case external:
		if v.text == toolkitPreload+" electronAPI" {
			return hearsWindow
		}
	case function:
		return l.takes[v.at] | l.gives[v.at]
	case class:
		// An instance may be made of it, and its static members reached.
		return l.classHolds(v.at, depth)
	case instance:
		steps := l.steps
		l.steps = 0
		c, ok := l.classOf(v, 0)
		l.steps = steps
		if ok {
			return l.classHolds(c.at, depth)
		}
	case self:
		return l.classHolds(v.at, depth)
	case object:
		pairs, _ := l.pairsRead(v)
		bits := 0
		for _, p := range pairs {
			l.steps = 0
			for _, x := range l.known(l.members(one(p), "#1", 0)) {
				bits |= l.holds(x, depth+1)
			}
		}
		return bits
	case array:
		l.steps = 0
		items, _, _ := l.items(v, 0)
		bits := 0
		for _, x := range items {
			bits |= l.holds(x, depth+1)
		}
		return bits
	case namespace:
		// The whole module: import * as bus from "./bus"
		return l.moduleHolds(v.at.file)
	case global:
		if len(v.path) == 0 {
			return 0
		}
		bits := 0
		for _, x := range l.exposures {
			if x.name == v.path[0] {
				for _, o := range l.offered(x, v.path[1:]) {
					bits |= l.holds(o, depth+1) & hearsWindow
				}
			}
		}
		return bits
	}
	return 0
}

// moduleHolds says it of the exports of a file, all kinds when there is one.
func (l *linker) moduleHolds(file string) int {
	bits, ok := l.moduleBits[file]
	if !ok {
		if l.moduleBits == nil {
			l.moduleBits = map[string]int{}
		}
		l.moduleBits[file] = 0
		if !l.naming(file) {
			return 0
		}
		near, steps := l.near, l.steps
		if u := l.unit(file); u != nil && len(l.carrying(u)) > 0 {
			bits = answersInvoke | answersMessage | hearsWindow
		}
		l.near, l.steps = near, steps
		l.moduleBits[file] = bits
	}
	return bits
}

// classHolds says it of an instance: its fields and its methods.
func (l *linker) classHolds(at loc, depth int) int {
	if bits, ok := l.classBits[at]; ok {
		return bits
	}
	if l.classBits == nil {
		l.classBits = map[loc]int{}
	}
	l.classBits[at] = 0
	if !l.naming(at.file) && len(l.takes) == 0 {
		return 0
	}
	u, n := l.node(at)
	if n == nil {
		return 0
	}
	names := map[string]bool{}
	bits := 0
	for _, m := range children(n.Fields["body"]) {
		if m.Kind == "method_definition" {
			bits |= l.takes[u.at(m)] | l.gives[u.at(m)]
			if keyOf(m.Fields["name"]) == "constructor" {
				for _, p := range parameters(m) {
					if pattern := p.Fields["pattern"]; pattern != nil {
						names[pattern.Text] = true
					}
				}
				var visit func(*parse.Node)
				visit = func(x *parse.Node) {
					if x.Kind == "assignment_expression" {
						if left := plain(x.Fields["left"]); left != nil && left.Kind == "member_expression" && left.Fields["object"].Kind == "this" {
							names[nameOf(left)] = true
						}
					}
					for _, c := range x.Children {
						visit(c)
					}
				}
				visit(m)
			}
			continue
		}
		names[memberKey(m)] = true
	}
	delete(names, "")
	steps := l.steps
	for name := range names {
		if l.field(at, name).kind == fieldAbsent {
			continue
		}
		l.steps = 0
		for _, x := range l.known(l.classMember(value{kind: self, at: at}, name, 0)) {
			if x.kind != self || x.at != at {
				bits |= l.holds(x, depth+1)
			}
		}
	}
	if from := superOf(n); from != nil {
		for _, s := range l.fresh(u, from) {
			if s.kind == class && s.at != at {
				bits |= l.classHolds(s.at, depth)
			}
		}
	}
	l.steps = steps
	l.classBits[at] = bits
	return bits
}

func (l *linker) bitsOf(u *unit, n *parse.Node) int {
	l.cut = false
	got := l.known(l.read(u, n, nil))
	single := len(got) == 1 && (got[0].kind == object || got[0].kind == global) && got[0].env == nil && got[0].byDefault == nil && len(got[0].tainted) == 0 && l.objectBits != nil && !l.cut
	var key objectKey
	if single {
		key = objectKey{got[0].at, strings.Join(got[0].path, "\x00")}
		if bits, ok := l.objectBits[key]; ok {
			return bits
		}
	}
	bits := l.bitsIn(got)
	if single && !l.cut {
		l.objectBits[key] = bits
	}
	if l.cut && bits == 0 && l.opened != nil && ipcWord.MatchString(n.Text) {
		// Too much to read: it may be one of the objects.
		l.open(u, n, answersInvoke|answersMessage|hearsWindow)
	}
	return bits
}

// objectKey is an object that is written, or a member of window.
type objectKey struct {
	at   loc
	path string
}

func (l *linker) bitsIn(values []value) int {
	bits := 0
	for _, v := range values {
		if b := l.holds(v, 0); b != 0 && (v.byDefault == nil || l.omitted(*v.byDefault)) {
			bits |= b
		}
	}
	return bits
}

// findUses follows every use, and again those of the functions that turn out
// to give such an object back.
func (l *linker) findUses() {
	if l.gives == nil {
		l.gives = map[loc]int{}
	}
	l.ended = map[loc]bool{}
	for _, s := range l.sites {
		l.ended[s.at] = true
	}
	for _, x := range l.exposures {
		l.ended[x.at] = true
	}
	files := map[string]bool{}
	for _, file := range l.reached {
		files[file] = true
	}
	for file := range l.pageFiles {
		files[file] = true
	}
	add := func(fn loc) {
		files[fn.file] = true
		u, n := l.node(fn)
		if n == nil {
			return
		}
		if root := l.rootName(u, n); root != "" {
			for _, file := range l.importersOf(fn.file, root) {
				files[file] = true
			}
		}
	}
	for fn := range l.takes {
		add(fn)
	}
	for round := 0; round < 6; round++ {
		l.openings, l.opened = slices.Clone(l.full), map[loc]bool{}
		l.exports, l.objectBits = map[string]int{}, map[objectKey]int{}
		l.classBits, l.thisBits, l.moduleBits = map[loc]int{}, map[fieldKey]int{}, nil
		before, given := len(files), 0
		for _, b := range l.gives {
			given += b
		}
		list := make([]string, 0, len(files))
		for file := range files {
			if !l.test(file) {
				list = append(list, file)
			}
		}
		sort.Strings(list)
		// Only files that name the objects, or hold a function that takes or
		// gives one, say more about a name.
		for file := range files {
			l.names[file] = true
		}
		l.near = true
		l.each(list, l.usesIn)
		l.near = false
		after := 0
		for fn, b := range l.gives {
			after += b
			add(fn)
		}
		if after == given && len(files) == before {
			break
		}
		if round == 5 {
			// It never came to rest: the functions may give more than was seen.
			for fn, bits := range l.gives {
				l.openings = append(l.openings, opening{fn, bits})
			}
		}
	}
	l.objectBits = nil
	sort.SliceStable(l.openings, func(i, j int) bool {
		a, b := l.openings[i].at, l.openings[j].at
		return a.file < b.file || a.file == b.file && a.start < b.start
	})
	for _, o := range l.openings {
		l.unread[o.at.file] = true
	}
}

func (l *linker) open(u *unit, n *parse.Node, bits int) {
	if at := u.at(n); bits != 0 && !l.opened[at] {
		if l.besideApp(u.file) {
			tag("EL-U6")
			return
		}
		tag("EL-U1")
		l.opened[at] = true
		l.openings = append(l.openings, opening{at, bits})
	}
}

var typeNodes = setOf("type_annotation", "type_arguments", "type_parameters", "interface_declaration", "type_alias_declaration", "type_query", "import_statement", "implements_clause", "comment", "string", "ambient_declaration", "function_signature")

func (l *linker) usesIn(u *unit) {
	hot := map[*decl]int{}
	declared := func(d *decl) int {
		if bits, ok := hot[d]; ok {
			return bits
		}
		hot[d] = 0
		if d.typeOnly {
			return 0
		}
		l.steps = 0
		l.cut = false
		bits := l.bitsIn(l.known(l.declared(u, d, nil, 0)))
		if l.cut && bits == 0 && (ipcWord.MatchString(d.name) || d.kind == declVariable && d.value != nil && ipcWord.MatchString(d.value.Text)) {
			l.open(u, d.node, answersInvoke|answersMessage|hearsWindow)
		}
		hot[d] = bits
		return bits
	}
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if typeNodes[n.Kind] {
			return
		}
		parent := u.parents[n]
		switch n.Kind {
		case "identifier", "shorthand_property_identifier":
			if parent == nil || n.Kind == "identifier" && declares(parent, n) {
				break
			}
			if d := u.lookup(n, n.Text); d != nil {
				if bits := declared(d); bits != 0 {
					l.follows(u, n, bits)
				}
			} else if !(n.Text == "window" || n.Text == "globalThis" || n.Text == "self") && l.pageNames[n.Text] {
				if bits := l.bitsOf(u, n); bits != 0 {
					l.follows(u, n, bits)
				}
			}
		case "member_expression":
			o := n.Fields["object"]
			if o == nil {
				break
			}
			if o.Kind == "this" {
				got := l.read(u, o, nil)
				if len(got) != 1 || got[0].kind != self {
					break
				}
				key := fieldKey{got[0].at, nameOf(n)}
				bits, ok := l.thisBits[key]
				if !ok {
					bits = l.bitsOf(u, n)
					l.thisBits[key] = bits
				}
				if bits != 0 {
					l.follows(u, n, bits)
				}
			}
			if root := plain(o); root != nil && root.Kind == "identifier" && l.pageNames[nameOf(n)] && (root.Text == "window" || root.Text == "globalThis" || root.Text == "self") && u.lookup(root, root.Text) == nil {
				if bits := l.bitsOf(u, n); bits != 0 {
					l.follows(u, n, bits)
				}
			}
			// The messages of one page: its ipc object must end in a call.
			if nameOf(n) == "ipc" && l.contents(u, o, 0) {
				if p := outer(u, n); p != nil && p.Kind == "member_expression" {
					if c := outer(u, p); c != nil && c.Kind == "call_expression" && (l.ended[u.at(c)] || !listenMethods[nameOf(p)] && !handleMethods[nameOf(p)]) {
						break
					}
				}
				l.open(u, n, answersInvoke|answersMessage)
			}
			// x.ipcMain.handle(...) of an x that was not read.
			if name := nameOf(n); name == "ipcMain" || name == "ipcRenderer" {
				if got := l.known(l.read(u, n, nil)); len(got) == 0 || slices.ContainsFunc(got, func(v value) bool { return v.kind == unknown }) {
					p := outer(u, n)
					bits := hearsWindow
					if name == "ipcMain" {
						bits = answersInvoke | answersMessage
					}
					if p != nil && p.Kind == "member_expression" && !listenMethods[nameOf(p)] && !handleMethods[nameOf(p)] || p != nil && p.Kind == "assignment_expression" && plain(p.Fields["left"]) == n {
						break
					}
					l.open(u, n, bits)
				}
			}
		case "this":
			if parent != nil && parent.Kind != "member_expression" {
				if bits := l.bitsOf(u, n); bits != 0 {
					l.follows(u, n, bits)
				}
			}
		case "call_expression":
			c := calleeOf(n)
			if c != nil && (c.Kind == "import" || c.Text == "require") {
				if args := argumentsOf(n); len(args) == 1 {
					if spec, ok := literal(args[0]); ok && isElectron(spec) {
						l.follows(u, n, answersInvoke|answersMessage|hearsWindow)
					}
				}
			}
		case "new_expression":
			if bits := l.bitsOf(u, n); bits != 0 {
				l.follows(u, n, bits)
			}
		case "arrow_function", "function_expression":
			if bits := l.takes[u.at(n)] | l.gives[u.at(n)]; bits != 0 {
				l.follows(u, n, bits)
			}
		case "method_definition":
			if bits := l.takes[u.at(n)] | l.gives[u.at(n)]; bits != 0 && parent != nil && parent.Kind == "object" {
				l.follows(u, parent, bits)
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(u.root)
	if !exporting.Match(l.in.Sources[u.file]) {
		return
	}
	for _, d := range u.scope(u.root) {
		if d.kind == declVariable || d.kind == declFunction || d.kind == declClass {
			l.exports[u.file] |= declared(d)
		}
	}
}

var exporting = regexp.MustCompile(`\bexports?\b`)

// declares reports a name that its parent declares or only names.
func declares(parent, n *parse.Node) bool {
	switch parent.Kind {
	case "variable_declarator", "function_declaration", "function_expression", "class_declaration", "class", "abstract_class_declaration", "enum_declaration", "generator_function_declaration":
		return parent.Fields["name"] == n
	case "required_parameter", "optional_parameter":
		return parent.Fields["pattern"] == n
	case "formal_parameters", "object_pattern", "array_pattern", "rest_pattern", "import_specifier", "import_clause", "namespace_import", "catch_clause", "labeled_statement", "break_statement", "continue_statement":
		return true
	case "arrow_function":
		return parent.Fields["parameter"] == n
	case "assignment_pattern", "for_in_statement", "assignment_expression":
		return parent.Fields["left"] == n
	case "pair_pattern":
		return true
	}
	return false
}

// outer is the parent without what changes no value.
func outer(u *unit, n *parse.Node) *parse.Node {
	p := u.parents[n]
	for p != nil {
		switch p.Kind {
		case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "type_assertion", "instantiation_expression":
			n, p = p, u.parents[p]
			continue
		case "sequence_expression":
			// (0, bus.register)(...)
			if list := children(p); len(list) == 2 && list[0].Kind == "number" && list[1] == n {
				n, p = p, u.parents[p]
				continue
			}
		}
		break
	}
	return p
}

// harmless are functions that only look at what they are given.
var harmless = regexp.MustCompile(`^(?:console\.\w+|Boolean|String|Object\.(?:keys|getOwnPropertyNames|is)|Array\.isArray)$`)

// quiet are the members of ipcMain and ipcRenderer that register nothing.
var quiet = setOf("removeHandler", "removeListener", "off", "removeAllListeners", "listenerCount", "listeners", "rawListeners", "eventNames", "setMaxListeners", "getMaxListeners", "emit", "invoke", "send", "sendSync", "sendToHost", "sendTo", "postMessage")

// follows goes outwards from a use until it ends. Its ends are a closed list
// (row EL-U1); any other parent opens the app.
func (l *linker) follows(u *unit, n *parse.Node, bits int) {
	for step := 0; step < 30; step++ {
		p := outer(u, n)
		if p == nil {
			return
		}
		is := func(field string) bool { return plain(p.Fields[field]) == n }
		// held goes on with the parent when it holds the object too.
		held := func(at *parse.Node) bool {
			got := l.bitsOf(u, at)
			if got == 0 {
				return false
			}
			bits, n = got, at
			return true
		}
		if (p.Kind == "arguments" || p.Kind == "pair") && l.runsProgram(u, n) {
			tag("EL-U6")
			return
		}
		switch p.Kind {
		case "expression_statement", "if_statement", "while_statement", "do_statement", "unary_expression", "extends_clause", "class_heritage",
			"required_parameter", "optional_parameter", "assignment_pattern":
			// A statement of its own, a test, a superclass, a default value.
			if p.Kind != "unary_expression" || !hasToken(p, "delete") {
				return
			}
		case "export_statement", "export_specifier":
			l.exports[u.file] |= bits
			return
		case "template_substitution":
			if t := u.parents[p]; t != nil && u.parents[t] != nil && u.parents[t].Kind != "call_expression" {
				return
			}
		case "member_expression":
			of := l.known(l.read(u, n, nil))
			if held(p) {
				continue
			}
			if nameOf(p) == "bind" {
				if call := outer(u, p); call != nil && call.Kind == "call_expression" && held(call) {
					continue
				}
			}
			if l.readMember(u, of, p) {
				return
			}
		case "subscript_expression":
			if is("index") {
				break
			}
			key, ok := literal(p.Fields["index"])
			of := l.known(l.read(u, n, nil))
			if held(p) {
				continue
			}
			if ok && quiet[key] && !slices.ContainsFunc(of, func(v value) bool { return v.kind != token }) {
				return
			}
		case "call_expression", "new_expression":
			if !is("function") && !is("constructor") {
				break
			}
			if l.ended[u.at(p)] {
				return
			}
			called := true
			gives := false
			for _, v := range l.known(l.calleeValues(u, p)) {
				switch {
				case v.kind == method:
					called = called && l.holds(v, 0) == 0
				case v.kind == function && l.takes[v.at] != 0:
					called = called && slices.ContainsFunc(l.callers(v.at), func(c pageCall) bool { return c.at == u.at(p) })
				}
				gives = gives || v.kind == function && l.gives[v.at] != 0
			}
			if called && p.Kind == "call_expression" && held(p) {
				continue
			}
			if called && !gives {
				return
			}
		case "arguments":
			call := u.parents[p]
			if l.taken(u, call, p, n, bits) {
				if c := calleeOf(call); call.Kind == "call_expression" && c != nil && c.Kind == "member_expression" && c.Fields["object"].Text == "Object" && held(call) {
					continue
				}
				return
			}
			l.open(u, call, bits)
			return
		case "variable_declarator":
			if !is("value") || l.bound(u, p.Fields["name"], p) {
				return
			}
		case "assignment_expression":
			if !is("right") {
				return
			}
			left := plain(p.Fields["left"])
			text := strings.TrimPrefix(left.Text, "module.")
			switch {
			case text == "exports" || strings.HasPrefix(text, "exports.") && strings.Count(text, ".") == 1:
				l.exports[u.file] |= bits
				return
			case left.Kind == "identifier" || left.Kind == "member_expression" && left.Fields["object"].Kind == "this":
				if l.bitsOf(u, left) != 0 {
					return
				}
			}
		case "pair", "object":
			o := p
			if p.Kind == "pair" {
				if !is("value") {
					break
				}
				o = u.parents[p]
			}
			if held(o) {
				continue
			}
		case "array", "await_expression":
			if held(p) {
				continue
			}
		case "spread_element":
			if o := u.parents[p]; o != nil && o.Kind == "object" && held(o) && !l.isToken(u, n) {
				continue
			}
		case "return_statement", "arrow_function":
			fn := p
			if p.Kind == "return_statement" {
				fn = u.function(p)
			} else if !is("body") {
				break
			}
			// A getter or a generator is no function that a call runs.
			if fn != nil && !hasToken(fn, "get") && !hasToken(fn, "*") {
				l.gives[u.at(fn)] |= bits
				return
			}
		case "ternary_expression":
			if is("condition") {
				return
			}
			if held(p) {
				continue
			}
		case "binary_expression":
			switch {
			case hasToken(p, "&&") && is("left"):
				return
			case hasToken(p, "&&"), hasToken(p, "||"), hasToken(p, "??"):
				if held(p) {
					continue
				}
			default:
				// A comparison.
				return
			}
		case "public_field_definition", "field_definition":
			if l.fieldHolds(u, p) {
				return
			}
		}
		l.open(u, p, bits)
		return
	}
	l.open(u, n, bits)
}

// readMember reports a member of what holds the object that is read and is
// none of it.
func (l *linker) readMember(u *unit, of []value, p *parse.Node) bool {
	name := nameOf(p)
	for _, v := range of {
		if l.holds(v, 0) == 0 {
			continue
		}
		switch v.kind {
		case token:
			if v.text != "electron" && !quiet[name] {
				return false
			}
		case method, function:
			if name != "name" && name != "length" {
				return false
			}
		case array:
			if name != "length" {
				return false
			}
		default:
			l.steps = 0
			got := l.members(one(v), name, 0)
			if len(got) == 0 || slices.ContainsFunc(got, func(m value) bool { return m.kind == unknown || m.kind == absent }) {
				return false
			}
		}
	}
	return true
}

func (l *linker) fieldHolds(u *unit, p *parse.Node) bool {
	for c := u.parents[p]; c != nil; c = u.parents[c] {
		if slices.Contains(u.classes, c) {
			l.steps = 0
			for _, v := range l.known(l.classMember(value{kind: self, at: u.at(c)}, memberKey(p), 0)) {
				if l.holds(v, 0) != 0 {
					return true
				}
			}
			break
		}
	}
	return false
}

func (l *linker) isToken(u *unit, n *parse.Node) bool {
	return slices.ContainsFunc(l.known(l.read(u, n, nil)), func(v value) bool { return v.kind == token })
}

// bound reports that a constant's names lead on to the object.
func (l *linker) bound(u *unit, pattern, at *parse.Node) bool {
	if pattern == nil {
		return false
	}
	ok := pattern.Kind != "identifier"
	bind(pattern, nil, nil, func(name string, way []string, _ *parse.Node) {
		if slices.Contains(way, rest) || slices.Contains(way, "?") {
			ok = false
			return
		}
		if pattern.Kind != "identifier" {
			return
		}
		if d := u.lookup(at, name); d != nil {
			l.steps = 0
			for _, v := range l.known(l.declared(u, d, nil, 0)) {
				ok = ok || l.holds(v, 0) != 0
			}
		}
	})
	if pattern.Kind != "identifier" && strings.Contains(pattern.Text, "...") {
		return false
	}
	return ok
}

var argumentsWord = regexp.MustCompile(`(?:^|[^\w$.])arguments\s*[\[.),]`)

// taken reports an argument that was followed into what is called.
func (l *linker) taken(u *unit, call, list, n *parse.Node, bits int) bool {
	c := calleeOf(call)
	if c != nil && harmless.MatchString(c.Text) || l.ended[u.at(call)] && l.exposing(u, call) {
		return true
	}
	if c != nil && c.Kind == "member_expression" && nameOf(c) == "bind" && l.bitsOf(u, call) != 0 {
		return true
	}
	if c != nil && c.Kind == "member_expression" && c.Fields["object"].Text == "Object" && (nameOf(c) == "freeze" || nameOf(c) == "seal") {
		return true
	}
	index := slices.IndexFunc(children(list), func(a *parse.Node) bool { return a.Start <= n.Start && a.End >= n.End })
	callee := l.known(l.calleeValues(u, call))
	if len(callee) == 0 || index < 0 {
		return false
	}
	for _, f := range callee {
		if f.kind != function {
			return false
		}
		_, fn := l.node(f.at)
		if fn == nil {
			return false
		}
		params := parameters(fn)
		if p := fn.Fields["parameter"]; p != nil && index == 0 {
			params = []*parse.Node{p}
		}
		if index >= len(params) || strings.HasPrefix(params[index].Text, "...") || strings.Contains(params[index].Text, "...") {
			return false
		}
		if argumentsWord.MatchString(fn.Text) {
			return false
		}
		prefix := parameterKey(f.at, index, nil)
		if len(l.flow[prefix]) == 0 && len(l.below(prefix)) == 0 {
			// A function that takes the channel is followed by its calls, not
			// by what its parameters are given.
			return false
		}
	}
	return true
}

func (l *linker) exposing(u *unit, call *parse.Node) bool {
	at := u.at(call)
	return slices.ContainsFunc(l.exposures, func(x *exposure) bool { return x.at == at })
}

// looseCall is a call `x.handle("a", ...)` of an x that may be anything.
type looseCall struct {
	at   loc
	bits int
}

var looseForm = regexp.MustCompile("\\.\\s*(handle|handleOnce|on|once|addListener)\\s*(?:<[^()]*>)?\\(\\s*(?:\"([^\"\\n]+)\"|'([^'\\n]+)'|`([^`$\\n]+)`)")

// maybe is a call of the app that may register the channel on an object that
// was not read (row EL-U2).
func (l *linker) maybe(app string, known bool, bits int, name string) (loc, bool) {
	if l.loose == nil {
		l.loose = map[string][]looseCall{}
		wanted := map[string]bool{}
		for _, r := range l.records {
			for _, n := range r.names {
				wanted[n] = true
			}
		}
		for file, source := range l.in.Sources {
			if !scriptFile(file) && !componentFile(file) || l.test(file) {
				continue
			}
			for _, m := range looseForm.FindAllSubmatchIndex(source, -1) {
				channel := ""
				for i := 4; i < 10; i += 2 {
					if m[i] >= 0 {
						channel = string(source[m[i]:m[i+1]])
					}
				}
				if !wanted[channel] {
					continue
				}
				l.rests(file)
				b := answersMessage | hearsWindow
				if handleMethods[string(source[m[2]:m[3]])] {
					b = answersInvoke
				}
				l.loose[channel] = append(l.loose[channel], looseCall{loc{file: file, start: uint32(m[2])}, b})
			}
		}
		for _, list := range l.loose {
			sort.Slice(list, func(i, j int) bool {
				a, b := list[i].at, list[j].at
				return a.file < b.file || a.file == b.file && a.start < b.start
			})
		}
	}
	for _, c := range l.loose[name] {
		if c.bits&bits == 0 {
			continue
		}
		if in, ok := l.apps.of(c.at.file); known && ok && in != app {
			continue
		}
		u := l.unit(c.at.file)
		if u == nil {
			continue
		}
		for _, n := range u.calls {
			f := calleeOf(n)
			if f == nil || f.Kind != "member_expression" || f.Fields["property"] == nil || f.Fields["property"].Start != c.at.start || l.ended[u.at(n)] {
				continue
			}
			if l.anything(u, f.Fields["object"], c.bits == answersInvoke) {
				tag("EL-U2")
				return u.at(n), true
			}
		}
	}
	return loc{}, false
}

var otherObjects = regexp.MustCompile(`^(?:process|document|window|console|navigator|self|globalThis)\b`)

// anything reports an object that may be Electron's: one whose value was not
// read and that is no known object of another kind; for a handler also one of
// a package, which may hand it on.
func (l *linker) anything(u *unit, n *parse.Node, handler bool) bool {
	n = plain(n)
	if n == nil || otherObjects.MatchString(n.Text) && u.lookup(n, rootOf(n)) == nil {
		return false
	}
	got := l.known(l.read(u, n, nil))
	if len(got) == 0 {
		return true
	}
	for _, v := range got {
		if v.kind == unknown || v.kind == parameter || handler && v.kind == external && !strings.HasPrefix(strings.TrimPrefix(v.text, "result "), "electron ") {
			return true
		}
	}
	return false
}

// unseen is an import of the app that may lead to what registers the channel:
// one of a file that is not in the index (row EL-U4), or, when a module of the
// app exports one of the objects, one that leads nowhere (row EL-U3).
func (l *linker) unseen(app string, bits int) (loc, bool) {
	s := l.blindSpotsOf(app)
	if s.relative != (loc{}) {
		tag("EL-U4")
		return s.relative, true
	}
	if at := s.main; bits&(answersInvoke|answersMessage) != 0 && at != (loc{}) {
		tag("EL-U5")
		return at, true
	}
	if at := s.page; bits&hearsWindow != 0 && at != (loc{}) {
		tag("EL-U5")
		return at, true
	}
	if s.other == (loc{}) {
		return loc{}, false
	}
	for file, has := range l.exports {
		if in, ok := l.apps.of(file); has&bits != 0 && (!ok || in == app) {
			tag("EL-U3")
			return s.other, true
		}
	}
	return loc{}, false
}
