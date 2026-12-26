package clients

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Options objects (rows KC-6, KC-7 and SK-U of docs/extract/clients.md).
// What an object literal holds under one key is written by its entries in
// order: an entry of that name, or a spread of an object that has one. The
// last one wins, and a spread that is not read may be it.

// optionStep is one entry that gives, or may give, a key its value.
type optionStep struct {
	// source is the value written for the key; nil with parameter set, and
	// for an entry that is not read.
	source *baseSource
	// parameter is a function parameter whose object is not known here: the
	// caller's, once a wrapper is applied.
	parameter string
	// maybe marks an entry that is not read but is known to have the key in
	// some case.
	maybe bool
	// named marks a value taken from a constant rather than written in place.
	named bool
}

// lastOption is what the steps leave: the value, or known false when it is
// not read. A parameter that no caller filled is taken to have no such key
// (a known gap).
func lastOption(steps []optionStep) (source *baseSource, named, known bool) {
	for i := len(steps) - 1; i >= 0; i-- {
		if s := steps[i]; s.parameter == "" {
			return s.source, s.named, s.source != nil
		}
	}
	return nil, false, true
}

// filled reads a parameter as an object that is not known.
func filled(steps []optionStep) []optionStep {
	out := slices.Clone(steps)
	for i := range out {
		out[i].parameter = ""
	}
	return out
}

// maxOptionDepth bounds the objects followed from one options object.
const maxOptionDepth = 6

// options lists the steps that write key in the object e stands for.
func (r *resolver) options(file string, scope int, e expr, key string, depth int) []optionStep {
	unread := []optionStep{{}}
	if depth > maxOptionDepth {
		return unread
	}
	switch e.Kind {
	case "", "null", "undefined", "fetch_undefined", "fetch_null", "false":
		return nil
	case "forwarded_options":
		if e.Object == nil {
			return unread
		}
		return r.options(file, scope, *e.Object, key, depth)
	case "object":
		return r.objectOptions(file, scope, e, key, depth)
	case "identifier":
		if e.Name == "undefined" {
			return nil
		}
		return r.namedOptions(file, scope, e, key, depth)
	case "member_expression":
		if v, ok := r.memberValue(file, scope, e, 0); ok {
			return marked(r.options(v.file, v.scope, v.value, key, depth+1))
		}
	case "binary_expression":
		if p := e.Parts(); len(p) == 2 && (e.Operator() == "&&" || e.Operator() == "||" || e.Operator() == "??") {
			sides := p
			if e.Operator() == "&&" {
				// A left side that holds is no object the spread copies.
				sides = p[1:]
			}
			return r.eitherOption(file, scope, sides, key, depth)
		}
	case "ternary_expression":
		if p := e.Parts(); len(p) == 3 {
			return r.eitherOption(file, scope, p[1:], key, depth)
		}
	}
	// A call or a member the evaluator reads as an object.
	values := newEvaluation(r).expression(evaluationContext{file: file}, e)
	for _, v := range values {
		if v.kind == "undefined" || v.kind == "null" {
			continue
		}
		if _, has := v.properties[key]; v.kind != "object" || v.spread || has {
			return unread
		}
	}
	if len(values) == 0 {
		return unread
	}
	return nil
}

// eitherOption reads an object that is one of several: nothing when none has
// the key.
func (r *resolver) eitherOption(file string, scope int, sides []expr, key string, depth int) []optionStep {
	out := optionStep{}
	steps := false
	for _, side := range sides {
		for _, s := range r.options(file, scope, side, key, depth+1) {
			steps = true
			out.maybe = out.maybe || s.maybe || s.source != nil
		}
	}
	if !steps {
		return nil
	}
	return []optionStep{out}
}

func marked(steps []optionStep) []optionStep {
	out := make([]optionStep, len(steps))
	for i, s := range steps {
		s.named = true
		out[i] = s
	}
	return out
}

// objectOptions reads the entries of an object literal in order.
func (r *resolver) objectOptions(file string, scope int, e expr, key string, depth int) []optionStep {
	if e.Spread() && len(e.Keywords()) == 0 {
		// Route syntax keeps no order.
		if e = r.expressionAt(baseSource{file: file, value: e}); e.Kind != "object" {
			return []optionStep{{}}
		}
	}
	own := func(v expr) optionStep {
		return optionStep{source: &baseSource{file: file, scope: scope, value: v}}
	}
	if !e.Spread() {
		if v, ok := property(e, key); ok {
			return []optionStep{own(v)}
		}
		return nil
	}
	var out []optionStep
	for _, k := range e.Keywords() {
		switch {
		case k.Name == key:
			v := k.Value
			if v.Kind == "" {
				v, _ = property(e, key)
			}
			out = append(out, own(v))
		case k.Name != "":
		case k.Value.Kind == "spread_element" && len(k.Value.Parts()) == 1:
			out = append(out, r.options(file, scope, k.Value.Parts()[0], key, depth+1)...)
		case k.Value.Kind == "method_definition" && !strings.Contains(k.Value.Text, key):
		default:
			// A computed key, or an accessor of that name.
			out = append(out, optionStep{})
		}
	}
	return out
}

// namedOptions reads the object a name holds: a constant of a module or of
// the function around it, or a constructor parameter.
func (r *resolver) namedOptions(file string, scope int, e expr, key string, depth int) []optionStep {
	unread := []optionStep{{}}
	b, at, ok := r.binding(file, scope, e.Name)
	if !ok {
		return unread
	}
	if b.Value.Kind == "parameter" {
		if k, ok := r.parameterAt(file, at, e.Name); ok {
			return r.parameterOptions(k, key)
		}
		return []optionStep{{parameter: e.Name}}
	}
	if at != 0 {
		if b.Mutable || b.Module != "" || b.Value.Kind == "" || b.Value.Kind == "function" || r.localKeyWritten(file, scope, at, e.Name, key) || r.localHandedOn(file, at, e.Name) {
			return unread
		}
		v := b.Value
		if v.Kind != "object" && v.Kind != "identifier" {
			// Route syntax keeps only a part of a condition or an assertion.
			if v = r.expressionAt(baseSource{file: file, value: v}); v.Kind == "" {
				return unread
			}
		}
		return marked(r.options(file, at, v, key, depth+1))
	}
	name := e.Name
	if b.Module != "" {
		t := r.modules.ImportBinding(file, b.Module, b.Export, "")
		if t.External || t.Ambiguous || t.Namespace || t.File == "" {
			return unread
		}
		file, name = t.File, t.Name
	}
	u, _, ok, _ := newEvaluation(r).binding(evaluationContext{file: file}, name)
	v := u.Evaluation
	if !ok || v == nil || !v.Constant || v.Value.Kind == "" {
		return unread
	}
	if v.Mutated || r.writtenByImporter(file, name) || v.Leaked && r.optionsHandedOn(file, name) || !v.Leaked && r.escapedByImporterFor(file, name, v) && r.optionsHandedOn(file, name) {
		// Other code may write the object (row KC-U).
		classTag("KC-U")
		return unread
	}
	return marked(r.options(file, 0, v.Value, key, depth+1))
}

// localHandedOn is nameHandedOn for a constant of a function, read once.
func (r *resolver) localHandedOn(file string, at int, name string) bool {
	key := [2]string{fmt.Sprint(file, "\x00", at), name}
	if out, ok := r.handedOptions[key]; ok {
		return out
	}
	if r.handedOptions == nil {
		r.handedOptions = map[[2]string]bool{}
	}
	r.handedOptions[key] = true
	r.handedOptions[key] = r.nameHandedOn(file, at, name, 0)
	return r.handedOptions[key]
}

// requestOption is what a request's config gives url or method when it has a
// spread. A value that may be another, or that another file writes, is not
// read.
func (r *resolver) requestOption(file string, scope int, config expr, key string) (value expr, given bool) {
	source, _, known := lastOption(r.options(file, scope, config, key, 0))
	switch {
	case !known:
		return expr{Kind: "dynamic", Text: config.Text}, true
	case source == nil:
		return expr{}, false
	case source.file == file || source.value.Kind == "literal":
		return source.value, true
	}
	return expr{Kind: "dynamic", Text: config.Text}, true
}

// importedName is a name a file's import gives an export.
type importedName struct{ file, local string }

// importsOf lists the production files that import the name of module at.
func (r *resolver) importsOf(at, name string) []importedName {
	if r.importedNames == nil {
		r.importedNames = map[[2]string][]importedName{}
		for _, file := range facts.Paths(r.files) {
			d := r.files[file].Routes
			if d == nil || len(d.Scopes) == 0 || testscope.Classify(file, r.woRules) == testscope.Test {
				continue
			}
			for _, local := range sortedKeys(d.Scopes[0].Bindings) {
				b := d.Scopes[0].Bindings[local]
				if b.Module == "" {
					continue
				}
				if t := r.modules.ImportBinding(file, b.Module, b.Export, ""); t.File != "" && t.Name != "" && !t.External && !t.Ambiguous && t.File != file {
					key := [2]string{t.File, t.Name}
					r.importedNames[key] = append(r.importedNames[key], importedName{file, local})
				}
			}
		}
	}
	return r.importedNames[[2]string{at, name}]
}

// localKeyWritten reports a write of the key, or of a computed key, on a
// constant of a function.
func (r *resolver) localKeyWritten(file string, scope, at int, name, key string) bool {
	for _, w := range r.keyWrites(file) {
		if w.root != name || w.key != "" && w.key != key {
			continue
		}
		if _, bound, ok := r.binding(file, w.scope, name); ok && bound == at {
			return true
		}
	}
	return false
}

// keyWrite is a write `root.key…= V`, or a call that writes root's
// members; key is "" when it is not known.
type keyWrite struct {
	root, key string
	scope     int
}

// keyWrites lists the member writes of a file on names.
func (r *resolver) keyWrites(file string) []keyWrite {
	if out, ok := r.targetWrites[file]; ok {
		return out
	}
	out := []keyWrite{}
	d := r.files[file].Routes
	for _, c := range d.Clients {
		e := c.Expression
		if e.Kind == "config_mutation" && len(e.Parts()) > 0 {
			target := e.Parts()[0]
			key := target.Name
			for target.Object != nil && target.Object.Object != nil {
				target = *target.Object
				key = target.Name
			}
			if target.Kind == "subscript_expression" {
				key = ""
				if p := target.Parts(); len(p) == 1 && p[0].Kind == "literal" {
					key = p[0].Name
				}
			}
			if target.Object != nil && target.Object.Kind == "identifier" {
				out = append(out, keyWrite{target.Object.Name, key, c.Scope})
			}
			continue
		}
		if o := e.Object; o != nil && o.Kind == "member_expression" && o.Object != nil && (o.Object.Name == "Object" || o.Object.Name == "Reflect") && len(e.Args) > 0 && e.Args[0].Kind == "identifier" {
			switch o.Name {
			case "assign", "defineProperty", "defineProperties", "set", "setPrototypeOf":
				out = append(out, keyWrite{e.Args[0].Name, "", c.Scope})
			}
		}
	}
	if r.targetWrites == nil {
		r.targetWrites = map[string][]keyWrite{}
	}
	r.targetWrites[file] = out
	return out
}

// optionsHandedOn reports a constant object that code which may write it
// gets: it is an argument of a call or a construction in production code,
// other than a request or creation of an axios object, SWR's hooks, and a
// function of the repository that writes no member of the parameter and
// hands it to nothing else that may.
func (r *resolver) optionsHandedOn(file, name string) bool {
	key := [2]string{file, name}
	if out, ok := r.handedOptions[key]; ok {
		return out
	}
	if r.handedOptions == nil {
		r.handedOptions = map[[2]string]bool{}
	}
	r.handedOptions[key] = true
	out := testscope.Classify(file, r.woRules) != testscope.Test && r.nameHandedOn(file, 0, name, 0)
	for _, use := range r.importsOf(file, name) {
		out = out || r.nameHandedOn(use.file, 0, use.local, 0)
	}
	r.handedOptions[key] = out
	return out
}

// nameHandedOn is optionsHandedOn for the name bound in route scope at of
// one file.
func (r *resolver) nameHandedOn(file string, at int, name string, depth int) bool {
	if depth > maxOptionDepth {
		return true
	}
	d := r.files[file].Routes
	held := func(scope int, args []expr) int {
		for i, a := range args {
			if a.Kind == "identifier" && a.Name == name {
				if _, bound, ok := r.binding(file, scope, name); ok && bound == at {
					return i
				}
			}
		}
		return -1
	}
	for _, c := range d.Clients {
		if c.Expression.Kind != "call_expression" || c.Expression.Object == nil {
			continue
		}
		i := held(c.Scope, c.Expression.Args)
		if i < 0 {
			continue
		}
		callee := *c.Expression.Object
		if callee.Kind == "member_expression" && callee.Object != nil && (callee.Name == "create" || instanceMembers[callee.Name]) && isAxios(r.resolve(file, c.Scope, *callee.Object, 0, nil)) || isAxios(r.resolve(file, c.Scope, callee, 0, nil)) {
			continue
		}
		if v := r.resolve(file, c.Scope, callee, 0, nil); v.kind == "external" && swrHooks[v.file][v.name] {
			continue
		}
		if r.readsOnly(file, c.Scope, callee) {
			continue
		}
		target := r.classTargets[siteKey(file, c.Span)]
		if target == "" {
			target = r.functionTarget(file, c.Scope, callee)
		}
		if r.parameterHandedOn(target, i, depth+1) {
			return true
		}
	}
	for _, n := range d.News {
		i := held(n.Scope, n.Expression.Args)
		if i < 0 {
			continue
		}
		c, ok := classRef{}, false
		if n.Expression.Object != nil {
			c, ok = r.classOf(file, n.Scope, *n.Expression.Object)
		}
		for ok && r.class(c).Constructor == [2]int{} {
			c, ok = r.classes().parents[c]
		}
		if !ok || r.parameterHandedOn(facts.ID("method", c.file, r.class(c).Name+".constructor"), i, depth+1) {
			return true
		}
	}
	return false
}

// readsOnly reports a call of a built-in function that writes nothing on its
// arguments: `Object.keys(config).length > 0 ? config : undefined` hands the
// object to no code that may change it. The list is closed.
func (r *resolver) readsOnly(file string, scope int, callee expr) bool {
	if callee.Kind == "identifier" && callee.Name == "fetch" || callee.Kind == "member_expression" && callee.Object != nil && callee.Object.Kind == "identifier" && callee.Object.Name == "console" {
		name := callee.Name
		if callee.Object != nil {
			name = callee.Object.Name
		}
		_, _, bound := r.binding(file, scope, name)
		return !bound
	}
	if callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind != "identifier" {
		return false
	}
	switch callee.Object.Name + "." + callee.Name {
	case "Object.keys", "Object.values", "Object.entries", "Object.getOwnPropertyNames", "Object.hasOwn", "Object.freeze", "Object.isFrozen", "JSON.stringify":
		_, _, bound := r.binding(file, scope, callee.Object.Name)
		return !bound
	}
	return false
}

// functionTarget is the function a plain callee names.
func (r *resolver) functionTarget(file string, scope int, callee expr) string {
	if callee.Kind != "identifier" {
		return ""
	}
	return r.functionIdentity(file, scope, callee.Name)
}

// parameterHandedOn reports a function that writes a member of its
// parameter, or hands it to code that may; one that is not read may.
func (r *resolver) parameterHandedOn(target string, index, depth int) bool {
	_, file, _, err := contract.ParseIdentity(target)
	if err != nil || r.files[file].Routes == nil {
		return true
	}
	d := r.files[file].Routes
	params, known := d.Parameters[target]
	if known && index < len(params) && params[index].Pattern != nil {
		// A pattern keeps no name of the object, but its names hold what the
		// entries hold.
		p := params[index].Pattern
		names := []string{p.Rest}
		for _, q := range p.Properties {
			names = append(names, q.Name)
		}
		return p.Written || slices.ContainsFunc(names, func(name string) bool {
			return name != "" && r.nameWritten(file, d.ParameterScopes[target], name, depth)
		})
	}
	if !known || index >= len(params) || params[index].Name == "" {
		return true
	}
	return r.nameWritten(file, d.ParameterScopes[target], params[index].Name, depth)
}

// nameWritten reports a name bound in route scope at whose object the file
// writes a member of, or hands on to code that may.
func (r *resolver) nameWritten(file string, at int, name string, depth int) bool {
	for _, w := range r.keyWrites(file) {
		if w.root != name {
			continue
		}
		if _, bound, ok := r.binding(file, w.scope, name); ok && bound == at {
			return true
		}
	}
	return r.nameHandedOn(file, at, name, depth)
}

// givenOptions are a wrapper's options with the caller's arguments in place
// of its parameters (row KC-7).
func (r *resolver) givenOptions(file string, scope int, w wrapper, args []expr) []optionStep {
	var out []optionStep
	index := func(name string) int {
		return slices.IndexFunc(w.params, func(p facts.ClientParameter) bool { return p.Name == name })
	}
	for _, s := range w.request.options {
		if s.parameter != "" {
			i := index(s.parameter)
			if i < 0 {
				out = append(out, optionStep{})
				continue
			}
			if a := arg(args, i); a.Kind != "" && a.Kind != "undefined" {
				out = append(out, r.options(file, scope, a, "baseURL", 0)...)
			} else if w.params[i].Default.Kind != "" {
				out = append(out, r.options(w.file, 0, w.params[i].Default, "baseURL", 0)...)
			}
			continue
		}
		if s.source != nil && s.source.file == w.file {
			if v := s.source.value; v.Kind == "identifier" && index(v.Name) >= 0 && !s.named {
				s.source = &baseSource{file: file, scope: scope, value: arg(args, index(v.Name))}
			} else if !s.named && slices.ContainsFunc(w.params, func(p facts.ClientParameter) bool { return p.Name != "" && readsName(v, map[string]bool{p.Name: true}) }) {
				s = optionStep{}
			}
		}
		out = append(out, s)
	}
	return out
}
