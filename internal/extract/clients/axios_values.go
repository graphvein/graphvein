package clients

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Axios value tracking (row AX-T1 of docs/extract/clients.md, "Wrapper
// objects, URL builders and document bases (T125)"). The axios objects of
// a repository are the axios module bindings (an import or require of
// 'axios', and the name `axios` itself, which a page may load as a global),
// the results of their create(…) calls and of functions returning them,
// and every name assigned from them, in production code. When none of them
// escapes (passed to a call, stored in an object, array, field or global,
// returned from a function that is not followed, loaded dynamically, or
// exported to an importer that does any of that), only expressions rooted
// at them can be axios objects, and the audit (axios_audit.go) judges only
// the `defaults` and `interceptors` members read on them. Otherwise the
// audit judges every occurrence of the two names in the repository, as
// before (rows WO-R3, WO-R4, AX-G1).

// axiosTracking is the outcome of the tracking.
type axiosTracking struct {
	// escape names the first escape ("" when every axios object is
	// followed) and site its file:line.
	escape, site string
	// escapes are all of them, each with the objects it concerns.
	escapes []trackingEscape
	// sites holds, by file, the offsets of the `defaults` and
	// `interceptors` member names read on a followed axios object, and the
	// objects each is read on.
	sites map[string]map[int]origins
	// parents holds, by created object, the objects it was created from.
	parents map[string]origins
}

// trackingEscape is one place the tracking could not follow.
type trackingEscape struct {
	file    string
	at      int
	reason  string
	written bool
	objects origins
	// gaveUp marks a file whose steps are spent (code_text.go).
	gaveUp bool
}

// heldName is a followed name another file's reading adds.
type heldName struct {
	factory bool
	objects origins
}

// addedName records a name another file's reading follows and reports a
// change.
func addedName(added map[string]map[string]*heldName, file, name string, factory bool, objects origins) bool {
	if added[file] == nil {
		added[file] = map[string]*heldName{}
	}
	old := added[file][name]
	if old == nil {
		old = &heldName{factory: factory, objects: origins{}}
		old.objects.merge(objects)
		added[file][name] = old
		return true
	}
	return old.objects.merge(objects)
}

// importStatement is one static import or export-from statement.
type importStatement struct {
	spec     string
	start    int
	end      int
	reexport bool
	typeOnly bool
	// require is the offset of `require` of a CommonJS binding statement
	// (`const { a, b: c } = require('m')`, `const m = require('m')`), -1
	// for an import.
	require int
	// bindings maps local names to the exported name ("default", "*" for a
	// namespace).
	bindings map[string]string
}

var (
	importHead    = regexp.MustCompile(`(?:^|[^\w$.])(import|export)\s+(type\s+)?([^;'"` + "`" + `]*?)\bfrom\s*(['"])`)
	requireString = filePattern{re: regexp.MustCompile(`(?:^|[^\w$.])require\s*\(\s*(['"])`), sign: called("require")}
	// axiosBinding is a require or a declaration that binds the name axios.
	axiosBinding = filePattern{re: regexp.MustCompile(`(^|[^\w$.])(const|let|var|function|class)\s+axios\b`), sign: holding("axios")}
	namedBinding = regexp.MustCompile(`^(?:type\s+)?([A-Za-z_$][\w$]*)(?:\s+as\s+([A-Za-z_$][\w$]*))?$`)
)

// quotedAt reads the string literal whose quote is at offset q of src.
func quotedAt(src string, q int) (string, int, bool) {
	if q >= len(src) {
		return "", 0, false
	}
	quote := src[q]
	end := strings.IndexByte(src[q+1:], quote)
	if end < 0 {
		return "", 0, false
	}
	text := src[q+1 : q+1+end]
	if strings.ContainsAny(text, "\\\n") {
		return "", 0, false
	}
	return text, q + 1 + end + 1, true
}

// importStatements reads the static import and export-from statements of
// a masked text (spec from src at the same offsets).
func importStatements(code, src string) []importStatement {
	reading("imports", src)
	var out []importStatement
	for _, m := range importHead.FindAllStringSubmatchIndex(code, -1) {
		spec, end, ok := quotedAt(src, m[8])
		if !ok {
			continue
		}
		st := importStatement{spec: spec, start: m[2], end: end, reexport: code[m[2]:m[3]] == "export", typeOnly: m[4] >= 0, bindings: map[string]string{}, require: -1}
		clause := strings.TrimSpace(code[m[6]:m[7]])
		if st.reexport {
			out = append(out, st)
			continue
		}
		if open := strings.IndexByte(clause, '{'); open >= 0 {
			close := strings.LastIndexByte(clause, '}')
			if close < open {
				continue
			}
			for _, part := range strings.Split(clause[open+1:close], ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				nm := namedBinding.FindStringSubmatch(part)
				if nm == nil {
					continue
				}
				if strings.HasPrefix(part, "type ") {
					continue
				}
				local := nm[1]
				if nm[2] != "" {
					local = nm[2]
				}
				st.bindings[local] = nm[1]
			}
			clause = strings.TrimSpace(clause[:open] + clause[close+1:])
		}
		for _, part := range strings.Split(clause, ",") {
			part = strings.TrimSpace(part)
			switch {
			case part == "":
			case strings.HasPrefix(part, "*"):
				if name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(part, "*")), "as")); identifierAt.MatchString(name) {
					st.bindings[name] = "*"
				}
			case leadingName(part) == part:
				st.bindings[part] = "default"
			}
		}
		out = append(out, st)
	}
	for _, m := range requireBinding.in(nil, code) {
		spec, end, ok := quotedAt(src, m[4])
		if !ok {
			continue
		}
		rest := strings.TrimLeft(code[end:], " \t\r\n")
		if !strings.HasPrefix(rest, ")") {
			continue
		}
		end = len(code) - len(rest) + 1
		if after := strings.TrimLeft(code[end:], " \t\r"); strings.HasPrefix(after, ".") || strings.HasPrefix(after, "[") || strings.HasPrefix(after, "(") || strings.HasPrefix(after, "?.") {
			continue
		}
		st := importStatement{spec: spec, start: m[2], end: end, bindings: map[string]string{}, require: m[0] + strings.LastIndex(code[m[0]:m[4]], "require")}
		target := code[m[2]:m[3]]
		if strings.HasPrefix(target, "{") {
			bound, ok := patternBindings(target[1 : len(target)-1])
			if !ok {
				continue
			}
			for key, local := range bound {
				if local != "" {
					st.bindings[local] = key
				}
			}
		} else {
			st.bindings[target] = "*"
		}
		out = append(out, st)
	}
	return out
}

var requireBinding = filePattern{sign: called("require"), re: regexp.MustCompile(`(?:^|[^\w$.])(?:const|let|var)\s+(\{[^{}]*\}|[A-Za-z_$][\w$]*)\s*=\s*require\s*\(\s*(['"])`)}

func axiosSpecifier(spec string) bool { return spec == "axios" || strings.HasPrefix(spec, "axios/") }

// trackedFile is one production file the tracking reads.
type trackedFile struct {
	src, code string
	text      *codeText
	// scripts is src with only the script blocks of a component or page.
	scripts string
	imports []importStatement
	f       *follower
}

// trackAxios runs the tracking over the production files.
func (r *resolver) trackAxios(rules testscope.Rules) axiosTracking {
	out := axiosTracking{sites: map[string]map[int]origins{}, parents: map[string]origins{}}
	files := map[string]*trackedFile{}
	var order []string
	for file, data := range r.parsedSources() {
		if !(auditedJS(file) || scriptExtensions[path.Ext(file)]) || testscope.Classify(file, rules) == testscope.Test {
			continue
		}
		src := string(data)
		var text *codeText
		scripts := src
		if auditedJS(file) {
			text = r.texts.text(src)
		} else {
			blocks, _ := scriptBlocks(src, path.Ext(file) == ".astro")
			b := []byte(strings.Repeat(" ", len(src)))
			for i := range src {
				if src[i] == '\n' {
					b[i] = '\n'
				}
			}
			for _, bl := range blocks {
				copy(b[bl[0]:bl[1]], r.texts.mask(src[bl[0]:bl[1]]))
			}
			text = r.texts.composed(string(b))
			// The grammar reads the scripts alone.
			p := []byte(strings.Repeat(" ", len(src)))
			for i := range p {
				if src[i] == '\n' {
					p[i] = '\n'
				}
			}
			for _, bl := range blocks {
				copy(p[bl[0]:bl[1]], src[bl[0]:bl[1]])
			}
			scripts = string(p)
		}
		files[file] = &trackedFile{src: src, scripts: scripts, text: text, code: text.code, imports: r.texts.importsOf(text.code, src)}
		order = append(order, file)
	}
	sort.Strings(order)
	found := map[string]int{}
	fail := func(e trackingEscape) {
		key := fmt.Sprintf("%s:%d:%s", e.file, e.at, e.reason)
		if i, ok := found[key]; ok {
			out.escapes[i].objects.merge(e.objects)
			return
		}
		objects := origins{}
		objects.merge(e.objects)
		e.objects = objects
		found[key] = len(out.escapes)
		out.escapes = append(out.escapes, e)
		if out.escape == "" {
			out.escape, out.site = e.reason, r.texts.site(e.file, files[e.file].src, e.at)
		}
	}
	theDefault := origins{defaultOrigin: true}
	// Initial names: `axios` and the axios module bindings.
	initial := map[string]map[string]bool{}
	creators := map[string]map[string]bool{}
	for _, file := range order {
		t := files[file]
		names := map[string]bool{"axios": false}
		for _, st := range t.imports {
			if !axiosSpecifier(st.spec) {
				continue
			}
			if st.reexport {
				fail(trackingEscape{file: file, at: st.start, reason: "axios re-exported", objects: theDefault})
				continue
			}
			if st.typeOnly {
				continue
			}
			for local, exported := range st.bindings {
				switch exported {
				case "default", "*":
					names[local] = false
				case "Axios":
					names[local] = true
				case "create":
					if st.spec == "axios" && st.require < 0 && r.exportsCreate(file) {
						names[local] = true
						if creators[file] == nil {
							creators[file] = map[string]bool{}
						}
						creators[file][local] = true
					}
				}
			}
		}
		// import('axios') hands the module to a promise.
		for _, m := range dynamicLoad.in(r.texts, t.code) {
			if t.code[m[4]:m[5]] != "import" {
				continue
			}
			rest := strings.TrimLeft(t.code[m[1]:], " \t\r\n")
			q := len(t.code) - len(rest)
			if spec, _, ok := quotedAt(t.src, q); ok && axiosSpecifier(spec) {
				fail(trackingEscape{file: file, at: m[4], reason: "axios loaded by import()", objects: theDefault})
			}
		}
		initial[file] = names
	}
	// Rounds: follow every file, then the importers of the followed
	// exports, until no name or property is added.
	added := map[string]map[string]*heldName{}
	holders := map[string]map[string]map[string]origins{}
	// props are the followed property names: `X.axios` in any file.
	// Also `X.K` for a class field that holds one (row KC-1).
	props := map[string]origins{"axios": origins{defaultOrigin: true}}
	for _, name := range r.axiosFields(order, files) {
		props[name] = origins{}
	}
	for round := 0; round < 16; round++ {
		changed := false
		for _, file := range order {
			t := files[file]
			skip := make([][2]int, 0, len(t.imports))
			for _, st := range t.imports {
				skip = append(skip, [2]int{st.start, st.end})
			}
			f := newFollower(t.text, true, skip)
			f.src, f.scripts = t.src, t.scripts
			packageCall := r.packageCallee(file, t.imports)
			f.packageCall = func(callee string) bool {
				t.text.spend(len(t.imports))
				return packageCall(callee)
			}
			// Every member `X.axios` (window.axios, this.axios) is
			// followed, so a store under that name is too.
			f.file, f.syntax, f.creators = file, r.syntaxes(), creators[file]
			for name, held := range props {
				f.props[name] = true
				f.propOrigins[name] = origins{}
				f.propOrigins[name].merge(held)
			}
			for _, name := range sortedKeys(holders[file]) {
				for prop, objects := range holders[file][name] {
					f.use(objects)
					f.addHolder(name, prop)
				}
			}
			for _, name := range sortedKeys(initial[file]) {
				f.use(theDefault)
				f.add(name, initial[file][name])
			}
			for _, name := range sortedKeys(added[file]) {
				f.use(added[file][name].objects)
				f.add(name, added[file][name].factory)
			}
			// require('axios') gives the module.
			for _, m := range requireString.in(r.texts, t.code) {
				spec, _, ok := quotedAt(t.src, m[2])
				if !ok || !axiosSpecifier(spec) {
					continue
				}
				start := m[0] + strings.Index(t.code[m[0]:], "require")
				open := strings.IndexByte(t.code[start:], '(') + start
				close, ok := t.text.closeOf(open)
				f.use(theDefault)
				if !ok {
					f.fail(start, "unbalanced require")
					continue
				}
				f.checked(start, "load", func(t *syntax) []sink { return t.expressionSinks(start, close+1, false, f.packageCall) }, func() { f.value(start, close+1, start) })
			}
			if f.run(); f.gaveUp {
				r.texts.giveUp(file)
			}
			for name, held := range props {
				if held.merge(f.propOrigins[name]) {
					changed = true
				}
			}
			t.f = f
		}
		// Objects handed to functions: the function's parameter (or the
		// local its pattern binds) is followed in the function's file.
		for _, file := range order {
			for _, a := range files[file].f.args {
				target, param, prop, reason := r.parameterOf(files, file, a)
				if reason != "" {
					files[file].f.use(a.objects)
					files[file].f.fail(a.at, reason)
					continue
				}
				if prop == "@unread" {
					continue
				}
				if prop == "" {
					if addedName(added, target, param, false, a.objects) {
						changed = true
					}
					continue
				}
				if holders[target] == nil {
					holders[target] = map[string]map[string]origins{}
				}
				if holders[target][param] == nil {
					holders[target][param] = map[string]origins{}
				}
				if holders[target][param][prop] == nil {
					holders[target][param][prop] = origins{}
				}
				if holders[target][param][prop].merge(a.objects) {
					changed = true
				}
			}
		}
		imported, escapes := r.trackImporters(files, order, added)
		settled := !changed && !imported
		if !settled && round < 15 {
			continue
		}
		if !settled {
			all := origins{}
			for _, file := range order {
				all.merge(files[file].f.every())
			}
			escapes = append(escapes, trackingEscape{file: order[0], reason: "the tracking did not settle", objects: all})
		}
		for _, file := range order {
			f := files[file].f
			for _, i := range f.issues {
				fail(trackingEscape{file: file, at: i.at, reason: i.reason, written: i.written, objects: i.objects, gaveUp: f.gaveUp})
			}
			if len(f.siteOrigins) > 0 {
				out.sites[file] = f.siteOrigins
			}
			for child, from := range f.parents {
				if out.parents[child] == nil {
					out.parents[child] = origins{}
				}
				out.parents[child].merge(from)
			}
		}
		for _, e := range escapes {
			fail(e)
		}
		return out
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// resolveAs returns the file whose imports resolve as file's: file itself
// for JS/TS, and for a component or page file (.vue, .svelte, .astro,
// .html) a production JS/TS file of its directory or of the nearest
// ancestor directory below the first one holding a tsconfig.json or
// jsconfig.json, which the compiler options that govern the component
// govern too (for a relative specifier, only a file of its own
// directory). A component with no such file resolves as itself.
func (r *resolver) resolveAs(file, spec string) string {
	if auditedJS(file) {
		return file
	}
	if strings.HasPrefix(spec, ".") {
		if f, ok := r.scriptDir(path.Dir(file)); ok {
			return f
		}
		return file
	}
	if p, ok := r.resolveProxy[file]; ok {
		return p
	}
	proxy := file
	for d := path.Dir(file); ; d = path.Dir(d) {
		if f, ok := r.scriptDir(d); ok {
			proxy = f
			break
		}
		config := false
		for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
			if _, ok := r.sources[path.Join(d, name)]; ok {
				config = true
			}
		}
		if config || d == "." || d == "/" {
			break
		}
	}
	r.resolveProxy[file] = proxy
	return proxy
}

// declaredPackage reports a specifier that names a Node built-in module, or
// a package that a scanned package.json declares as a dependency or an npm
// lockfile installs, and that no scanned package.json is named and no
// lockfile links to a folder: never a repository module.
func (r *resolver) declaredPackage(spec string) bool {
	if spec == "" || strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, "~") || strings.HasPrefix(spec, "#") || strings.HasPrefix(spec, "@/") {
		return false
	}
	if typescript.NodeBuiltin(spec) {
		return true
	}
	if r.packageDeps == nil {
		r.packageDeps, r.packageNames = map[string]bool{}, map[string]bool{}
		for f, data := range r.sources {
			if path.Base(f) == "package-lock.json" {
				for name, linked := range lockedPackages(data) {
					if linked {
						r.packageNames[name] = true
					} else {
						r.packageDeps[name] = true
					}
				}
				continue
			}
			if path.Base(f) != "package.json" {
				continue
			}
			var m struct {
				Name                                                                  string
				Dependencies, DevDependencies, PeerDependencies, OptionalDependencies map[string]any
			}
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			r.packageNames[m.Name] = true
			for _, deps := range []map[string]any{m.Dependencies, m.DevDependencies, m.PeerDependencies, m.OptionalDependencies} {
				for name := range deps {
					r.packageDeps[name] = true
				}
			}
		}
	}
	parts := strings.Split(spec, "/")
	name := parts[0]
	if strings.HasPrefix(spec, "@") && len(parts) > 1 {
		name = parts[0] + "/" + parts[1]
	}
	return r.packageDeps[name] && !r.packageNames[name]
}

// lockedPackages are the packages an npm lockfile (version 2 or 3) puts in
// a node_modules folder, by name, and whether one is a link to a folder of
// the repository.
func lockedPackages(data []byte) map[string]bool {
	var lock struct {
		Packages map[string]struct{ Link bool }
	}
	if json.Unmarshal(data, &lock) != nil {
		return nil
	}
	out := map[string]bool{}
	for key, p := range lock.Packages {
		if i := strings.LastIndex(key, "node_modules/"); i >= 0 {
			name := key[i+len("node_modules/"):]
			out[name] = out[name] || p.Link
		}
	}
	return out
}

// scriptDir returns a production JS/TS file of the directory.
func (r *resolver) scriptDir(dir string) (string, bool) {
	if r.resolveProxy == nil {
		r.resolveProxy = map[string]string{}
		r.scriptDirs = map[string]string{}
		for f := range r.sources {
			if auditedJS(f) && testscope.Classify(f, r.woRules) != testscope.Test {
				d := path.Dir(f)
				if old, ok := r.scriptDirs[d]; !ok || f < old {
					r.scriptDirs[d] = f
				}
			}
		}
	}
	f, ok := r.scriptDirs[dir]
	return f, ok
}

// packageCallee reports whether a callee as written (a name or
// `namespace.name`) is bound by an import of the file to an installed
// package other than axios.
func (r *resolver) packageCallee(file string, imports []importStatement) func(string) bool {
	return func(callee string) bool {
		ns, _, _ := strings.Cut(callee, ".")
		for _, st := range imports {
			if _, ok := st.bindings[ns]; !ok || st.reexport || st.typeOnly || axiosSpecifier(st.spec) || r.modules == nil {
				continue
			}
			return r.modules.Resolve(r.resolveAs(file, st.spec), st.spec).Package()
		}
		return false
	}
}

// parameterOf reads the function a followed object is handed to: the file
// defining it, the parameter (or, for an object pattern, the local bound
// to the argument's property) that receives the object, and the property
// of a parameter that receives a literal holding it ("" when the
// parameter is the object itself). reason explains a function the
// tracking cannot read.
func (r *resolver) parameterOf(files map[string]*trackedFile, file string, a argFlow) (string, string, string, string) {
	target, name := file, a.callee
	ns, member, qualified := strings.Cut(a.callee, ".")
	t := files[file]
	resolved := false
	for _, st := range t.imports {
		exported, ok := st.bindings[ns]
		if !ok || st.reexport || st.typeOnly || r.modules == nil {
			continue
		}
		if qualified {
			if exported != "*" {
				return "", "", "", "argument of a member call " + a.callee
			}
			exported = member
		} else if exported == "*" {
			return "", "", "", "argument of a module namespace call " + a.callee
		}
		b := r.modules.ImportBinding(r.resolveAs(file, st.spec), st.spec, exported, "")
		if b.External || b.Ambiguous || b.Namespace || b.File == "" || files[b.File] == nil {
			return "", "", "", "argument of a function not read: " + a.callee
		}
		target, name, resolved = b.File, b.Name, true
		break
	}
	if !resolved && qualified {
		return "", "", "", "argument of a member call " + a.callee
	}
	text, ok := functionText(files[target].text, name)
	if !ok {
		return "", "", "", "argument of a function not read: " + a.callee
	}
	param, ok := parameterAt(text, a.index)
	if !ok {
		return "", "", "", "argument of " + a.callee + " not bound to a parameter"
	}
	if strings.HasPrefix(param, "{") {
		if a.prop == "" {
			return "", "", "", "axios object destructured by " + a.callee
		}
		end, ok := closeOf(param, 0)
		if !ok {
			return "", "", "", "parameter pattern of " + a.callee
		}
		bound, ok := patternBindings(param[1:end])
		if !ok {
			return "", "", "", "parameter pattern of " + a.callee + " with a rest or nested element"
		}
		local, ok := bound[a.prop]
		if !ok {
			// The function does not read the property.
			return target, "", "@unread", ""
		}
		if local == "" {
			return "", "", "", "nested pattern of a followed property in " + a.callee
		}
		return target, local, "", ""
	}
	if strings.HasPrefix(param, "[") || strings.HasPrefix(param, "...") {
		return "", "", "", "parameter pattern of " + a.callee
	}
	return target, param, a.prop, ""
}

// parameterAt returns the parameter number i of a function text (an
// object pattern as written, or the name without type or default).
func parameterAt(text string, i int) (string, bool) {
	open := strings.IndexByte(text, '(')
	if open < 0 {
		return "", false
	}
	close, ok := closeOf(text, open)
	if !ok {
		return "", false
	}
	params := splitTopLevel(text[open+1 : close])
	if len(params) > 0 {
		if first := strings.TrimSpace(params[0]); first == "this" || strings.HasPrefix(first, "this:") || strings.HasPrefix(first, "this ") {
			params = params[1:]
		}
	}
	if i >= len(params) {
		return "", false
	}
	p := strings.TrimSpace(params[i])
	if strings.HasPrefix(p, "{") || strings.HasPrefix(p, "[") || strings.HasPrefix(p, "...") {
		return p, true
	}
	name := leadingName(p)
	return name, name != ""
}

// exportKey identifies an exported binding as the module resolver does.
type exportKey struct{ file, name string }

// trackImporters adds the importers' names of every followed export and
// returns the imports and loads that may reach one unfollowed.
func (r *resolver) trackImporters(files map[string]*trackedFile, order []string, added map[string]map[string]*heldName) (bool, []trackingEscape) {
	tracked := map[exportKey]*heldName{}
	// trackedNames, byFile and all are the objects exported under a name,
	// by a file, and by any.
	trackedNames := map[string]origins{}
	byFile := map[string]origins{}
	all := origins{}
	var escapes []trackingEscape
	fail := func(objects origins, reason, file string, at int) {
		escapes = append(escapes, trackingEscape{file: file, at: at, reason: reason, objects: objects})
	}
	export := func(key exportKey, name string, factory bool, objects origins) {
		if tracked[key] == nil {
			tracked[key] = &heldName{factory: factory, objects: origins{}}
		}
		tracked[key].objects.merge(objects)
		if trackedNames[name] == nil {
			trackedNames[name] = origins{}
		}
		trackedNames[name].merge(objects)
		if byFile[key.file] == nil {
			byFile[key.file] = origins{}
		}
		byFile[key.file].merge(objects)
		all.merge(objects)
	}
	for _, file := range order {
		f := files[file].f
		if f == nil {
			continue
		}
		bound := f.exportDefault
		for name := range f.names {
			if name != "axios" || boundAxios(f.code, files[file].imports, r.texts) {
				bound = true
			}
		}
		if !bound {
			continue
		}
		if r.modules == nil {
			if f.exportDefault || f.exported {
				fail(f.every(), "an axios object may be exported", file, 0)
			}
			continue
		}
		for _, name := range r.exportNames(file) {
			eb := r.modules.Export(file, name)
			switch {
			case eb.External && axiosSpecifier(eb.File):
				// The module re-exports the axios package.
				export(exportKey{file, "@axios:" + name}, name, eb.Name == "Axios", origins{defaultOrigin: true})
			case eb.File == file && !eb.Ambiguous && !eb.External:
				factory, ok := f.names[eb.Name]
				if ok && (eb.Name != "axios" || boundAxios(f.code, files[file].imports, r.texts)) || name == "default" && f.exportDefault && !ok {
					objects := origins{}
					objects.merge(f.nameOrigins[eb.Name])
					if name == "default" && f.exportDefault {
						objects.merge(f.defaultOrigins)
					}
					export(exportKey{eb.File, eb.Name}, name, factory, objects)
				}
			case name == "default" && f.exportDefault:
				fail(f.defaultOrigins, "default export of an axios object not resolved", file, 0)
			}
		}
	}
	if r.modules == nil {
		return false, escapes
	}
	changed := false
	addName := func(file, local string, factory bool, objects origins) {
		if addedName(added, file, local, factory, objects) {
			changed = true
		}
	}
	for _, file := range order {
		t := files[file]
		for _, st := range t.imports {
			if axiosSpecifier(st.spec) {
				continue
			}
			res := r.modules.Resolve(r.resolveAs(file, st.spec), st.spec)
			if res.Package() || res.File == "" && r.declaredPackage(st.spec) {
				continue
			}
			if r.runsNoCode(res.File, st.spec) {
				woTag("AX-N1")
				continue
			}
			if st.reexport {
				// Re-exports are read through the resolver's export chain
				// by the importers; a namespace re-export of a module with
				// a followed export hands out its namespace.
				if res.File == "" && len(trackedNames) > 0 {
					fail(all, "re-export of a module exporting an axios object", file, st.start)
				} else if res.File != "" && byFile[res.File] != nil && strings.Contains(t.code[st.start:st.end], "*") {
					fail(byFile[res.File], "re-export of a module exporting an axios object", file, st.start)
				}
				continue
			}
			for local, exported := range st.bindings {
				b := r.modules.ImportBinding(r.resolveAs(file, st.spec), st.spec, exported, "")
				switch {
				case b.External && axiosSpecifier(b.File):
					// A module re-exporting the axios package.
					switch {
					case b.Name == "default" || b.Name == "*" || b.Namespace || strings.HasPrefix(b.Name, "default."):
						addName(file, local, false, origins{defaultOrigin: true})
					case b.Name == "Axios":
						addName(file, local, true, origins{defaultOrigin: true})
					}
				case b.Ambiguous:
					if len(tracked) > 0 {
						fail(all, "ambiguous import where an axios object is exported", file, st.start)
					}
				case b.External:
				case b.File == "":
					if trackedNames[exported] != nil {
						fail(trackedNames[exported], "unresolved import of a name an axios object is exported as", file, st.start)
					} else if exported == "*" && !namespaceMembersOnly(t.text, local, trackedNames, st) {
						fail(all, "unresolved import of a name an axios object is exported as", file, st.start)
					}
				case b.Namespace:
					if objects := r.reachesTracked(b.File, tracked, all, map[string]bool{}); len(objects) > 0 {
						fail(objects, "namespace import of a module exporting an axios object", file, st.start)
					}
				default:
					if held, ok := tracked[exportKey{b.File, b.Name}]; ok {
						addName(file, local, held.factory, held.objects)
					}
				}
			}
		}
		// CommonJS and dynamic loads of a module exporting an axios
		// object.
		if len(tracked) == 0 {
			continue
		}
		bindingRequires := map[int]bool{}
		for _, st := range t.imports {
			if st.require >= 0 {
				bindingRequires[st.require] = true
			}
		}
		for _, m := range dynamicLoad.in(r.texts, t.code) {
			if bindingRequires[m[4]] {
				// Read with the imports above.
				continue
			}
			open := m[1] - 1
			close, ok := t.text.closeOf(open)
			if !ok {
				fail(all, "unbalanced load", file, m[4])
				continue
			}
			t.text.spend(4 * (close - open))
			args := splitTopLevel(t.code[open+1 : close])
			if len(args) == 0 {
				continue
			}
			if r.jsonLoad(t.src[open+1:close]) || importsNoValue(t.text, m[4], close+1) {
				continue
			}
			arg := strings.TrimSpace(args[0])
			spec, literal := stringLiteral(t.src, open+1+strings.Index(t.code[open+1:close], arg), arg)
			if literal && axiosSpecifier(spec) {
				continue
			}
			var may origins
			if !literal {
				may = all
			}
			if literal {
				res := r.modules.Resolve(r.resolveAs(file, spec), spec)
				switch {
				case res.Package() || res.File == "" && r.declaredPackage(spec):
				case r.runsNoCode(res.File, spec):
					woTag("AX-N1")
				case res.File == "":
					may = all
				default:
					may = r.reachesTracked(res.File, tracked, all, map[string]bool{})
				}
			}
			if len(may) == 0 {
				continue
			}
			if t.code[m[4]:m[5]] == "require" && literal {
				fail(may, "CommonJS load of a module exporting an axios object", file, m[4])
				continue
			}
			unsafe, touches := r.loadUse(file, t.scripts, t.text, m[4], close+1)
			if unsafe != "" || touches {
				if unsafe == "" {
					unsafe = "defaults or interceptors read"
				}
				fail(may, "dynamic load that may reach an exported axios object: "+unsafe, file, m[4])
			}
		}
	}
	return changed, escapes
}

// namespaceMembersOnly reports whether every use of a namespace import
// local (outside its import statement) is a member `NS.K` whose K is no
// name a followed object is exported as.
func namespaceMembersOnly(c *codeText, local string, trackedNames map[string]origins, st importStatement) bool {
	code := c.code
	for _, at := range c.occurrences(local) {
		if at[0] >= st.start && at[0] < st.end {
			continue
		}
		before := strings.TrimRight(code[:at[0]], " \t\r\n")
		if strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...") {
			continue
		}
		key, _, ok := memberName(strings.TrimLeft(code[at[1]:], " \t\r\n"))
		if !ok || trackedNames[key] != nil || key == "default" {
			return false
		}
	}
	return true
}

// boundAxios reports whether the name `axios` is bound in the file by an
// import, a require or a declaration (not only a global).
func boundAxios(code string, imports []importStatement, texts *sourceTexts) bool {
	for _, st := range imports {
		if _, ok := st.bindings["axios"]; ok {
			return true
		}
	}
	return len(axiosBinding.in(texts, code)) > 0
}

// exportNames lists the names a module exports (its export map, the route
// facts' exports and its export clauses), with "default".
func (r *resolver) exportNames(file string) []string {
	seen := map[string]bool{"default": true}
	out := []string{"default"}
	f, ok := r.files[file]
	if !ok {
		return out
	}
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for n := range f.Exports {
		add(n)
	}
	if f.Routes != nil {
		for n := range f.Routes.Exports {
			add(n)
		}
	}
	for _, c := range f.ExportClauses {
		if !c.Star {
			add(c.Alias)
		}
	}
	sort.Strings(out[1:])
	return out
}

// reachesTracked returns the followed axios objects a module, or one it
// re-exports from, exports (all of them where a re-export is not
// resolved).
func (r *resolver) reachesTracked(file string, tracked map[exportKey]*heldName, all origins, seen map[string]bool) origins {
	out := origins{}
	if seen[file] {
		return out
	}
	seen[file] = true
	for _, name := range r.exportNames(file) {
		eb := r.modules.Export(file, name)
		if held, ok := tracked[exportKey{eb.File, eb.Name}]; ok {
			out.merge(held.objects)
		}
		if eb.External && axiosSpecifier(eb.File) {
			out[defaultOrigin] = true
		}
		if eb.Namespace && eb.File != "" {
			out.merge(r.reachesTracked(eb.File, tracked, all, seen))
		}
	}
	for _, c := range r.files[file].ExportClauses {
		if c.Star && c.Module != "" {
			if res := r.modules.Resolve(file, c.Module); res.File != "" {
				out.merge(r.reachesTracked(res.File, tracked, all, seen))
			} else if !res.Package() {
				out.merge(all)
			}
		}
	}
	return out
}

// loadUse follows the value of a dynamic load [s,e) (row WO-R2): the
// reason it is written or escapes ("" when it is only read or called), and
// whether a `defaults` or `interceptors` member is read on it.
func loadUse(cache *syntaxCache, file, src string, code *codeText, s, e int) (string, bool) {
	f := newFollower(code, false, nil)
	f.file, f.scripts, f.syntax = file, src, cache
	f.checked(s, "load", func(t *syntax) []sink { return t.expressionSinks(s, e, true, nil) }, func() { f.value(s, e, s) })
	f.run()
	return f.escape, f.touches
}

func (a axiosTracking) String() string {
	if a.escape == "" {
		return "followed"
	}
	return fmt.Sprintf("%s at %s", a.escape, a.site)
}

// importedFunction resolves a name a file imports to the function a
// scanned module defines: the module's text and the function's masked
// text (an interceptor registered with an imported function, rows WO-R3
// and AX-T1).
func (r *resolver) importedFunction(file, name string) (*codeText, string, string, bool) {
	if r.modules == nil {
		return nil, "", "", false
	}
	for _, st := range r.source(file).imports() {
		exported, ok := st.bindings[name]
		if !ok || st.reexport || st.typeOnly || exported == "*" {
			continue
		}
		b := r.modules.ImportBinding(r.resolveAs(file, st.spec), st.spec, exported, "")
		if b.External || b.Ambiguous || b.Namespace || b.File == "" || strings.HasPrefix(b.Name, "@") {
			return nil, "", "", false
		}
		if _, ok := r.sources[b.File]; !ok || !auditedJS(b.File) || r.unparsed[b.File] {
			return nil, "", "", false
		}
		module := r.source(b.File).text()
		text, ok := functionText(module, b.Name)
		if !ok {
			return nil, "", "", false
		}
		return module, r.source(b.File).src, text, true
	}
	return nil, "", "", false
}
