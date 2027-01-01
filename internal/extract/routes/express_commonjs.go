package routes

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// CommonJS modules (T036, rows CJ-U1..CJ-U5 and CJ-E1..CJ-E5 of
// docs/extract/routes.md). A `require` of a relative module resolves to the
// file's CommonJS exports the way an ESM import resolves to its exports, so
// a router a module exports with `module.exports = router` composes through
// `app.use("/p", require("./routes"))` exactly as through
// `import routes from "./routes"`.

// requiredFile resolves the specifier of `require("spec")` in file to a
// repository module. local reports a relative specifier: it never names a
// package, so one that does not resolve gives target "" (an unresolved
// mount, never a factory).
//
// Only a JavaScript requirer (`.js`, `.cjs`) is read, and it resolves as
// Node's CommonJS loader does (LOAD_AS_FILE, then LOAD_AS_DIRECTORY): the
// path itself, then with `.js`, `.json`, `.node` appended, then the
// directory's `index` with the same extensions; a directory with its own
// package.json (a "main" field) is refused. The first candidate in the
// inventory wins, and only a `.js` or `.cjs` module has CommonJS exports
// to read; an earlier candidate on disk that was not scanned gives no
// target (nodeRequire). A compiler's options do not apply: `require` is resolved at run
// time, never as an import. A TypeScript requirer runs as compiled output
// whose layout the cached syntax does not show, and an ES module has no
// `require`: both give no target.
//
// A specifier a module-alias registration of the file's package maps
// (row CJ-U5, rows MA-1..MA-4 of docs/lang/typescript-structure.md) is
// local too: it resolves from the aliased path the same way, and an alias
// the resolver refuses gives no target. The registering files are added to
// r.aliased: a path composed through the module rests on row MA-3's
// assumption.
func (r *resolver) requiredFile(file, spec string, offset int) (target string, local bool) {
	relative := strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == ".."
	aliased, isAlias := "", false
	if !relative {
		var refused bool
		aliased, isAlias, refused = r.modules.RouteAlias(file, spec, r.modules.LineAt(file, offset))
		if !isAlias && !refused {
			return "", false
		}
		if refused {
			return "", true
		}
	}
	if ext := path.Ext(file); ext != ".js" && ext != ".cjs" {
		return "", true
	}
	if isAlias {
		target := r.nodeRequireAt(aliased)
		if target != "" {
			r.aliased = goUnion(r.aliased, r.modules.AliasRegistrations(file))
		}
		return target, true
	}
	return r.nodeRequire(file, spec), true
}

// nodeRequire is Node's CommonJS resolution of a relative specifier from a
// JavaScript file over the scanned inventory (see requiredFile). A
// candidate that exists on disk but was not scanned (an ignored, skipped
// or dropped entry, as the scanner lists them: typescript.ModuleResolver
// Unread) and comes before the first scanned one is the module Node
// loads, whose code Graphvein never read: the require gives no target and
// the unread entry is recorded in r.unscanned for the mount's
// route_mount_unresolved diagnostic.
func (r *resolver) nodeRequire(file, spec string) string {
	return r.nodeRequireAt(path.Join(path.Dir(file), spec))
}

// nodeRequireAt is nodeRequire for the joined path base.
func (r *resolver) nodeRequireAt(base string) string {
	if strings.HasPrefix(base, "../") || base == ".." {
		return ""
	}
	exists := func(p string) bool {
		_, ok := r.files[p]
		return ok
	}
	// try reports whether candidate c decides the outcome: a scanned file
	// (target is c when Node reads it as CommonJS JavaScript) or an
	// unread entry (no target).
	try := func(c string) (target string, decided bool) {
		if exists(c) {
			if ext := path.Ext(c); ext == ".js" || ext == ".cjs" {
				return c, true
			}
			return "", true
		}
		if entry, unread := r.modules.Unread(c); unread {
			r.unscanned = entry
			return "", true
		}
		return "", false
	}
	for _, c := range []string{base, base + ".js", base + ".json", base + ".node"} {
		if target, decided := try(c); decided {
			return target
		}
	}
	// A directory with its own package.json loads its "main": refused,
	// whether the file was scanned or not.
	if _, decided := try(path.Join(base, "package.json")); decided {
		return ""
	}
	for _, c := range []string{path.Join(base, "index.js"), path.Join(base, "index.json"), path.Join(base, "index.node")} {
		if target, decided := try(c); decided {
			return target
		}
	}
	return ""
}

// assumeModuleAlias is the path assumption of row CJ-U5.
const assumeModuleAlias = "MA-3"

// resolveAliased is resolve with the module-alias registrations the value
// was read through.
func (r *resolver) resolveAliased(file string, scope int, e facts.RouteExpr) (value, []string) {
	r.aliased = nil
	v := r.resolve(file, scope, e, 0, nil)
	aliases := r.aliased
	r.aliased = nil
	return v, aliases
}

// aliasEntry puts row MA-3's assumption on an entry whose chain passes the
// registrations.
func aliasEntry(p pathEntry, aliases []string) pathEntry {
	if len(aliases) > 0 {
		p.Assumptions = goUnion(p.Assumptions, []string{assumeModuleAlias})
		p.AliasRegistrations = goUnion(p.AliasRegistrations, aliases)
	}
	return p
}

// commonJSModule is the value `require` returns for target: the module
// value of `module.exports = E` (CJ-E1), or the exports object whose
// members CJ-E2 and CJ-E3 read. A file with unread exports, or without
// CommonJS exports (an ES module), gives no value.
func (r *resolver) commonJSModule(target string, depth int, seen resolving) value {
	data := r.files[target].Routes
	if target == "" || data == nil || data.CommonJS == nil || data.CommonJS.Unread {
		return value{}
	}
	exports := data.CommonJS
	if exports.Mixed {
		// Row CJ-E5: the module value is a router with members written
		// onto it, none of which Express reads from a router.
		v := r.resolve(target, exports.Scope, *exports.Module, depth, seen)
		if v.kind == "function" {
			// Members change nothing of what a call of the function gives.
			return v
		}
		if v.kind != "router" {
			return value{}
		}
		for name := range exports.Members {
			if routerProperties[name] {
				return value{}
			}
		}
		return v
	}
	if exports.Module != nil && exports.Module.Kind != "object" {
		return r.resolve(target, exports.Scope, *exports.Module, depth, seen)
	}
	return value{kind: "commonjs", file: target}
}

// routerProperties are the property names a member write onto a router
// may replace, or that Express reads from a mounted function (row CJ-E5,
// audited from Express 4.21.1 lib/router/index.js and lib/application.js,
// router 2.2.0 index.js and Express 5.1.0 lib/application.js, and Node
// 24's Function.prototype, Object.prototype and http.METHODS): the
// router's own properties, its prototype's methods, one method per HTTP
// verb and `all`, the sub-app test and mount writes of `app.use` (`handle`,
// `set`, `mountpath`, `parent`, `emit`), and the inherited properties of
// every function.
var routerProperties = func() map[string]bool {
	names := strings.Fields(`params _params caseSensitive mergeParams strict stack
		param handle process_params use route all set mountpath parent emit
		acl bind checkout connect copy delete get head link lock m-search merge
		mkactivity mkcalendar mkcol move notify options patch post propfind
		proppatch purge put query rebind report search source subscribe trace
		unbind unlink unlock unsubscribe
		length name arguments caller constructor apply call toString
		__defineGetter__ __defineSetter__ hasOwnProperty __lookupGetter__
		__lookupSetter__ isPrototypeOf propertyIsEnumerable valueOf __proto__
		toLocaleString prototype`)
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}()

// commonJSMember is member name of target's exports object: a property of
// the object literal `module.exports = { name, other: value }` without a
// spread element (CJ-E2), or the value of `exports.name = E` (CJ-E3).
func (r *resolver) commonJSMember(target, name string, depth int, seen resolving) value {
	exports := r.files[target].Routes.CommonJS
	if exports.Mixed {
		// Row CJ-E5: a member written onto the module value.
		if member, ok := exports.Members[name]; ok && !functionProperties[name] {
			return r.resolve(target, exports.Scope, member, depth, seen)
		}
		return value{}
	}
	if exports.Module != nil {
		if exports.Module.Spread() {
			return value{}
		}
		if property, ok := exports.Module.Properties()[name]; ok {
			return r.resolve(target, exports.Scope, property, depth, seen)
		}
		return value{}
	}
	if member, ok := exports.Members[name]; ok {
		return r.resolve(target, exports.Scope, member, depth, seen)
	}
	return value{}
}

// functionProperties are the properties every function has: writing some of
// them does nothing, so a member of that name is not read (row CJ-E5).
var functionProperties = wordSet("name length arguments caller prototype constructor apply bind call toString __proto__")

// functionModule is the module an expression requires, when its value is a
// function with members written onto it (row CJ-E5): `require("./make")` or a
// name bound to it.
func (r *resolver) functionModule(file string, scope int, e facts.RouteExpr) (string, bool) {
	for step := 0; e.Kind == "identifier"; step++ {
		b, at, ok := r.binding(file, scope, e.Name)
		if !ok || b.Module != "" || step > maxDerefDepth {
			return "", false
		}
		scope, e = at, b.Value
	}
	if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "identifier" || e.Object.Name != "require" || len(e.Args) != 1 || e.Args[0].Kind != "literal" {
		return "", false
	}
	if _, _, shadowed := r.binding(file, scope, "require"); shadowed {
		return "", false
	}
	target, _ := r.requiredFile(file, e.Args[0].Name, e.Offset)
	data := r.files[target].Routes
	if target == "" || data == nil || data.CommonJS == nil || data.CommonJS.Unread || !data.CommonJS.Mixed || data.CommonJS.Module.Kind == "object" {
		return "", false
	}
	return target, true
}
