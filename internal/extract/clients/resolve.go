// Package clients recognizes source-backed HTTP calls and rebuilds route links.
package clients

import (
	"fmt"
	pathpkg "path"
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

type expr = facts.RouteExpr
type object struct {
	kind, key, file, name string
	scope                 int
	base                  *expr
	returns               []expr
	// options are a got or ky instance's options, in chain order (rows
	// OB-TS1, OB-TS2).
	options []nodeOptions
	// absoluteAppended marks an axios instance created with
	// allowAbsoluteUrls (TA-08).
	absoluteAppended bool
}
type resolver struct {
	// nextEnv is the Next.js public env table (rows NE-1 to NE-D).
	nextEnv *nextEnvState
	// sources are the retained sources (package.json files give the ky
	// version, row OB-TS2).
	sources           map[string][]byte
	heyClients        map[string]*heyClient
	angularBases      map[string]angularBase
	angularTouches    bool
	angularOpaque     bool
	overrides         map[string]bool
	overrideLocations map[string][]contract.Evidence
	files             map[string]facts.Facts
	modules           *typescript.ModuleResolver
	defaults          map[string][]baseAssignment
	memo              map[string]memoValue
	// ambient holds the build-time constants of the repository: names
	// declared only by `declare const NAME: string` in declaration files
	// (built on first use; docs/extract/clients.md "Build-time constant
	// bases").
	ambient map[string]bool
	// importing is what other modules do with a module's bindings. Built on
	// first use (indexImporters).
	importing *importerIndex
	// woRules, woWritten, woReached, woUnread, woFunctions and woLoaded serve the
	// wrapper object rows (wrapper_objects.go): the test-scope rules, the
	// places of production importers that write a module's default object
	// or pass it on, the default objects each module hands out, the places
	// a WO-1 call rests on by site, the modules whose default object passes
	// the whole-object check, and the places of loads by import() or
	// require(), "" for a module not known (built on first use).
	woRules   testscope.Rules
	woWritten map[string][]woPlace
	woReached map[string]map[string]bool
	woHanded  map[string]map[string]bool
	// syntax and loadReadings are the readings of value_tree.go.
	syntax *syntaxCache
	// texts are the masked texts and import statements of the files read so
	// far (source_texts.go).
	texts *sourceTexts
	// effects are the requests of Effect's HTTP client.
	effects map[string]EffectRequest
	// unparsed are the files whose text no reading of whole files looks at,
	// since the indexer did not parse them; parsed keeps parsedSources.
	unparsed map[string]bool
	parsed   map[string][]byte
	// doubleNames are the scripts' names without their extension that end in
	// another one (module_kinds.go).
	doubleNames  map[string]bool
	loadReadings map[string]loadReading
	woUnread     map[string]unreadPlaces
	woFunctions  map[string]bool
	woLoaded     map[string][]woPlace
	// loadBuilds are the workspace build outputs the check of dynamic
	// loads reads as their sources where it refuses without them (row
	// AX-B1); loadBuilt the resolver state of that second check.
	loadBuilds []typescript.BuildUse
	loadBuilt  *resolver
	// axios is the repository-wide axios audit (axios_audit.go), built on
	// first use; defaultsWriteEnds holds, by file, the offsets just past
	// the receiver of each recorded defaults.baseURL write on an axios
	// object, which the audit admits.
	axios              *axiosAudit
	axiosBuilt         *axiosAudit
	axiosReadings      map[string]axiosReading
	defaultsWriteEnds  map[string]map[int]bool
	collectingDefaults bool
	// methodsWritten holds the axios objects (objectKey) whose request
	// members a production statement writes (row AX-G2).
	methodsWritten map[string]bool
	// resolveProxy holds, by component file, the JS/TS file whose imports
	// resolve as the component's (row AX-T1); scriptDirs a production
	// JS/TS file of each directory. Built on first use.
	resolveProxy map[string]string
	scriptDirs   map[string]string
	// packageDeps and packageNames are the dependencies and the names of
	// the scanned package.json files (declaredPackage).
	packageDeps, packageNames map[string]bool
	// classIndex relates the class declarations (class_fields.go), built on
	// first use.
	classIndex *classIndex
	// classArguments, handedClasses and components serve client_classes.go.
	classArguments map[parameterKey][]classValue
	// What constructor parameters and the fields that read them are.
	parameterObjects map[parameterKey]object
	parameterClasses map[parameterKey]classRef
	optionParameters map[optionKey][]optionStep
	fieldTexts       map[classMember]textValue
	fieldBases       map[classMember]baseValues
	parameterBases   map[parameterKey]baseValues
	parameterTexts   map[parameterKey]textValue
	// callOptions are the options of the calls read, by site and key;
	// importedNames the names files give the exports of a module.
	callOptions   map[string][]optionStep
	importedNames map[[2]string][]importedName
	// handedPaths are the arguments of method calls that hold a path.
	handedPaths map[handedPath]bool
	// classTargets are the functions and methods calls run, by site;
	// targetWrites and handedOptions serve client_options.go.
	classTargets  map[string]string
	targetWrites  map[string][]keyWrite
	handedOptions map[[2]string]bool
	handedClasses map[classRef]bool
	// writtenEntries, callsAt and objectBytes serve object_uses.go.
	writtenEntries map[string]bool
	callsAt        map[string]map[[2]int]int
	objectBytes    int
	// createExported serves axios_create.go, by package directory.
	createExported map[string]bool
	components     []string
	escaped        map[string][]escapedImport
	// swrApplications are the SWR providers by package directory,
	// namesSWRConfig the files whose text names one (swr_provider.go).
	swrApplications map[string]swrApplication
	namesSWRConfig  map[string]bool
	// constants are the values bundler configurations define
	// (build_constants.go), pages the repository's HTML pages
	// (page_base.go), both built on first use.
	constants map[string][]constantDefinition
	pages     *pageIndex
	pageCache map[string]pageAnswer
	workers   map[string]bool
	// interceptors are the readings of interceptor_effects.go, by place.
	interceptors map[string]interceptorReading
	// treeBytes and matchSteps count the work of rows IW-1 to IW-U.
	treeBytes, matchSteps int
	functionNodes         map[[2]string]definedFunction
	// importedBy, importers, entryFiles and removes serve module_reach.go.
	importedBy map[string][]string
	importers  map[string]map[string]bool
	entryFiles []string
	removes    *bool
	// baseMemo, manifests and applications serve base_values.go.
	baseMemo     map[string]baseValues
	manifests    map[string]bool
	applications *applications
	// settingFiles and settingPaths serve base_names.go.
	settingFiles []string
	settings     map[[2]string]settingFacts
	removedPaths map[string]string
}

// ambientConstant reports whether name is a build-time constant: a global
// `declare const name: string` in a scanned declaration file, with no
// value definition anywhere in the repository (facts.RouteFacts
// GlobalDefinitions). Its value comes from outside the source, typically a
// bundler define, so it can only be an unresolved base.
func (r *resolver) ambientConstant(name string) bool {
	if r.ambient == nil {
		r.ambient = map[string]bool{}
		defined := map[string]bool{}
		for _, f := range r.files {
			if f.Routes == nil {
				continue
			}
			for _, n := range f.Routes.AmbientStrings {
				r.ambient[n] = true
			}
			for _, n := range f.Routes.GlobalDefinitions {
				defined[n] = true
			}
		}
		for n := range defined {
			delete(r.ambient, n)
		}
	}
	return r.ambient[name]
}

// autoImport returns the declaration file and module of the generated
// auto-import declaration that binds name for a module in file (row UP-41,
// facts.RouteFacts AutoImports): the declaration file's directory must
// hold file, and exactly one such declaration may bind the name. A
// declaration file never uses one.
func (r *resolver) autoImport(file, name string) (string, string, bool) {
	if strings.HasSuffix(file, ".d.ts") || strings.HasSuffix(file, ".d.mts") || strings.HasSuffix(file, ".d.cts") {
		return "", "", false
	}
	declaration, module, count := "", "", 0
	for path, f := range r.files {
		if f.Routes == nil {
			continue
		}
		dir := pathpkg.Dir(path)
		if dir != "." && !strings.HasPrefix(file, dir+"/") {
			continue
		}
		for _, a := range f.Routes.AutoImports {
			if a.Name == name {
				declaration, module = path, a.Module
				count++
			}
		}
	}
	return declaration, module, count == 1
}

type baseAssignment struct {
	value, kind, expression string
	// source is the expression, when one is known.
	source *baseSource
}

func (r *resolver) freeze(file string, scope int, e expr) expr {
	if s, ok := r.literal(file, scope, e, nil); ok {
		return expr{Kind: "literal", Name: s, Text: e.Text}
	}
	e.SetParts(append([]expr(nil), e.Parts()...))
	for i := range e.Parts() {
		e.Parts()[i] = r.freeze(file, scope, e.Parts()[i])
	}
	return e
}

func (r *resolver) binding(file string, scope int, name string) (facts.RouteBinding, int, bool) {
	d := r.files[file].Routes
	if d != nil {
		for scope >= 0 && scope < len(d.Scopes) {
			if b, ok := d.Scopes[scope].Bindings[name]; ok {
				return b, scope, true
			}
			scope = d.Scopes[scope].Parent
		}
	}
	return facts.RouteBinding{}, 0, false
}

func (r *resolver) imported(b typescript.ExportBinding, depth int, seen resolving) object {
	if b.Ambiguous {
		return object{}
	}
	if b.External {
		return object{kind: "external", file: b.File, name: defaultExport(b.File, b.Name)}
	}
	if b.Namespace {
		return object{kind: "namespace", file: b.File}
	}
	if b.File != "" && b.Name != "" {
		return r.resolve(b.File, 0, expr{Kind: "identifier", Name: b.Name}, depth, seen)
	}
	return object{}
}

// resolving are the expressions being resolved, to stop at a circle.
type resolving map[resolved]bool

type resolved struct {
	file       string
	scope      int
	kind, name string
	offset     int
}

func (r *resolver) resolve(file string, scope int, e expr, depth int, seen resolving) object {
	if seen == nil {
		seen = resolving{}
	}
	key := resolved{file, scope, e.Kind, e.Name, int(e.Offset)}
	if seen[key] {
		return object{}
	}
	seen[key] = true
	defer delete(seen, key)
	switch e.Kind {
	case "identifier":
		b, at, ok := r.binding(file, scope, e.Name)
		if !ok {
			return object{}
		}
		if b.Module != "" {
			return r.imported(r.modules.ImportBinding(file, b.Module, b.Export, ""), depth, seen)
		}
		if at == 0 && r.heyClients[file+"#"+e.Name] != nil {
			return object{kind: "hey-api", key: file + "#" + e.Name, file: file, name: e.Name}
		}
		if b.Value.Kind == "function" {
			return object{kind: "function", file: file, scope: b.ReturnScope, returns: b.Returns}
		}
		if b.Value.Kind == "parameter" {
			// Row KC-2: a constructor parameter.
			if k, ok := r.parameterAt(file, at, e.Name); ok {
				return r.parameterObject(k)
			}
			return object{}
		}
		return r.resolve(file, at, b.Value, depth, seen)
	case "member_expression":
		if e.Object == nil {
			return object{}
		}
		v := r.resolve(file, scope, *e.Object, depth, seen)
		if v.kind == "namespace" {
			return r.imported(r.modules.Export(v.file, e.Name), depth, seen)
		}
		if v.kind == "external" {
			if v.name == "*" {
				v.name = e.Name
			} else {
				v.name = defaultExport(v.file, v.name+"."+e.Name)
			}
			return v
		}
		if v.kind == "" {
			// Row KC-1: a field of a class.
			if v, ok := r.memberValue(file, scope, e, 0); ok {
				if out := r.resolve(v.file, v.scope, v.value, depth, seen); isAxios(out) {
					classTag("KC-1")
					return out
				}
			}
		}
	case "call_expression":
		if e.Object == nil {
			return object{}
		}
		if e.Object.Kind == "identifier" && e.Object.Name == "require" && len(e.Args) == 1 && e.Args[0].Kind == "literal" {
			if _, _, shadow := r.binding(file, scope, "require"); !shadow {
				return r.imported(r.modules.ImportBinding(file, e.Args[0].Name, "default", ""), depth, seen)
			}
		}
		callee := *e.Object
		if v, ok := r.nodeInstance(file, scope, e, depth, seen); ok {
			return v
		}
		created := object{}
		if callee.Kind == "member_expression" && callee.Name == "create" && callee.Object != nil {
			created = r.resolve(file, scope, *callee.Object, depth, seen)
		}
		if r.importedCreate(file, scope, callee) {
			// `import { create } from 'axios'` is axios.create (row KC-6).
			created, callee = object{kind: "external", file: "axios", name: "default"}, expr{Kind: "member_expression", Name: "create", Object: &expr{Kind: "identifier", Name: "axios", Text: "axios"}}
		}
		if v := created; v.kind != "" {
			if isAxios(v) {
				parent := v
				v = object{kind: "axios", key: fmt.Sprintf("%s:%d", file, e.Offset), file: file, scope: scope}
				own := false
				if len(e.Args) > 0 {
					// Row KC-6: the options in place, by a name or spread.
					if e.Args[0].Kind != "object" || e.Args[0].Spread() {
						classTag("KC-6")
					}
					base, _, known := lastOption(filled(r.options(file, scope, e.Args[0], "baseURL", 0)))
					if !known {
						v.base, own = &expr{Kind: "dynamic", Text: "baseURL"}, true
					} else if base != nil {
						v.base, v.file, v.scope, own = &base.value, base.file, base.scope, true
					}
					if absolute, _, known := lastOption(r.options(file, scope, e.Args[0], "allowAbsoluteUrls", 0)); known && absolute != nil {
						// An absolute URL may then be appended to the base
						// (TA-08): absolute URLs of the instance are not read.
						v.absoluteAppended = true
					}
				}
				if parent.kind == "axios" && !own {
					// An instance made from another takes its settings, a
					// base written to its defaults included.
					if _, written := r.defaults[parent.key]; written || r.collectingDefaults {
						v.base = &expr{Kind: "dynamic", Text: compact(callee.Object.Text) + ".defaults.baseURL"}
					} else if parent.base != nil {
						v.base, v.file, v.scope = parent.base, parent.file, parent.scope
					}
					v.absoluteAppended = v.absoluteAppended || parent.absoluteAppended
				}
				return v
			}
		}
		if v, ok := r.assignedInstance(file, scope, e, depth, seen); ok {
			return v
		}
		v := r.resolve(file, scope, callee, depth, seen)
		if v.kind == "function" && depth == 0 && len(v.returns) > 0 {
			var result object
			for i, e := range v.returns {
				next := r.resolve(v.file, v.scope, e, depth+1, seen)
				if !isAxios(next) || i > 0 && next.key != result.key {
					return object{}
				}
				result = next
			}
			return result
		}
	}
	return object{}
}

// defaultExport is the name of an export without the second "default" of
// require("axios").default: axios, got, ky and node-fetch give their default
// export under this name too (axios: module.exports.default = axios).
func defaultExport(library, name string) string {
	switch library {
	case "axios", libraryGot, libraryKy, libraryNodeFetch:
		if rest, ok := strings.CutPrefix(name, "default.default"); ok && (rest == "" || rest[0] == '.') {
			return "default" + rest
		}
	}
	return name
}

func isAxios(v object) bool {
	return v.kind == "axios" || v.kind == "external" && v.file == "axios" && v.name == "default"
}
func objectKey(v object) string {
	if v.kind == "external" {
		return "axios:default"
	}
	return v.key
}
func property(e expr, name string) (expr, bool) {
	if e.Kind != "object" {
		return expr{}, false
	}
	v, ok := e.Properties()[name]
	return v, ok
}

// literal follows only module-level constant literals through the shared resolver.
func (r *resolver) literal(file string, scope int, e expr, seen map[string]bool) (string, bool) {
	if e.Kind == "literal" {
		return e.Name, true
	}
	if seen == nil {
		seen = map[string]bool{}
	}
	key := fmt.Sprintf("%s:%d:%s:%s", file, scope, e.Kind, e.Name)
	if seen[key] {
		return "", false
	}
	seen[key] = true
	defer delete(seen, key)
	if e.Kind == "identifier" {
		b, at, ok := r.binding(file, scope, e.Name)
		if !ok {
			// Row BV-1: a build-time constant the bundler defines.
			if r.ambientConstant(e.Name) {
				return r.buildConstant(file, e.Name)
			}
			return "", false
		}
		if at == 0 && b.ModuleConst && b.Value.Kind == "" && b.Module == "" && len(b.Returns) == 0 {
			return r.buildConstant(file, e.Name)
		}
		if b.Module != "" {
			return r.importLiteral(r.modules.ImportBinding(file, b.Module, b.Export, ""), seen)
		}
		if at == 0 && b.Constant && b.Value.Kind == "literal" {
			return b.Value.Name, true
		}
	}
	if e.Kind == "member_expression" && e.Object != nil && e.Object.Kind == "identifier" {
		b, _, ok := r.binding(file, scope, e.Object.Name)
		if ok && b.Module != "" {
			return r.importLiteral(r.modules.ImportBinding(file, b.Module, b.Export, e.Name), seen)
		}
	}
	return "", false
}
func (r *resolver) importLiteral(b typescript.ExportBinding, seen map[string]bool) (string, bool) {
	if b.External || b.Ambiguous || b.Namespace || b.File == "" {
		return "", false
	}
	return r.literal(b.File, 0, expr{Kind: "identifier", Name: b.Name}, seen)
}

func envMember(e expr) bool {
	if e.Kind == pageSettingKind {
		// Row ES-2: a value from outside the code, as an environment member.
		return true
	}
	if e.Kind != "member_expression" || e.Object == nil {
		return false
	}
	s := compact(e.Text)
	if strings.HasPrefix(s, "import.meta.env.") || strings.HasPrefix(s, "process.env.") {
		return true
	}
	return e.Object.Kind == "member_expression" && e.Object.Name == "env" && e.Object.Object != nil && (e.Object.Object.Kind == "identifier" && e.Object.Object.Name == "process" || e.Object.Object.Kind == "meta_property" && compact(e.Object.Object.Text) == "import.meta")
}
func envBase(e expr) bool {
	if e.Kind == "environment_base" {
		return true
	}
	if envMember(e) {
		return true
	}
	if e.Kind == "binary_expression" && (e.Operator() == "??" || e.Operator() == "||") && len(e.Parts()) == 2 && envMember(e.Parts()[0]) && e.Parts()[1].Kind == "literal" {
		if !loopbackOrEmptyFallback(e.Parts()[1].Name) {
			// Row CP-5: with an external or other fallback the request
			// may leave for another server.
			precisionTag("CP-5")
			return false
		}
		return true
	}
	if e.Kind == "binary_expression" && (e.Operator() == "??" || e.Operator() == "||") && len(e.Parts()) == 2 {
		// Row EB-2: a chain of environment members ending in a fallback.
		return envChain(e)
	}
	if e.Kind == "call_expression" {
		// Row EB-3: a trailing slash removed from such a base.
		return envReplace(e)
	}
	return false
}
func (r *resolver) baseShaped(file string, scope int, e expr) bool {
	if envBase(e) {
		return true
	}
	if e.Kind != "identifier" {
		return false
	}
	b, at, ok := r.binding(file, scope, e.Name)
	if !ok {
		// An unbound name is a base only as a build-time constant.
		return r.ambientConstant(e.Name)
	}
	if b.Module != "" {
		v := r.modules.ImportBinding(file, b.Module, b.Export, "")
		if v.External || v.Ambiguous || v.File == "" {
			return false
		}
		b, at, ok = r.binding(v.File, 0, v.Name)
		file, e.Name = v.File, v.Name
	}
	if ok && at == 0 && b.ModuleConst {
		if envBase(b.Value) {
			return true
		}
		// Rich client syntax has already removed transparent assertions.
		v, _, found, _ := newEvaluation(r).binding(evaluationContext{file: file}, e.Name)
		return found && v.Evaluation != nil && envBase(v.Evaluation.Value)
	}
	return false
}

// compact preserves literal text while removing trivia from template substitutions too.
func compact(s string) string {
	chars := []rune(s)
	var out strings.Builder
	at := 0
	var code func(bool)
	var literal func(rune)
	literal = func(quote rune) {
		out.WriteRune(quote)
		at++
		for at < len(chars) {
			c := chars[at]
			out.WriteRune(c)
			at++
			if c == '\\' && at < len(chars) {
				out.WriteRune(chars[at])
				at++
				continue
			}
			if c == quote {
				return
			}
			if quote == '`' && c == '$' && at < len(chars) && chars[at] == '{' {
				out.WriteRune('{')
				at++
				code(true)
			}
		}
	}
	code = func(substitution bool) {
		depth := 0
		for at < len(chars) {
			c := chars[at]
			if c == '\'' || c == '"' || c == '`' {
				literal(c)
				continue
			}
			if c == '/' && at+1 < len(chars) && chars[at+1] == '/' {
				for at < len(chars) && chars[at] != '\n' {
					at++
				}
				continue
			}
			if c == '/' && at+1 < len(chars) && chars[at+1] == '*' {
				at += 2
				for at+1 < len(chars) && !(chars[at] == '*' && chars[at+1] == '/') {
					at++
				}
				if at+1 < len(chars) {
					at += 2
				}
				continue
			}
			at++
			if c == '{' {
				depth++
			}
			if c == '}' {
				if substitution && depth == 0 {
					out.WriteRune(c)
					return
				}
				depth--
			}
			if !unicode.IsSpace(c) {
				out.WriteRune(c)
			}
		}
	}
	code(false)
	return out.String()
}
