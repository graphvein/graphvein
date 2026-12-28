package tableaccess

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file finds every call of a function, and every construction of a
// class, for the client rows of supabase_clients.go. A use of the name that
// is neither a call nor one of the listed harmless uses means that code may
// call the function which is not seen here, and then no caller decides.

// callerSite is one call with its arguments and the scope they are read in.
type callerSite struct {
	file        string
	line, scope int
	args        []facts.RouteExpr
}

// callerList is what the calls of one function are; refused says why they
// are not all known, form names the refusal in the contract row.
type callerList struct {
	sites         []callerSite
	refused, form string
	// exported marks a function other files can import.
	exported bool
}

// callers lists the calls of the function whose parameters scope at binds.
func (l *supabaseLinker) callers(file string, at int) *callerList {
	id := fmt.Sprintf("%s\x00%d", file, at)
	if c, ok := l.called[id]; ok {
		return c
	}
	c := l.findCallers(file, at)
	l.called[id] = c
	return c
}

func (l *supabaseLinker) findCallers(file string, at int) *callerList {
	r := l.in.TypeScript[file].Routes
	t := l.tree(file)
	if t == nil {
		return &callerList{form: "not read", refused: "its file could not be read"}
	}
	n := t.function(r.Scopes[at].Start)
	if n == nil {
		return &callerList{}
	}
	if n.Kind == "method_definition" {
		class := t.parents[t.parents[n]]
		if text(n.Fields["name"]) != "constructor" || class == nil || class.Fields["name"] == nil || class.Fields["body"] != t.parents[n] {
			return &callerList{form: "method", refused: "the calls of the method `" + text(n.Fields["name"]) + "` are not followed"}
		}
		return l.uses(file, class.Fields["name"].Text, 0, true)
	}
	parent := r.Scopes[at].Parent
	for name, b := range r.Scopes[parent].Bindings {
		own := b.Value.Kind == "function" && b.ReturnScope == at
		if v := b.Value; v.Kind == "call_expression" && v.Object != nil && len(v.Args) == 1 && v.Args[0].Offset == r.Scopes[at].Start && (parent > 0 || b.ModuleConst) && l.packageFunction(file, parent, *v.Object, "react") == "cache" {
			l.in.tag("SB-K4/React's `cache`")
			own = true
		}
		if own {
			if b.Mutable {
				return &callerList{form: "used as a value", refused: "`" + name + "` may be given another function"}
			}
			return l.uses(file, name, parent, false)
		}
	}
	// A callback, or a function that is only stored: nothing names it.
	return &callerList{}
}

// uses lists the calls (constructions with class set) of what scope at of a
// file binds name to.
func (l *supabaseLinker) uses(file, name string, at int, class bool) *callerList {
	out := &callerList{}
	exports := []string{}
	if at == 0 {
		r := l.in.TypeScript[file].Routes
		for alias, local := range r.Exports {
			if local == name {
				exports = append(exports, alias)
			}
		}
		if class && len(exports) == 0 && l.exportedClass(file, name) {
			exports = append(exports, name)
		}
	}
	out.exported = len(exports) > 0
	u := &useReader{l: l, file: file, name: name, at: at, class: class, out: out, names: map[string]bool{}}
	if !u.read(file, map[string]bool{name: true}, nil) || !out.exported {
		return out
	}
	for _, e := range exports {
		u.names[e] = true
	}
	l.renames(u.names)
	for _, f := range l.componentFiles() {
		if n := u.named(f); n != "" {
			u.refuse("component file", "`"+n+"` is named in "+f+", which is not read for calls")
			return out
		}
	}
	tested := l.tests(file)
	for _, f := range facts.Paths(l.in.TypeScript) {
		r := l.in.TypeScript[f].Routes
		if f == file || r == nil || len(r.Scopes) == 0 || !tested && l.tests(f) {
			continue
		}
		mentioned := u.named(f) != ""
		if !mentioned && !u.names["default"] {
			continue
		}
		if a := l.in.TypeScript[f].Actions; a != nil {
			for _, spec := range a.Loads {
				if u.reached(f, spec) {
					u.refuse("loaded at run time", f+" loads `"+name+"` while it runs, so not every call is known")
					return out
				}
			}
		}
		locals, spaces := map[string]bool{}, map[string]bool{}
		for local, b := range r.Scopes[0].Bindings {
			if b.Module == "" || b.Value.Invalid() || l.in.Modules == nil {
				continue
			}
			switch {
			case b.Export == "*":
				if u.reached(f, b.Module) {
					spaces[local] = true
				}
			case u.names[b.Export]:
				x := l.in.Modules.ImportBinding(f, b.Module, b.Export, "")
				if x.File == file && x.Name == name {
					locals[local] = true
				}
			case mentioned:
				// `export * as group from './module'` gives a namespace a name.
				if x := l.in.Modules.ImportBinding(f, b.Module, b.Export, ""); x.Namespace && !x.External && u.member(f, b) {
					spaces[local] = true
				}
			}
		}
		if len(locals) == 0 && len(spaces) == 0 {
			// A global that a build tool imports by itself, or a name that
			// is something else here.
			if mentioned && u.unbound(f, r) {
				u.refuse("loaded at run time", f+" calls `"+name+"` without importing it")
				return out
			}
			continue
		}
		if !u.read(f, locals, spaces) {
			return out
		}
	}
	return out
}

// exportedClass reports a class declaration that its file exports in place;
// the route facts list the other exports.
func (l *supabaseLinker) exportedClass(file, name string) bool {
	x := l.in.Modules
	if x == nil {
		return true
	}
	return x.Export(file, name).File != ""
}

// renames adds the names under which the repository exports one of names
// again (`export { a as b }`).
func (l *supabaseLinker) renames(names map[string]bool) {
	if l.renamed == nil {
		l.renamed = map[string][]string{}
		for _, f := range facts.Paths(l.in.TypeScript) {
			for _, clause := range exportClause.FindAllSubmatch(l.in.Sources[f], -1) {
				for _, m := range exportRename.FindAllSubmatch(clause[1], -1) {
					l.renamed[string(m[1])] = append(l.renamed[string(m[1])], string(m[2]))
				}
			}
		}
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	for i := 0; i < len(list); i++ {
		for _, to := range l.renamed[list[i]] {
			if !names[to] {
				names[to] = true
				list = append(list, to)
			}
		}
	}
}

var (
	exportClause = regexp.MustCompile(`export\s*\{([^}]*)\}`)
	exportRename = regexp.MustCompile(`([\w$]+)\s+as\s+([\w$]+)`)
)

// componentFiles are the files whose scripts are not read as modules.
func (l *supabaseLinker) componentFiles() []string {
	if l.components == nil {
		l.components = []string{}
		for f := range l.in.Sources {
			switch path.Ext(f) {
			case ".vue", ".svelte", ".astro", ".mdx", ".html":
				if !l.tests(f) {
					l.components = append(l.components, f)
				}
			}
		}
		slices.Sort(l.components)
	}
	return l.components
}

// useReader reads the uses of one function or class.
type useReader struct {
	l          *supabaseLinker
	file, name string
	at         int
	class      bool
	out        *callerList
	// names are the names it is exported under.
	names map[string]bool
}

func (u *useReader) refuse(form, why string) bool {
	u.out.sites, u.out.form, u.out.refused = nil, form, why
	return false
}

// named is a name of the function that a file's text contains, "" for none.
func (u *useReader) named(file string) string {
	src := u.l.in.Sources[file]
	for _, n := range sortedSet(u.names) {
		if n != "default" && containsWord(src, n) {
			return n
		}
	}
	return ""
}

func containsWord(src []byte, word string) bool {
	s := string(src)
	for at := 0; ; {
		i := strings.Index(s[at:], word)
		if i < 0 {
			return false
		}
		at += i
		if (at == 0 || !wordByte(s[at-1])) && (at+len(word) == len(s) || !wordByte(s[at+len(word)])) {
			return true
		}
		at += len(word)
	}
}

func wordByte(b byte) bool {
	return b == '_' || b == '$' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

// reached reports a module specifier through which the function can be had.
func (u *useReader) reached(file, spec string) bool {
	if u.l.in.Modules == nil {
		return false
	}
	for _, n := range sortedSet(u.names) {
		if x := u.l.in.Modules.ImportBinding(file, spec, n, ""); x.File == u.file && x.Name == u.name {
			return true
		}
	}
	return false
}

// member reports an imported namespace the function is a member of.
func (u *useReader) member(file string, b facts.RouteBinding) bool {
	return slices.ContainsFunc(sortedSet(u.names), func(n string) bool {
		x := u.l.in.Modules.ImportBinding(file, b.Module, b.Export, n)
		return x.File == u.file && x.Name == u.name
	})
}

// unbound reports a call of one of the names that nothing in the file binds.
func (u *useReader) unbound(file string, r *facts.RouteFacts) bool {
	return slices.ContainsFunc(r.Clients, func(c facts.ClientCall) bool {
		o := c.Expression.Object
		if c.Expression.Kind != "call_expression" || o == nil || o.Kind != "identifier" || !u.names[o.Name] {
			return false
		}
		_, _, ok := u.l.binding(file, c.Scope, o.Name)
		return !ok
	})
}

// read classifies every use in one file: locals are the names that are the
// function there, spaces the namespaces it is a member of.
func (u *useReader) read(file string, locals, spaces map[string]bool) bool {
	t := u.l.tree(file)
	if t == nil {
		return u.refuse("not read", "`"+u.name+"` is used in "+file+", which could not be read")
	}
	for _, n := range t.leaves {
		switch n.Kind {
		case "identifier":
			if !locals[n.Text] {
				continue
			}
			if ok, done := u.use(t, file, n, n); !ok {
				return false
			} else if done {
				continue
			}
		case "shorthand_property_identifier":
			if !locals[n.Text] {
				continue
			}
		case "property_identifier", "shorthand_property_identifier_pattern":
			if len(spaces) == 0 || !u.names[n.Text] {
				continue
			}
			p := t.parents[n]
			if p.Kind == "member_expression" && p.Fields["property"] == n {
				if o := p.Fields["object"]; o == nil || o.Kind != "identifier" || !spaces[o.Text] {
					continue
				}
				if ok, done := u.use(t, file, p, n); !ok {
					return false
				} else if done {
					continue
				}
			} else if p.Kind != "object_pattern" && p.Kind != "pair_pattern" {
				continue
			}
		default:
			continue
		}
		return u.refuse("used as a value", fmt.Sprintf("`%s` is also used as a value (%s:%d), so not every call is known", u.name, file, n.Row+1))
	}
	return true
}

// use reads one use n (a name, or a member of a namespace): done says that it
// is a call that was kept or a use that calls nothing, ok is false after a
// refusal.
func (u *useReader) use(t *clientTree, file string, n, name *parse.Node) (ok, done bool) {
	p := t.parents[n]
	call := p
	if p.Kind == "await_expression" && t.parents[p] != nil && t.parents[p].Fields["function"] == p {
		// The grammar puts the await of `await f<T>()` around the callee.
		call = t.parents[p]
	}
	if u.class {
		switch p.Kind {
		case "new_expression":
			if p.Fields["constructor"] == n {
				return u.construction(t, file, p), true
			}
			return true, false
		case "extends_clause", "class_heritage":
			return u.refuse("related class", "a class extends `"+u.name+"`"), true
		case "class_declaration", "abstract_class_declaration":
			return true, true
		case "binary_expression":
			return true, p.Fields["right"] == n && slices.Contains(p.Tokens, "instanceof")
		case "member_expression":
			return true, p.Fields["object"] == n
		}
	} else if call.Kind == "call_expression" && (call.Fields["function"] == n || call != p) {
		return u.call(t, file, call, n), true
	}
	if harmlessUse(p, name) {
		return true, true
	}
	return true, false
}

// harmlessUse reports a place where a name calls nothing and is handed to no
// code: its declaration, an import or export, a type.
func harmlessUse(p, n *parse.Node) bool {
	switch p.Kind {
	case "function_declaration", "generator_function_declaration", "function_signature", "variable_declarator":
		return p.Fields["name"] == n
	case "required_parameter", "optional_parameter":
		return p.Fields["pattern"] == n
	case "import_specifier", "import_clause", "namespace_import", "export_specifier", "export_statement", "type_query":
		return true
	}
	return false
}

func (u *useReader) call(t *clientTree, file string, call, callee *parse.Node) bool {
	c, ok := u.l.clientAt(file, int(call.Start), len(call.Text))
	if !ok {
		return u.refuse("not read", fmt.Sprintf("its call in %s:%d could not be read", file, call.Row+1))
	}
	if callee.Kind == "identifier" {
		if _, at, bound := u.l.binding(file, c.Scope, callee.Text); bound && (file == u.file && at != u.at || file != u.file && at != 0) {
			// Another variable of that name.
			return true
		}
	}
	u.site(file, call, c.Scope)
	return true
}

func (u *useReader) construction(t *clientTree, file string, n *parse.Node) bool {
	for _, s := range u.l.in.TypeScript[file].Routes.News {
		if s.Expression.Offset == int(n.Start) {
			u.site(file, n, s.Scope)
			return true
		}
	}
	return u.refuse("not read", fmt.Sprintf("its construction in %s:%d could not be read", file, n.Row+1))
}

func (u *useReader) site(file string, call *parse.Node, scope int) {
	s := callerSite{file: file, line: int(call.Row) + 1, scope: scope}
	if a := call.Fields["arguments"]; a != nil {
		for _, c := range uncommented(a) {
			s.args = append(s.args, typescript.RouteSyntax(c))
		}
	}
	u.out.sites = append(u.out.sites, s)
}

// clientTree is a file's syntax tree with what the client rows ask of it.
type clientTree struct {
	root    *parse.Node
	parents map[*parse.Node]*parse.Node
	// leaves are the nodes without children, in source order.
	leaves []*parse.Node
	size   int
}

// maxClientTrees bounds the source text of the trees kept at a time.
const maxClientTrees = 4 << 20

// tree parses a file, nil when it cannot be read without an error.
func (l *supabaseLinker) tree(file string) *clientTree {
	if t, ok := l.trees[file]; ok {
		return t
	}
	src, ok := l.in.Sources[file]
	if !ok || l.in.TypeScript[file].Routes == nil {
		return nil
	}
	language := "typescript"
	switch path.Ext(file) {
	case ".js", ".jsx", ".mjs", ".cjs":
		language = "javascript"
	case ".tsx":
		language = "tsx"
	}
	if l.parser == nil {
		l.parser = parse.NewSession(parse.Options{})
	}
	var t *clientTree
	if result := l.parser.Parse(context.Background(), parse.Job{Language: language, Source: src}); result.Err == nil && result.Root != nil && !result.SyntaxError {
		t = &clientTree{root: result.Root, parents: map[*parse.Node]*parse.Node{}, size: len(src)}
		var visit func(*parse.Node)
		visit = func(n *parse.Node) {
			if len(n.Children) == 0 {
				t.leaves = append(t.leaves, n)
			}
			for _, c := range n.Children {
				t.parents[c] = n
				visit(c)
			}
		}
		visit(t.root)
	}
	if l.treeBytes += len(src); l.treeBytes > maxClientTrees {
		l.trees, l.treeBytes = map[string]*clientTree{}, len(src)
	}
	l.trees[file] = t
	return t
}

func (l *supabaseLinker) close() {
	if l.parser != nil {
		l.parser.Close()
		l.parser = nil
	}
}

func uncommented(n *parse.Node) []*parse.Node {
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *parse.Node) bool { return c.Kind == "comment" })
}

func text(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return n.Text
}

// at is the node of a kind that starts at an offset.
func (t *clientTree) at(offset int, kind string) *parse.Node {
	return t.find(offset, func(n *parse.Node) bool { return n.Kind == kind })
}

// function is the function that starts at an offset.
func (t *clientTree) function(offset int) *parse.Node { return t.find(offset, functionNode) }

func (t *clientTree) find(offset int, is func(*parse.Node) bool) *parse.Node {
	for n := t.root; n != nil; {
		if int(n.Start) == offset && is(n) {
			return n
		}
		i := slices.IndexFunc(n.Children, func(c *parse.Node) bool { return int(c.Start) <= offset && offset < int(c.End) })
		if i < 0 {
			return nil
		}
		n = n.Children[i]
	}
	return nil
}

// innermost is the smallest node around an offset.
func (t *clientTree) innermost(offset int) *parse.Node {
	n := t.root
	for {
		i := slices.IndexFunc(n.Children, func(c *parse.Node) bool { return int(c.Start) <= offset && offset < int(c.End) })
		if i < 0 {
			return n
		}
		n = n.Children[i]
	}
}

// declaration finds the `const` that declares a name used at an offset with
// a pattern, and the value it takes apart; nil for any other declaration.
func (t *clientTree) declaration(offset int, name string) (pattern, value *parse.Node) {
	for n := t.innermost(offset); n != nil; n = t.parents[n] {
		if functionNode(n) && slices.ContainsFunc([]*parse.Node{n.Fields["parameters"], n.Fields["parameter"]}, func(p *parse.Node) bool { return binds(p, name) }) {
			return nil, nil
		}
		if n.Kind != "statement_block" && n.Kind != "program" && n.Kind != "switch_case" && n.Kind != "switch_default" {
			continue
		}
		for _, s := range n.Children {
			if s.Kind == "export_statement" && s.Fields["declaration"] != nil {
				s = s.Fields["declaration"]
			}
			if s.Kind != "lexical_declaration" && s.Kind != "variable_declaration" {
				continue
			}
			for _, d := range s.Children {
				if d.Kind != "variable_declarator" || !binds(d.Fields["name"], name) {
					continue
				}
				if p := d.Fields["name"]; slices.Contains(s.Tokens, "const") && (p.Kind == "object_pattern" || p.Kind == "array_pattern") {
					return p, d.Fields["value"]
				}
				return nil, nil
			}
		}
	}
	return nil, nil
}

// binds reports a pattern or parameter list that names something.
func binds(n *parse.Node, name string) bool {
	if n == nil {
		return false
	}
	if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier_pattern") && n.Text == name {
		return true
	}
	return slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return binds(c, name) })
}

// innerDeclaration reports a block between an offset and the body of the
// function that starts at start which declares a name.
func (t *clientTree) innerDeclaration(offset, start int, name string) bool {
	for n := t.innermost(offset); n != nil; n = t.parents[n] {
		if functionNode(n) && int(n.Start) == start {
			return false
		}
		if n.Kind == "statement_block" {
			if p := t.parents[n]; p != nil && functionNode(p) && int(p.Start) == start {
				return false
			}
		}
		switch n.Kind {
		case "statement_block", "switch_case", "switch_default":
			for _, s := range n.Children {
				if s.Kind != "lexical_declaration" && s.Kind != "variable_declaration" {
					continue
				}
				for _, d := range s.Children {
					if d.Kind == "variable_declarator" && binds(d.Fields["name"], name) {
						return true
					}
				}
			}
		case "for_in_statement":
			if binds(n.Fields["left"], name) {
				return true
			}
		case "catch_clause":
			if binds(n.Fields["parameter"], name) {
				return true
			}
		}
	}
	return false
}

// written reports a write of a name, or of a member of it, inside the
// function that starts at an offset. A write of another variable of that
// name counts too.
func (t *clientTree) written(start int, name string) bool {
	fn := t.function(start)
	if fn == nil {
		return true
	}
	i, _ := slices.BinarySearchFunc(t.leaves, fn.Start, func(n *parse.Node, at uint32) int { return int(n.Start) - int(at) })
	for ; i < len(t.leaves) && t.leaves[i].Start < fn.End; i++ {
		if n := t.leaves[i]; n.Text == name && (n.Kind == "identifier" || strings.HasPrefix(n.Kind, "shorthand_property_identifier")) && t.writeTarget(n) {
			return true
		}
	}
	return false
}

// writeTarget reports a node that an assignment, an update or a loop head
// gives a value to, directly, as a part of a pattern or through a member.
func (t *clientTree) writeTarget(n *parse.Node) bool {
	for p := t.parents[n]; p != nil; n, p = p, t.parents[p] {
		switch p.Kind {
		case "assignment_expression", "augmented_assignment_expression":
			return p.Fields["left"] == n
		case "for_in_statement":
			return p.Fields["left"] == n
		case "update_expression":
			return true
		case "unary_expression":
			return slices.Contains(p.Tokens, "delete") || strings.HasPrefix(p.Text, "delete")
		case "member_expression", "subscript_expression":
			if p.Fields["object"] != n {
				return false
			}
		case "assignment_pattern", "object_assignment_pattern":
			if p.Fields["left"] != n {
				return false
			}
		case "pair_pattern", "pair":
			if p.Fields["value"] != n {
				return false
			}
		case "array_pattern", "object_pattern", "rest_pattern", "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression", "array", "object", "spread_element":
		default:
			return false
		}
	}
	return false
}

// defaultValue is the default of a parameter of the function that starts at
// an offset.
func (t *clientTree) defaultValue(start, index int) *parse.Node {
	fn := t.function(start)
	if fn == nil || fn.Fields["parameters"] == nil {
		return nil
	}
	list := uncommented(fn.Fields["parameters"])
	if index >= len(list) {
		return nil
	}
	if v := list[index].Fields["value"]; v != nil {
		return v
	}
	return list[index].Fields["right"]
}

// instanceClass is the body of the class whose instance `this` is at an
// offset, nil when it is something else.
func (t *clientTree) instanceClass(offset int) *parse.Node {
	for n := t.innermost(offset); n != nil; n = t.parents[n] {
		p := t.parents[n]
		switch n.Kind {
		case "function_declaration", "generator_function_declaration", "function_expression", "generator_function":
			return nil
		case "method_definition", "public_field_definition", "field_definition":
			if p == nil || p.Kind != "class_body" || slices.Contains(n.Tokens, "static") {
				return nil
			}
			return p
		case "class_static_block":
			return nil
		}
	}
	return nil
}

// extends reports a class with a superclass.
func extends(class *parse.Node) bool {
	return slices.ContainsFunc(class.Children, func(c *parse.Node) bool {
		return c.Kind == "class_heritage" && (slices.Contains(c.Tokens, "extends") || strings.HasPrefix(strings.TrimSpace(c.Text), "extends"))
	})
}

// fieldValue is the one value a class gives its field, nil for none; ok is
// false when there may be several. null and undefined are no value: a call on
// them reaches nothing.
func (t *clientTree) fieldValue(body *parse.Node, name string) (value *parse.Node, ok bool) {
	var values []*parse.Node
	add := func(v *parse.Node) {
		if v != nil && v.Kind != "null" && v.Kind != "undefined" && v.Text != "undefined" {
			values = append(values, v)
		}
	}
	for i, m := range body.Children {
		key := m.Fields["name"]
		if key == nil {
			key = m.Fields["property"]
		}
		if m.Kind == "method_definition" && text(key) == "constructor" && m.Fields["parameters"] != nil {
			for _, p := range m.Fields["parameters"].Children {
				if pattern := p.Fields["pattern"]; pattern != nil && pattern.Text == name && parameterProperty(p) {
					add(pattern)
				}
			}
		}
		if text(key) != name {
			continue
		}
		if m.Kind != "public_field_definition" && m.Kind != "field_definition" {
			return nil, false
		}
		if i > 0 && body.Children[i-1].Kind == "decorator" || slices.ContainsFunc(m.Children, func(c *parse.Node) bool { return c.Kind == "decorator" }) {
			return nil, false
		}
		add(m.Fields["value"])
	}
	whole := true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if n.Kind == "call_expression" && n.Fields["arguments"] != nil && n.Fields["function"].Kind == "member_expression" {
			if a := uncommented(n.Fields["arguments"]); len(a) > 0 && a[0].Kind == "this" && writers[n.Fields["function"].Text] {
				whole = false
			}
		}
		if o := n.Fields["object"]; o != nil && o.Kind == "this" {
			if n.Kind == "subscript_expression" && t.writeTarget(n) {
				whole = false
			}
			if n.Kind == "member_expression" && text(n.Fields["property"]) == name && t.writeTarget(n) {
				p := t.parents[n]
				plain := p.Kind == "assignment_expression" || p.Kind == "augmented_assignment_expression" && (slices.Contains(p.Tokens, "??=") || slices.Contains(p.Tokens, "||=") || text(p.Fields["operator"]) == "??=" || text(p.Fields["operator"]) == "||=")
				if plain && p.Fields["left"] == n {
					add(p.Fields["right"])
				} else {
					whole = false
				}
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(body)
	if !whole || len(values) > 1 {
		return nil, false
	}
	if len(values) == 0 {
		return nil, true
	}
	return values[0], true
}

var writers = map[string]bool{"Object.assign": true, "Object.defineProperty": true, "Object.defineProperties": true, "Reflect.set": true, "Reflect.defineProperty": true}

// parameterProperty reports a constructor parameter that is also a field.
func parameterProperty(p *parse.Node) bool {
	return slices.Contains(p.Tokens, "readonly") || slices.ContainsFunc(p.Children, func(c *parse.Node) bool { return c.Kind == "accessibility_modifier" || c.Kind == "override_modifier" })
}
