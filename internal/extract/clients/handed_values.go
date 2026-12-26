package clients

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The values a caller hands to a function that sends a request (rows HP-1 to
// HP-U of docs/extract/clients.md). An argument is read where the caller
// writes it, and only when the request's address asks for it, so an options
// object costs what the address reads of it.

// handedFrame is one call of a function: what each parameter name of the
// function stands for. scope is the URL scope the parameters are bound in.
type handedFrame struct {
	file  string
	scope int
	// start is where the function starts.
	start int
	names map[string]handedName
}

// handedName is a name of a parameter: the argument itself, its property
// key, or, with rest set, all of it but the keys taken before the rest.
type handedName struct {
	argument handedValue
	key      string
	rest     bool
	taken    []string
	def      expr
}

// handedValue is an expression with the place it is read at, or values that
// are known already. The zero value is an argument that is not given.
type handedValue struct {
	at     evaluationContext
	e      expr
	values valueSet
	// from are the entries of named objects the value was read as: code that
	// writes one of them, or below it, may change what is read of the value.
	from []objectEntryOf
	// path are the keys that lead to the path the caller gives, set (and
	// empty) for the path itself.
	path  []string
	given bool
}

// handedParameter is the kind of the placeholder that stands for an argument
// while a function is read without a caller.
const handedParameter = "handed_parameter"

func (v handedValue) absent() bool { return v.values == nil && v.e.Kind == "" }

// presence says whether an object has an entry of a key.
type presence int

const (
	entryUnknown presence = iota
	entryAbsent
	entryPresent
)

// frame is the call a context stands in, nil outside of one.
func (e *environment) frame() *handedFrame {
	for at := e; at != nil; at = at.parent {
		if at.handed != nil {
			return at.handed
		}
	}
	return nil
}

// handedName reads a name that is a parameter of the function around it, or
// that a constant pattern takes from an object (`const { path } = options`).
// handed is false for every other name and outside of a handed call.
func (ev *evaluation) handedName(c evaluationContext, b facts.RouteBinding, at int, bound bool, e expr) (values valueSet, handed bool) {
	f := c.env.frame()
	if f == nil || !bound {
		return nil, false
	}
	if at == f.scope && c.file == f.file {
		n, ok := f.names[e.Name]
		if !ok || n.rest {
			return nil, false
		}
		return ev.handedValues(f, c, n, e), true
	}
	p, ok := patternOf(b)
	if !ok || p.Rest || at == 0 {
		return nil, false
	}
	def := expr{}
	if p.Default != nil {
		def = *p.Default
	}
	c.scope = at
	return ev.entryValues(c, handedValue{at: c, e: p.Source}, p.Key, def, e), true
}

// patternOf is what a constant pattern binds a name to.
func patternOf(b facts.RouteBinding) (facts.PatternEntry, bool) {
	switch {
	case b.Entry != nil:
		return *b.Entry, true
	case b.Pattern != nil:
		return facts.PatternEntry{Source: b.Pattern.Source, Key: b.Pattern.Key, Default: b.Pattern.Default}, true
	}
	return facts.PatternEntry{}, false
}

// handedValues are the values of a parameter name in a call.
func (ev *evaluation) handedValues(f *handedFrame, c evaluationContext, n handedName, e expr) valueSet {
	c.scope = f.scope
	if n.key != "" {
		return ev.entryValues(c, n.argument, n.key, n.def, e)
	}
	return n.argument.paths(ev.orDefault(c, ev.read(n.argument), n.def))
}

// entryValues are the values of an object's entry, def for one that is not
// given.
func (ev *evaluation) entryValues(c evaluationContext, object handedValue, key string, def, e expr) valueSet {
	if !ev.step() {
		return valueSet{unknownValue(e)}
	}
	entry, state := ev.entry(object, key)
	switch state {
	case entryAbsent:
		return ev.orDefault(c, valueSet{{kind: "undefined", text: "undefined"}}, def)
	case entryPresent:
		return entry.paths(ev.orDefault(c, ev.read(entry), def))
	}
	return valueSet{unknownValue(e)}
}

// orDefault puts the default in the place of an undefined value.
func (ev *evaluation) orDefault(c evaluationContext, values valueSet, def expr) valueSet {
	if def.Kind == "" {
		return values
	}
	var out valueSet
	for _, v := range values {
		if v.kind != "undefined" {
			out = append(out, v)
			continue
		}
		for _, d := range ev.expression(c, def) {
			d.conditional = d.conditional || v.conditional
			out = append(out, d)
		}
	}
	return out
}

// read evaluates a handed value where it is written. A piece that stays
// unread keeps that place.
func (ev *evaluation) read(v handedValue) valueSet {
	if v.values != nil {
		return v.values
	}
	if v.absent() {
		return valueSet{{kind: "undefined", text: "undefined"}}
	}
	keys := ev.keys
	ev.keys = false
	values := ev.expression(v.at, v.e)
	ev.keys = keys
	out := make(valueSet, 0, len(values))
	home := v.at
	for _, value := range values {
		value.pieces = slices.Clone(value.pieces)
		for i := range value.pieces {
			if p := &value.pieces[i]; !p.literal && p.home == nil && p.expression.Kind != handedParameter {
				p.home = &home
			}
		}
		out = append(out, value)
	}
	return out
}

// paths leaves an empty alternative of the path the caller gives out when
// another one is not empty: no request is sent for it.
func (v handedValue) paths(values valueSet) valueSet {
	if !v.given || len(v.path) > 0 {
		return values
	}
	out := slices.DeleteFunc(slices.Clone(values), urlValue.emptyKey)
	if len(out) == 0 || len(out) == len(values) {
		return values
	}
	for i := range out {
		out[i].conditional = true
	}
	return out
}

// methodNamed reports a method of an object literal that has the key or a
// computed name.
func methodNamed(text, key string) bool {
	head, _, _ := strings.Cut(text, "(")
	for _, w := range []string{"async", "get", "set", "*"} {
		head = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(head), w+" "))
	}
	head, _, _ = strings.Cut(strings.Trim(head, "* "), "<")
	return head == key || strings.HasPrefix(head, "[")
}

// entry finds the entry of an object a value holds: the last one written
// for the key, also in what the object spreads. It is unknown when a spread
// after it is not read, since that may replace it.
func (ev *evaluation) entry(object handedValue, key string) (handedValue, presence) {
	if !ev.step() {
		return handedValue{}, entryUnknown
	}
	from := make([]objectEntryOf, 0, len(object.from))
	for _, e := range object.from {
		e.path = append(slices.Clone(e.path), key)
		if ev.r.entryWritten(e) {
			return handedValue{}, entryUnknown
		}
		from = append(from, e)
	}
	out, state := ev.find(object, key)
	out.from = append(from, out.from...)
	if object.given && len(object.path) > 0 && object.path[0] == key {
		out.given, out.path = true, object.path[1:]
	}
	return out, state
}

// entryOfName is an entry of the object a name holds, unknown when code may
// write it.
func (ev *evaluation) entryOfName(name objectName, value handedValue, key string) (handedValue, presence) {
	e := objectEntryOf{name, []string{key}}
	if ev.r.entryWritten(e) {
		return handedValue{}, entryUnknown
	}
	out, state := ev.entry(value, key)
	out.from = append(out.from, e)
	return out, state
}

// find is entry without the check of the names the object was read from.
func (ev *evaluation) find(object handedValue, key string) (handedValue, presence) {
	if object.values != nil {
		return entryOfValues(object.values, key)
	}
	c, e := object.at, object.e
	switch e.Kind {
	case "", "undefined", "null", "fetch_undefined", "fetch_null":
		return handedValue{}, entryAbsent
	case "forwarded_options":
		if e.Object != nil {
			return ev.entry(handedValue{at: c, e: *e.Object}, key)
		}
	case "object":
		return ev.objectEntry(c, e, key)
	case "identifier":
		b, at, bound, _ := ev.binding(c, e.Name)
		if !bound {
			return handedValue{}, entryUnknown
		}
		if f := c.env.frame(); f != nil && at == f.scope && c.file == f.file {
			n, ok := f.names[e.Name]
			if !ok {
				return handedValue{}, entryUnknown
			}
			if n.rest && slices.Contains(n.taken, key) {
				return handedValue{}, entryAbsent
			}
			value := n.argument
			if n.key != "" {
				var state presence
				if value, state = ev.entry(value, n.key); state == entryUnknown {
					return handedValue{}, entryUnknown
				} else if state == entryAbsent {
					value = handedValue{}
				}
			}
			if value.absent() && n.def.Kind != "" {
				c.scope = f.scope
				value = handedValue{at: c, e: n.def}
			}
			return ev.entryOfName(objectName{file: f.file, at: f.start, name: e.Name}, value, key)
		}
		if p, ok := patternOf(b); ok && at != 0 {
			c.scope = at
			name := objectName{file: c.file, at: p.Source.Offset, name: e.Name, value: true}
			if p.Rest {
				if slices.Contains(p.Taken, key) {
					return handedValue{}, entryAbsent
				}
				return ev.entryOfName(name, handedValue{at: c, e: p.Source}, key)
			}
			value, state := ev.entry(handedValue{at: c, e: p.Source}, p.Key)
			switch {
			case state == entryPresent:
				return ev.entryOfName(name, value, key)
			case state == entryAbsent && p.Default != nil:
				return ev.entryOfName(name, handedValue{at: c, e: *p.Default}, key)
			case state == entryAbsent:
				return handedValue{}, entryAbsent
			}
			return handedValue{}, entryUnknown
		}
		if v := b.Evaluation; at != 0 && v != nil && v.Constant && v.Single && !v.Mutated && v.Helper == nil && v.Value.Kind == "object" && (v.Offset < e.Offset || e.Offset == 0) {
			// A constant object of the function: read entry by entry.
			c.scope = at
			return ev.entryOfName(objectName{file: c.file, at: v.Offset, name: e.Name}, handedValue{at: c, e: v.Value}, key)
		}
	case "member_expression":
		if e.Object != nil && ev.localRoot(c, *e.Object) {
			value, state := ev.entry(handedValue{at: c, e: *e.Object}, e.Name)
			if state == entryPresent {
				return ev.entry(value, key)
			}
			return handedValue{}, state
		}
	case "ternary_expression":
		if len(e.Parts()) == 3 {
			switch ev.holds(c, e.Parts()[0]) {
			case "true":
				return ev.entry(handedValue{at: c, e: e.Parts()[1]}, key)
			case "false":
				return ev.entry(handedValue{at: c, e: e.Parts()[2]}, key)
			}
			// Without the entry on either side the condition does not matter.
			_, a := ev.entry(handedValue{at: c, e: e.Parts()[1]}, key)
			_, b := ev.entry(handedValue{at: c, e: e.Parts()[2]}, key)
			if a == entryAbsent && b == entryAbsent {
				return handedValue{}, entryAbsent
			}
			return handedValue{}, entryUnknown
		}
	case "binary_expression":
		if parts := e.Parts(); len(parts) == 2 {
			left, right := handedValue{at: c, e: parts[0]}, handedValue{at: c, e: parts[1]}
			switch e.Operator() {
			case "||", "??":
				// `options || {}`: the object, or the other for none.
				switch ev.shape(left) {
				case "object":
					return ev.entry(left, key)
				case "none":
					return ev.entry(right, key)
				}
				return handedValue{}, entryUnknown
			case "&&":
				entry, state := ev.entry(right, key)
				if state == entryAbsent || ev.holds(c, parts[0]) == "true" {
					return entry, state
				}
				if ev.holds(c, parts[0]) == "false" {
					return handedValue{}, entryAbsent
				}
				return handedValue{}, entryUnknown
			}
		}
	}
	return entryOfValues(ev.read(object), key)
}

// objectEntry is entry for an object literal.
func (ev *evaluation) objectEntry(c evaluationContext, e expr, key string) (handedValue, presence) {
	entries := e.Keywords()
	// later is what a caller may give after the entry: it decides in a call,
	// and only stands for the entry when none is written.
	var later *handedValue
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		value := entry.Value
		if entry.Name != "" && value.Kind == "" {
			value = e.Properties()[entry.Name]
		}
		switch {
		case entry.Name == key:
			return handedValue{at: c, e: value}, entryPresent
		case entry.Name == "__proto__":
			return handedValue{}, entryUnknown
		case entry.Name != "":
		case value.Kind == "spread_element" && len(value.Parts()) == 1:
			v, state := ev.entry(handedValue{at: c, e: value.Parts()[0]}, key)
			if state == entryPresent && handedOnly(v) {
				if later == nil {
					later = &v
				}
				continue
			}
			if state != entryAbsent {
				return v, state
			}
		case value.Kind == "method_definition" && !methodNamed(value.Text, key) && value.Text != "":
		default:
			// A computed key may be any key.
			return handedValue{}, entryUnknown
		}
	}
	if later != nil {
		return *later, entryPresent
	}
	return handedValue{}, entryAbsent
}

// entryOfValues is entry for a value that is evaluated already.
func entryOfValues(values valueSet, key string) (handedValue, presence) {
	var out valueSet
	absent := 0
	for _, v := range values {
		switch {
		case v.kind == "undefined" || v.kind == "null":
			absent++
		case v.kind == "object" && !v.spread:
			p, ok := v.properties[key]
			if !ok {
				absent++
				continue
			}
			p.conditional = p.conditional || v.conditional
			out = append(out, p)
		case v.kind == "dynamic" && len(v.pieces) == 1 && v.pieces[0].expression.Kind == handedParameter:
			e := v.pieces[0].expression
			e.Name += "." + key
			out = append(out, unknownValue(e))
		default:
			return handedValue{}, entryUnknown
		}
	}
	switch {
	case len(out) == 0 && absent > 0:
		return handedValue{}, entryAbsent
	case len(out) > 0 && absent == 0:
		return handedValue{values: out}, entryPresent
	}
	return handedValue{}, entryUnknown
}

// shape says whether a value is an object or nothing, "" when neither is
// known.
func (ev *evaluation) shape(v handedValue) string {
	if v.values == nil {
		c, e := v.at, v.e
		if e.Kind == "object" {
			return "object"
		}
		if e.Kind == "identifier" {
			b, at, bound, _ := ev.binding(c, e.Name)
			if f := c.env.frame(); f != nil && bound && at == f.scope && c.file == f.file {
				if n, ok := f.names[e.Name]; ok && n.key == "" && !n.rest && n.def.Kind == "" {
					return ev.shape(n.argument)
				}
			}
			if v := b.Evaluation; bound && at != 0 && v != nil && v.Constant && v.Single && v.Value.Kind == "object" {
				return "object"
			}
		}
	}
	out := ""
	for i, value := range ev.read(v) {
		now := ""
		switch {
		case value.kind == "object", value.kind == "dynamic" && len(value.pieces) == 1 && value.pieces[0].expression.Kind == handedParameter:
			now = "object"
		case value.kind == "undefined", value.kind == "null":
			now = "none"
		}
		if i > 0 && now != out {
			return ""
		}
		out = now
	}
	return out
}

// decided is what a condition is in every case: "true", "false", or "".
func (ev *evaluation) decided(c evaluationContext, e expr) string {
	out := ""
	for i, v := range ev.value(c, e) {
		if !v.known() {
			return ""
		}
		now := "false"
		if v.truth() {
			now = "true"
		}
		if i > 0 && now != out {
			return ""
		}
		out = now
	}
	return out
}

// handedMember reads a member of a handed object, `options.path`.
func (ev *evaluation) handedMember(c evaluationContext, e expr) (values valueSet, handed bool) {
	if c.env.frame() == nil || e.Kind != "member_expression" || !ev.fromHanded(c, *e.Object) {
		return nil, false
	}
	entry, state := ev.entry(handedValue{at: c, e: *e.Object}, e.Name)
	switch state {
	case entryPresent:
		return entry.paths(ev.read(entry)), true
	case entryAbsent:
		return valueSet{{kind: "undefined", text: "undefined"}}, true
	}
	return valueSet{unknownValue(e)}, true
}

// fromHanded reports a name of a parameter, a member of one, or a name a
// constant pattern takes from one.
func (ev *evaluation) fromHanded(c evaluationContext, e expr) bool {
	for range maxOptionDepth {
		if e.Kind == "member_expression" && e.Object != nil {
			e = *e.Object
			continue
		}
		if e.Kind != "identifier" {
			return false
		}
		b, at, bound, _ := ev.binding(c, e.Name)
		if !bound || at == 0 {
			return false
		}
		if f := c.env.frame(); f != nil && at == f.scope && c.file == f.file {
			_, ok := f.names[e.Name]
			return ok
		}
		p, ok := patternOf(b)
		if !ok {
			return false
		}
		c.scope, e = at, p.Source
		if e.Kind == "binary_expression" && len(e.Parts()) == 2 {
			e = e.Parts()[0]
		}
	}
	return false
}

// localRoot reports a name of the function, or a member of one.
func (ev *evaluation) localRoot(c evaluationContext, e expr) bool {
	for e.Kind == "member_expression" && e.Object != nil {
		e = *e.Object
	}
	if e.Kind != "identifier" {
		return false
	}
	_, at, bound, _ := ev.binding(c, e.Name)
	return bound && at != 0
}

// holds is what a condition is in a call: "true", "false", or "" when that is
// not known.
func (ev *evaluation) holds(c evaluationContext, e expr) string {
	not := map[string]string{"true": "false", "false": "true"}
	parts := e.Parts()
	switch {
	case e.Kind == "unary_expression" && e.Operator() == "!" && len(parts) == 1:
		return not[ev.holds(c, parts[0])]
	case e.Kind == "binary_expression" && len(parts) == 2 && (e.Operator() == "&&" || e.Operator() == "||"):
		ends := "false"
		if e.Operator() == "||" {
			ends = "true"
		}
		left, right := ev.holds(c, parts[0]), ev.holds(c, parts[1])
		switch {
		case left == ends || right == ends:
			return ends
		case left == "" || right == "":
			return ""
		}
		return not[ends]
	}
	return ev.decided(c, e)
}

// handedTest reads `address.startsWith('http')` in a function that is handed
// a path: known when the start of the text is.
func (ev *evaluation) handedTest(c evaluationContext, e expr) (values valueSet, handed bool) {
	callee := e.Object
	if c.env.frame() == nil || callee == nil || callee.Kind != "member_expression" || callee.Name != "startsWith" || callee.Object == nil || len(e.Args) != 1 || e.Args[0].Kind != "literal" {
		return nil, false
	}
	want := e.Args[0].Name
	for _, v := range ev.value(c, *callee.Object) {
		if v.kind != "string" || len(v.pieces) == 0 || !v.pieces[0].literal && !allLiteral(v.pieces) {
			values = append(values, unknownValue(e))
			continue
		}
		text := ""
		for _, p := range v.pieces {
			if !p.literal {
				break
			}
			text += p.text
		}
		if len(text) < len(want) && !allLiteral(v.pieces) && strings.HasPrefix(want, text) {
			values = append(values, unknownValue(e))
			continue
		}
		result := "false"
		if strings.HasPrefix(text, want) {
			result = "true"
		}
		ev.evaluated = true
		handedTag("HP-6")
		values = append(values, urlValue{kind: "boolean", text: result, conditional: v.conditional})
	}
	return values, true
}
