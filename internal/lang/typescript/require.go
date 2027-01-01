package typescript

import (
	"bytes"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// CommonJS require sites (rows RQ-1..RQ-5 of
// docs/lang/typescript-structure.md, "CommonJS require sites") and the
// module-alias package (rows MA-1..MA-3). A module-level `require("s")` in
// a CommonJS JavaScript file loads a module exactly as an import does, so
// it is a claim site: link time resolves it as Node 24's CommonJS loader
// does (Module._resolveFilename, Module._findPath, tryPackage and the
// exports resolution of internal/modules/esm/resolve), over the scanned
// inventory and the workspace links of row TS-C3. The TypeScript
// compiler's resolution (rows TS-I1..TS-I7) is not used: Node adds `.js`,
// `.json` and `.node` only and reads no `types` condition, no compiler
// option and no build output.

// requireRow is one row of the CommonJS require and module-alias tables.
type requireRow struct {
	ID, Claim string
}

// requireRows is the Go side of the two tables, in document order;
// TestCommonJSRequireContract keeps them 1:1 with the document and the
// fixture testdata/fixtures/commonjs-require.
var requireRows = []requireRow{
	{"RQ-1", "a module-level require call in a CommonJS JavaScript file is a claim site"},
	{"RQ-2", "imports edge to the file Node loads for a relative specifier"},
	{"RQ-3", "imports edge to the file Node loads in a workspace package or the file's own package"},
	{"RQ-4", "imports edge to external:.#npm:<package> for a built-in or a declared package"},
	{"RQ-5", "the require binding of a name to the CommonJS export it reads, for calls"},
	{"MA-1", "a module-alias registration with a base the syntax fixes"},
	{"MA-2", "a module-alias registration without a base, in a package outside any workspace"},
	{"MA-3", "an aliased specifier resolves from the aliased path"},
}

// Default-branch forms of the require rows (counted in
// ts_structure_unread with the structural forms).
const (
	unreadRequireUnscanned  = "require_unscanned"
	unreadRequireUnmodelled = "require_unmodelled"
	unreadAlias             = "alias_unread"
)

// requireUnreadForms lists the forms the require rows add to the default
// branch (the contract test checks the document names each).
var requireUnreadForms = []string{unreadRequireUnscanned, unreadRequireUnmodelled, unreadAlias}

// requireTagHook is a test-only hook: every branch of the require rows
// reports its row id. It is nil in production.
var requireTagHook func(row string)

func requireTag(row string) {
	if requireTagHook != nil {
		requireTagHook(row)
	}
}

// nodeRequireConditions are the conditions Node 24's CommonJS loader
// matches in package.json "exports" (internal/modules/helpers.js,
// initializeCjsConditions, with require(esm) on by default), plus
// "default", which every lookup matches.
var nodeRequireConditions = map[string]bool{"require": true, "node": true, "node-addons": true, "module-sync": true, "default": true}

// aliasAdjudicated counts the adjudicated imports and calls edges of row
// MA-3 outside test files, all correct; aliasConfidence is their evidence
// band ("checked": the Wilson lower bound, capped at 0.9). The edges hold
// under AliasAssumption (text approved by the developer, 2026-12-22).
const (
	aliasAdjudicated = 51
	aliasConfidence  = 0.9
)

// AliasAssumption is row MA-3's assumption text (approved 2026-12-22).
const AliasAssumption = "the module-alias registration of <file> runs before this module is loaded"

// aliasText is AliasAssumption for the package scope of file.
func (r *ModuleResolver) aliasText(file string) string {
	list := r.AliasRegistrations(file)
	name := strings.Join(list, " or ")
	if len(list) > 2 {
		name = list[0] + ", " + list[1] + " or " + strconv.Itoa(len(list)-2) + " other files"
		if len(list) == 3 {
			name = strings.Join(list[:2], ", ") + " or " + list[2]
		}
	}
	return strings.Replace(AliasAssumption, "<file>", name, 1)
}

// AliasRegistrations are the files whose module-alias registration is in
// force for file's package scope, sorted.
func (r *ModuleResolver) AliasRegistrations(file string) []string {
	if r == nil {
		return nil
	}
	scope, _, found, refusal := r.nearestPackageJSON(path.Dir(file))
	if t := r.requires().aliases[scope]; found && refusal == "" && t != nil {
		return sortedKeys(t.lines)
	}
	return nil
}

// requireSite is one require call the syntax pass accepts as a site.
type requireSite struct {
	call, decl *parse.Node
	module     string
	bindings   map[string]string
	constDecl  bool
	statement  *parse.Node
	// body is the body of the function that runs at once around the statement (row
	// CJ-E7), nil for the module.
	body *parse.Node
}

// requireCallee reports a call of the identifier require.
func requireCallee(n *parse.Node) bool {
	if n == nil || n.Kind != "call_expression" {
		return false
	}
	callee := n.Fields["function"]
	return callee != nil && callee.Kind == "identifier" && callee.Text == "require"
}

// requireSpecifier is the specifier of `require("s")`: one plain string
// literal argument without escapes.
func requireSpecifier(call *parse.Node) (string, bool) {
	args := call.Fields["arguments"]
	if args == nil || args.Kind != "arguments" {
		return "", false
	}
	var only *parse.Node
	for _, a := range args.Children {
		if a.Kind == "comment" {
			continue
		}
		if only != nil {
			return "", false
		}
		only = a
	}
	if only == nil || only.Kind != "string" || len(only.Text) < 2 || strings.Contains(only.Text, "\\") {
		return "", false
	}
	return only.Text[1 : len(only.Text)-1], true
}

// requireHead is the require call that expression n evaluates first and
// unconditionally: n itself, or the head of the call and member chain n
// is (`require("s").a`, `require("s")(x)`, `require("s").m()`); nil
// otherwise.
func requireHead(n *parse.Node) *parse.Node {
	for n != nil {
		switch n.Kind {
		case "parenthesized_expression":
			if len(n.Children) != 1 {
				return nil
			}
			n = n.Children[0]
		case "call_expression":
			if requireCallee(n) {
				return n
			}
			n = n.Fields["function"]
		case "member_expression":
			n = n.Fields["object"]
		default:
			return nil
		}
	}
	return nil
}

// stripParens removes parentheses around an expression.
func stripParens(n *parse.Node) *parse.Node {
	for n != nil && n.Kind == "parenthesized_expression" && len(n.Children) == 1 {
		n = n.Children[0]
	}
	return n
}

// esmSyntax reports a module with import or export declarations: Node
// runs it as an ES module, where require is not defined.
func esmSyntax(root *parse.Node) bool {
	for _, c := range root.Children {
		if c.Kind == "import_statement" || c.Kind == "export_statement" {
			return true
		}
	}
	return false
}

// requireSites reads the require sites of a JavaScript file (row RQ-1):
// each statement of the program that is a declaration whose declarator
// initializer, or an expression statement whose expression (or the right
// side of its `=` assignment), has a require call of a literal specifier
// at the head of its chain. Bindings (row RQ-5): `x = require("s")`
// binds x to the module value ("*"), `x = require("s").a` to member a,
// `{ a, b: c } = require("s")` a and c to members a and b; any other
// pattern element binds nothing. The statements of a function that runs at once
// (row CJ-E7) are statements of the program too.
func requireSites(file string, root *parse.Node) []requireSite {
	if root == nil {
		return nil
	}
	if ext := path.Ext(file); ext != ".js" && ext != ".cjs" {
		return nil
	}
	if esmSyntax(root) {
		return nil
	}
	var out []requireSite
	// in is the body of the function that runs at once around the statement (row
	// CJ-E7), nil for the module.
	var in *parse.Node
	add := func(statement, expr, decl, name *parse.Node, constDecl bool) {
		call := requireHead(expr)
		if call == nil {
			return
		}
		module, ok := requireSpecifier(call)
		if !ok {
			return
		}
		site := requireSite{body: in, call: call, decl: decl, module: module, constDecl: constDecl, statement: statement}
		value := stripParens(expr)
		switch {
		case name == nil:
		case name.Kind == "identifier" && value == call:
			site.bindings = map[string]string{name.Text: "*"}
		case name.Kind == "identifier" && value.Kind == "member_expression" && stripParens(value.Fields["object"]) == call:
			if p := value.Fields["property"]; p != nil && p.Kind == "property_identifier" {
				site.bindings = map[string]string{name.Text: p.Text}
			}
		case name.Kind == "object_pattern" && value == call:
			site.bindings = map[string]string{}
			for _, c := range name.Children {
				switch c.Kind {
				case "shorthand_property_identifier_pattern":
					site.bindings[c.Text] = c.Text
				case "pair_pattern":
					key, local := c.Fields["key"], c.Fields["value"]
					if key != nil && local != nil && key.Kind == "property_identifier" && local.Kind == "identifier" {
						site.bindings[local.Text] = key.Text
					}
				}
			}
		}
		out = append(out, site)
	}
	read := func(statement *parse.Node) {
		switch statement.Kind {
		case "lexical_declaration", "variable_declaration":
			constDecl := hasToken(statement, "const")
			for _, c := range statement.Children {
				if c.Kind == "variable_declarator" && c.Fields["value"] != nil {
					add(statement, c.Fields["value"], c, c.Fields["name"], constDecl)
				}
			}
		case "expression_statement":
			for _, e := range statement.Children {
				if e.Kind == "comment" {
					continue
				}
				if e.Kind == "assignment_expression" {
					e = e.Fields["right"]
				}
				add(statement, e, nil, nil, false)
				break
			}
		}
	}
	for _, statement := range root.Children {
		read(statement)
	}
	for _, b := range moduleBodies(root) {
		in = b.block
		for _, statement := range b.statements {
			read(statement)
		}
	}
	return out
}

// bindRequires turns the names the accepted sites bind into require
// bindings (row TSX-27) in the module scope, before the write check: a
// name another declaration of the scope repeats stays opaque (TSX-16).
// It returns, per name, the site index and the export it reads.
// In a function that runs at once (row CJ-E7) the names are those of its body's
// scope, in bodies; one that the module binds too is left out, because calls are
// read by the name.
func bindRequires(sites []requireSite, module *lexScope, bodies map[*parse.Node]*lexScope) map[string]facts.CJSRef {
	refs := map[string]facts.CJSRef{}
	for i, site := range sites {
		scope := module
		if site.body != nil {
			scope = bodies[site.body]
		}
		for local, exported := range site.bindings {
			if scope == nil {
				delete(site.bindings, local)
				continue
			}
			b, ok := scope.names[local]
			if _, taken := refs[local]; taken && b.row != "TSX-16" {
				ok = false
			}
			if !ok || b.decl != site.decl || b.row == "TSX-16" {
				delete(site.bindings, local)
				continue
			}
			scope.names[local] = binding{kind: bindImport, decl: site.decl, row: "TSX-27", mutable: !site.constDecl, pattern: b.pattern}
			refs[local] = facts.CJSRef{Require: i + 1, Export: exported}
		}
	}
	return refs
}

// commonJSBindings is row RQ-5's reading of the file's CommonJS exports
// (rows CJ-E1..CJ-E3 and CJ-E5 of docs/extract/routes.md, cached by
// cacheCommonJS): what the module value and each member name, when that
// is an identifier the module scope (that of the function that runs at once, row
// CJ-E7) binds to a never-written function
// declaration or function-valued declarator (TSX-3, TSX-8) or to a
// require binding (TSX-27). Members written onto a function value never
// name `name`, `length`, `caller` or `arguments`: a function's own
// properties of those names cannot be replaced by assignment.
func commonJSBindings(exports *facts.CommonJSExports, module *lexScope, requires map[string]facts.CJSRef, classes map[int]string) *facts.CJSBindings {
	if exports == nil || exports.Unread || module == nil || module.uncertain {
		return nil
	}
	ref := func(e facts.RouteExpr) facts.CJSRef {
		if q := classes[e.Offset]; q != "" && e.Kind != "identifier" {
			return facts.CJSRef{Q: q} // module.exports = class X { ... }
		}
		if e.Kind != "identifier" {
			return facts.CJSRef{}
		}
		b, ok := module.names[e.Name]
		if !ok || b.written {
			return facts.CJSRef{}
		}
		switch {
		case b.kind == bindNamed && (b.row == "TSX-3" || b.row == "TSX-7" || b.row == "TSX-8"):
			return facts.CJSRef{Q: b.q}
		case b.kind == bindImport && b.row == "TSX-27":
			return requires[e.Name]
		}
		return facts.CJSRef{}
	}
	out := &facts.CJSBindings{Members: map[string]facts.CJSRef{}}
	members := exports.Members
	switch {
	case exports.Module != nil && exports.Module.Kind == "object":
		out.Object = true
		if exports.Module.Spread() {
			// Row CJ-E2: a spread element may supply any member.
			members = nil
		} else {
			members = exports.Module.Properties()
		}
	case exports.Module != nil:
		out.Value = ref(*exports.Module)
	default:
		out.Object = true
	}
	for name, e := range members {
		if exports.Mixed && (name == "name" || name == "length" || name == "caller" || name == "arguments") {
			continue
		}
		if r := ref(e); !r.Empty() {
			out.Members[name] = r
		}
	}
	if out.Value.Empty() && len(out.Members) == 0 {
		return nil
	}
	if len(out.Members) == 0 {
		out.Members = nil
	}
	return out
}

// aliasRegistrations reads the module-alias registrations of the file
// (rows MA-1, MA-2): `require("module-alias/register")` and
// `require("module-alias")()` as expression statements of the program
// (no base), and `require("module-alias")(B)` or
// `require("module-alias")({ base: B })` there, where B is `__dirname`, or
// `P.resolve(__dirname, "lit", ...)` or `P.join(__dirname, "lit", ...)`
// with P a never-written require binding of "path" or "node:path" and
// relative literals. Every other require of "module-alias" or
// "module-alias/register" in the file (inside a function, a binding of
// the package, another argument) is an unread registration.
func aliasRegistrations(file string, root *parse.Node, sites []requireSite, module *lexScope) []facts.AliasRegistration {
	var out []facts.AliasRegistration
	accepted := map[*parse.Node]bool{}
	for _, site := range sites {
		if site.module != "module-alias" && site.module != "module-alias/register" || site.decl != nil {
			continue
		}
		expr := site.statement
		for _, c := range site.statement.Children {
			if c.Kind != "comment" {
				expr = stripParens(c)
				break
			}
		}
		line := int(site.statement.Row) + 1
		switch {
		case site.module == "module-alias/register" && expr == site.call:
			accepted[site.call] = true
			out = append(out, facts.AliasRegistration{Line: line, Default: true})
		case site.module == "module-alias" && expr.Kind == "call_expression" && stripParens(expr.Fields["function"]) == site.call:
			accepted[site.call] = true
			reg := facts.AliasRegistration{Line: line}
			var args []*parse.Node
			if a := expr.Fields["arguments"]; a != nil {
				for _, c := range a.Children {
					if c.Kind != "comment" {
						args = append(args, c)
					}
				}
			}
			switch {
			case len(args) == 0:
				reg.Default = true
			case len(args) == 1:
				base, defaulted, ok := aliasBase(file, args[0], module)
				switch {
				case !ok:
					// A registration statement whose base the syntax
					// does not fix: its process's table is unknown.
					reg.Entry = true
				case defaulted:
					reg.Default = true
				default:
					reg.Base = base
				}
			default:
				reg.Entry = true
			}
			out = append(out, reg)
		}
	}
	// Any other mention of the package as a module (a require elsewhere,
	// a binding of it, an import) may add aliases or paths at run time.
	added := addedAliases(file, root)
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		if accepted[n] {
			return
		}
		if regs := added[n]; regs != nil {
			out = append(out, regs...)
			return
		}
		if n.Kind == "string" {
			if v, ok := plainString(n); ok && (v == "module-alias" || v == "module-alias/register") {
				out = append(out, facts.AliasRegistration{Line: int(n.Row) + 1, Unread: true})
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

// aliasBase reads the argument of `require("module-alias")(arg)`: an
// options object's `base` property (absent: no base) or the base itself.
// The base is the repository path B evaluates to, with a trailing
// "/package.json" removed as module-alias does.
func aliasBase(file string, arg *parse.Node, module *lexScope) (base string, defaulted, ok bool) {
	arg = stripParens(arg)
	if arg.Kind == "object" {
		var value *parse.Node
		for _, c := range arg.Children {
			switch c.Kind {
			case "pair":
				key := c.Fields["key"]
				if key == nil {
					return "", false, false
				}
				name := key.Text
				switch key.Kind {
				case "property_identifier":
				case "string":
					name = strings.Trim(name, "\"'")
				default:
					return "", false, false
				}
				if name == "base" {
					value = c.Fields["value"]
				}
			case "comment":
			case "shorthand_property_identifier":
				if c.Text == "base" {
					return "", false, false
				}
			default:
				// A spread, method or computed key may set base.
				return "", false, false
			}
		}
		if value == nil {
			return "", true, true
		}
		arg = stripParens(value)
	}
	dir := path.Dir(file)
	dirname := func(n *parse.Node) bool {
		if n == nil || n.Kind != "identifier" || n.Text != "__dirname" {
			return false
		}
		_, bound := module.names["__dirname"]
		return !bound
	}
	var p string
	switch {
	case dirname(arg):
		p = dir
	case arg.Kind == "call_expression":
		callee := arg.Fields["function"]
		if callee == nil || callee.Kind != "member_expression" {
			return "", false, false
		}
		object, method := callee.Fields["object"], text(callee.Fields["property"])
		if method != "resolve" && method != "join" {
			return "", false, false
		}
		inline := false
		if object != nil && requireCallee(stripParens(object)) {
			// `require("path").resolve(...)` itself.
			if spec, ok := requireSpecifier(stripParens(object)); ok && (spec == "path" || spec == "node:path") {
				if _, shadowed := module.names["require"]; !shadowed {
					inline = true
				}
			}
		}
		var b binding
		if !inline {
			if object == nil || object.Kind != "identifier" {
				return "", false, false
			}
			var bound bool
			b, bound = module.names[object.Text]
			if !bound || b.kind != bindImport || b.row != "TSX-27" || b.written || b.decl == nil {
				return "", false, false
			}
		}
		var args []*parse.Node
		if a := arg.Fields["arguments"]; a != nil {
			for _, c := range a.Children {
				if c.Kind != "comment" {
					args = append(args, c)
				}
			}
		}
		if len(args) == 0 || !dirname(args[0]) {
			return "", false, false
		}
		parts := []string{dir}
		for _, a := range args[1:] {
			s, ok := plainString(a)
			if !ok || strings.HasPrefix(s, "/") {
				return "", false, false
			}
			parts = append(parts, s)
		}
		p = path.Join(parts...)
		if !inline && !pathModuleBinding(b.decl, object.Text) {
			return "", false, false
		}
	default:
		return "", false, false
	}
	p = path.Clean(p)
	if strings.HasSuffix(p, "/package.json") || p == "package.json" {
		p = path.Dir(p)
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", false, false
	}
	return p, false, true
}

// pathModuleBinding reports a declarator `name = require("path")` (or
// "node:path").
func pathModuleBinding(decl *parse.Node, name string) bool {
	if decl == nil || decl.Kind != "variable_declarator" {
		return false
	}
	n, v := decl.Fields["name"], stripParens(decl.Fields["value"])
	if n == nil || n.Kind != "identifier" || n.Text != name || !requireCallee(v) {
		return false
	}
	s, ok := requireSpecifier(v)
	return ok && (s == "path" || s == "node:path")
}

// plainString is a plain string literal's value.
func plainString(n *parse.Node) (string, bool) {
	if n == nil || n.Kind != "string" || len(n.Text) < 2 || strings.Contains(n.Text, "\\") {
		return "", false
	}
	return n.Text[1 : len(n.Text)-1], true
}

// requireFile describes how Node's CommonJS loader treats one requiring
// file: whether it runs as CommonJS at all.
func (r *ModuleResolver) commonJSFormat(file string) (ok bool, refusal string) {
	switch path.Ext(file) {
	case ".cjs":
		return true, ""
	case ".js":
	default:
		return false, unreadRequireCall
	}
	_, v, found, refusal := r.nearestPackageJSON(path.Dir(file))
	if refusal != "" {
		return false, refusal
	}
	if found {
		if t, _ := v.str("type"); t == "module" {
			return false, unreadRequireCall
		}
	}
	return true, ""
}

// nearestPackageJSON is the package scope Node reads for dir: the nearest
// package.json at or above it. A package.json the scan skipped refuses
// (require_unscanned); one that does not parse refuses
// (require_unmodelled).
func (r *ModuleResolver) nearestPackageJSON(dir string) (scope string, v jsonValue, found bool, refusal string) {
	for d := dir; ; d = path.Dir(d) {
		p := path.Join(d, "package.json")
		if r.isFile(p) {
			v, ok := r.packageJSON(p)
			if !ok {
				return d, jsonValue{}, false, unreadRequireUnmodelled
			}
			return d, v, true, ""
		}
		if _, unread := r.Unread(p); unread {
			return d, jsonValue{}, false, unreadRequireUnscanned
		}
		if d == "." || d == "/" {
			return "", jsonValue{}, false, ""
		}
	}
}

// requireState memoizes the require resolution of one relink.
type requireState struct {
	dirs    map[string]bool
	results map[string]ModuleResolution
	aliases map[string]*aliasTable
}

// aliasTable is the module-alias configuration in force for the files of
// one package scope (rows MA-1..MA-3).
type aliasTable struct {
	// names are the alias keys, sorted as module-alias sorts them; targets
	// the repository path each maps to; unread marks a scope whose
	// aliases are not known.
	names   []string
	targets map[string]string
	unread  bool
	// lines are the registration lines of each registering file of the
	// scope: a require of that file before the registration is not
	// aliased.
	lines map[string]int
	// opaque holds the files of the scope with a registration statement
	// whose table is unknown (a base the syntax does not fix, a default
	// registration in a workspace member): an aliased specifier there is
	// refused. With no readable registration the scope is unread.
	opaque map[string]bool
	// elsewhere holds the alias keys another package scope may register
	// with another target (otherScopeAliases).
	elsewhere map[string]bool
	// shared are the targets a production registration of the scope may
	// give each key in its process; blind marks one that may add any key.
	shared map[string]map[string]bool
	blind  bool
}

func (r *ModuleResolver) requires() *requireState {
	if r.require != nil {
		return r.require
	}
	s := &requireState{dirs: map[string]bool{}, results: map[string]ModuleResolution{}}
	for _, f := range r.inventory {
		for d := path.Dir(f); d != "." && d != "/"; d = path.Dir(d) {
			if s.dirs[d] {
				break
			}
			s.dirs[d] = true
		}
	}
	r.require = s
	s.aliases = r.aliasTables()
	return s
}

// aliasTables reads every registration of the inventory (rows MA-1,
// MA-2) into the table of its file's package scope.
func (r *ModuleResolver) aliasTables() map[string]*aliasTable {
	tables := map[string]*aliasTable{}
	members := map[string]bool{}
	for _, dir := range r.links {
		members[dir] = true
	}
	for _, file := range r.inventory {
		f := r.files[file]
		if f.TypeScript == nil || len(f.TypeScript.Aliases) == 0 {
			continue
		}
		scope, _, found, refusal := r.nearestPackageJSON(path.Dir(file))
		if !found || refusal != "" {
			continue
		}
		t := tables[scope]
		if t == nil {
			t = &aliasTable{lines: map[string]int{}, opaque: map[string]bool{}}
			tables[scope] = t
		}
		for _, reg := range f.TypeScript.Aliases {
			base := reg.Base
			if testscope.Classify(file, testscope.Rules{}) != testscope.Test {
				r.shareAliases(t, scope, reg)
			}
			switch {
			case reg.Unread:
				t.unread = true
				continue
			case reg.Entry:
				t.opaque[file] = true
				continue
			case reg.Default:
				// init() without a base reads the package.json above the
				// node_modules folder module-alias is installed in: the
				// scope's own, when the scope declares it and is no
				// workspace member (whose dependencies a package manager
				// may hoist to the workspace root). Otherwise the
				// registering file's table is unknown.
				if members[scope] || !r.declares(path.Join(scope, "package.json"), "module-alias") {
					t.opaque[file] = true
					continue
				}
				base = scope
			}
			names, targets, ok := r.readAliases(base)
			if !ok {
				t.unread = true
				continue
			}
			if reg.Default {
				requireTag("MA-2")
			} else {
				requireTag("MA-1")
			}
			if t.targets != nil && !sameAliases(t.targets, targets) {
				t.unread = true
				continue
			}
			t.names, t.targets = names, targets
			if old, seen := t.lines[file]; !seen || reg.Line < old {
				t.lines[file] = reg.Line
			}
		}
	}
	for _, t := range tables {
		if t.targets == nil && len(t.opaque) > 0 {
			// Only registrations whose table is unknown.
			t.unread = true
		}
	}
	r.otherScopeAliases(tables)
	return tables
}

// declares reports a package.json that lists name in a dependency field.
func (r *ModuleResolver) declares(p, name string) bool {
	v, ok := r.packageJSON(p)
	if !ok {
		return false
	}
	for _, field := range dependencyFields {
		if deps, ok := v.get(field); ok && deps.Kind == "object" {
			if _, ok := deps.get(name); ok {
				return true
			}
		}
	}
	return false
}

// readAliases reads `_moduleAliases` of base/package.json as module-alias
// 2.2.3's init() does: each string target not starting with "/" joined to
// the base. It refuses a package.json the scan did not read or that does
// not parse, a non-string or absolute target, a target outside the
// repository, a key that starts with "." or "/" or that a package name
// could be (without the registration the specifier names a package),
// and `_moduleDirectories` with any folder but node_modules (it changes
// every bare lookup).
func (r *ModuleResolver) readAliases(base string) ([]string, map[string]string, bool) {
	v, ok := r.packageJSON(path.Join(base, "package.json"))
	if !ok || !r.isFile(path.Join(base, "package.json")) {
		return nil, nil, false
	}
	if dirs, ok := v.get("_moduleDirectories"); ok && dirs.Kind == "array" {
		for _, d := range dirs.Items {
			if d.Kind != "string" || d.Str != "node_modules" {
				return nil, nil, false
			}
		}
	}
	aliases, ok := v.get("_moduleAliases")
	targets := map[string]string{}
	if !ok {
		return nil, targets, true
	}
	if aliases.Kind != "object" {
		return nil, nil, false
	}
	for i, key := range aliases.Keys {
		val := aliases.Values[i]
		if val.Kind != "string" || val.Str == "" || strings.HasPrefix(val.Str, "/") || strings.Contains(val.Str, "\\") {
			return nil, nil, false
		}
		if key == "" || strings.HasPrefix(key, ".") || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") || validPackageName(packageName(key)) {
			return nil, nil, false
		}
		target := path.Join(base, val.Str)
		if target == ".." || strings.HasPrefix(target, "../") {
			return nil, nil, false
		}
		targets[key] = target
	}
	names := make([]string, 0, len(targets))
	for k := range targets {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, targets, true
}

func sameAliases(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// RequireAlias maps a require specifier of file through the module-alias
// registration of the file's package scope (row MA-3): the joined
// repository path Node then resolves, as module-alias 2.2.3's
// _resolveFilename hook writes it (the last alias in sorted order that
// is the specifier or a "/"-separated prefix of it, the rest joined to
// its target). refused reports a specifier the rules cannot place: the
// scope's registrations are unread and the specifier is not relative, or
// the joined path ends with "/" or leaves the repository, or the file is
// a registering file (a require there may come before its registration;
// RequireAliasAt reads the line).
func (r *ModuleResolver) RequireAlias(file, spec string) (target string, aliased, refused bool) {
	return r.RequireAliasAt(file, spec, 0)
}

// RouteAlias is RequireAliasAt for the route linker (row CJ-U5): in a
// package scope whose aliases are unread it refuses nothing, so a package
// specifier keeps row CJ-U4's reading (`require("express")`), as before
// aliases were read; a specifier a read alias maps is resolved or refused
// as RequireAliasAt does.
func (r *ModuleResolver) RouteAlias(file, spec string, line int) (target string, aliased, refused bool) {
	if r == nil {
		return "", false, false
	}
	return r.requireAlias(file, spec, line, true)
}

// LineAt is the 1-based line of byte offset in a scanned file's source (0
// when the source is not known).
func (r *ModuleResolver) LineAt(file string, offset int) int {
	if r == nil {
		return 0
	}
	source, ok := r.sources[file]
	if !ok || offset < 0 || offset > len(source) {
		return 0
	}
	return bytes.Count(source[:offset], []byte("\n")) + 1
}

// PositionAt is the line (from 1) and the column in bytes (from 0) of a byte
// offset in a scanned file; both are 0 when its source is not known.
func (r *ModuleResolver) PositionAt(file string, offset int) (line, column int) {
	if line = r.LineAt(file, offset); line == 0 {
		return 0, 0
	}
	source := r.sources[file][:offset]
	return line, len(source) - (bytes.LastIndexByte(source, '\n') + 1)
}

// RequireAliasAt is RequireAlias for a require on line (0: unknown).
func (r *ModuleResolver) RequireAliasAt(file, spec string, line int) (target string, aliased, refused bool) {
	return r.requireAlias(file, spec, line, false)
}

// requireAlias is RequireAliasAt; knownOnly refuses nothing in a scope
// whose aliases are unread (RouteAlias).
func (r *ModuleResolver) requireAlias(file, spec string, line int, knownOnly bool) (target string, aliased, refused bool) {
	if r == nil {
		return "", false, false
	}
	s := r.requires()
	if len(s.aliases) == 0 {
		return "", false, false
	}
	scope, _, found, refusal := r.nearestPackageJSON(path.Dir(file))
	if !found || refusal != "" {
		return "", false, false
	}
	t := s.aliases[scope]
	if t == nil {
		return "", false, false
	}
	relative := strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/")
	if t.unread {
		return "", false, !relative && !knownOnly
	}
	for i := len(t.names) - 1; i >= 0; i-- {
		alias := t.names[i]
		if !strings.HasPrefix(spec, alias) || len(spec) > len(alias) && spec[len(alias)] != '/' {
			continue
		}
		if t.opaque[file] || t.elsewhere[alias] {
			return "", false, true
		}
		if _, registers := t.lines[file]; !registers && testscope.Classify(file, testscope.Rules{}) == testscope.Test {
			// A test runner maps or mocks the specifier itself, or runs no
			// registration.
			return "", false, true
		}
		if at, registering := t.lines[file]; registering && (line == 0 || line <= at) {
			return "", false, true
		}
		rest := spec[len(alias):]
		if strings.HasSuffix(rest, "/") || strings.HasSuffix(rest, "/.") || strings.HasSuffix(rest, "/..") {
			return "", false, true
		}
		joined := path.Join(t.targets[alias], rest)
		if joined == ".." || strings.HasPrefix(joined, "../") {
			return "", false, true
		}
		return joined, true, false
	}
	return "", false, false
}

// statKind is what Node's stat of a candidate path finds in the
// inventory.
type statKind int

const (
	statNone statKind = iota
	statFile
	statDir
	// statUnread: an entry the scan skipped stands for the path; Node
	// reads code Graphvein never read.
	statUnread
)

func (r *ModuleResolver) stat(p string) statKind {
	if p == "" || p == ".." || strings.HasPrefix(p, "../") {
		return statUnread
	}
	if r.isFile(p) || r.builtOutput(p) != nil {
		return statFile
	}
	if _, unread := r.Unread(p); unread {
		return statUnread
	}
	if r.unread[p+"/"] {
		return statUnread
	}
	if p == "." || r.requires().dirs[p] {
		return statDir
	}
	return statNone
}

// requireOutcome is the end of one lookup: a file, a refusal, or neither
// (Node finds nothing).
type requireOutcome struct {
	file, refusal string
}

func (o requireOutcome) decided() bool { return o.file != "" || o.refusal != "" }

// nodeExtensions are Module._extensions of Node 24 in order.
var nodeExtensions = []string{".js", ".json", ".node"}

// loadFileOrDir is Module._findPath's lookup of one base path: the path
// as a file, with each extension, then as a directory (tryPackage); with
// a trailing slash only as a directory.
func (r *ModuleResolver) loadFileOrDir(x string, trailing bool) requireOutcome {
	kind := r.stat(x)
	if kind == statUnread {
		return requireOutcome{refusal: unreadRequireUnscanned}
	}
	if !trailing {
		if kind == statFile {
			return requireOutcome{file: x}
		}
		if o := r.tryExtensions(x); o.decided() {
			return o
		}
	}
	if kind == statDir {
		return r.tryPackage(x)
	}
	return requireOutcome{}
}

// tryExtensions tries base + each extension in order.
func (r *ModuleResolver) tryExtensions(base string) requireOutcome {
	for _, ext := range nodeExtensions {
		switch r.stat(base + ext) {
		case statFile:
			return requireOutcome{file: base + ext}
		case statUnread:
			return requireOutcome{refusal: unreadRequireUnscanned}
		}
	}
	return requireOutcome{}
}

// tryPackage is Node's tryPackage: the directory's package.json "main"
// (as a file, with each extension, as a directory's index), then the
// directory's index (also after a "main" that names nothing, Node's
// DEP0128 fallback).
func (r *ModuleResolver) tryPackage(x string) requireOutcome {
	pj := path.Join(x, "package.json")
	main := ""
	switch r.stat(pj) {
	case statUnread:
		return requireOutcome{refusal: unreadRequireUnscanned}
	case statFile:
		v, ok := r.packageJSON(pj)
		if !ok {
			return requireOutcome{refusal: unreadRequireUnmodelled}
		}
		if m, present := v.get("main"); present {
			switch {
			case m.Kind == "string":
				main = m.Str
			case m.Kind == "null" || m.Kind == "bool" && !m.Bool:
			default:
				return requireOutcome{refusal: unreadRequireUnmodelled}
			}
		}
	}
	if main != "" {
		if strings.HasPrefix(main, "/") || strings.Contains(main, "\\") {
			return requireOutcome{refusal: unreadRequireUnmodelled}
		}
		m := path.Join(x, main)
		switch r.stat(m) {
		case statFile:
			return requireOutcome{file: m}
		case statUnread:
			return requireOutcome{refusal: unreadRequireUnscanned}
		}
		if o := r.tryExtensions(m); o.decided() {
			return o
		}
		if o := r.tryExtensions(path.Join(m, "index")); o.decided() {
			return o
		}
	}
	return r.tryExtensions(path.Join(x, "index"))
}

// trailingSlash is Module._findPath's test of a request that names a
// directory only.
func trailingSlash(request string) bool {
	return strings.HasSuffix(request, "/") || request == "." || request == ".." || strings.HasSuffix(request, "/.") || strings.HasSuffix(request, "/..")
}

// relativeRequest is Module._resolveLookupPaths's test of a relative
// request: "." alone, or "." followed by "." or "/".
func relativeRequest(request string) bool {
	return request == "." || strings.HasPrefix(request, "..") || strings.HasPrefix(request, "./")
}

// ResolveRequire resolves the specifier of a require site of file (row
// RQ-1) on line as Node 24's CommonJS loader does (rows RQ-2..RQ-4,
// MA-3): a module-alias rewrite of the file's package scope first, then a
// built-in, a relative path, the file's own package through its
// "exports", a workspace link through node_modules, or a package outside
// the repository. The outcome's Refusal is a default-branch form; a
// relative specifier that names nothing gives no file, no refusal and no
// external (Node throws; the linker warns).
func (r *ModuleResolver) ResolveRequire(file, module string, line int) ModuleResolution {
	s := r.requires()
	key := file + "\x00" + module + "\x00" + strconv.Itoa(line)
	if v, ok := s.results[key]; ok {
		return v
	}
	v := r.resolveRequire(file, module, line)
	if v.Refusal == unreadWorkspaceEntry || v.Refusal == unreadRequireUnscanned || v.NotFound() {
		// Row WS-4: the entry may be the output of a build the
		// repository's configuration names (an output on disk the scan
		// skipped is one too).
		if use := r.builtLookup(func() string { return r.resolveRequire(file, module, line).File }); use != nil {
			v = ModuleResolution{File: use.Source, Row: "WS-4", Build: use}
		}
	}
	s.results[key] = v
	return v
}

func (r *ModuleResolver) resolveRequire(file, module string, line int) ModuleResolution {
	if ok, refusal := r.commonJSFormat(file); !ok {
		return ModuleResolution{Refusal: refusal}
	}
	if target, aliased, refused := r.RequireAliasAt(file, module, line); refused {
		return ModuleResolution{Refusal: unreadAlias}
	} else if aliased {
		o := r.loadFileOrDir(target, trailingSlash(module))
		return r.requireResult(o, "MA-3", target)
	}
	if nodeBuiltin(module) {
		return ModuleResolution{External: true, Row: "RQ-4"}
	}
	switch {
	case module == "" || strings.HasPrefix(module, "/") || strings.HasPrefix(module, "#") || strings.Contains(module, "\\") || strings.Contains(module, "%"):
		return ModuleResolution{Refusal: unreadRequireUnmodelled}
	case relativeRequest(module):
		x := path.Join(path.Dir(file), module)
		if x == ".." || strings.HasPrefix(x, "../") {
			return ModuleResolution{Refusal: unreadRequireUnmodelled}
		}
		o := r.loadFileOrDir(x, trailingSlash(module))
		res := r.requireResult(o, "RQ-2", x)
		if !o.decided() {
			res.Row = "RQ-2"
		}
		return res
	case strings.Contains(module, ":"):
		return ModuleResolution{Refusal: unreadRequireUnmodelled}
	}
	name, sub := requirePackage(module)
	if name == "" {
		return ModuleResolution{Refusal: unreadRequireUnmodelled}
	}
	// trySelf: the requiring file's own package through its "exports".
	scope, v, found, refusal := r.nearestPackageJSON(path.Dir(file))
	if refusal != "" {
		return ModuleResolution{Refusal: refusal}
	}
	if found {
		if n, _ := v.str("name"); n == name {
			if exports, ok := v.get("exports"); ok {
				o := r.exportsResolve(scope, exports, sub)
				if o.file == "" && o.refusal == "" {
					o.refusal = unreadWorkspaceEntry
				}
				return r.requireResult(o, "RQ-3", "")
			}
		}
	}
	if dir, ok := r.LinkedPackageDir(file, name); ok {
		pj := path.Join(dir, "package.json")
		switch r.stat(pj) {
		case statUnread:
			return ModuleResolution{Refusal: unreadRequireUnscanned}
		case statFile:
			pv, ok := r.packageJSON(pj)
			if !ok {
				return ModuleResolution{Refusal: unreadRequireUnmodelled}
			}
			if exports, ok := pv.get("exports"); ok && exports.Kind != "null" {
				o := r.exportsResolve(dir, exports, sub)
				if !o.decided() {
					o.refusal = unreadWorkspaceEntry
				}
				return r.requireResult(o, "RQ-3", "")
			}
		}
		// Node looks up node_modules/<name>[/sub]; the package folder
		// itself is a directory (tryPackage), never <name>.js beside it.
		var o requireOutcome
		if rest := strings.TrimPrefix(sub, "./"); sub == "." || rest == "" {
			o = r.tryPackage(dir)
		} else {
			o = r.loadFileOrDir(path.Join(dir, rest), trailingSlash(module))
		}
		if !o.decided() {
			o.refusal = unreadWorkspaceEntry
		}
		return r.requireResult(o, "RQ-3", "")
	}
	if !validPackageName(name) {
		return ModuleResolution{Refusal: unreadNotAPackage}
	}
	if r.scannedPackageName(name) {
		return ModuleResolution{Refusal: unreadUnlinkedPackage}
	}
	if r.declaredDependency(file, name) {
		return ModuleResolution{External: true, Row: "RQ-4"}
	}
	return ModuleResolution{Refusal: unreadUndeclaredPackage}
}

// requireResult turns a lookup's outcome into a resolution: a file Node
// loads as a module (.js, .cjs, .mjs, .json) under row; any other file
// (a native addon, a file of another extension) is not modelled. An
// outcome with neither keeps the joined path for the warning.
func (r *ModuleResolver) requireResult(o requireOutcome, row, joined string) ModuleResolution {
	switch {
	case o.refusal != "":
		return ModuleResolution{Refusal: o.refusal}
	case o.file != "":
		switch path.Ext(o.file) {
		case ".js", ".cjs", ".mjs", ".json":
			if use := r.builtOutput(o.file); use != nil {
				r.foundBuild = use
				return ModuleResolution{File: use.Source, Row: row}
			}
			return ModuleResolution{File: o.file, Row: row}
		}
		return ModuleResolution{Refusal: unreadRequireUnmodelled}
	}
	if joined != "" {
		return ModuleResolution{Candidates: []string{joined}}
	}
	return ModuleResolution{}
}

// requirePackage splits a bare request into its package name and the
// subpath ("." or "./rest"), as Node's EXPORTS_PATTERN does; "" for a
// request the pattern does not match.
func requirePackage(spec string) (string, string) {
	parts := strings.Split(spec, "/")
	n := 1
	if strings.HasPrefix(spec, "@") {
		if len(parts) < 2 || parts[0] == "@" || parts[1] == "" {
			return "", ""
		}
		n = 2
	}
	if len(parts) < n || parts[n-1] == "" || strings.HasPrefix(parts[n-1], ".") {
		return "", ""
	}
	name := strings.Join(parts[:n], "/")
	if len(parts) == n {
		return name, "."
	}
	return name, "./" + strings.Join(parts[n:], "/")
}

// exportsResolve is PACKAGE_EXPORTS_RESOLVE for the require conditions,
// over the package in dir: the file of the matched target. Arrays,
// targets that do not start with "./", targets or pattern matches with a
// segment Node treats specially (empty, ".", "..", "node_modules"), a
// percent sign or a backslash, and a mix of "." and condition keys are
// not modelled (require_unmodelled). A subpath the map does not export,
// or a target that is null, gives neither file nor refusal.
func (r *ModuleResolver) exportsResolve(dir string, exports jsonValue, sub string) requireOutcome {
	unmodelled := requireOutcome{refusal: unreadRequireUnmodelled}
	switch exports.Kind {
	case "string", "array":
		exports = jsonValue{Kind: "object", Keys: []string{"."}, Values: []jsonValue{exports}}
	case "object":
		dots := 0
		for _, k := range exports.Keys {
			if strings.HasPrefix(k, ".") {
				dots++
			}
		}
		switch {
		case dots == 0:
			exports = jsonValue{Kind: "object", Keys: []string{"."}, Values: []jsonValue{exports}}
		case dots != len(exports.Keys):
			return unmodelled
		}
	default:
		return unmodelled
	}
	if t, ok := exports.get(sub); ok && !strings.Contains(sub, "*") && !strings.HasSuffix(sub, "/") {
		target, _, o := exportsMapTarget(t, "", false)
		if o.decided() || target == "" {
			return o
		}
		return r.exactFile(path.Join(dir, target))
	}
	best, match := "", ""
	var bestValue jsonValue
	for i, key := range exports.Keys {
		star := strings.Index(key, "*")
		if star < 0 || strings.LastIndex(key, "*") != star || !strings.HasPrefix(sub, key[:star]) {
			continue
		}
		trailer := key[star+1:]
		if len(sub) >= len(key) && strings.HasSuffix(sub, trailer) && patternKeyCompare(best, key) == 1 {
			best, bestValue = key, exports.Values[i]
			match = sub[star : len(sub)-len(trailer)]
		}
	}
	if best == "" {
		return requireOutcome{}
	}
	if strings.HasSuffix(sub, "/") || strings.Contains(match, "%") || strings.Contains(match, "\\") || badSegments(match) {
		return unmodelled
	}
	target, _, o := exportsMapTarget(bestValue, match, true)
	if o.decided() || target == "" {
		return o
	}
	return r.exactFile(path.Join(dir, target))
}

// exportsMapTarget is PACKAGE_TARGET_RESOLVE for the require conditions: a
// string target with the match put in, or the value of the first
// condition key whose result is not undefined. null reports a null
// result (not exported); an outcome reports the unmodelled forms.
func exportsMapTarget(t jsonValue, match string, pattern bool) (target string, null bool, o requireOutcome) {
	unmodelled := requireOutcome{refusal: unreadRequireUnmodelled}
	switch t.Kind {
	case "string":
		s := t.Str
		if !strings.HasPrefix(s, "./") || strings.Contains(s, "%") || strings.Contains(s, "\\") {
			return "", false, unmodelled
		}
		if pattern {
			if !strings.Contains(s, "*") {
				return "", false, unmodelled
			}
			if badSegments(strings.ReplaceAll(strings.TrimPrefix(s, "./"), "*", "x")) {
				return "", false, unmodelled
			}
			return strings.ReplaceAll(s, "*", match), false, requireOutcome{}
		}
		if badSegments(strings.TrimPrefix(s, "./")) {
			return "", false, unmodelled
		}
		return s, false, requireOutcome{}
	case "null":
		return "", true, requireOutcome{}
	case "object":
		for i, k := range t.Keys {
			if _, err := strconv.Atoi(k); err == nil {
				return "", false, unmodelled
			}
			if !nodeRequireConditions[k] {
				continue
			}
			target, null, o := exportsMapTarget(t.Values[i], match, pattern)
			if o.decided() || target != "" || null {
				return target, null, o
			}
		}
		return "", false, requireOutcome{}
	}
	return "", false, unmodelled
}

// badSegments reports a path with a segment Node's invalid segment test
// matches: empty, ".", "..", or "node_modules" in any case.
func badSegments(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.EqualFold(seg, "node_modules") {
			return true
		}
	}
	return false
}

// patternKeyCompare is Node's PATTERN_KEY_COMPARE.
func patternKeyCompare(a, b string) int {
	ai, bi := strings.Index(a, "*"), strings.Index(b, "*")
	baseA, baseB := len(a), len(b)
	if ai >= 0 {
		baseA = ai + 1
	}
	if bi >= 0 {
		baseB = bi + 1
	}
	switch {
	case baseA > baseB:
		return -1
	case baseB > baseA:
		return 1
	case ai < 0:
		return 1
	case bi < 0:
		return -1
	case len(a) > len(b):
		return -1
	case len(b) > len(a):
		return 1
	}
	return 0
}

// exactFile is a file an exports target names exactly.
func (r *ModuleResolver) exactFile(p string) requireOutcome {
	switch r.stat(p) {
	case statFile:
		return requireOutcome{file: p}
	case statUnread:
		return requireOutcome{refusal: unreadRequireUnscanned}
	}
	return requireOutcome{}
}

// RequireBinding resolves the binding of a require site's name (row
// RQ-5): the module value ("*") or a member of the module a site of file
// loads.
func (r *ModuleResolver) RequireBinding(file string, imp Import, exported string) ExportBinding {
	return r.requireBinding(file, imp, exported, map[string]bool{})
}

func (r *ModuleResolver) requireBinding(file string, imp Import, exported string, seen map[string]bool) ExportBinding {
	res := r.ResolveRequire(file, imp.Module, imp.Span.StartLine)
	switch {
	case res.External:
		return ExportBinding{File: imp.Module, Name: exported, External: true, Namespace: exported == "*"}
	case res.File == "":
		return ExportBinding{}
	case res.Build != nil:
		// Row WS-4: the bundler's CommonJS output gives the source's ES
		// exports by name. What it gives for a default export depends on
		// the module's other exports and the interop options: not read.
		if head, _, _ := strings.Cut(exported, "."); head == "default" {
			return ExportBinding{}
		}
		b := ExportBinding{File: res.File, Namespace: true}
		if exported != "*" {
			b = r.Export(res.File, exported)
		}
		return r.entered(b.throughBuild(res.Build), res.Build)
	}
	b := r.cjsExport(res.File, exported, seen)
	if res.Row == "MA-3" && (b.Identity != "" || b.CommonJS || b.Namespace) {
		b = b.restingOn(ExportBinding{Aliased: true, Registrations: file})
	}
	return b
}

// cjsExport is what `require(target)` gives for name: the module value
// ("*") or one member (dotted for a chain), read from the target's
// CommonJS bindings when it runs as CommonJS.
func (r *ModuleResolver) cjsExport(target, name string, seen map[string]bool) ExportBinding {
	key := target + "\x00" + name
	if seen[key] {
		return ExportBinding{}
	}
	seen[key] = true
	defer delete(seen, key)
	if ok, _ := r.commonJSFormat(target); !ok {
		return ExportBinding{}
	}
	f := r.files[target]
	if f.TypeScript == nil || f.TypeScript.CommonJS == nil {
		return ExportBinding{}
	}
	cj := f.TypeScript.CommonJS
	if name == "*" {
		if cj.Object {
			return ExportBinding{File: target, Namespace: true, CommonJS: true}
		}
		if cj.Value.Q != "" {
			// A function value: its members are the ones written onto it
			// (row CJ-E5).
			b := r.cjsRef(target, cj.Value, seen)
			if b.Identity != "" {
				b.CommonJS, b.File = true, target
			}
			return b
		}
		if len(cj.Members) > 0 {
			// Members written onto another module's value would change
			// that module's exports for every reader: not followed.
			return ExportBinding{}
		}
		return r.cjsRef(target, cj.Value, seen)
	}
	head, tail, chain := strings.Cut(name, ".")
	ref, ok := cj.Members[head]
	if !ok || r.exportWritten(target, head) {
		return ExportBinding{}
	}
	b := r.cjsRef(target, ref, seen)
	if chain {
		out := r.Member(b, tail)
		if out.Identity != "" {
			out = out.restingOn(b)
		}
		return out
	}
	return b
}

// cjsRef resolves one reference of target's CommonJS bindings.
func (r *ModuleResolver) cjsRef(target string, ref facts.CJSRef, seen map[string]bool) ExportBinding {
	f := r.files[target]
	switch {
	case ref.Q != "":
		for _, n := range f.Nodes {
			if n.QualifiedName == ref.Q && (n.Kind == "function" || n.Kind == "method" || n.Kind == "class") {
				return ExportBinding{File: target, Name: ref.Q, Identity: n.Identity}
			}
		}
	case ref.Require > 0 && ref.Require <= len(f.TypeScript.Requires):
		return r.requireBinding(target, f.TypeScript.Requires[ref.Require-1], ref.Export, seen)
	}
	return ExportBinding{}
}
