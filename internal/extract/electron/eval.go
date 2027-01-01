package electron

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

type valueKind int

const (
	// unknown is everything the rows do not read.
	unknown valueKind = iota
	// text is a string.
	text
	// token is an object of Electron: its name in text.
	token
	// method is a method of a token: "ipcMain.handle".
	method
	// external is an export of a package: "module name".
	external
	namespace
	// global is window or a member of it: path.
	global
	object
	array
	function
	class
	enum
	// instance is a `new X()`; self is `this` in a class.
	instance
	self
	// parameter is what a caller gives: at is the function, index and path
	// the place in its arguments.
	parameter
	// turn is the element of a loop whose turn is not chosen yet.
	turn
	// entries are the entries, keys or values of an object: mode in text.
	entries
	// pair is one entry of an object: at is the property.
	pair
	absent
)

// value is what an expression may be.
type value struct {
	kind valueKind
	text string
	at   loc
	// env chooses the caller and the turn of a loop for what at holds.
	env   *env
	index int
	path  []string
	// turns is how many turns a loop has.
	turns int
	// via is set on what a page reaches through a name of window.
	via *exposure
	// fallback is a parameter's default value.
	fallback loc
	// byDefault is the parameter whose default value this is: it counts only
	// when a caller gives nothing for the parameter.
	byDefault *defaultUse
	// by is the condition that chose the value: that of a ? : or the left side
	// of an &&.
	by loc
	// tainted are the members of an object whose value may have been changed.
	tainted []string
	// parts are the elements of an array put together from others.
	parts []value
}

type defaultUse struct {
	fn    loc
	index int
}

// env holds the choices a value is read under: for a function the call whose
// arguments its parameters take, for a loop the turn.
type env struct {
	parent *env
	key    loc
	call   loc
	// args is where the call's arguments are read; nil means in the whole
	// environment, so that a caller's own parameters can be chosen later.
	args *env
	turn int
}

func (e *env) find(key loc) *env {
	for ; e != nil; e = e.parent {
		if e.key == key {
			return e
		}
	}
	return nil
}

// within adds the choices of rest to those of first, which count before them.
func within(first, rest *env) *env {
	if first == nil || first == rest {
		return rest
	}
	if rest == nil {
		return first
	}
	out := rest
	var list []*env
	for e := first; e != nil && e != rest; e = e.parent {
		list = append(list, e)
	}
	for _, e := range slices.Backward(list) {
		if old := out.find(e.key); old != nil && old.call == e.call && old.args == e.args && old.turn == e.turn {
			continue
		}
		out = &env{parent: out, key: e.key, call: e.call, args: e.args, turn: e.turn}
	}
	return out
}

const (
	maxDepth = 24
	maxSteps = 6000
	maxAlts  = 24
)

// beyond reports that a reading reached its limit; what was looked for is then
// not known, and a use of Electron's objects counts as not read.
func (l *linker) beyond(depth int) bool {
	if depth > maxDepth || l.steps > maxSteps {
		l.cut = true
		return true
	}
	return false
}

func isElectron(module string) bool {
	switch module {
	case "electron", "electron/main", "electron/renderer", "electron/common":
		return true
	}
	return false
}

// toolkitPreload is the package whose electronAPI holds an ipcRenderer that
// hands every message on (row EL-B5).
const toolkitPreload = "@electron-toolkit/preload"

func one(v value) []value { return []value{v} }

var nothing = one(value{})

// read evaluates an expression with a fresh budget.
func (l *linker) read(u *unit, n *parse.Node, e *env) []value {
	l.steps, l.cut = 0, false
	return l.eval(u, n, e, 0)
}

func (l *linker) eval(u *unit, n *parse.Node, e *env, depth int) []value {
	n = plain(n)
	if l.steps++; n == nil || u == nil || l.beyond(depth) {
		return nothing
	}
	depth++
	switch n.Kind {
	case "string":
		if s, ok := literal(n); ok {
			return one(value{kind: text, text: s})
		}
	case "template_string":
		return l.template(u, n, e, depth)
	case "identifier", "shorthand_property_identifier":
		if d := u.lookup(n, n.Text); d != nil {
			return l.declared(u, d, e, depth)
		}
		switch n.Text {
		case "window", "globalThis", "self", "global":
			return one(value{kind: global})
		case "undefined":
			return one(value{kind: absent})
		case "process", "console", "Buffer", "performance", "crypto", "navigator", "document", "location":
			// The program's own, also where a page has one of that name.
			return nothing
		}
		return one(value{kind: global, path: []string{n.Text}})
	case "null":
		return one(value{kind: absent})
	case "this":
		for p := u.parents[n]; p != nil; p = u.parents[p] {
			if p.Kind == "class_body" {
				return one(value{kind: self, at: u.at(u.parents[p]), env: e})
			}
			if isFunction(p) && p.Kind != "arrow_function" && (p.Kind != "method_definition" || u.parents[p] != nil && u.parents[p].Kind == "object") {
				break
			}
		}
	case "member_expression":
		return l.members(l.eval(u, n.Fields["object"], e, depth), nameOf(n), depth)
	case "subscript_expression":
		of := l.eval(u, n.Fields["object"], e, depth)
		index := n.Fields["index"]
		if index != nil && index.Kind == "number" {
			return l.members(of, "#"+index.Text, depth)
		}
		var out []value
		for _, k := range l.eval(u, index, e, depth) {
			switch k.kind {
			case text:
				out = append(out, l.members(of, k.text, depth)...)
			case parameter, turn:
				out = append(out, k)
			default:
				out = append(out, value{})
			}
		}
		return out
	case "binary_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		switch {
		case hasToken(n, "+"):
			return join(l.eval(u, left, e, depth), l.eval(u, right, e, depth))
		case hasToken(n, "&&"):
			return chosen(l.eval(u, right, e, depth), u.at(left))
		case hasToken(n, "??"), hasToken(n, "||"):
			out := slices.DeleteFunc(slices.Clone(l.eval(u, left, e, depth)), func(v value) bool { return v.kind == absent })
			return append(out, l.eval(u, right, e, depth)...)
		}
	case "ternary_expression":
		return chosen(append(slices.Clone(l.eval(u, n.Fields["consequence"], e, depth)), l.eval(u, n.Fields["alternative"], e, depth)...), u.at(n.Fields["condition"]))
	case "await_expression":
		if c := children(n); len(c) == 1 {
			return l.eval(u, c[0], e, depth)
		}
	case "call_expression":
		return l.called(u, n, e, depth)
	case "new_expression":
		c := n.Fields["constructor"]
		if c != nil && (c.Text == "Set" || c.Text == "Array") && u.lookup(n, c.Text) == nil {
			if args := argumentsOf(n); len(args) == 1 {
				return l.eval(u, args[0], e, depth)
			}
		}
		return one(value{kind: instance, at: u.at(n), env: e})
	case "object":
		return one(value{kind: object, at: u.at(n), env: e})
	case "array":
		return one(value{kind: array, at: u.at(n), env: e})
	case "class":
		return one(value{kind: class, at: u.at(n), env: e})
	}
	if isFunction(n) {
		return one(value{kind: function, at: u.at(n), env: e})
	}
	return nothing
}

// chosen notes the condition that values stand under.
func chosen(values []value, by loc) []value {
	out := slices.Clone(values)
	for i := range out {
		if out[i].by == (loc{}) {
			out[i].by = by
		}
	}
	return out
}

// byOf is the first condition that chose one of the values.
func byOf(values []value) loc {
	for _, v := range values {
		if v.by != (loc{}) {
			return v.by
		}
	}
	return loc{}
}

// join puts two texts together; what is not known stays not known, and a
// caller or a turn that must be chosen first comes before both.
func join(a, b []value) []value {
	for _, list := range [][]value{a, b} {
		for _, v := range list {
			if v.kind == parameter || v.kind == turn {
				return one(v)
			}
		}
	}
	var out []value
	for _, x := range a {
		for _, y := range b {
			if x.kind != text || y.kind != text || len(out) >= maxAlts {
				return nothing
			}
			z := value{kind: text, text: x.text + y.text, by: x.by}
			if z.by == (loc{}) {
				z.by = y.by
			}
			out = append(out, z)
		}
	}
	return out
}

func (l *linker) template(u *unit, n *parse.Node, e *env, depth int) []value {
	out := one(value{kind: text})
	at := n.Start + 1
	piece := func(to uint32) {
		if to > at {
			s, ok := unquote(n.Text[at-n.Start : to-n.Start])
			if !ok {
				out = nothing
				return
			}
			out = join(out, one(value{kind: text, text: s}))
		}
	}
	for _, c := range n.Children {
		if c.Kind != "template_substitution" {
			continue
		}
		piece(c.Start)
		if inner := children(c); len(inner) == 1 {
			out = join(out, l.eval(u, inner[0], e, depth))
		} else {
			out = nothing
		}
		at = c.End
	}
	piece(n.End - 1)
	return out
}

// declared reads a name.
func (l *linker) declared(u *unit, d *decl, e *env, depth int) []value {
	if l.steps++; l.beyond(depth) {
		return nothing
	}
	depth++
	switch d.kind {
	case declImport:
		if d.typeOnly {
			return nothing
		}
		return l.imported(u.file, d.module, d.export, depth)
	case declFunction:
		u.writes()
		if u.reassigned[d] {
			return nothing
		}
		return one(value{kind: function, at: u.at(d.node), env: e})
	case declClass:
		u.writes()
		if u.reassigned[d] {
			return nothing
		}
		return one(value{kind: class, at: u.at(d.node), env: e})
	case declEnum:
		return one(value{kind: enum, at: u.at(d.node), env: e})
	case declVariable:
		u.writes()
		if u.reassigned[d] {
			return nothing
		}
		if len(u.later[d]) > 0 {
			return l.laterValue(u, d, e, depth)
		}
		if d.value == nil {
			return nothing
		}
		out := l.follow(l.eval(u, d.value, e, depth), d.path, depth)
		if d.fallback != nil {
			out = append(slices.DeleteFunc(slices.Clone(out), func(v value) bool { return v.kind == absent }), l.eval(u, d.fallback, e, depth)...)
		}
		listed := func(v value) bool {
			return v.kind == object || v.kind == array && v.text != zodEnum || v.kind == entries
		}
		if slices.ContainsFunc(out, listed) {
			// What a statement adds or replaces is not followed.
			if u.written[d] {
				return nothing
			}
			if !l.near {
				c := l.changed(u, d, out)
				if c.all {
					return nothing
				}
				if len(c.members) > 0 {
					out = slices.Clone(out)
					for i := range out {
						out[i].tainted = c.members
					}
				}
			}
		}
		return out
	case declParameter:
		u.writes()
		if u.reassigned[d] {
			return nothing
		}
		return l.parameter(u, d, e, depth)
	case declLoop:
		return l.follow(l.turnOf(u, u.at(d.node), d.value, e, depth), d.path, depth)
	}
	return nothing
}

// laterValue reads a let or var that starts empty and gets one value: null
// and undefined, before or after it, change nothing.
func (l *linker) laterValue(u *unit, d *decl, e *env, depth int) []value {
	var given *parse.Node
	for _, n := range append([]*parse.Node{d.value}, u.later[d]...) {
		n = plain(n)
		if n == nil || n.Kind == "null" || n.Kind == "undefined" || n.Text == "undefined" {
			continue
		}
		if given != nil {
			return nothing
		}
		given = n
	}
	if given == nil || u.written[d] {
		return nothing
	}
	return l.eval(u, given, e, depth)
}

// turnOf is the element of the turn that e chooses.
func (l *linker) turnOf(u *unit, key loc, list *parse.Node, e *env, depth int) []value {
	var items []value
	for _, over := range l.eval(u, list, e, depth) {
		switch over.kind {
		case parameter:
			over.path = append(slices.Clone(over.path), "[]")
			return one(over)
		case turn:
			return one(over)
		case absent:
			continue
		}
		// One of several lists: the loop may go through each.
		more, need, ok := l.items(over, depth)
		if need != nil {
			return one(*need)
		}
		if !ok {
			return nothing
		}
		for _, m := range chosen(more, over.by) {
			if m.kind != text || !slices.ContainsFunc(items, func(o value) bool { return o.kind == text && o.text == m.text }) {
				items = append(items, m)
			}
		}
	}
	if f := e.find(key); f != nil {
		if f.turn < len(items) {
			return one(items[f.turn])
		}
		return nothing
	}
	return one(value{kind: turn, at: key, turns: len(items)})
}

// items are the elements of a list. need is a caller or turn to choose first.
func (l *linker) items(v value, depth int) (out []value, need *value, ok bool) {
	if v.env != nil || v.parts != nil || v.kind != array && v.kind != entries {
		return l.itemsOf(v, depth)
	}
	// A list of a module is asked for again for each of its elements.
	key := listKey{v.at, v.text, l.near}
	if list, known := l.lists[key]; known {
		return list, nil, true
	}
	out, need, ok = l.itemsOf(v, depth)
	if ok && !l.cut {
		l.lists[key] = out[:len(out):len(out)]
	}
	return out, need, ok
}

type listKey struct {
	at   loc
	mode string
	near bool
}

func (l *linker) itemsOf(v value, depth int) (out []value, need *value, ok bool) {
	if l.steps++; l.beyond(depth) {
		return nil, nil, false
	}
	switch v.kind {
	case array:
		if v.parts != nil {
			return v.parts, nil, true
		}
		u, n := l.node(v.at)
		if n == nil {
			return nil, nil, false
		}
		for _, c := range children(n) {
			if c.Kind != "spread_element" {
				got := l.eval(u, c, v.env, depth+1)
				if len(got) != 1 {
					return nil, nil, false
				}
				if got[0].kind == parameter || got[0].kind == turn {
					return nil, &got[0], false
				}
				out = append(out, got[0])
				continue
			}
			inner := l.eval(u, children(c)[0], v.env, depth+1)
			if len(inner) != 1 {
				return nil, nil, false
			}
			if inner[0].kind == parameter || inner[0].kind == turn {
				return nil, &inner[0], false
			}
			more, need, ok := l.items(inner[0], depth+1)
			if !ok {
				return nil, need, false
			}
			out = append(out, more...)
		}
		return out, nil, true
	case entries:
		pairs, whole := l.pairs(v, depth+1)
		if !whole {
			// The rest of the object is one element that is not known.
			defer func() { out = append(out, value{}) }()
		}
		for _, p := range pairs {
			switch v.text {
			case "keys":
				p = value{kind: text, text: p.text, by: p.by}
			case "values":
				got := l.members(one(p), "#1", depth+1)
				if len(got) != 1 {
					return nil, nil, false
				}
				p = chosen(got, p.by)[0]
			}
			out = append(out, p)
		}
		return out, nil, true
	}
	return nil, nil, false
}

// pairs are the entries of an object or enum, and whether these are all. An
// entry that a later part of the object may replace has no value (index -1).
func (l *linker) pairs(v value, depth int) (out []value, whole bool) {
	if len(v.tainted) > 0 {
		defer func() {
			for i := range out {
				if slices.Contains(v.tainted, out[i].text) {
					out[i].index = -1
				}
			}
		}()
	}
	u, n := l.node(v.at)
	if n == nil || depth > maxDepth {
		return nil, false
	}
	whole = true
	put := func(p value) {
		if i := slices.IndexFunc(out, func(o value) bool { return o.text == p.text }); i >= 0 {
			out[i] = p
			return
		}
		out = append(out, p)
	}
	open := func() {
		whole = false
		for i := range out {
			out[i].index = -1
		}
	}
	if n.Kind == "enum_declaration" {
		n = n.Fields["body"]
	}
	for _, c := range children(n) {
		switch c.Kind {
		case "pair", "enum_assignment", "method_definition", "shorthand_property_identifier":
			key := c
			if c.Kind == "pair" {
				key = c.Fields["key"]
			} else if c.Kind != "shorthand_property_identifier" {
				key = c.Fields["name"]
			}
			name := l.keyName(u, key, v.env, depth)
			if name == "" || hasToken(c, "get") || hasToken(c, "set") {
				open()
				continue
			}
			put(value{kind: pair, text: name, at: u.at(c), env: v.env})
		case "spread_element":
			// `...(x ? a : {})` may add what is in either.
			for _, inner := range l.eval(u, children(c)[0], v.env, depth+1) {
				if inner.kind == absent {
					continue
				}
				if inner.kind == namespace {
					// ...require("./a")
					names, all := l.exportNames(inner.at.file)
					if !all {
						open()
					}
					for _, name := range names {
						put(value{kind: pair, text: name, at: loc{file: inner.at.file}, by: inner.by})
					}
					continue
				}
				if inner.kind != object {
					open()
					continue
				}
				more, all := l.pairs(inner, depth+1)
				more = chosen(more, inner.by)
				if !all {
					open()
				}
				for _, p := range more {
					put(p)
				}
			}
		default:
			open()
		}
	}
	return out, whole
}

// keyName is the name of a property, also of a computed one that is a
// constant.
func (l *linker) keyName(u *unit, key *parse.Node, e *env, depth int) string {
	if k := keyOf(key); k != "" || key == nil || key.Kind != "computed_property_name" {
		return k
	}
	if c := children(key); len(c) == 1 {
		if got := l.eval(u, c[0], e, depth+1); len(got) == 1 && got[0].kind == text {
			return got[0].text
		}
	}
	return ""
}

// parameter reads a parameter: from the call that e chooses, as the element
// of a list that forEach or map goes through, or as itself.
func (l *linker) parameter(u *unit, d *decl, e *env, depth int) []value {
	fn := u.at(d.node)
	if f := e.find(fn); f != nil {
		args := within(f.args, e)
		cu, call := l.node(f.call)
		if call == nil {
			return nothing
		}
		list := argumentsOf(call)
		for i, a := range list {
			if a.Kind == "spread_element" && i <= d.index {
				return nothing
			}
		}
		out := one(value{kind: absent})
		if d.index < len(list) {
			if len(d.path) > 0 && d.path[0] == rest {
				return nothing
			}
			out = l.follow(l.eval(cu, list[d.index], args, depth), d.path, depth)
		}
		if d.fallback != nil && slices.ContainsFunc(out, func(v value) bool { return v.kind == absent }) {
			out = append(slices.DeleteFunc(slices.Clone(out), func(v value) bool { return v.kind == absent }), l.eval(u, d.fallback, e, depth)...)
		}
		return out
	}
	if outer := u.parents[d.node]; outer != nil && outer.Kind == "arguments" && d.index == 0 {
		call := u.parents[outer]
		if c := calleeOf(call); c != nil && c.Kind == "member_expression" && argumentsOf(call)[0] == d.node && (nameOf(c) == "forEach" || nameOf(c) == "map") {
			return l.follow(l.turnOf(u, u.at(call), c.Fields["object"], e, depth), d.path, depth)
		}
		if c := calleeOf(call); c != nil && c.Kind == "member_expression" && argumentsOf(call)[0] == d.node && nameOf(c) == "then" {
			if got := l.eval(u, c.Fields["object"], e, depth); len(got) == 1 && (got[0].kind == namespace || got[0].kind == token) {
				return l.follow(got, d.path, depth)
			}
		}
	}
	v := value{kind: parameter, at: fn, index: d.index, path: d.path, env: e}
	if d.fallback != nil {
		v.fallback = u.at(d.fallback)
	}
	return one(v)
}

func (l *linker) follow(from []value, steps []string, depth int) []value {
	for _, s := range steps {
		if s == rest || s == "?" {
			return nothing
		}
		from = l.members(from, s, depth)
	}
	return from
}

func (l *linker) members(of []value, name string, depth int) []value {
	var out []value
	for _, v := range of {
		for _, m := range l.member(v, name, depth) {
			if v.via != nil && m.via == nil {
				m.via = v.via
			}
			if v.by != (loc{}) && m.by == (loc{}) {
				m.by = v.by
			}
			if v.byDefault != nil && m.byDefault == nil {
				m.byDefault = v.byDefault
			}
			out = append(out, m)
		}
		if len(out) > maxAlts {
			return nothing
		}
	}
	return out
}

// tokens are the members of the electron module the rows read.
var tokens = map[string]bool{"ipcMain": true, "ipcRenderer": true, "contextBridge": true}

func (l *linker) member(v value, name string, depth int) []value {
	if l.steps++; l.beyond(depth) || name == "" {
		return nothing
	}
	depth++
	switch v.kind {
	case token:
		if v.text == "electron" {
			switch {
			case name == "default":
				return one(v)
			case tokens[name]:
				return one(value{kind: token, text: name})
			}
			return one(value{kind: external, text: "electron " + name})
		}
		return one(value{kind: method, text: v.text + "." + name})
	case external:
		module, export, _ := strings.Cut(v.text, " ")
		if export == "*" || export == "default" {
			return one(value{kind: external, text: module + " " + name})
		}
		if v.text == "zod z" || v.text == "zod *" && name == "enum" {
			return one(value{kind: external, text: "zod z." + name})
		}
		if v.text == toolkitPreload+" electronAPI" && name == "ipcRenderer" {
			tag("EL-B5")
			return one(value{kind: token, text: "ipcRenderer"})
		}
	case namespace:
		return l.exported(v.at.file, name, depth, map[string]bool{})
	case global:
		return one(value{kind: global, path: append(slices.Clone(v.path), name)})
	case parameter:
		out := one(value{kind: parameter, at: v.at, index: v.index, path: append(slices.Clone(v.path), name), env: v.env, via: v.via})
		if u, n := l.node(v.fallback); n != nil {
			// What the default value has under the name, for a caller that
			// gives nothing.
			for _, m := range l.members(l.eval(u, n, v.env, depth), name, depth) {
				if m.kind == token || m.kind == method || m.kind == function {
					m.byDefault = &defaultUse{fn: v.at, index: v.index}
					out = append(out, m)
				}
			}
		}
		return out
	case turn:
		return one(v)
	case pair:
		if name == "#0" {
			return one(value{kind: text, text: v.text})
		}
		if name != "#1" || v.index < 0 {
			return nothing
		}
		if v.at.kind == "" {
			return l.exported(v.at.file, v.text, depth, map[string]bool{})
		}
		u, n := l.node(v.at)
		if n == nil {
			return nothing
		}
		return l.property(u, n, v.env, depth)
	case array:
		if i, err := strconv.Atoi(strings.TrimPrefix(name, "#")); err == nil {
			items, _, ok := l.items(v, depth)
			if ok && i < len(items) {
				return one(items[i])
			}
		}
	case object:
		if slices.Contains(v.tainted, name) {
			return nothing
		}
		return l.entry(v, name, depth)
	case enum:
		u, n := l.node(v.at)
		if n == nil {
			return nothing
		}
		for _, c := range children(n.Fields["body"]) {
			if c.Kind == "enum_assignment" && keyOf(c.Fields["name"]) == name {
				return l.eval(u, c.Fields["value"], v.env, depth)
			}
		}
	case instance, self, class:
		return l.classMember(v, name, depth)
	}
	return nothing
}

// property is the value of one written property.
func (l *linker) property(u *unit, n *parse.Node, e *env, depth int) []value {
	switch n.Kind {
	case "pair", "enum_assignment":
		return l.eval(u, n.Fields["value"], e, depth)
	case "method_definition":
		if hasToken(n, "get") || hasToken(n, "set") {
			return nothing
		}
		return one(value{kind: function, at: u.at(n), env: e})
	}
	return l.eval(u, n, e, depth)
}

// entry reads a property of an object literal: the last one of that name. A
// spread or a computed key behind it that is not read may replace it.
func (l *linker) entry(v value, name string, depth int) []value {
	u, n := l.node(v.at)
	if n == nil {
		return nothing
	}
	list := children(n)
	for i := len(list) - 1; i >= 0; i-- {
		c := list[i]
		key := c
		switch c.Kind {
		case "spread_element":
			got := l.eval(u, children(c)[0], v.env, depth)
			var found []value
			missing := 0
			for _, g := range got {
				if g.kind == absent {
					missing++
					continue
				}
				if g.kind == namespace {
					names, all := l.exportNames(g.at.file)
					switch {
					case slices.Contains(names, name):
						found = append(found, l.exported(g.at.file, name, depth, map[string]bool{})...)
					case all:
						missing++
					default:
						return nothing
					}
					continue
				}
				if g.kind != object {
					return nothing
				}
				for _, m := range l.entry(g, name, depth+1) {
					if m.kind == absent {
						missing++
						continue
					}
					found = append(found, m)
				}
			}
			if len(found) == 0 {
				continue
			}
			if missing > 0 {
				// It may also come from an earlier property.
				return nothing
			}
			return found
		case "pair":
			key = c.Fields["key"]
		case "method_definition":
			key = c.Fields["name"]
		}
		switch k := l.keyName(u, key, v.env, depth); k {
		case "":
			return nothing
		case name:
			return l.property(u, c, v.env, depth)
		}
	}
	return one(value{kind: absent})
}

// classOf is the class of an instance or of `this`.
func (l *linker) classOf(v value, depth int) (value, bool) {
	if v.kind != instance {
		return v, v.kind == class || v.kind == self
	}
	u, n := l.node(v.at)
	if n == nil {
		return value{}, false
	}
	got := l.eval(u, n.Fields["constructor"], v.env, depth)
	if len(got) != 1 || got[0].kind != class {
		return value{}, false
	}
	return got[0], true
}

// called reads what a call gives.
func (l *linker) called(u *unit, n *parse.Node, e *env, depth int) []value {
	callee := calleeOf(n)
	args := argumentsOf(n)
	if callee == nil {
		return nothing
	}
	if callee.Kind == "import" || callee.Kind == "identifier" && callee.Text == "require" && l.nodeRequire(u, callee) ||
		callee.Kind == "member_expression" && callee.Text == "window.require" {
		if len(args) == 0 {
			return nothing
		}
		module, ok := literal(args[0])
		if !ok {
			return nothing
		}
		return l.imported(u.file, module, "*", depth)
	}
	if callee.Kind == "member_expression" && len(args) > 0 {
		name := nameOf(callee)
		if o := callee.Fields["object"]; o.Text == "Object" {
			switch name {
			case "freeze", "seal":
				return l.eval(u, args[0], e, depth)
			case "entries", "keys", "values":
				got := l.eval(u, args[0], e, depth)
				if len(got) != 1 {
					return nothing
				}
				switch got[0].kind {
				case object, enum:
					return one(value{kind: entries, text: name, at: got[0].at, env: got[0].env, tainted: got[0].tainted})
				case parameter, turn:
					return got
				}
				return nothing
			}
		} else if o.Text == "Array" && name == "from" {
			return l.eval(u, args[0], e, depth)
		} else if name == "filter" && isFunction(plain(args[0])) {
			return l.filtered(u, o, plain(args[0]), e, depth)
		}
	}
	if nameOf(callee) == "bind" && callee.Kind == "member_expression" {
		return l.eval(u, callee.Fields["object"], e, depth)
	}
	var out []value
	for _, f := range l.eval(u, callee, e, depth) {
		switch f.kind {
		case method:
			if on, m, _ := strings.Cut(f.text, "."); emitting[m] && (on == "ipcMain" || on == "ipcRenderer") {
				// An event emitter gives itself back: ipcMain.on(...).on(...)
				out = append(out, value{kind: token, text: on})
				continue
			}
			out = append(out, value{kind: external, text: "result " + f.text})
		case external:
			if f.text == "zod z.enum" && len(args) > 0 {
				// The list of the texts that the schema lets through.
				for _, v := range l.eval(u, args[0], e, depth) {
					v.text = zodEnum
					out = append(out, v)
				}
				continue
			}
			out = append(out, value{kind: external, text: "result " + f.text})
		case function:
			fu, fn := l.node(f.at)
			if fn == nil || hasToken(fn, "*") {
				out = append(out, value{})
				continue
			}
			if f.env.find(f.at) != nil || e.find(f.at) != nil || u.file == fu.file && u.inside(n, fn) {
				out = append(out, value{})
				continue
			}
			inner := &env{parent: within(f.env, e), key: f.at, call: u.at(n), args: e}
			for _, r := range returnsOf(fu, fn) {
				for _, v := range l.eval(fu, r, inner, depth) {
					if f.via != nil && v.via == nil {
						v.via = f.via
					}
					out = append(out, v)
				}
			}
		default:
			out = append(out, value{})
		}
	}
	if len(out) == 0 || len(out) > maxAlts {
		return nothing
	}
	return out
}

var emitting = setOf("on", "once", "off", "addListener", "prependListener", "prependOnceListener", "removeListener", "removeAllListeners", "setMaxListeners")

// filtered reads `LIST.filter((x) => x !== "a")`, with conditions that compare
// x with a text or ask whether a list has it.
func (l *linker) filtered(u *unit, list, fn *parse.Node, e *env, depth int) []value {
	name := onlyParameter(fn)
	test := returnsOf(u, fn)
	from := l.eval(u, list, e, depth)
	if len(test) != 1 || len(from) != 1 || name == "" {
		return nothing
	}
	if from[0].kind == parameter || from[0].kind == turn {
		return from
	}
	items, need, ok := l.items(from[0], depth)
	if need != nil {
		return one(*need)
	}
	if !ok {
		return nothing
	}
	kept := []value{}
	for _, item := range items {
		if item.kind != text {
			return nothing
		}
		keep, ok := l.accepts(u, test[0], name, item.text, e, depth)
		if !ok {
			return nothing
		}
		if keep {
			kept = append(kept, item)
		}
	}
	return one(value{kind: array, parts: kept})
}

// onlyParameter is the name of a function's one parameter.
func onlyParameter(fn *parse.Node) string {
	if fn == nil {
		return ""
	}
	if p := fn.Fields["parameter"]; p != nil {
		return p.Text
	}
	params := parameters(fn)
	if len(params) != 1 {
		return ""
	}
	p := params[0]
	if inner := p.Fields["pattern"]; inner != nil {
		p = inner
	}
	if p.Kind != "identifier" {
		return ""
	}
	return p.Text
}

func (l *linker) accepts(u *unit, n *parse.Node, name, item string, e *env, depth int) (yes, ok bool) {
	n = plain(n)
	if l.steps++; n == nil || l.beyond(depth) {
		return false, false
	}
	depth++
	switch n.Kind {
	case "identifier":
		// const known = LIST.includes(x)
		if d := u.lookup(n, n.Text); d != nil && d.kind == declVariable && d.constant && len(d.path) == 0 && d.value != nil && n.Text != name {
			return l.accepts(u, d.value, name, item, e, depth)
		}
	case "unary_expression":
		if hasToken(n, "!") {
			yes, ok = l.accepts(u, n.Fields["argument"], name, item, e, depth)
			return !yes, ok
		}
	case "binary_expression":
		left, right := plain(n.Fields["left"]), plain(n.Fields["right"])
		if hasToken(n, "&&") || hasToken(n, "||") {
			a, okA := l.accepts(u, left, name, item, e, depth)
			b, okB := l.accepts(u, right, name, item, e, depth)
			if hasToken(n, "&&") {
				return a && b, okA && okB
			}
			return a || b, okA && okB
		}
		equal, unequal := hasToken(n, "===") || hasToken(n, "=="), hasToken(n, "!==") || hasToken(n, "!=")
		if right != nil && right.Text == name {
			left, right = right, left
		}
		if left == nil || left.Text != name || !equal && !unequal {
			return false, false
		}
		got := l.eval(u, right, e, depth)
		if len(got) != 1 || got[0].kind != text {
			return false, false
		}
		return (got[0].text == item) == equal, true
	case "member_expression":
		// SCHEMA.safeParse(x).success, SCHEMA a z.enum([...]) of zod
		call := plain(n.Fields["object"])
		if nameOf(n) != "success" || call == nil || call.Kind != "call_expression" {
			return false, false
		}
		c, args := calleeOf(call), argumentsOf(call)
		if c == nil || c.Kind != "member_expression" || nameOf(c) != "safeParse" || len(args) != 1 || plain(args[0]).Text != name {
			return false, false
		}
		of := l.eval(u, c.Fields["object"], e, depth)
		if len(of) != 1 || of[0].text != zodEnum {
			return false, false
		}
		return l.among(of[0], item, depth)
	case "call_expression":
		c, args := calleeOf(n), argumentsOf(n)
		if c != nil && len(args) == 1 && plain(args[0]).Text == name {
			// A function of the project that answers for the name.
			if got := l.eval(u, c, e, depth); len(got) == 1 && got[0].kind == function {
				fu, fn := l.node(got[0].at)
				to := onlyParameter(fn)
				if back := returnsOf(fu, fn); to != "" && len(back) == 1 && (fn.Fields["body"].Kind != "statement_block" || len(children(fn.Fields["body"])) == 1) {
					return l.accepts(fu, back[0], to, item, got[0].env, depth)
				}
				return false, false
			}
		}
		if c == nil || c.Kind != "member_expression" || nameOf(c) != "has" && nameOf(c) != "includes" || len(args) != 1 || plain(args[0]).Text != name {
			return false, false
		}
		of := l.eval(u, c.Fields["object"], e, depth)
		if len(of) != 1 {
			return false, false
		}
		return l.among(of[0], item, depth)
	}
	return false, false
}

// among reports whether a list of texts has one.
func (l *linker) among(list value, item string, depth int) (yes, ok bool) {
	items, _, whole := l.items(list, depth)
	if !whole || slices.ContainsFunc(items, func(v value) bool { return v.kind != text }) {
		return false, false
	}
	return slices.ContainsFunc(items, func(v value) bool { return v.text == item }), true
}

// zodEnum marks the list of a z.enum([...]) of zod.
const zodEnum = "zod enum"

// nodeRequire reports a `require` that is Node's own, also one made with
// createRequire.
func (l *linker) nodeRequire(u *unit, n *parse.Node) bool {
	d := u.lookup(n, "require")
	if d == nil {
		return true
	}
	v := plain(d.value)
	return d.kind == declVariable && len(d.path) == 0 && v != nil && v.Kind == "call_expression" && nameOf(calleeOf(v)) == "createRequire"
}

// returnsOf are the expressions a function gives back.
func returnsOf(u *unit, fn *parse.Node) []*parse.Node {
	body := fn.Fields["body"]
	if body == nil {
		return nil
	}
	if body.Kind != "statement_block" {
		return []*parse.Node{body}
	}
	var out []*parse.Node
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		for _, c := range n.Children {
			if isFunction(c) || c.Kind == "class" || c.Kind == "class_declaration" {
				continue
			}
			if c.Kind == "return_statement" {
				if list := children(c); len(list) == 1 {
					out = append(out, list[0])
				}
				continue
			}
			visit(c)
		}
	}
	visit(body)
	return out
}

// module finds what a specifier loads: a file, or a package.
func (l *linker) module(file, spec string) (string, bool) {
	r := l.in.Modules.Resolve(file, spec)
	if r.File != "" {
		return r.File, !r.Asset
	}
	if strings.HasPrefix(spec, "#") {
		return l.subpath(file, spec)
	}
	if componentFile(file) && strings.HasPrefix(spec, ".") {
		base := path.Join(path.Dir(file), spec)
		for _, end := range []string{"", ".ts", ".tsx", ".js", ".mjs", ".jsx", "/index.ts", "/index.js"} {
			if _, ok := l.in.TypeScript[base+end]; ok {
				return base + end, true
			}
		}
	}
	return "", false
}

// importNames are the names of `imports` in the manifest of a folder that stand
// for one file each; false when it has no manifest.
func (l *linker) importNames(dir string) (map[string]string, bool) {
	if names, ok := l.subpaths[dir]; ok {
		return names, names != nil
	}
	if l.subpaths == nil {
		l.subpaths = map[string]map[string]string{}
	}
	source, ok := l.in.Sources[path.Join(dir, "package.json")]
	if !ok {
		l.subpaths[dir] = nil
		return nil, false
	}
	var m struct{ Imports map[string]any }
	names := map[string]string{}
	if json.Unmarshal(source, &m) == nil {
		for key, to := range m.Imports {
			if t, ok := to.(string); ok {
				names[key] = t
			}
		}
	}
	l.subpaths[dir] = names
	return names, true
}

// subpath reads the `imports` of the package.json at or above a file, as Node
// does for a name with "#".
func (l *linker) subpath(file, spec string) (string, bool) {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		names, ok := l.importNames(dir)
		if !ok {
			if dir == "." {
				return "", false
			}
			continue
		}
		best, target := "", ""
		for key, t := range names {
			before, after, star := strings.Cut(key, "*")
			switch {
			case key == spec:
				best, target = key, t
			case star && best != spec && len(spec) >= len(before)+len(after) && strings.HasPrefix(spec, before) && strings.HasSuffix(spec, after) && len(key) > len(best):
				best, target = key, strings.ReplaceAll(t, "*", spec[len(before):len(spec)-len(after)])
			}
		}
		to := path.Join(dir, target)
		if _, ok = l.in.TypeScript[to]; !ok || target == "" || !scriptFile(to) {
			return "", false
		}
		return to, true
	}
}

func (l *linker) imported(file, spec, export string, depth int) []value {
	target, ok := l.module(file, spec)
	if !ok {
		if isElectron(spec) {
			v := value{kind: token, text: "electron"}
			if export == "*" || export == "default" {
				return one(v)
			}
			return l.member(v, export, depth)
		}
		if strings.HasPrefix(spec, ".") {
			return nothing
		}
		return one(value{kind: external, text: spec + " " + export})
	}
	if export == "*" {
		return one(value{kind: namespace, at: loc{file: target}})
	}
	if l.near && !l.naming(target) {
		return nothing
	}
	return l.exported(target, export, depth, map[string]bool{})
}

// exported reads an export of a file.
func (l *linker) exported(file, name string, depth int, seen map[string]bool) []value {
	key := file + "\x00" + name
	u := l.unit(file)
	if l.steps++; u == nil || seen[key] || l.beyond(depth) {
		return nothing
	}
	seen[key] = true
	depth++
	var stars []string
	var whole *parse.Node
	unread := false
	for _, n := range u.root.Children {
		switch n.Kind {
		case "export_statement":
			isDefault := hasToken(n, "default")
			if hasToken(n, "=") && len(children(n)) > 0 && n.Fields["declaration"] == nil {
				// export = { main }
				list := children(n)
				whole = list[len(list)-1]
				continue
			}
			if d := n.Fields["declaration"]; d != nil && !isDefault {
				var found *decl
				u.declare(d, func(x *decl) {
					if x.name == name {
						found = x
					}
				})
				if found != nil {
					return l.declared(u, u.lookup(u.root, name), nil, depth)
				}
				continue
			}
			if isDefault {
				if name == "default" {
					v := n.Fields["value"]
					if v == nil {
						v = n.Fields["declaration"]
					}
					if v != nil && v.Kind == "class_declaration" {
						return one(value{kind: class, at: u.at(v)})
					}
					return l.eval(u, v, nil, depth)
				}
				continue
			}
			module, from := literal(n.Fields["source"])
			clause := false
			for _, c := range n.Children {
				switch c.Kind {
				case "export_clause":
					clause = true
					for _, s := range children(c) {
						local := keyOf(s.Fields["name"])
						alias := local
						if a := s.Fields["alias"]; a != nil {
							alias = keyOf(a)
						}
						if alias != name || hasToken(n, "type") || hasToken(s, "type") {
							continue
						}
						if from {
							return l.importedFrom(file, module, local, depth, seen)
						}
						if d := u.lookup(u.root, local); d != nil {
							return l.declared(u, d, nil, depth)
						}
						return nothing
					}
				case "namespace_export":
					clause = true
					if len(c.Children) == 1 && keyOf(c.Children[0]) == name {
						return l.imported(file, module, "*", depth)
					}
				}
			}
			if from && !clause && !hasToken(n, "type") {
				stars = append(stars, module)
			}
		case "expression_statement":
			if len(n.Children) != 1 || n.Children[0].Kind != "assignment_expression" {
				continue
			}
			left, right := plain(n.Children[0].Fields["left"]), n.Children[0].Fields["right"]
			// exports = module.exports = {...}
			for plain(right) != nil && plain(right).Kind == "assignment_expression" {
				right = plain(right).Fields["right"]
			}
			switch compact := strings.TrimPrefix(left.Text, "module."); {
			case compact == "exports":
				whole = right
			case compact == "exports."+name:
				return l.exportedList(file, name, l.eval(u, right, nil, depth))
			case strings.HasPrefix(compact, "exports["):
				unread = true
			}
		}
	}
	if whole != nil && !unread {
		got := l.eval(u, whole, nil, depth)
		if name == "default" {
			return got
		}
		return l.exportedList(file, name, l.members(got, name, depth))
	}
	if name == "default" {
		return one(value{kind: namespace, at: loc{file: file}})
	}
	for _, m := range stars {
		if isElectron(m) && tokens[name] {
			return l.imported(file, m, name, depth)
		}
		if target, ok := l.module(file, m); ok {
			if got := l.exported(target, name, depth, seen); got[0].kind != unknown {
				return got
			}
		}
	}
	return nothing
}

// exportNames are the names a file exports, and whether these are all.
func (l *linker) exportNames(file string) ([]string, bool) {
	u := l.unit(file)
	if u == nil {
		return nil, false
	}
	var out []string
	whole := true
	for _, n := range u.root.Children {
		switch n.Kind {
		case "export_statement":
			d := n.Fields["declaration"]
			if d == nil || hasToken(n, "default") {
				whole = false
				continue
			}
			u.declare(d, func(x *decl) { out = append(out, x.name) })
		case "expression_statement":
			if len(n.Children) != 1 || n.Children[0].Kind != "assignment_expression" {
				continue
			}
			left := strings.TrimPrefix(plain(n.Children[0].Fields["left"]).Text, "module.")
			switch {
			case strings.HasPrefix(left, "exports.") && strings.Count(left, ".") == 1:
				out = append(out, strings.TrimPrefix(left, "exports."))
			case left == "exports":
				right := plain(n.Children[0].Fields["right"])
				if right == nil || right.Kind != "object" {
					whole = false
					continue
				}
				pairs, all := l.pairsRead(value{kind: object, at: u.at(right)})
				whole = whole && all
				for _, p := range pairs {
					out = append(out, p.text)
				}
			case strings.HasPrefix(left, "exports["):
				whole = false
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), whole
}

// naming reports a file that names Electron's package or ipc.
func (l *linker) naming(file string) bool {
	yes, ok := l.names[file]
	if !ok {
		source := l.in.Sources[file]
		yes = namesElectron(source) || hasIpc(source)
		if yes || len(l.in.TypeScript[file].ExportClauses) > 0 {
			l.rests(file)
		}
		l.names[file] = yes
		if !yes {
			// A file that exports what another holds.
			for _, c := range l.in.TypeScript[file].ExportClauses {
				if to, ok := l.module(file, c.Module); c.Module != "" && ok && l.naming(to) {
					yes = true
					break
				}
			}
			l.names[file] = yes
		}
	}
	return yes
}

// hasIpc is ipcWord for a whole file.
func hasIpc(source []byte) bool {
	return (bytes.Contains(source, []byte("ipc")) || bytes.Contains(source, []byte("Ipc"))) && ipcWord.Match(source)
}

var ipcWord = regexp.MustCompile(`[iI]pc(?:Main|Renderer)|\bipc\b`)

func (l *linker) importedFrom(file, spec, export string, depth int, seen map[string]bool) []value {
	if target, ok := l.module(file, spec); ok {
		return l.exported(target, export, depth, seen)
	}
	return l.imported(file, spec, export, depth)
}
