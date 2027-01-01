package clients

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// What a name in a base expression stands for (base_values.go): the
// declaration it reads, every value the file writes to it, the arguments of
// a parameter, and whether other code may change an object it holds.

// declaration is what an identifier reads: nothing (none: the name is not
// bound), a name of the module (all fields empty), or a name of a function.
type declaration struct {
	none, unread bool
	tree         *syntax
	// node is the identifier that declares the name, scope the block or
	// function it is visible in.
	node, scope *parse.Node
	// parameter marks a parameter; plain a declarator or parameter without a
	// pattern.
	parameter, plain bool
	// function is the function of a parameter, index its place.
	function *parse.Node
	index    int
}

// declared finds what an identifier of a base expression reads.
func (r *resolver) declared(s baseSource, e expr) declaration {
	d := r.files[s.file].Routes
	if d == nil {
		return declaration{none: true}
	}
	bound, module := 0, false
	for i := range d.URLScopes {
		if _, ok := d.URLScopes[i].Bindings[e.Name]; ok {
			bound++
			module = module || i == 0
		}
	}
	switch {
	case bound == 0:
		return declaration{none: true}
	case bound == 1 && module:
		return declaration{}
	}
	t := r.tree(s.file)
	if t == nil || t.broken || len(t.namesOf(e.Name)) > maxNameReads {
		return declaration{unread: true}
	}
	out := declaration{none: true}
	for _, n := range t.namesOf(e.Name) {
		c, ok := t.declares(n)
		if !ok || c.scope.Start > uint32(e.Offset) || c.scope.End <= uint32(e.Offset) {
			continue
		}
		if out.scope == nil || c.scope.Start >= out.scope.Start && c.scope.End <= out.scope.End {
			out = c
		}
	}
	if out.scope != nil && out.scope.Kind == "program" {
		return declaration{}
	}
	return out
}

// moduleName reports a name that no function of the file hides.
func (r *resolver) moduleName(s baseSource, e expr) bool {
	d := r.declared(s, e)
	return d.node == nil && !d.none && !d.unread
}

// maxNameReads bounds the occurrences of one name in a file that are looked
// at for each base: a generated file may hold a name in every function.
const maxNameReads = 2000

// namesOf are the identifiers with a text, in source order.
func (t *syntax) namesOf(name string) []*parse.Node {
	if t.byName == nil {
		t.byName = map[string][]*parse.Node{}
		at := make([]int, 0, len(t.names))
		for i := range t.names {
			at = append(at, i)
		}
		slices.Sort(at)
		for _, i := range at {
			n := t.names[i]
			t.byName[n.Text] = append(t.byName[n.Text], n)
		}
	}
	return t.byName[name]
}

// declares reads the identifier of a declaration.
func (t *syntax) declares(n *parse.Node) (declaration, bool) {
	if n.Kind != "identifier" && n.Kind != "shorthand_property_identifier_pattern" {
		return declaration{}, false
	}
	out := declaration{tree: t, node: n, plain: true}
	// top is the pattern the name stands in.
	top := n
	for p := t.parents[top]; p != nil; p = t.parents[p] {
		switch p.Kind {
		case "object_pattern", "array_pattern", "rest_pattern":
			out.plain = false
		case "pair_pattern", "object_assignment_pattern", "assignment_pattern":
			if p.Kind == "pair_pattern" && p.Fields["value"] != top || p.Kind != "pair_pattern" && p.Fields["left"] != top {
				return declaration{}, false
			}
			if p.Kind == "pair_pattern" {
				out.plain = false
			}
		default:
			return t.declaredIn(out, top, p)
		}
		top = p
	}
	return declaration{}, false
}

func (t *syntax) declaredIn(out declaration, top, p *parse.Node) (declaration, bool) {
	block := func(n *parse.Node, function bool) *parse.Node {
		for ; n != nil; n = t.parents[n] {
			switch n.Kind {
			case "program", "function_declaration", "function_expression", "arrow_function", "method_definition", "generator_function_declaration", "generator_function":
				return n
			case "statement_block", "for_statement", "for_in_statement", "switch_body", "catch_clause":
				if !function {
					return n
				}
			}
		}
		return t.root
	}
	switch p.Kind {
	case "variable_declarator":
		if p.Fields["name"] != top {
			return out, false
		}
		d := t.parents[p]
		out.scope = block(d, d != nil && d.Kind == "variable_declaration")
		return out, true
	case "required_parameter", "optional_parameter", "formal_parameters", "arrow_function":
		at := top
		if p.Kind == "required_parameter" || p.Kind == "optional_parameter" {
			at, p = p, t.parents[p]
		} else if p.Kind == "arrow_function" && p.Fields["parameter"] != top {
			return out, false
		}
		fn := p
		if p.Kind == "formal_parameters" {
			fn = t.parents[p]
			for i, c := range uncommented(p) {
				if c == at {
					out.index = i
				}
			}
		}
		out.parameter, out.function, out.scope = true, fn, fn
		return out, fn != nil
	case "function_declaration", "class_declaration", "generator_function_declaration":
		out.plain, out.scope = false, block(t.parents[p], false)
		return out, p.Fields["name"] == top
	case "import_specifier", "import_clause", "namespace_import":
		out.scope = t.root
		return out, true
	case "catch_clause", "for_in_statement":
		out.plain, out.scope = false, p
		return out, p.Fields["parameter"] == top || p.Fields["left"] == top && (slices.Contains(p.Tokens, "const") || slices.Contains(p.Tokens, "let") || slices.Contains(p.Tokens, "var"))
	}
	return out, false
}

// reads reports the occurrences of a name that read the declaration of the
// scope: another declaration of it further in hides them.
func (t *syntax) reads(name string, scope *parse.Node) []*parse.Node {
	var hidden []*parse.Node
	list := t.namesOf(name)
	for _, n := range list {
		if d, ok := t.declares(n); ok && d.scope != scope && d.scope.Start >= scope.Start && d.scope.End <= scope.End {
			hidden = append(hidden, d.scope)
		}
	}
	var out []*parse.Node
	for _, n := range list {
		if n.Start < scope.Start || n.End > scope.End || slices.ContainsFunc(hidden, func(h *parse.Node) bool { return n.Start >= h.Start && n.End <= h.End }) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// writesOf are the values written to a name in its scope: its initializer
// and every plain assignment. self reports a value that reads the name; ok is
// false for a write of another form. An array element or a member is no
// write of the name.
func (t *syntax) writesOf(name string, scope *parse.Node) (out []expr, self, ok bool) {
	take := func(n *parse.Node) {
		v := typescript.URLExpression(n)
		self = self || references(v, name)
		out = append(out, v)
	}
	if len(t.namesOf(name)) > maxNameReads {
		return nil, false, false
	}
	for _, n := range t.reads(name, scope) {
		if n.Kind != "identifier" && n.Kind != "shorthand_property_identifier_pattern" {
			continue
		}
		p := t.parents[n]
		switch {
		case p.Kind == "variable_declarator" && p.Fields["name"] == n:
			if v := p.Fields["value"]; v != nil {
				take(v)
			} else {
				out = append(out, expr{Kind: "undefined"})
			}
		case p.Kind == "assignment_expression" && p.Fields["left"] == n:
			take(p.Fields["right"])
		case p.Kind == "augmented_assignment_expression" && p.Fields["left"] == n, p.Kind == "update_expression":
			return nil, true, false
		case n.Kind != "identifier", t.written(n):
			return nil, self, false
		}
	}
	return out, self, len(out) > 0 && len(out) <= 16
}

// writes are the values of a variable by its writes.
func (x *baseReader) writes(s baseSource, t *syntax, name string, scope *parse.Node, depth int) baseValues {
	if scope == nil {
		scope = t.root
	}
	values, self, ok := t.writesOf(name, scope)
	if self || !ok {
		return baseValues{unread: true, never: self, open: true}
	}
	var out baseValues
	for _, v := range values {
		out.add(x.values(s.of(v), depth+1))
	}
	return out
}

// local reads a name of a function.
func (x *baseReader) local(s baseSource, d declaration, depth int) baseValues {
	name := d.node.Text
	switch {
	case d.parameter:
		if base, ok := x.constructorParameter(s, d); ok {
			return base
		}
		list, ok, open := x.r.argumentsOf(d)
		if !ok {
			return unreadBase
		}
		var out baseValues
		if open || len(list) == 0 {
			out.add(settingBase(s.value))
		}
		for _, v := range list {
			out.add(x.values(s.of(v), depth+1))
		}
		return out
	case d.plain:
		return x.writes(s, d.tree, name, d.scope, depth)
	}
	if v, ok := d.tree.patternRead(d.node); ok {
		return x.values(s.of(v), depth+1)
	}
	return unreadBase
}

// patternValue is the member a name of the module takes out of a pattern.
func (r *resolver) patternValue(file, name string) (expr, bool) {
	t := r.tree(file)
	if t == nil || t.broken {
		return expr{}, false
	}
	for _, n := range t.namesOf(name) {
		if d, ok := t.declares(n); ok && d.scope == t.root && !d.plain {
			return t.patternRead(n)
		}
	}
	return expr{}, false
}

// patternRead is the expression a name of `const { K: name = E } = V` reads:
// V.K, with its default.
func (t *syntax) patternRead(n *parse.Node) (expr, bool) {
	key := n.Text
	var initial *parse.Node
	at := n
	p := t.parents[at]
	if p.Kind == "object_assignment_pattern" || p.Kind == "assignment_pattern" {
		initial, at = p.Fields["right"], p
		p = t.parents[p]
	}
	if p.Kind == "pair_pattern" {
		k := p.Fields["key"]
		if k == nil || k.Kind != "property_identifier" {
			return expr{}, false
		}
		key, at = k.Text, p
		p = t.parents[p]
	}
	if p == nil || p.Kind != "object_pattern" {
		return expr{}, false
	}
	d := t.parents[p]
	if d == nil || d.Kind != "variable_declarator" || d.Fields["name"] != p || d.Fields["value"] == nil || len(t.writesElsewhere(n)) > 0 {
		return expr{}, false
	}
	value := typescript.URLExpression(d.Fields["value"])
	out := expr{Kind: "member_expression", Object: &value, Name: key, Text: value.Text + "." + key, Offset: value.Offset}
	if initial != nil {
		both := expr{Kind: "binary_expression", Text: out.Text, Offset: value.Offset}
		both.SetOperator("??")
		both.SetParts([]expr{out, typescript.URLExpression(initial)})
		out = both
	}
	return out, true
}

// writesElsewhere are the writes of a name beside its declaration.
func (t *syntax) writesElsewhere(n *parse.Node) []*parse.Node {
	var out []*parse.Node
	for _, m := range t.namesOf(n.Text) {
		if m == n || m.Kind != "identifier" && m.Kind != "shorthand_property_identifier_pattern" {
			continue
		}
		if p := t.parents[m]; t.written(m) || p.Kind == "object_pattern" || p.Kind == "augmented_assignment_expression" && p.Fields["left"] == m {
			out = append(out, m)
		}
	}
	return out
}

// argumentsOf are the values the calls of the file give a parameter, and
// whether others may call the function. ok is false when the parameter is
// written, or its values are not listed.
func (r *resolver) argumentsOf(d declaration) (out []expr, ok, open bool) {
	t := d.tree
	name := d.node.Text
	key := ""
	if !d.plain {
		// `({ url }) => …`: the member of the argument.
		p := t.parents[d.node]
		if p.Kind != "object_pattern" || t.parents[p] == nil || !slices.Contains([]string{"required_parameter", "formal_parameters"}, t.parents[p].Kind) {
			return nil, true, true
		}
		key = name
	}
	for _, n := range t.reads(name, d.scope) {
		if p := t.parents[n]; n != d.node && (t.written(n) || p.Kind == "augmented_assignment_expression" && p.Fields["left"] == n) {
			return nil, false, false
		}
	}
	fn := d.function
	callee, constructed := (*parse.Node)(nil), false
	owner := t.parents[fn]
	switch {
	case fn.Kind == "function_declaration":
		callee = fn.Fields["name"]
	case fn.Kind == "method_definition" && text(fn.Fields["name"]) == "constructor":
		for owner != nil && !classKindNode(owner) {
			owner = t.parents[owner]
		}
		if owner != nil {
			callee, constructed = owner.Fields["name"], true
		}
	case owner != nil && owner.Kind == "variable_declarator" && slices.Contains(t.parents[owner].Tokens, "const"):
		callee = owner.Fields["name"]
	}
	if callee == nil || len(t.namesOf(callee.Text)) > maxNameReads {
		return nil, true, true
	}
	for _, n := range t.namesOf(callee.Text) {
		p := t.parents[n]
		if n == callee {
			for q := p; q != nil && q.Kind != "program" && q.Kind != "statement_block"; q = t.parents[q] {
				open = open || q.Kind == "export_statement"
			}
			continue
		}
		called := p.Kind == "call_expression" && p.Fields["function"] == n && !constructed || p.Kind == "new_expression" && p.Fields["constructor"] == n && constructed
		if !called {
			open = open || n.Kind == "identifier" || n.Kind == "shorthand_property_identifier"
			continue
		}
		args := arguments(p)
		if len(args) <= d.index || slices.ContainsFunc(args[:d.index+1], func(a *parse.Node) bool { return a.Kind == "spread_element" }) {
			// The default, which is not read here, or nothing.
			open = true
			continue
		}
		v := typescript.URLExpression(args[d.index])
		if key != "" {
			argument := v
			v = expr{Kind: "member_expression", Object: &argument, Name: key, Text: argument.Text + "." + key, Offset: argument.Offset}
		}
		if out = append(out, v); len(out) > 16 {
			return nil, true, true
		}
	}
	return out, true, open
}

// memberPath are the names of a chain of member reads from its root on; ""
// stands for one that is computed.
func memberPath(e expr) ([]string, expr) {
	var names []string
	for (e.Kind == "member_expression" || e.Kind == "subscript_expression") && e.Object != nil {
		name := ""
		if e.Kind == "member_expression" {
			name = e.Name
		}
		names = append(names, name)
		e = *e.Object
	}
	slices.Reverse(names)
	return names, e
}

// kept reports an object that nothing but member reads down to the last
// name of path uses, in the scope of the name that holds it: no code of the
// file is given the object, or one on the way to the member. A function may
// return it when it is made anew for each call (fresh).
func (t *syntax) kept(name string, scope *parse.Node, path []string, fresh bool) bool {
	if scope == nil {
		scope = t.root
	}
	if len(t.namesOf(name)) > maxNameReads {
		return false
	}
	for _, n := range t.reads(name, scope) {
		if n.Kind == "property_identifier" || n.Kind == "shorthand_property_identifier_pattern" {
			continue
		}
		at := t.same(n)
		depth := 0
		for {
			p := t.parents[at]
			if p == nil || p.Kind != "member_expression" && p.Kind != "subscript_expression" || p.Fields["object"] != at {
				break
			}
			if depth < len(path) && p.Kind == "member_expression" && path[depth] != "" && text(p.Fields["property"]) != path[depth] {
				// Another member.
				depth = len(path) + 1
				break
			}
			depth++
			at = t.same(p)
		}
		if depth >= len(path) && len(path) > 0 {
			if depth == len(path) && t.written(at) {
				return false
			}
			continue
		}
		p := t.parents[at]
		if p == nil {
			return false
		}
		switch p.Kind {
		case "variable_declarator":
			if p.Fields["name"] == at {
				continue
			}
			if pattern := p.Fields["name"]; depth == len(path)-1 && pattern != nil && pattern.Kind == "object_pattern" {
				// `const { base } = conf`
				continue
			}
		case "export_specifier", "type_query", "export_statement":
			continue
		case "return_statement":
			if fresh && depth == 0 {
				continue
			}
		}
		return false
	}
	return true
}

// moduleObjectKept is kept for a constant of a module, with every module
// that imports it (row CP-8).
func (r *resolver) moduleObjectKept(file, name string, v *facts.URLBinding, path []string) bool {
	if v.Mutated || r.writtenByImporter(file, name) || r.escapedByImporterFor(file, name, v) {
		return false
	}
	for _, p := range r.aliasedByImporter(file, name) {
		if len(p) < len(path) && samePath(p, path[:len(p)]) {
			return false
		}
	}
	t := r.tree(file)
	return t != nil && !t.broken && t.kept(name, nil, path, false)
}

// memberWritten reports production code that writes a member of a name, of
// any object.
func (r *resolver) memberWritten(name string) bool {
	x := r.classes()
	r.readTemplates(x)
	return x.written[name]+len(x.own[name]) > 0
}

// environment reports an expression that is the environment itself:
// `import.meta.env`, `process.env`, or a constant that holds it.
func (x *baseReader) environment(s baseSource, depth int) bool {
	if x.steps++; x.steps > maxBaseSteps || depth > 24 {
		return false
	}
	e := s.value
	switch t := strings.ReplaceAll(compact(e.Text), "?.", "."); {
	case t == "import.meta.env", t == "process.env", spelling(e) == "process.env", e.Kind == "member_expression" && e.Name == "env" && e.Object != nil && (e.Object.Kind == "meta_property" || e.Object.Kind == "identifier" && e.Object.Name == "process"):
		return true
	}
	if e.Kind != "identifier" || s.opaque[e.Name] {
		return false
	}
	if list, ok := s.locals[e.Name]; ok {
		return len(list) == 1 && x.environment(list[0], depth+1)
	}
	d := x.r.declared(s, e)
	if d.node != nil {
		values, self, ok := d.tree.writesOf(e.Name, d.scope)
		return !d.parameter && d.plain && ok && !self && len(values) == 1 && x.environment(s.of(values[0]), depth+1)
	}
	if d.none || d.unread {
		return false
	}
	ev := newEvaluation(x.r)
	b, _, ok, _ := ev.binding(evaluationContext{file: s.file}, e.Name)
	file := s.file
	if ok && b.Module != "" {
		var c evaluationContext
		c, b, ok = ev.imported(x.r.modules.ImportBinding(s.file, b.Module, b.Export, ""))
		file = c.file
	}
	return ok && b.Evaluation != nil && b.Evaluation.Constant && b.Evaluation.Value.Kind != "" && x.environment(baseSource{file: file, value: b.Evaluation.Value}, depth+1)
}

// settingRoot reports a name whose members are settings: a parameter, an
// imported name whose module is not read, or a constant bound to a chain of
// member reads of one.
func (x *baseReader) settingRoot(s baseSource, name string, depth int) bool {
	if x.steps++; x.steps > maxBaseSteps || depth > 24 || s.opaque[name] {
		return false
	}
	chain := func(s baseSource) bool {
		_, root := memberPath(s.value)
		return root.Kind == "identifier" && x.settingRoot(s, root.Name, depth+1)
	}
	if list, ok := s.locals[name]; ok {
		return len(list) > 0 && !slices.ContainsFunc(list, func(v baseSource) bool { return !chain(v) })
	}
	d := x.r.declared(s, expr{Kind: "identifier", Name: name, Offset: s.value.Offset})
	switch {
	case d.unread:
		return false
	case d.none:
		return x.r.ambientConstant(name)
	case d.node != nil && d.parameter:
		list, ok, open := x.r.argumentsOf(d)
		return ok && (len(list) == 0 || open && !slices.ContainsFunc(list, func(v expr) bool { return v.Kind == "object" }))
	case d.node != nil && d.plain:
		values, self, ok := d.tree.writesOf(name, d.scope)
		return ok && !self && len(values) == 1 && chain(s.of(values[0]))
	case d.node != nil:
		v, ok := d.tree.patternRead(d.node)
		return ok && v.Kind == "member_expression" && chain(s.of(v))
	}
	ev := newEvaluation(x.r)
	b, _, ok, _ := ev.binding(evaluationContext{file: s.file}, name)
	file, local := s.file, name
	if ok && b.Module != "" {
		target := x.r.modules.ImportBinding(s.file, b.Module, b.Export, "")
		var c evaluationContext
		if c, b, ok = ev.imported(target); !ok {
			// No module of the repository, or a whole one.
			return !target.Namespace
		}
		file, local = c.file, target.Name
	}
	if !ok {
		return false
	}
	if b.Evaluation == nil {
		v, ok := x.r.patternValue(file, local)
		return ok && v.Kind == "member_expression" && chain(baseSource{file: file, value: v})
	}
	return b.Evaluation.Constant && b.Evaluation.Value.Kind != "" && chain(baseSource{file: file, value: b.Evaluation.Value})
}

// jsonMember reads a member of an imported JSON file.
func (x *baseReader) jsonMember(s baseSource, root string, names []string) (baseValues, bool) {
	if _, local := s.locals[root]; local || slices.Contains(names, "") {
		return baseValues{}, false
	}
	d := x.r.declared(s, expr{Kind: "identifier", Name: root, Offset: s.value.Offset})
	if d.node != nil || d.none || d.unread {
		return baseValues{}, false
	}
	b, _, ok, _ := newEvaluation(x.r).binding(evaluationContext{file: s.file}, root)
	if !ok || b.Module == "" {
		return baseValues{}, false
	}
	return x.r.importedJSON(s.file, b.Module, b.Export, names)
}

// importedJSON reads a value of a JSON file imported by a relative path.
func (r *resolver) importedJSON(file, spec, export string, names []string) (baseValues, bool) {
	if !strings.HasPrefix(spec, ".") || !strings.HasSuffix(spec, ".json") {
		return baseValues{}, false
	}
	data, ok := r.sources[path.Join(path.Dir(file), spec)]
	var v any
	if !ok || json.Unmarshal(data, &v) != nil {
		return baseValues{}, false
	}
	if export != "default" && export != "*" && export != "" {
		names = append([]string{export}, names...)
	}
	for _, n := range names {
		m, ok := v.(map[string]any)
		if !ok {
			return unreadBase, true
		}
		v = m[n]
	}
	switch v := v.(type) {
	case nil:
		return baseValues{empty: true}, true
	case string:
		return writtenValue(v), true
	}
	return unreadBase, true
}

// settingFacts is what the files of the repository say of an environment
// variable: a path one gives it, and the hosts its values name.
type settingFacts struct {
	path, file string
	hosts      []string
	// forwarded says that a configuration sends requests on to the address
	// the variable holds: it names another server.
	forwarded bool
	// written and writtenFile are the path without the lines that are commented
	// out, which give the setting no value (row NX-L4).
	written, writtenFile string
}

var bundlerFile = regexp.MustCompile(`^(?:vite|webpack|rspack|rollup|rolldown|vue|next|nuxt|craco|rsbuild|farm|setupProxy|proxy)\b[\w.-]*\.[cm]?[jt]s$`)
var proxyFile = regexp.MustCompile(`(?i)(?:\.conf(?:\.\w+)*$|^nginx|^Caddyfile)`)

// settingFactsOf reads the environment files, the files of commands (a
// compose file, a Dockerfile) and the bundler configurations in the caller's
// package or in a directory above it, and those beside it when they build it.
func (r *resolver) settingFactsOf(file, name string) settingFacts {
	if !outerName.MatchString(name) {
		return settingFacts{}
	}
	dir := r.packageDirectory(file)
	key := [2]string{dir, name}
	if out, ok := r.settings[key]; ok {
		return out
	}
	if r.settingFiles == nil {
		r.settingFiles = []string{}
		for f := range r.sources {
			base := path.Base(f)
			if (strings.Contains(base, ".env") || commandFile(f) || bundlerFile.MatchString(base)) && !documentText[path.Ext(f)] && testscope.Classify(f, r.woRules) != testscope.Test {
				r.settingFiles = append(r.settingFiles, f)
			}
		}
		// The production build's own file first: its value is the one named.
		rank := func(f string) int {
			return slices.Index([]string{".env.production", ".env"}, path.Base(f))&3 + strings.Count(path.Base(f), "mock")
		}
		slices.SortFunc(r.settingFiles, func(a, b string) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a, b)) })
	}
	quoted := regexp.QuoteMeta(name)
	value := regexp.MustCompile(`(?m)(?:^|[\s"'(\[{,-])` + quoted + `(?:["']?\s*[=:]|[ \t])[ \t]*["'\\]*([^\s"'\\#,}]+(?:\}[^\s"'\\#,}]*)?)`)
	defined := regexp.MustCompile(`\benv\.` + quoted + `["']\s*:([^\n]*)`)
	forwarded := regexp.MustCompile(`\b(?:destination|target)["']?\s*:[^\n]*\b` + quoted + `\b`)
	out := settingFacts{}
	take := func(f, v string, commented bool) {
		if shown, _, withheld := outbound.Redact(name, v); withheld || shown != v {
			return
		}
		p, host := valueParts(v)
		if p != "" && out.path == "" {
			out.path, out.file = p, f
		}
		if p != "" && out.written == "" && !commented {
			out.written, out.writtenFile = p, f
		}
		if host != "" {
			out.hosts = addNew(out.hosts, host)
		}
	}
	for _, f := range r.settingFiles {
		at := path.Dir(f)
		// A Dockerfile of the frontend often stands in a directory of its
		// own beside the package.
		beside := strings.HasPrefix(path.Base(f), "Dockerfile")
		if at != "." && dir != "." && at != dir && !strings.HasPrefix(at, dir+"/") && !strings.HasPrefix(dir, at+"/") && !beside {
			continue
		}
		src := r.source(f).src
		if !strings.Contains(src, name) {
			continue
		}
		if auditedJS(f) {
			for _, m := range defined.FindAllStringSubmatchIndex(src, -1) {
				for _, v := range valueLiteral.FindAllStringSubmatch(src[m[2]:m[3]], -1) {
					take(f, v[1], commentedLine(src, m[0]))
				}
			}
			out.forwarded = out.forwarded || forwarded.MatchString(src)
			continue
		}
		for _, m := range value.FindAllStringSubmatchIndex(src, -1) {
			take(f, src[m[2]:m[3]], commentedLine(src, m[2]))
		}
	}
	if r.settings == nil {
		r.settings = map[[2]string]settingFacts{}
	}
	r.settings[key] = out
	return out
}

// commentedLine reports a place of a line that starts with a comment mark.
func commentedLine(src string, at int) bool {
	line := strings.TrimLeft(src[strings.LastIndexByte(src[:at], '\n')+1:at], " \t")
	return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//")
}

var valueLiteral = regexp.MustCompile(`["'\\` + "`" + `]((?:https?://|/)[^"'\\\s` + "`" + `]*)`)

var valueDefault = regexp.MustCompile(`^\$\{\w+:?-([^}]*)\}?(.*)$`)
var valueName = regexp.MustCompile(`^\$(?:\w+|\{\w+\}?)`)

// valueParts are the path and the host with its port of a value as an
// environment file writes it.
func valueParts(v string) (string, string) {
	if m := valueDefault.FindStringSubmatch(v); m != nil {
		v = m[1] + m[2]
	}
	if loc := valueName.FindStringIndex(v); loc != nil {
		v = v[loc[1]:]
	}
	if !absolute.MatchString(v) && !strings.HasPrefix(v, "/") {
		return "", ""
	}
	p, host := "", ""
	if m := absolute.FindString(v); m != "" {
		host, _, _ = strings.Cut(v[len(m):], "/")
	}
	if w := writtenValue(v).written; len(w) == 1 && plainBase.MatchString(w[0].path) {
		p = w[0].path
	}
	return p, host
}

// removesPath is the file of a server or bundler configuration that takes a
// path off a request before it sends it on, "" without one.
func (r *resolver) removesPath(p string) string {
	if out, ok := r.removedPaths[p]; ok {
		return out
	}
	slashed := strings.ReplaceAll(regexp.QuoteMeta(p), "/", `\\?/`)
	forms := regexp.MustCompile(`(?:rewrite\s+["']?\^?` + slashed + `/?\(\.[*+]\)\$?["']?\s+["']?/?\$1` +
		`|handle_path\s+` + slashed + `/?\*` +
		`|strip_prefix\s+` + slashed + `(?:\s|$)` +
		`|stripprefix\.prefixes=` + slashed + `/?(?:["',\s]|$)` +
		`|replace\(\s*/\^` + slashed + `(?:\\?/)?/\s*,\s*["']/?["']` +
		`|["']\^` + slashed + `/?["']\s*:\s*["']/?["'])`)
	location := regexp.MustCompile(`location\s+(?:\^~\s+|=\s+)?` + regexp.QuoteMeta(p) + `(/[^\s{]*)?\s*\{`)
	pass := regexp.MustCompile(`proxy_pass\s+["']?https?://[^/\s;"']+(/[^\s;"']*)`)
	found := ""
	files := make([]string, 0, 16)
	for f := range r.sources {
		base := path.Base(f)
		if (proxyFile.MatchString(base) || bundlerFile.MatchString(base) || commandFile(f)) && !documentText[path.Ext(f)] {
			files = append(files, f)
		}
	}
	slices.Sort(files)
	for _, f := range files {
		src := r.source(f).src
		if !strings.Contains(strings.ReplaceAll(src, `\/`, "/"), p) {
			continue
		}
		if forms.MatchString(src) {
			found = f
			break
		}
		for _, m := range location.FindAllStringSubmatchIndex(src, -1) {
			rest := "/"
			if m[2] >= 0 {
				rest = src[m[2]:m[3]]
			}
			body := src[m[1]:]
			if end := strings.Index(body, "\n}"); end >= 0 {
				body = body[:end]
			}
			if next := strings.Index(body, "location "); next >= 0 {
				body = body[:next]
			}
			if q := pass.FindStringSubmatch(body); q != nil && strings.TrimRight(q[1], "/") == strings.TrimRight(rest, "/") {
				found = f
			}
		}
		if found != "" {
			break
		}
	}
	if r.removedPaths == nil {
		r.removedPaths = map[string]string{}
	}
	r.removedPaths[p] = found
	return found
}

var nextPort = regexp.MustCompile(`\bnext\s+(?:dev|start)\b[^"&|]*?(?:-p|--port)[ =]+(\d+)`)

// anotherServer reports a base whose setting some file, or the code's own
// default, gives another host than the calling Next.js application's own.
func (r *resolver) anotherServer(file string, v baseValues) bool {
	hosts := slices.Clone(v.local)
	names := []string{}
	for _, s := range v.settings {
		names = append(names, s.name)
	}
	for _, w := range v.written {
		names = append(names, w.setting, w.lead)
	}
	for _, n := range names {
		facts := r.settingFactsOf(file, n)
		if facts.forwarded {
			return true
		}
		hosts = append(hosts, facts.hosts...)
	}
	port := "3000"
	if m := nextPort.FindSubmatch(r.sources[path.Join(r.packageDirectory(file), "package.json")]); m != nil {
		port = string(m[1])
	}
	return len(v.origins) > 0 || slices.ContainsFunc(hosts, func(h string) bool {
		host, p, _ := strings.Cut(h, ":")
		return !outbound.LoopbackHost(strings.ToLower(host)) || p != port
	})
}

// outsideHost reports a base that some value of the code, or a committed file
// for its setting, gives a host on the network: a name with a dot that is not
// the caller's own machine. A one-word host is a service of the deployment.
func (r *resolver) outsideHost(file string, v baseValues) bool {
	outside := func(host string) bool {
		if _, rest, ok := strings.Cut(host, "://"); ok {
			host = rest
		}
		host, _, _ = strings.Cut(strings.ToLower(host), "/")
		host, _, _ = strings.Cut(host, ":")
		return strings.Contains(host, ".") && !outbound.LoopbackHost(host)
	}
	if slices.ContainsFunc(v.origins, outside) {
		return true
	}
	for _, s := range v.settings {
		if s.environment && slices.ContainsFunc(r.settingFactsOf(file, s.name).hosts, outside) {
			return true
		}
	}
	for _, w := range v.written {
		if w.setting != "" && slices.ContainsFunc(r.settingFactsOf(file, w.setting).hosts, outside) || outside(w.origin) {
			return true
		}
	}
	return false
}

// samePath reports a member path that starts path: an alias of the object
// there holds the ones below it.
func samePath(p facts.MemberPath, path []string) bool {
	for i, k := range p {
		if !k.Any && k.Name != path[i] {
			return false
		}
	}
	return true
}
