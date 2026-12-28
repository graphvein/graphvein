package clients

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Wrapper objects (rows WO-1, WO-R1..WO-R4 and WO-D of docs/extract/clients.md,
// "Wrapper objects, URL builders and document bases (T125)"). A module
// often exports its request wrappers as one default object,
//
//	async function _get(url, options) { return (await axios.get(url, { ...options })).data; }
//	export default { get: _get, post: _post };
//
// and the application calls `request.get(url)`. The call graph gives such a
// member call no target, so no wrapper applied. Row WO-1 reads the member
// of the default object as the module function it names, when nothing can
// have replaced it, and the call is then a wrapper invocation as a direct
// call `_get(url)` is.

// WrapperObjectRows lists the rows of the wrapper object claim table, in
// table order (TestWrapperObjectContract keeps it 1:1 with the table).
var WrapperObjectRows = []string{"WO-1", "WO-R1", "WO-R2", "WO-R3", "WO-R4", "WO-D"}

var woTagHook func(row string)

// SetWrapperObjectTagHook installs (or, with nil, removes) the hook every
// branch of the wrapper object rows reports its row to. Tests only.
func SetWrapperObjectTagHook(hook func(row string)) { woTagHook = hook }

func woTag(row string) {
	if woTagHook != nil {
		woTagHook(row)
	}
}

// wrapperObjectTargets returns, by call site, the function identity row
// WO-1 reads a member call's callee as. Sites the call graph already
// targets are skipped.
func (r *resolver) wrapperObjectTargets(targets map[string]string, rules testscope.Rules) map[string]string {
	owners := map[string]string{}
	for _, file := range facts.Paths(r.files) {
		if d := r.files[file].Routes; d != nil {
			for _, c := range d.Clients {
				key := file + "#" + c.OwnerName
				if old, ok := owners[key]; ok && old != c.Owner {
					owners[key] = ""
					continue
				}
				owners[key] = c.Owner
			}
		}
	}
	out := map[string]string{}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil {
			continue
		}
		for _, c := range d.Clients {
			site := siteKey(file, c.Span)
			if targets[site] != "" {
				continue
			}
			if target, ok := r.wrapperObjectTarget(file, c, owners, rules); ok {
				out[site] = target
			}
		}
	}
	return out
}

// wrapperObjectTarget applies rows WO-1 and WO-R1..WO-R3 to one call.
func (r *resolver) wrapperObjectTarget(file string, c facts.ClientCall, owners map[string]string, rules testscope.Rules) (string, bool) {
	callee := c.Expression.Object
	if callee == nil || callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind != "identifier" || callee.Name == "" {
		return "", false
	}
	b, _, ok := r.binding(file, c.Scope, callee.Object.Name)
	if !ok || b.Module == "" || r.modules == nil {
		return "", false
	}
	target := r.modules.ImportBinding(file, b.Module, b.Export, "")
	if target.External || target.Ambiguous || target.Namespace || target.File == "" || target.Name != "@default" {
		// Not an anonymous default export of a scanned module (row WO-D).
		woTag("WO-D")
		return "", false
	}
	d := r.files[target.File].Routes
	if d == nil || len(d.Scopes) == 0 {
		return "", false
	}
	object, ok := d.Scopes[0].Bindings["@default"]
	if !ok || object.Value.Kind != "object" {
		woTag("WO-D")
		return "", false
	}
	if !object.PlainObject || object.Value.Spread() {
		// A spread, method, accessor or computed key (row WO-R1).
		woTag("WO-R1")
		return "", false
	}
	member, ok := object.Value.Properties()[callee.Name]
	if !ok || member.Kind != "identifier" {
		woTag("WO-R1")
		return "", false
	}
	fn, at, ok := r.binding(target.File, 0, member.Name)
	if !ok || at != 0 || fn.Module != "" || fn.Value.Kind != "function" || fn.Mutable || reassignedModuleBinding(d, member.Name) {
		// Not a module function of the defining module, or one that is
		// written (row WO-R1).
		woTag("WO-R1")
		return "", false
	}
	if !r.wrapperObjectFunctions(target.File, object.Value) {
		// A property that is no module function, or one that uses `this`
		// (row WO-R1).
		woTag("WO-R1")
		return "", false
	}
	written, places := r.wrapperObjectWritten(target.File, rules)
	loaded, loads := r.dynamicallyLoaded(target.File, rules)
	if !loaded && len(loads) > 0 {
		replaced, read := r.builtLoads(target.File, rules)
		loaded = replaced
		if read {
			loads = nil
		}
	}
	if written || loaded {
		woTag("WO-R2")
		return "", false
	}
	if places = append(places, loads...); len(places) > 0 {
		// Row AX-U1: the object may be replaced where it is not followed.
		if r.woUnread == nil {
			r.woUnread = map[string]unreadPlaces{}
		}
		r.woUnread[siteKey(file, c.Span)] = unreadPlaces{object: "the wrapper object of " + target.File, sites: sortedSet(places)}
	}
	owner := owners[target.File+"#"+member.Name]
	if owner == "" {
		woTag("WO-D")
		return "", false
	}
	return owner, true
}

// wrapperObjectFunctions applies row WO-1's whole-object condition: every
// property of the default object is a name bound at the module's top
// level to a function of that module, never written, whose text has no
// `this` (a member call passes the object as `this`, so a function using
// it could replace the object's members).
func (r *resolver) wrapperObjectFunctions(file string, value expr) bool {
	if ok, done := r.woFunctions[file]; done {
		return ok
	}
	ok := r.checkWrapperObjectFunctions(file, value)
	if r.woFunctions == nil {
		r.woFunctions = map[string]bool{}
	}
	r.woFunctions[file] = ok
	return ok
}

func (r *resolver) checkWrapperObjectFunctions(file string, value expr) bool {
	d := r.files[file].Routes
	properties := value.Properties()
	if d == nil || len(properties) == 0 {
		return false
	}
	code := r.source(file).text()
	this := regexp.MustCompile(`\bthis\b`)
	for _, member := range properties {
		if member.Kind != "identifier" {
			return false
		}
		fn, at, ok := r.binding(file, 0, member.Name)
		if !ok || at != 0 || fn.Module != "" || fn.Value.Kind != "function" || fn.Mutable || reassignedModuleBinding(d, member.Name) {
			return false
		}
		text, ok := functionText(code, member.Name)
		if !ok || this.MatchString(text) {
			return false
		}
	}
	return true
}

var dynamicLoad = filePattern{re: regexp.MustCompile(`(^|[^\w$.])(import|require)\s*\(`), sign: called("import", "require")}

// woPlace is one place that may replace a member of a wrapper object:
// written when a member is written there.
type woPlace struct {
	site    string
	written bool
	// names are the exports the place takes from the module; nil is any.
	names []string
}

// dynamicallyLoaded applies row WO-R2 to loads other than static imports:
// a production import(…) or require(…) whose specifier resolves to file (or
// to a module re-exporting its default object), or is not one string
// literal, or names no known module, may load the object. Such a load
// matters only when its value, or a value derived from it by member reads,
// is written (a member assignment, delete or update) or escapes (passed to
// a call, stored, returned, exported): a loaded value that is only read or
// called cannot replace the object's members (loadUse, follow.go). It
// returns whether a load of the object writes it, and the places of the
// other loads (row AX-U1).
//
// builtLoads repeats the check over the sources of workspace build outputs
// (row AX-B1).
func (r *resolver) dynamicallyLoaded(file string, rules testscope.Rules) (bool, []string) {
	if r.woLoaded == nil {
		r.woLoaded = map[string][]woPlace{}
		for _, f := range r.unreadFiles() {
			if auditedJS(f) {
				r.woLoaded[""] = append(r.woLoaded[""], woPlace{site: f})
			}
		}
		sources := r.parsedSources()
		files := make([]string, 0, len(sources))
		for f := range sources {
			if auditedJS(f) && testscope.Classify(f, rules) != testscope.Test {
				files = append(files, f)
			}
		}
		sort.Strings(files)
		for _, f := range files {
			src, c := r.source(f).src, r.source(f).text()
			code := c.code
			for _, at := range dynamicLoad.in(r.texts, code) {
				open := at[1] - 1
				site := r.texts.site(f, src, at[4])
				end, ok := c.closeOf(open)
				if !ok {
					r.woLoaded[""] = append(r.woLoaded[""], woPlace{site: site})
					break
				}
				args := splitTopLevel(code[open+1 : end])
				if len(args) == 0 {
					continue
				}
				target := ""
				spec, ok := stringLiteral(src, open+1+strings.Index(code[open+1:end], strings.TrimSpace(args[0])), strings.TrimSpace(args[0]))
				if ok && r.modules != nil {
					resolved := r.modules.Resolve(f, spec)
					if resolved.Package() || resolved.File == "" && r.declaredPackage(spec) {
						continue
					}
					if r.runsNoCode(resolved.File, spec) {
						woTag("AX-N1")
						continue
					}
					target = resolved.File
				}
				if r.jsonLoad(src[open+1:end]) || importsNoValue(c, at[4], end+1) {
					continue
				}
				unsafe, _ := r.loadUse(f, src, c, at[4], end+1)
				if c.spent() {
					// Given up: the file stands for the rest of its loads.
					r.texts.giveUp(f)
					r.woLoaded[""] = append(r.woLoaded[""], woPlace{site: f})
					break
				}
				if unsafe == "" {
					// Only read or called.
					continue
				}
				// A load of no known module may be any.
				r.woLoaded[target] = append(r.woLoaded[target], woPlace{site: site, written: unsafe == "written" && target != "", names: loadedNames(c, at[4], end+1)})
			}
		}
	}
	return r.reaching(r.woLoaded, file)
}

// reaching reads, for the default object of file, the places recorded for
// the modules whose exports reach it ("" for a module not known).
func (r *resolver) reaching(places map[string][]woPlace, file string) (bool, []string) {
	written := false
	var out []string
	for module, list := range places {
		if module != "" && module != file && !r.defaultsReached(module)[file] {
			continue
		}
		for _, p := range list {
			if p.names != nil && !r.namesReach(module, p.names, file) {
				continue
			}
			written = written || p.written
			out = append(out, p.site)
		}
	}
	return written, out
}

// importsNoValue reports an `import(m)` that never gives the module: a type
// (`import('m').T`, `typeof import('m')`), which an expression of the same
// text is not either (a promise has no member but then, catch and finally).
func importsNoValue(c *codeText, s, e int) bool {
	code := c.code
	if !strings.HasPrefix(code[s:], "import") {
		return false
	}
	if wordBefore(c.before(s), "typeof") {
		return true
	}
	links, _ := postfixChain(c, e)
	if len(links) == 0 || links[0].kind != '.' {
		return false
	}
	switch links[0].name {
	case "then", "catch", "finally", "":
		return false
	}
	return true
}

// loadedNames are the exports a load [s,e) takes from its module, when
// its text names them: `const { a, b: c } = require(m)` (also after
// `await`), or `require(m).a`. nil is any export.
func loadedNames(c *codeText, s, e int) []string {
	code := c.code
	if links, _ := postfixChain(c, e); len(links) > 0 {
		if strings.HasPrefix(code[s:], "require") && links[0].kind == '.' {
			return []string{links[0].name}
		}
		return nil
	}
	after := strings.TrimLeft(code[e:], " \t")
	if after != "" && !strings.ContainsRune(";,\r\n", rune(after[0])) {
		return nil
	}
	if next := strings.TrimLeft(after, " \t\r\n"); next != "" && !strings.HasPrefix(next, ";") && !strings.HasPrefix(next, ",") && !isIdentifierByte(next[0]) {
		return nil
	}
	head := c.before(s)
	if wordBefore(head, "await") {
		head = strings.TrimRight(strings.TrimSuffix(head, "await"), " \t\r\n")
	}
	head, ok := strings.CutSuffix(head, "=")
	if !ok {
		return nil
	}
	head = strings.TrimRight(head, " \t\r\n")
	if !strings.HasSuffix(head, "}") {
		return nil
	}
	open, ok := c.openOf(len(head) - 1)
	if !ok {
		return nil
	}
	before := c.before(open)
	if !wordBefore(before, "const") && !wordBefore(before, "let") && !wordBefore(before, "var") {
		return nil
	}
	bound, ok := patternBindings(code[open+1 : len(head)-1])
	if !ok {
		return nil
	}
	out := []string{}
	for name := range bound {
		out = append(out, name)
	}
	return out
}

// namesReach reports whether one of the names, taken from module, may be or
// hold the default object of file. An object stored in another export is a
// place of its own (wrapperObjectWritten, dynamicallyLoaded). For a module
// not known, the names are those any module hands the object out under.
func (r *resolver) namesReach(module string, names []string, file string) bool {
	if module == "" {
		handed := r.handedNames(file)
		for _, name := range names {
			if name == "default" || handed[name] {
				return true
			}
		}
		return false
	}
	for _, name := range names {
		if r.nameReaches(module, name, file) {
			return true
		}
	}
	return false
}

func (r *resolver) nameReaches(module, name, file string) bool {
	b := r.modules.Export(module, name)
	switch {
	case name == "default" || b.Ambiguous || b.File == "" && !b.External:
		return true
	case b.External:
		return false
	case b.Namespace:
		return b.File == file || r.defaultsReached(b.File)[file]
	}
	return b.Name == "@default" && b.File == file
}

// handedNames are the names some module exports the default object of file
// under.
func (r *resolver) handedNames(file string) map[string]bool {
	if out, ok := r.woHanded[file]; ok {
		return out
	}
	out := map[string]bool{}
	for module := range r.files {
		if module != file && !r.defaultsReached(module)[file] {
			continue
		}
		for _, name := range r.exportNames(module) {
			if !out[name] && r.nameReaches(module, name, file) {
				out[name] = true
			}
		}
	}
	if r.woHanded == nil {
		r.woHanded = map[string]map[string]bool{}
	}
	r.woHanded[file] = out
	return out
}

// jsonTemplate is one template literal whose substitutions are names or
// member reads and whose text ends in ".json".
var jsonTemplate = regexp.MustCompile("^`(?:[^`\\\\$]|\\$\\{\\s*[A-Za-z_$][\\w$]*(?:\\s*\\.\\s*[A-Za-z_$][\\w$]*)*\\s*\\})*\\.json`$")

// jsonLoad reports whether the argument of a dynamic load names a JSON file
// whatever its substitutions are (`./locales/${lang}.json`): it loads data,
// never a module exporting an object of the repository. A scanned module
// named X.json.js refuses, since a loader may append the extension.
func (r *resolver) jsonLoad(arg string) bool {
	if !jsonTemplate.MatchString(strings.TrimSpace(arg)) {
		return false
	}
	for file := range r.sources {
		if strings.HasSuffix(strings.TrimSuffix(file, path.Ext(file)), ".json") {
			return false
		}
	}
	return true
}

// stringLiteral reads a masked argument as one string literal (quoted,
// without substitutions) from the source at offset.
func stringLiteral(src string, offset int, masked string) (string, bool) {
	if len(masked) < 2 || offset < 0 || offset+len(masked) > len(src) {
		return "", false
	}
	q := masked[0]
	if q != '\'' && q != '"' && q != '`' || masked[len(masked)-1] != q {
		return "", false
	}
	text := src[offset+1 : offset+len(masked)-1]
	if q == '`' && strings.Contains(text, "${") || strings.ContainsAny(text, "\\\n") {
		return "", false
	}
	return text, true
}

// defaultsReached returns the modules whose anonymous default object a
// name of module exports hands out: directly, through export clauses, a
// namespace or `export *`.
func (r *resolver) defaultsReached(module string) map[string]bool {
	if out, ok := r.woReached[module]; ok {
		return out
	}
	out := map[string]bool{}
	seen := map[string]bool{}
	var visit func(m string)
	visit = func(m string) {
		f, ok := r.files[m]
		if !ok || seen[m] {
			return
		}
		seen[m] = true
		for _, name := range r.exportNames(m) {
			b := r.modules.Export(m, name)
			switch {
			case b.File == "" || b.External:
			case b.Namespace:
				out[b.File] = true
				visit(b.File)
			case b.Name == "@default":
				out[b.File] = true
			}
		}
		for _, c := range f.ExportClauses {
			if c.Module == "" {
				continue
			}
			// An export the resolver does not read (a `default` specifier
			// of a JavaScript file) hands out what its module does.
			if res := r.modules.Resolve(m, c.Module); res.File != "" && (c.Star || c.Name == "default" || c.Name == "") {
				if c.Name == "default" {
					out[res.File] = true
				}
				visit(res.File)
			}
		}
	}
	visit(module)
	if r.woReached == nil {
		r.woReached = map[string]map[string]bool{}
	}
	r.woReached[module] = out
	return out
}

// reassignedModuleBinding reports a write of the module-level name.
func reassignedModuleBinding(d *facts.RouteFacts, name string) bool {
	if len(d.URLScopes) == 0 {
		return false
	}
	b, ok := d.URLScopes[0].Bindings[name]
	return ok && b.Evaluation != nil && (b.Evaluation.Reassigned || b.Evaluation.Mutated)
}

// wrapperObjectWritten applies row WO-R2: a production module importing
// the default object of file, or a namespace that hands it out,
// member-writes it (row CP-8's writes), which it reports, or passes it on,
// stores or aliases it (an escape other than a member call), whose import
// it returns as a place not followed (row AX-U1).
// Test-scope importers do not count: their spies and stubs run in the test
// process, which the application's module graph does not load.
func (r *resolver) wrapperObjectWritten(file string, rules testscope.Rules) (bool, []string) {
	if r.woWritten == nil {
		r.woWritten = map[string][]woPlace{}
		importers := make([]string, 0, len(r.files))
		for importer := range r.files {
			importers = append(importers, importer)
		}
		sort.Strings(importers)
		for _, importer := range importers {
			f := r.files[importer]
			if f.Routes == nil || len(f.Routes.URLScopes) == 0 || testscope.Classify(importer, rules) == testscope.Test {
				continue
			}
			var statements []importStatement
			bindings := f.Routes.URLScopes[0].Bindings
			for _, local := range sortedKeys(bindings) {
				b := bindings[local]
				if b.Module == "" || !b.MemberWritten && !b.EscapedBeyondCall {
					continue
				}
				if statements == nil {
					statements = r.source(importer).imports()
				}
				if _, _, typeOnly := importStatementOf(statements, local); typeOnly {
					continue
				}
				t := r.modules.ImportBinding(importer, b.Module, b.Export, "")
				if t.External {
					continue
				}
				place := func(target string, written bool) {
					p := woPlace{site: r.importedEscape(importer, local, statements), written: written}
					if t.File == "" && b.Export != "" && b.Export != "*" {
						p.names = []string{b.Export}
					}
					r.woWritten[target] = append(r.woWritten[target], p)
				}
				switch {
				case t.File != "" && t.Name == "@default":
					place(t.File, b.MemberWritten)
				case t.File != "" && t.Namespace:
					place(t.File, b.MemberWritten)
				case t.File == "":
					// The name is not resolved: it may be any default object
					// its module hands out, or, for a module not found, any.
					res := r.modules.Resolve(importer, b.Module)
					if res.Package() || res.File == "" && r.declaredPackage(b.Module) || r.runsNoCode(res.File, b.Module) {
						continue
					}
					place(res.File, b.MemberWritten && res.File != "")
				}
			}
		}
	}
	return r.reaching(r.woWritten, file)
}

// importStatementOf returns the static import (or require binding) of file
// that binds the local name, and whether every one that does imports types
// only (erased: such a file loads nothing by it).
func importStatementOf(statements []importStatement, name string) (importStatement, bool, bool) {
	typeOnly := false
	for _, st := range statements {
		if _, ok := st.bindings[name]; !ok || st.reexport {
			continue
		}
		if !st.typeOnly {
			return st, true, false
		}
		typeOnly = true
	}
	return importStatement{}, false, typeOnly
}

// importedEscape is the place where file writes the imported local name or
// lets it escape, or its import statement when no place is found.
func (r *resolver) importedEscape(file, name string, statements []importStatement) string {
	src := r.source(file).src
	st, found, _ := importStatementOf(statements, name)
	at := 0
	if found {
		at = st.start
	}
	if !auditedJS(file) {
		return siteAt(file, src, at)
	}
	var skip [][2]int
	for _, s := range statements {
		skip = append(skip, [2]int{s.start, s.end})
	}
	f := newFollower(r.source(file).text(), false, skip)
	f.file, f.scripts, f.syntax = file, src, r.syntaxes()
	f.add(name, false)
	if f.run(); f.gaveUp {
		r.texts.giveUp(file)
		return file
	}
	if f.escape != "" {
		at = f.escapeAt
	}
	return siteAt(file, src, at)
}

// wrapperObjectTransport applies rows WO-R3 and WO-R4 to the wrapper a
// WO-1 call reaches: an axios wrapper is refused when the axios
// audit (axios_audit.go) refuses its object, or admits a defaults.baseURL write.
func (r *resolver) wrapperObjectTransport(w wrapper) bool {
	if w.request.library != "axios" {
		return true
	}
	a := r.axiosReadingOf(w.request.object)
	if a.refused {
		woTag(a.row)
		return false
	}
	if a.baseWrite {
		woTag("WO-R4")
		return false
	}
	return true
}

var (
	regexStart   = regexp.MustCompile(`[(,=:\[!&|?{};]\s*/[^/*]`)
	identifierAt = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
)

// functionParts splits an inline arrow or function expression into its
// first parameter's name and its body text.
func functionParts(fn string) (string, string, bool) {
	s := strings.TrimSpace(fn)
	s = strings.TrimSpace(strings.TrimPrefix(s, "async"))
	if strings.HasPrefix(s, "function") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "function"))
		s = strings.TrimSpace(strings.TrimLeft(s, "*"))
		if name := leadingName(s); name != "" {
			s = strings.TrimSpace(s[len(name):])
		}
		if !strings.HasPrefix(s, "(") {
			return "", "", false
		}
		end, ok := matchingParen(s, 0)
		if !ok {
			return "", "", false
		}
		params := splitTopLevel(s[1:end])
		if len(params) != 1 {
			return "", "", false
		}
		p := leadingName(strings.TrimSpace(params[0]))
		rest := strings.TrimSpace(s[end+1:])
		if strings.HasPrefix(rest, ":") {
			// A return type annotation before the body.
			rest = skipReturnType(rest)
		}
		if p == "" || !strings.HasPrefix(rest, "{") {
			return "", "", false
		}
		return p, rest, true
	}
	var p, rest string
	if strings.HasPrefix(s, "(") {
		end, ok := matchingParen(s, 0)
		if !ok {
			return "", "", false
		}
		params := splitTopLevel(s[1:end])
		if len(params) != 1 {
			return "", "", false
		}
		p = leadingName(strings.TrimSpace(params[0]))
		rest = strings.TrimSpace(s[end+1:])
		if strings.HasPrefix(rest, ":") {
			k := strings.Index(rest, "=>")
			if k < 0 {
				return "", "", false
			}
			rest = rest[k:]
		}
	} else {
		p = leadingName(s)
		rest = strings.TrimSpace(s[len(p):])
	}
	if p == "" || !strings.HasPrefix(rest, "=>") {
		return "", "", false
	}
	return p, strings.TrimSpace(rest[2:]), true
}

// skipReturnType skips `: T` before a function body: T has no `=` or `;`,
// and an object type `{ … }` is skipped when another brace follows it.
func skipReturnType(rest string) string {
	open := strings.IndexByte(rest, '{')
	if open < 0 || strings.ContainsAny(rest[:open], "=;") {
		return rest
	}
	if end, ok := matchingParen(rest, open); ok {
		if after := strings.TrimSpace(rest[end+1:]); strings.HasPrefix(after, "{") {
			return after
		}
	}
	return rest[open:]
}

// splitTopLevel splits text at commas outside brackets, strings and
// template literals.
func splitTopLevel(s string) []string {
	var out []string
	level, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\'', '"', '`':
			j, ok := skipString(s, i)
			if !ok {
				return nil
			}
			i = j
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
		case ',':
			if level == 0 {
				out = append(out, s[last:i])
				last = i + 1
			}
		}
	}
	if strings.TrimSpace(s[last:]) != "" {
		out = append(out, s[last:])
	}
	return out
}

// matchingParen returns the index of the bracket closing the one at open
// ('(', '[' or '{'), skipping strings and template literals.
func matchingParen(s string, open int) (int, bool) {
	left := stringSteps(s)
	return matchingParenIn(s, open, &left)
}

// stringSteps bounds the walks over the strings of a text: a template inside
// a template that nothing closes is walked once per level.
func stringSteps(s string) int { return 64*len(s) + 4096 }

func matchingParenIn(s string, open int, left *int) (int, bool) {
	level := 0
	for i := open; i < len(s); i++ {
		if *left--; *left < 0 {
			return 0, false
		}
		switch c := s[i]; c {
		case '\'', '"', '`':
			j, ok := skipStringIn(s, i, left)
			if !ok {
				return 0, false
			}
			i = j
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
			if level == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// skipString returns the index of the quote closing the string or
// template literal starting at i (template substitutions included).
func skipString(s string, i int) (int, bool) {
	left := stringSteps(s)
	return skipStringIn(s, i, &left)
}

func skipStringIn(s string, i int, left *int) (int, bool) {
	quote := s[i]
	for j := i + 1; j < len(s); j++ {
		if *left--; *left < 0 {
			return 0, false
		}
		switch s[j] {
		case '\\':
			j++
		case quote:
			return j, true
		case '\n':
			if quote != '`' {
				return 0, false
			}
		case '$':
			if quote == '`' && j+1 < len(s) && s[j+1] == '{' {
				end, ok := matchingParenIn(s, j+1, left)
				if !ok {
					return 0, false
				}
				j = end
			}
		}
	}
	return 0, false
}

// stripComments blanks // and /* */ comments outside strings and
// template literals, keeping offsets; false when the text's strings nest too
// deeply to be read.
func stripComments(s string) (string, bool) {
	reading("strip", s)
	b := []byte(s)
	left := stringSteps(s)
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '\'', '"', '`':
			if j, ok := skipStringIn(s, i, &left); ok {
				i = j
			}
			if left < 0 {
				return "", false
			}
		case '/':
			if i+1 < len(b) && b[i+1] == '/' {
				for i < len(b) && b[i] != '\n' {
					b[i] = ' '
					i++
				}
			} else if i+1 < len(b) && b[i+1] == '*' {
				end := strings.Index(s[i+2:], "*/")
				stop := len(b)
				if end >= 0 {
					stop = i + 2 + end + 2
				}
				for ; i < stop; i++ {
					if b[i] != '\n' {
						b[i] = ' '
					}
				}
				i--
			}
		}
	}
	return string(b), true
}

func isIdentifierByte(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
