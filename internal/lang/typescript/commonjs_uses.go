package typescript

import (
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// moduleMembers are the members of a CommonJS `module` whose read says
// nothing about its exports.
var moduleMembers = keySet("id filename path paths loaded hot parent require")

// exportsHandedOn reports a use of the file's exports object outside the
// closed list of row CJ-E4 (docs/extract/routes.md): the object may then be
// written through another name. Accepted are the recorded export writes
// (by their start), a member read or call `exports.K`, `module.exports.K`
// or `this.K`; `this` left of `&&` or `instanceof`; `typeof`; a comparison
// of `module` or `this`; and moduleMembers. A call `m.f()` runs f with the
// exports object as `this`, so in a function that is no class member a
// write of `this.K`, K an exported member, refuses, and so does any other
// use of `this`. `arguments` outside functions holds the exports object
// too. So does, for a
// module value with members written onto it (row CJ-E5), any use of the
// name that holds the value other than calling it or reading a member.
// bodies are the functions that run at once (row CJ-E7): their parameters that get
// the module's own objects are these objects. from is the one that holds the
// writes, nil for the module itself: its names are where the value is held.
func exportsHandedOn(root *parse.Node, out *facts.CommonJSExports, recorded map[uint32]bool, bodies []moduleBody, from *moduleBody) bool {
	own := map[*parse.Node]bool{}
	for _, b := range bodies {
		for n := range b.own {
			own[n] = true
		}
	}
	value := ""
	if out.Module != nil && len(out.Members) > 0 && out.Module.Kind == "identifier" {
		value = out.Module.Name
	}
	exported := func(name string) bool {
		if _, ok := out.Members[name]; ok {
			return true
		}
		if out.Module != nil && out.Module.Kind == "object" {
			if out.Module.Spread() {
				return true
			}
			_, ok := out.Module.Properties()[name]
			return ok
		}
		return false
	}
	type scope struct {
		module, exports, value bool // the name is another binding here
		this                   bool // `this` is not the exports object
		class                  bool // `this` is an instance
	}
	handed := false
	// visit walks n; target marks the place of an assignment, update,
	// delete or pattern.
	var visit func(n *parse.Node, s scope, target bool)
	children := func(n *parse.Node, s scope, target bool, but ...*parse.Node) {
	next:
		for _, c := range n.Children {
			for _, b := range but {
				if c == b {
					continue next
				}
			}
			visit(c, s, target)
		}
	}
	shadow := func(s scope, name string) scope {
		switch name {
		case "module":
			s.module = true
		case "exports":
			s.exports = true
		}
		if name == value {
			s.value = true
		}
		return s
	}
	visit = func(n *parse.Node, s scope, target bool) {
		if n == nil || handed || own[n] {
			return
		}
		switch n.Kind {
		case "function_declaration", "function_expression", "function", "generator_function", "generator_function_declaration", "method_definition", "arrow_function", "class_static_block", "field_definition", "public_field_definition":
			if n.Kind != "arrow_function" {
				s.this = true
			}
			for _, field := range []string{"parameters", "parameter"} {
				unownedBindings(n.Fields[field], own, func(name string) { s = shadow(s, name) })
			}
			name := n.Fields["name"]
			for _, c := range n.Children {
				if c != name || c.Kind == "computed_property_name" {
					visit(c, s, false)
				}
			}
			return
		case "class_body":
			s.class, s.this = true, true
		case "statement_block", "statement":
			for _, c := range n.Children {
				if c.Kind != "lexical_declaration" || from != nil && n == from.block {
					continue
				}
				for _, d := range c.Children {
					if d.Kind == "variable_declarator" {
						patternBindings(d.Fields["name"], func(name string) { s = shadow(s, name) })
					}
				}
			}
		case "catch_clause":
			patternBindings(n.Fields["parameter"], func(name string) { s = shadow(s, name) })
		case "for_in_statement":
			if n.Fields["kind"] != nil || hasToken(n, "const") || hasToken(n, "let") {
				patternBindings(n.Fields["left"], func(name string) { s = shadow(s, name) })
				children(n, s, false, n.Fields["left"])
				return
			}
			visit(n.Fields["left"], s, true)
			children(n, s, false, n.Fields["left"])
			return
		case "assignment_expression", "augmented_assignment_expression":
			if recorded[n.Start] && n.Kind == "assignment_expression" {
				right := n.Fields["right"]
				if value != "" && right != nil && right.Kind == "identifier" && right.Text == value && compact(text(n.Fields["left"])) == "module.exports" {
					return
				}
				visit(right, s, false)
				return
			}
			visit(n.Fields["left"], s, true)
			visit(n.Fields["right"], s, false)
			return
		case "update_expression":
			children(n, s, true)
			return
		case "unary_expression":
			operand := n.Fields["argument"]
			if operand != nil && hasToken(n, "typeof") && (operand.Kind == "identifier" || operand.Kind == "this" || compact(operand.Text) == "module.exports") {
				return
			}
			children(n, s, hasToken(n, "delete"))
			return
		case "binary_expression":
			for _, side := range []string{"left", "right"} {
				c := n.Fields[side]
				comparison := hasToken(n, "===") || hasToken(n, "==") || hasToken(n, "!==") || hasToken(n, "!=")
				if c != nil && (c.Kind == "identifier" && c.Text == "module" && comparison || c.Kind == "this" && (side == "left" && (hasToken(n, "&&") || hasToken(n, "instanceof")) || comparison)) {
					continue
				}
				visit(c, s, false)
			}
			return
		case "variable_declarator":
			if name := n.Fields["name"]; name != nil && name.Kind == "identifier" && name.Text == value && !s.value {
				visit(n.Fields["value"], s, false)
				return
			}
		case "member_expression":
			object, property := n.Fields["object"], n.Fields["property"]
			if object == nil || property == nil || property.Kind != "property_identifier" {
				break
			}
			if object.Kind == "this" {
				switch {
				case s.class:
				case s.this:
					handed = handed || target && exported(property.Text) || protoMember(property.Text)
				default:
					handed = handed || target || protoMember(property.Text)
				}
				return
			}
			holder := compact(object.Text)
			switch {
			case holder == "module" && !s.module:
				// `module.exports` itself is a use of the object.
				handed = target || !moduleMembers[property.Text]
				return
			case holder == "exports" && !s.exports, holder == "module.exports" && !s.module:
				handed = target || protoMember(property.Text)
				return
			case value != "" && holder == value && !s.value:
				handed = target || protoMember(property.Text)
				return
			}
			visit(object, s, target)
			return
		case "call_expression", "new_expression":
			callee := n.Fields["function"]
			if n.Kind == "new_expression" {
				callee = n.Fields["constructor"]
			}
			if callee != nil && callee.Kind == "identifier" && callee.Text == value && value != "" && !s.value {
				children(n, s, false, callee)
				return
			}
		case "pair", "pair_pattern":
			if key := n.Fields["key"]; key != nil && key.Kind == "computed_property_name" {
				visit(key, s, false)
			}
			visit(n.Fields["value"], s, target || n.Kind == "pair_pattern")
			return
		case "array_pattern", "object_pattern", "rest_pattern":
			target = true
		case "this":
			// A function that is no class member may run as a method of the
			// exports object: there too, `this` other than in `this.K`
			// hands the object on.
			if !s.class {
				handed = true
			}
			return
		case "identifier", "shorthand_property_identifier", "shorthand_property_identifier_pattern":
			if n.Text == "arguments" && !s.this || n.Text == "module" && !s.module || n.Text == "exports" && !s.exports || value != "" && n.Text == value && !s.value {
				handed = true
			}
			return
		}
		children(n, s, target)
	}
	children(root, scope{}, false)
	return handed
}

// unownedBindings are patternBindings without the parameters that are the module's
// own objects.
func unownedBindings(n *parse.Node, own map[*parse.Node]bool, bind func(string)) {
	switch {
	case n == nil || own[n]:
	case n.Kind == "formal_parameters":
		for _, c := range n.Children {
			unownedBindings(c, own, bind)
		}
	case own[n.Fields["pattern"]]:
	default:
		patternBindings(n, bind)
	}
}

// protoMember names a member whose read hands the object on or changes it.
func protoMember(name string) bool {
	return strings.HasPrefix(name, "__") && name != "__esModule" && !strings.HasPrefix(name, "__import") && !strings.HasPrefix(name, "__create") && !strings.HasPrefix(name, "__set") && !strings.HasPrefix(name, "__export") && !strings.HasPrefix(name, "__awaiter") && !strings.HasPrefix(name, "__generator") || name == "constructor"
}

// writtenExports are, per CommonJS file, the members of its exports object
// a production file writes from outside ("*": any of them). The entry ""
// holds the members written on a load whose module is not read: any module
// that exports the name may be the one.
func (r *ModuleResolver) writtenExports() map[string]map[string]bool {
	if r.exportsWritten != nil {
		return r.exportsWritten
	}
	// The lookups below read the exports without the writes.
	r.exportsWritten = map[string]map[string]bool{}
	out := map[string]map[string]bool{}
	mark := func(target, member string) {
		if out[target] == nil {
			out[target] = map[string]bool{}
		}
		out[target][member] = true
	}
	for _, file := range r.inventory {
		f := r.files[file]
		if f.TypeScript == nil || len(f.TypeScript.ExportWrites) == 0 || testscope.Classify(file, testscope.Rules{}) == testscope.Test {
			continue
		}
		for _, w := range f.TypeScript.ExportWrites {
			targets, read := r.loadedFiles(file, w)
			if !read && w.Object == "" && w.Member != "*" {
				mark("", w.Member)
			}
			for _, target := range targets {
				for _, holder := range r.exportHolders(target, w.Object, map[string]bool{}) {
					mark(holder, w.Member)
				}
			}
		}
	}
	r.exportsWritten = out
	return out
}

// loadedFiles are the files a load may give; read is false when the load
// names no package and no file is found.
func (r *ModuleResolver) loadedFiles(file string, w facts.ExportWrite) ([]string, bool) {
	if prefix, ok := strings.CutSuffix(w.Module, "*"); ok {
		base := path.Join(path.Dir(file), prefix)
		if base == "." {
			base = ""
		} else if strings.HasSuffix(prefix, "/") {
			base += "/"
		}
		var out []string
		for _, f := range r.inventory {
			if strings.HasPrefix(f, base) && commonJSFile(f) {
				out = append(out, f)
			}
		}
		return out, true
	}
	if w.Module == unreadLoad {
		return nil, false
	}
	targets := map[string]bool{}
	external := false
	for _, res := range []ModuleResolution{r.ResolveRequire(file, w.Module, w.Line), r.Resolve(file, w.Module)} {
		if res.File != "" {
			targets[res.File] = true
		}
		external = external || res.Package()
	}
	return sortedKeys(targets), external || len(targets) > 0
}

// exportHolders are the CommonJS files whose exports object is what target
// exports under the member path ("" for its value): its own, or that of a
// module it loads and exports.
func (r *ModuleResolver) exportHolders(target, member string, seen map[string]bool) []string {
	key := target + "\x00" + member
	if seen[key] || len(seen) > 64 {
		return nil
	}
	seen[key] = true
	out := map[string]bool{}
	name := member
	if name == "" {
		name = "*"
		if ok, _ := r.commonJSFormat(target); ok {
			out[target] = true
		}
	}
	if b := r.cjsExport(target, name, map[string]bool{}); b.CommonJS {
		out[b.File] = true
	}
	if f := r.files[target]; f.TypeScript != nil {
		for _, l := range f.TypeScript.ExportLoads {
			rest := member
			if l.Member != "" {
				var ok bool
				if rest, ok = strings.CutPrefix(member, l.Member); !ok || rest != "" && rest[0] != '.' {
					continue
				}
				rest = strings.TrimPrefix(rest, ".")
			}
			files, _ := r.loadedFiles(target, l)
			for _, file := range files {
				for _, holder := range r.exportHolders(file, strings.Trim(l.Object+"."+rest, "."), seen) {
					out[holder] = true
				}
			}
		}
	}
	return sortedKeys(out)
}

// exportWritten reports a member of a CommonJS file another file writes.
func (r *ModuleResolver) exportWritten(file, member string) bool {
	all := r.writtenExports()
	return all[file]["*"] || all[file][member] || all[""]["*"] || all[""][member]
}

// commonJSFile reports the file extensions of row RQ-5.
func commonJSFile(file string) bool {
	ext := path.Ext(file)
	return ext == ".js" || ext == ".cjs"
}

// addedAliases reads the `addAlias("key", B)` calls of a file on
// `require("module-alias")` itself, or on a name declared with it whose
// every use is such a call, keyed by the require call they replace the
// blind reading of.
func addedAliases(file string, root *parse.Node) map[*parse.Node][]facts.AliasRegistration {
	declared := map[string][]*parse.Node{}
	walk(root, func(n *parse.Node) bool {
		if name := n.Fields["name"]; n.Kind == "variable_declarator" && name != nil && name.Kind == "identifier" {
			declared[name.Text] = append(declared[name.Text], n)
		}
		return true
	})
	moduleAlias := func(n *parse.Node) bool {
		s, ok := "", false
		if requireCallee(n) {
			s, ok = requireSpecifier(n)
		}
		return ok && s == "module-alias"
	}
	var folder func(n *parse.Node, depth int) (base, pkg string, ok bool)
	folder = func(n *parse.Node, depth int) (string, string, bool) {
		n = peelExpression(n)
		if n == nil || depth > 4 {
			return "", "", false
		}
		if n.Kind == "identifier" {
			if n.Text == "__dirname" {
				return path.Dir(file), "", true
			}
			if d := declared[n.Text]; len(d) == 1 {
				return folder(d[0].Fields["value"], depth+1)
			}
			return "", "", false
		}
		callee, args := n.Fields["function"], n.Fields["arguments"]
		if n.Kind != "call_expression" || callee == nil || args == nil {
			return "", "", false
		}
		list := nonCommentChildren(args)
		if len(list) == 0 {
			return "", "", false
		}
		switch compact(callee.Text) {
		case "path.resolve", "path.join":
			base, pkg, ok := folder(list[0], depth+1)
			for _, a := range list[1:] {
				s, literal := plainString(a)
				if !literal || strings.HasPrefix(s, "/") {
					return "", "", false
				}
				base = path.Join(base, s)
			}
			return base, pkg, ok && (pkg == "" || len(list) == 1)
		case "path.dirname":
			c := peelExpression(list[0])
			if c == nil || c.Kind != "call_expression" || compact(text(c.Fields["function"])) != "require.resolve" {
				return "", "", false
			}
			s, ok := requireSpecifier(c)
			pkg, ok2 := strings.CutSuffix(s, "/package.json")
			return "", pkg, ok && ok2 && pkg != "" && !strings.HasPrefix(pkg, ".")
		}
		return "", "", false
	}
	read := func(call *parse.Node) (facts.AliasRegistration, bool) {
		args := call.Fields["arguments"]
		if args == nil {
			return facts.AliasRegistration{}, false
		}
		list := nonCommentChildren(args)
		if len(list) != 2 {
			return facts.AliasRegistration{}, false
		}
		key, ok := plainString(list[0])
		base, pkg, read := folder(list[1], 0)
		return facts.AliasRegistration{Line: int(call.Row) + 1, Unread: true, Adds: key, Base: base, Package: pkg}, ok && read && key != ""
	}
	out := map[*parse.Node][]facts.AliasRegistration{}
	// addCall is the object O of a call `O.addAlias(…)`.
	addCall := func(n *parse.Node) *parse.Node {
		callee := n.Fields["function"]
		if n.Kind != "call_expression" || callee == nil || callee.Kind != "member_expression" || text(callee.Fields["property"]) != "addAlias" {
			return nil
		}
		return stripParens(callee.Fields["object"])
	}
	walk(root, func(n *parse.Node) bool {
		if object := addCall(n); moduleAlias(object) {
			if reg, ok := read(n); ok {
				out[object] = []facts.AliasRegistration{reg}
			}
		}
		return true
	})
	for name, list := range declared {
		if len(list) != 1 || !moduleAlias(stripParens(list[0].Fields["value"])) {
			continue
		}
		var regs []facts.AliasRegistration
		all := true
		walk(root, func(n *parse.Node) bool {
			if n == list[0] {
				return false
			}
			if object := addCall(n); object != nil && object.Kind == "identifier" && object.Text == name {
				reg, ok := read(n)
				all = all && ok
				regs = append(regs, reg)
				return false
			}
			if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier") && n.Text == name {
				all = false
			}
			return true
		})
		if all && len(regs) > 0 {
			out[stripParens(list[0].Fields["value"])] = regs
		}
	}
	return out
}

// shareAliases adds what one registration gives its process to the table
// of its scope: a registration without a base reads the package.json above
// the node_modules folder that holds module-alias, which is the scope's or
// one of a folder above it.
func (r *ModuleResolver) shareAliases(t *aliasTable, scope string, reg facts.AliasRegistration) {
	if t.shared == nil {
		t.shared = map[string]map[string]bool{}
	}
	add := func(key, target string) {
		if t.shared[key] == nil {
			t.shared[key] = map[string]bool{}
		}
		t.shared[key][path.Clean(target)] = true
	}
	table := func(base string) {
		_, targets, ok := r.readAliases(base)
		if !ok {
			t.blind = true
		}
		for _, k := range sortedKeys(targets) {
			add(k, targets[k])
		}
	}
	switch {
	case reg.Adds != "" && reg.Package != "":
		dir, ok := r.LinkedPackageDir(path.Join(scope, "package.json"), reg.Package)
		if !ok {
			t.blind = true
			return
		}
		add(reg.Adds, dir)
	case reg.Adds != "":
		add(reg.Adds, reg.Base)
	case reg.Unread || reg.Entry:
		t.blind = true
	case reg.Default:
		for d := scope; ; d = path.Dir(d) {
			if r.isFile(path.Join(d, "package.json")) {
				table(d)
			}
			if d == "." || d == "/" {
				return
			}
		}
	default:
		table(reg.Base)
	}
}

// loadedModule matches the specifier of any require, import or re-export of
// a file's text, also inside functions and comments.
var loadedModule = regexp.MustCompile("(?:require|import|from|resolve)\\s*\\(?\\s*[\"'`]([^\"'`\\n]+)[\"'`]")

// computedLoad matches a load whose argument is no quoted literal, up to the end of its line; joinedPath reads the ones that join
// literals to `__dirname`.
var computedLoad = regexp.MustCompile("(?:^|[^\\w$])(?:require|import)\\s*\\(\\s*([^\"'\\s)][^\\n]*|(?:\"[^\"\\n]*\"|'[^'\\n]*')\\s*\\+[^\\n]*)")

var (
	joinedCall    = regexp.MustCompile(`^(?:[\w$]+\.|require\(\s*['"](?:node:)?path['"]\s*\)\.)?(?:join|resolve)\(\s*__dirname((?:\s*,\s*(?:'[^'\\]*'|"[^"\\]*"))+)\s*,?\s*\)\s*\)`)
	joinedLiteral = regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
	plainTemplate = regexp.MustCompile("^`([^`$\\\\]*)`\\s*\\)")
)

func joinedPath(text string) (string, bool) {
	if m := plainTemplate.FindStringSubmatch(text); m != nil {
		return m[1], true
	}
	m := joinedCall.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	spec := "."
	for _, l := range joinedLiteral.FindAllStringSubmatch(m[1], -1) {
		part := l[1] + l[2]
		if strings.HasPrefix(part, "/") {
			return "", false
		}
		spec = path.Join(spec, part)
	}
	if !strings.HasPrefix(spec, ".") {
		spec = "./" + spec
	}
	return spec, true
}

// otherScopeAliases marks, in every table, the alias keys a registration
// of another package scope may give another target. module-alias keeps one
// table per process, so this concerns two scopes one process may load:
// scopes that a chain of files loading one another connects, by the
// specifiers of the production files: a literal, or a path joined to
// `__dirname` from literals. A load of any other specifier may load every
// scope that registers aliases.
func (r *ModuleResolver) otherScopeAliases(tables map[string]*aliasTable) {
	scopes := sortedKeys(tables)
	conflicts := map[string]map[string][]string{}
	for _, a := range scopes {
		t := tables[a]
		for _, b := range scopes {
			if a == b {
				continue
			}
			var names []string
			for _, name := range t.names {
				other := tables[b].blind
				for key, targets := range tables[b].shared {
					// A longer key of the other scope takes a part of this
					// key's specifiers: `~/m` beside `~`.
					rest, ok := strings.CutPrefix(key, name)
					if !ok || rest != "" && !strings.HasPrefix(rest, "/") {
						continue
					}
					for target := range targets {
						other = other || target != path.Join(t.targets[name], rest)
					}
				}
				if other {
					names = append(names, name)
				}
			}
			if len(names) > 0 {
				if conflicts[a] == nil {
					conflicts[a] = map[string][]string{}
				}
				conflicts[a][b] = names
			}
		}
	}
	if len(conflicts) == 0 {
		return
	}
	connected := r.connectedScopes(tables)
	for _, a := range scopes {
		for _, b := range sortedKeys(conflicts[a]) {
			if connected(a) != connected(b) {
				continue
			}
			if tables[a].elsewhere == nil {
				tables[a].elsewhere = map[string]bool{}
			}
			for _, name := range conflicts[a][b] {
				tables[a].elsewhere[name] = true
			}
		}
	}
}

// connectedScopes groups the package scopes by the files of one that load
// a file of another; it gives the representative of a scope's group.
func (r *ModuleResolver) connectedScopes(tables map[string]*aliasTable) func(string) string {
	parent := map[string]string{}
	var find func(string) string
	find = func(s string) string {
		if p, ok := parent[s]; ok && p != s {
			parent[s] = find(p)
			return parent[s]
		}
		return s
	}
	scopeOf := map[string]string{}
	scope := func(dir string) (string, bool) {
		if s, ok := scopeOf[dir]; ok {
			return s, s != ""
		}
		s, _, found, refusal := r.nearestPackageJSON(dir)
		if !found || refusal != "" {
			s = ""
		}
		scopeOf[dir] = s
		return s, s != ""
	}
	for _, file := range r.inventory {
		switch path.Ext(file) {
		case ".js", ".cjs", ".mjs", ".jsx", ".ts", ".cts", ".mts", ".tsx":
		default:
			continue
		}
		own, ok := scope(path.Dir(file))
		if !ok || testscope.Classify(file, testscope.Rules{}) == testscope.Test {
			continue
		}
		join := func(target string) {
			if other, ok := scope(target); ok && find(other) != find(own) {
				parent[find(other)] = find(own)
			}
		}
		var specs []string
		for _, m := range loadedModule.FindAllSubmatch(r.sources[file], -1) {
			specs = append(specs, string(m[1]))
		}
		for _, m := range computedLoad.FindAllSubmatch(r.sources[file], -1) {
			if spec, ok := joinedPath(string(m[1])); ok {
				specs = append(specs, spec)
				continue
			}
			for other := range tables {
				join(other)
			}
		}
		for _, spec := range specs {
			if strings.HasPrefix(spec, ".") {
				p := path.Join(path.Dir(file), spec)
				if r.isFile(path.Join(p, "package.json")) {
					join(p)
				}
				join(path.Dir(p))
				continue
			}
			if name, _ := requirePackage(spec); name != "" {
				if dir, ok := r.LinkedPackageDir(file, name); ok {
					join(dir)
				}
			}
			if t := tables[own]; t != nil {
				for key, targets := range t.shared {
					if spec == key || strings.HasPrefix(spec, key+"/") {
						for target := range targets {
							join(target)
						}
					}
				}
			}
		}
	}
	return find
}
