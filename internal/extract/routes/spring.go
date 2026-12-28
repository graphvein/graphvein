package routes

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/javabuild"
	"github.com/graphvein/graphvein/internal/lang/besteffort"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Annotated Spring MVC controllers become HTTP route nodes (ADR 0118).
// The rows named in the comments (SM-*) are those of
// docs/contract/claims/spring-mvc.md; a mapping no row reads is listed
// with its reason, never guessed.

// SpringFramework is the framework attribute of the routes.
const SpringFramework = "spring"

const (
	springWeb        = "org.springframework.web.bind.annotation."
	springController = "org.springframework.stereotype.Controller"
	springBoot       = "org.springframework.boot.autoconfigure.SpringBootApplication"
)

// springVerbs are the methods of the mapping annotations (SM-M1).
var springVerbs = map[string]string{springWeb + "GetMapping": "GET", springWeb + "PostMapping": "POST", springWeb + "PutMapping": "PUT",
	springWeb + "DeleteMapping": "DELETE", springWeb + "PatchMapping": "PATCH"}

// springRequestMethods are the constants of RequestMethod.
var springRequestMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE"}

// springKnown are the annotations and types an on-demand import of a
// Spring package can give (row SM-A1): the names the rows ask about.
var springKnown = map[string][]string{
	"org.springframework.web.bind.annotation":               {"RequestMapping", "GetMapping", "PostMapping", "PutMapping", "DeleteMapping", "PatchMapping", "RestController", "ResponseBody", "ResponseStatus", "RequestMethod"},
	"org.springframework.stereotype":                        {"Controller"},
	"org.springframework.http":                              {"ResponseEntity", "HttpEntity", "HttpHeaders", "ProblemDetail"},
	"org.springframework.ui":                                {"Model", "ModelMap"},
	"org.springframework.web":                               {"ErrorResponse"},
	"org.springframework.web.servlet":                       {"ModelAndView", "View"},
	"org.springframework.web.servlet.view":                  {"RedirectView", "AbstractView", "InternalResourceView", "JstlView", "AbstractUrlBasedView"},
	"org.springframework.web.context.request.async":         {"DeferredResult", "WebAsyncTask"},
	"org.springframework.web.servlet.mvc.method.annotation": {"SseEmitter", "ResponseBodyEmitter", "StreamingResponseBody"},
	"java.util.concurrent":                                  {"Callable", "CompletableFuture", "CompletionStage"},
	"java.io":                                               {"OutputStream", "Writer", "PrintWriter"},
	"javax.servlet.http":                                    {"HttpServletResponse", "HttpServlet"},
	"jakarta.servlet.http":                                  {"HttpServletResponse", "HttpServlet"},
	"javax.servlet":                                         {"ServletResponse", "GenericServlet"},
	"jakarta.servlet":                                       {"ServletResponse", "GenericServlet"},
	"javax.servlet.annotation":                              {"WebServlet"},
	"jakarta.servlet.annotation":                            {"WebServlet"},
	"reactor.core.publisher":                                {"Mono", "Flux"},
	"org.springframework.context.annotation":                {"Profile", "Conditional", "ComponentScan", "ComponentScans", "PropertySource"},
	"org.springframework.boot.autoconfigure":                {"SpringBootApplication"},
	"org.springframework.boot.autoconfigure.condition":      {"ConditionalOnProperty", "ConditionalOnBean", "ConditionalOnMissingBean", "ConditionalOnClass", "ConditionalOnExpression", "ConditionalOnWebApplication", "ConditionalOnBooleanProperty"},
	"org.springframework.cloud.openfeign":                   {"FeignClient"},
	"org.springframework.web.service.annotation":            {"HttpExchange"},
}

// springPathEntry is one stored path of a Spring route.
type springPathEntry struct {
	Template      string          `json:"template"`
	TrailingSlash bool            `json:"trailing_slash,omitempty"`
	Optional      bool            `json:"optional,omitempty"`
	Conditional   bool            `json:"conditional"`
	Resolution    string          `json:"resolution"`
	Scope         testscope.Scope `json:"scope,omitempty"`
	Assumptions   []string        `json:"assumptions,omitempty"`
	// Texts are the assumptions' texts that name something of this path
	// (SM-V1, SM-V7), by id.
	Texts map[string]string `json:"assumption_texts,omitempty"`
	// VariablePatterns are the regular expressions of the path variables
	// that have one, by name; Wildcards the names standing for a `*`
	// segment (row SM-P3).
	VariablePatterns map[string]string `json:"variable_patterns,omitempty"`
	Wildcards        []string          `json:"wildcards,omitempty"`
}

// springType is one declared type with its file.
type springType struct {
	file, pkg string
	*facts.JavaType
}

func (t *springType) fqn() string { return facts.Join(t.pkg, t.Path) }

type springLinker struct {
	files       map[string]facts.Facts
	sources     map[string][]byte
	rules       testscope.Rules
	builds      *javabuild.Model
	types       map[string][]*springType
	hidden      []besteffort.Hider
	configs     map[string]*springModuleConfig
	extra       map[string][]springExtra // property files code adds, by module
	mentions    []springMention
	services    springServices
	moduleDirs  []string
	runtime     map[string][]string
	decided     map[string]springApplication
	apps        []springApp
	hooks       []springHook
	diagnostics []contract.Diagnostic
	nodes       []contract.Node
	edges       []contract.Edge
	repeats     map[string]int
	keywords    map[string]*regexp.Regexp
	shapes      *springShapes
	login       *springLogin
	// What leadsTo follows: the main types by simple name, their subtypes,
	// the text of each file without comments and the answers given.
	byName, subtypes map[string][]*springType
	plain            map[string][]byte
	reached          map[string]bool
	packages         map[string]bool
}

// newJavaTypes holds the declared types of the files that were read, for
// name resolution (row SM-A1).
func newJavaTypes(files map[string]facts.Facts, sources map[string][]byte, rules testscope.Rules) (*springLinker, []*springType) {
	l := &springLinker{files: files, sources: sources, rules: rules, types: map[string][]*springType{}, configs: map[string]*springModuleConfig{}, extra: map[string][]springExtra{}, runtime: map[string][]string{}, decided: map[string]springApplication{},
		repeats: map[string]int{}, keywords: map[string]*regexp.Regexp{}}
	var all []*springType
	for _, file := range facts.Paths(files) {
		f := files[file]
		if !f.Java.Valid() || !f.BestEffort.Valid() || f.BestEffort.Refused {
			continue // SM-F1
		}
		for i := range f.Java.Types {
			t := &springType{file: file, pkg: f.BestEffort.Package, JavaType: &f.Java.Types[i]}
			l.types[t.fqn()] = append(l.types[t.fqn()], t)
			all = append(all, t)
		}
	}
	l.hidden = besteffort.Hidden(files)
	if len(all) > 0 {
		l.builds = javabuild.Read(sources)
	}
	return l, all
}

// LinkSpring builds the routes of the repository's annotated Spring MVC
// controllers, their containment and exposes_route edges, and the
// diagnostics that name every mapping no row reads. deployment are the
// identity pass's nodes: which Compose service gets which environment.
func LinkSpring(files map[string]facts.Facts, sources map[string][]byte, deployment []contract.Node, depth int, scopeRules ...testscope.Rules) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	l, all := newJavaTypes(files, sources, selectedRules(scopeRules))
	l.unreadFiles()
	if len(all) == 0 {
		return nil, nil, l.diagnostics
	}
	for _, file := range facts.Paths(files) {
		if f := files[file]; f.Java.Valid() && f.BestEffort.Valid() && len(f.Java.Hooks) > 0 && l.scope(file) != testscope.Test {
			l.hooks = append(l.hooks, springHook{dir: l.moduleDir(file), pkg: f.BestEffort.Package, file: file, hooks: f.Java.Hooks})
		}
	}
	for _, t := range all {
		l.propertySources(t)
		if app, ok := l.readApp(t); ok && l.scope(t.file) != testscope.Test {
			l.apps = append(l.apps, app)
		}
	}
	dirs := map[string]bool{}
	for _, m := range l.builds.Modules {
		dirs[m.Dir] = true
	}
	for _, t := range all {
		dirs[l.moduleDir(t.file)] = true
	}
	for d := range dirs {
		l.moduleDirs = append(l.moduleDirs, d)
	}
	sort.Strings(l.moduleDirs)
	l.services = readSpringServices(deployment)
	l.mentions = springMentions(sources, l.rules)
	for _, h := range l.hooks {
		for _, hook := range h.hooks {
			if name, ok := strings.CutPrefix(hook.Name, "property "); ok {
				key := springSettingOf(name)
				l.mentions = append(l.mentions, springMention{file: h.file, line: hook.Line, kind: springSettingNames[key], key: key, value: hook.Value, text: hook.Value})
			} else if hook.Name == "profiles" {
				l.mentions = append(l.mentions, springMention{file: h.file, line: hook.Line, kind: mentionProfiles, key: "spring.profiles.active", value: hook.Value, text: hook.Value, literal: hook.Value != "" && !strings.Contains(hook.Value, "?")})
			}
		}
	}
	l.shapes = newSpringShapes(l, depth)
	l.login = newSpringLogin(l, all)
	for _, t := range all {
		l.safeType(t)
	}
	sort.SliceStable(l.diagnostics, func(i, j int) bool { return l.diagnostics[i].File < l.diagnostics[j].File })
	return l.nodes, l.edges, l.diagnostics
}

var springMappingText = regexp.MustCompile(`@(?:[A-Za-z0-9_.]+\.)?(?:Get|Post|Put|Delete|Patch|Request)Mapping\b`)

// unreadFiles names each Java file that was not read and whose text holds a
// mapping annotation (row SM-F1).
func (l *springLinker) unreadFiles() {
	for _, h := range l.hidden {
		text := l.sources[h.File]
		found := springMappingText.FindAllIndex(text, -1)
		if len(found) == 0 {
			continue
		}
		springTag("SM-F1")
		line := 1 + bytes.Count(text[:found[0][0]], []byte("\n"))
		column := found[0][0] - 1 - bytes.LastIndexByte(text[:found[0][0]], '\n')
		span := contract.Span{StartLine: line, StartColumn: column, EndLine: line, EndColumn: column + found[0][1] - found[0][0]}
		l.diagnose(h.File, codeRegistrationUnread, "info", fmt.Sprintf("%d mapping annotation%s (this file has a syntax error, so its routes are not read)", len(found), springPlural(len(found))), span)
	}
}

func (l *springLinker) scope(file string) testscope.Scope { return testscope.Classify(file, l.rules) }

// safeType reads one type; a failure is a warning on its file and never
// stops the others.
func (l *springLinker) safeType(t *springType) {
	defer func() {
		if v := recover(); v != nil {
			l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: t.file, Severity: "warning", Code: "spring_routes_failed", Message: fmt.Sprintf("%s: Spring routes of %s failed: %v", t.file, t.Path, v)})
		}
	}()
	l.readType(t)
}

func (l *springLinker) diagnose(file, code, severity, expression string, span contract.Span) {
	l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: severity, Code: code,
		Message: fmt.Sprintf("%s at %d:%d-%d:%d", expression, span.StartLine, span.StartColumn, span.EndLine, span.EndColumn)})
}

func (l *springLinker) unread(t *springType, what, reason string, span contract.Span) {
	l.diagnose(t.file, codeRegistrationUnread, "info", what+" ("+reason+")", span)
}

// name resolution (row SM-A1)

// javaName is a resolved type name: its fully qualified name, and the
// declaration when the repository holds exactly one.
type javaName struct {
	fqn  string
	typ  *springType
	how  string
	many bool
	// hidden is a file that does not parse and may declare the name.
	hidden string
}

// importsOf returns the import directives of a file.
func (l *springLinker) importsOf(file string) []facts.BestEffortImport {
	return l.files[file].BestEffort.Imports
}

// declared looks a fully qualified name up for a use in file: one
// declaration, or, when several modules declare the name, the one of the
// file's own module.
func (l *springLinker) declared(file, fqn string) (javaName, bool) {
	list := l.types[fqn]
	if len(list) > 1 {
		dir := l.moduleDir(file)
		var near []*springType
		for _, t := range list {
			if l.moduleDir(t.file) == dir {
				near = append(near, t)
			}
		}
		if len(near) != 1 {
			return javaName{fqn: fqn, how: "repository", many: true}, true
		}
		list = near
	}
	if len(list) == 0 {
		return javaName{}, false
	}
	return javaName{fqn: fqn, typ: list[0], how: "repository"}, true
}

// annotation resolves an annotation name written on a declaration of t
// and reports the way through the hook.
func (l *springLinker) annotation(t *springType, name string) javaName {
	r := l.resolve(t, name)
	if r.how != "" {
		springTag("SM-A1/" + r.how)
	}
	return r
}

// resolve finds the type a name written inside t denotes, in the order of
// JLS 6.4.1: a member type of the enclosing types, a type of the file, a
// single-type import, a type of the package, an on-demand import.
func (l *springLinker) resolve(t *springType, name string) javaName {
	head, rest, dotted := strings.Cut(name, ".")
	found := l.simple(t, head)
	if !dotted {
		return found
	}
	if found.fqn != "" {
		full := found.fqn + "." + rest
		if d, ok := l.declared(t.file, full); ok {
			return d
		}
		return javaName{fqn: full, how: found.how}
	}
	if d, ok := l.declared(t.file, name); ok {
		return d
	}
	// A name that starts with a lower-case letter is taken for a package.
	if head != "" && head[0] >= 'a' && head[0] <= 'z' {
		return javaName{fqn: name, how: "qualified"}
	}
	return javaName{}
}

// mayDeclare reports whether the text of a file that was not read can
// declare a type: it holds the name after a type keyword, in comments and
// strings too, or a Unicode escape, which could spell one.
func (l *springLinker) mayDeclare(file, name string) bool {
	text, ok := l.sources[file]
	if !ok || bytes.Contains(text, []byte(`\u`)) {
		return true
	}
	re := l.keywords[name]
	if re == nil {
		re = regexp.MustCompile(`\b(?:class|interface|enum|record)\s+(?:/\*(?s:.*?)\*/\s*)?` + regexp.QuoteMeta(name) + `\b`)
		l.keywords[name] = re
	}
	return re.Match(text)
}

func (l *springLinker) simple(t *springType, name string) javaName {
	for owner := t.Path; ; {
		if d, ok := l.declared(t.file, facts.Join(facts.Join(t.pkg, owner), name)); ok {
			return d
		}
		if owner == "" {
			break
		}
		if owner == name || strings.HasSuffix(owner, "."+name) {
			if d, ok := l.declared(t.file, facts.Join(t.pkg, owner)); ok {
				return d
			}
		}
		i := strings.LastIndexByte(owner, '.')
		if i < 0 {
			i = 0
		}
		owner = owner[:i]
		if owner == "" {
			// Types of this file come before imports; types of the other
			// files of the package after them.
			for _, own := range l.types[facts.Join(t.pkg, name)] {
				if own.file == t.file {
					return javaName{fqn: own.fqn(), typ: own, how: "repository"}
				}
			}
			break
		}
	}
	imports := l.importsOf(t.file)
	for _, imp := range imports {
		if !imp.Static && !imp.Star && strings.HasSuffix(imp.Name, "."+name) {
			if d, ok := l.declared(t.file, imp.Name); ok {
				return d
			}
			return javaName{fqn: imp.Name, how: "import"}
		}
	}
	if d, ok := l.declared(t.file, facts.Join(t.pkg, name)); ok {
		return d
	}
	for _, file := range besteffort.Hiding(l.hidden, facts.Join(t.pkg, name), false, false) {
		if l.mayDeclare(file, name) {
			return javaName{hidden: file}
		}
	}
	var out []javaName
	for _, imp := range imports {
		if imp.Static || !imp.Star {
			continue
		}
		if d, ok := l.declared(t.file, imp.Name+"."+name); ok {
			out = append(out, d)
		} else if slices.Contains(springKnown[imp.Name], name) || slices.Contains(springShapeKnown[imp.Name], name) {
			out = append(out, javaName{fqn: imp.Name + "." + name, how: "star"})
		}
	}
	if len(out) == 1 {
		return out[0]
	}
	return javaName{}
}

// constant expressions (row SM-K1)

// text evaluates a compile-time constant string: literals, + , ?: and
// constant fields of the repository. constant is set when a field was read.
func (l *springLinker) text(t *springType, e facts.JavaExpr, depth int) (value string, constant, ok bool) {
	kind, value, constant := l.constant(t, e, depth)
	return value, constant, kind == facts.JavaString
}

// constant evaluates a constant expression to a value of one kind (string,
// int, char or bool), "" when it is not read. Arithmetic on numbers is not
// evaluated.
func (l *springLinker) constant(t *springType, e facts.JavaExpr, depth int) (kind, value string, constant bool) {
	if depth > 16 {
		return "", "", false
	}
	switch e.Kind {
	case facts.JavaString, facts.JavaInt, facts.JavaChar, facts.JavaBool:
		return e.Kind, e.Text, false
	case facts.JavaConcat:
		for i, item := range e.Items {
			k, v, c := l.constant(t, item, depth+1)
			if k == "" || i > 0 && kind != facts.JavaString && k != facts.JavaString {
				return "", "", false
			}
			constant = constant || c
			value += v
			if i == 0 {
				kind = k
			} else {
				kind = facts.JavaString
			}
		}
		return kind, value, constant
	case facts.JavaChoice:
		k, v, c := l.constant(t, e.Items[0], depth+1)
		if k != facts.JavaBool {
			return "", "", false
		}
		pick, other := e.Items[1], e.Items[2]
		if v == "false" {
			pick, other = other, pick
		}
		kind, value, constant = l.constant(t, pick, depth+1)
		if k, _, _ := l.constant(t, other, depth+1); k != kind {
			return "", "", false
		}
		return kind, value, constant || c
	case facts.JavaName:
		owner, field, ok := l.field(t, e.Text)
		if !ok {
			return "", "", false
		}
		kind, value, _ = l.constant(owner, field.Value, depth+1)
		// A field's type converts its value (a char printed as a number).
		want := map[string]string{"String": facts.JavaString, "char": facts.JavaChar, "boolean": facts.JavaBool}[field.Type]
		if want == "" {
			want = facts.JavaInt
		}
		if kind != want {
			return "", "", false
		}
		return kind, value, true
	}
	return "", "", false
}

// field finds the constant field a name denotes: a field of the enclosing
// types, a static import, or a member of a type of the repository.
func (l *springLinker) field(t *springType, name string) (*springType, facts.JavaConstant, bool) {
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		owner := l.resolve(t, name[:i])
		if owner.typ == nil {
			return nil, facts.JavaConstant{}, false
		}
		at, value, state := l.member(owner.typ, name[i+1:], 0)
		return at, value, state == memberFound
	}
	for owner := t.Path; owner != ""; {
		if d, ok := l.declared(t.file, facts.Join(t.pkg, owner)); ok && d.typ != nil {
			switch at, value, state := l.member(d.typ, name, 0); state {
			case memberFound:
				return at, value, true
			case memberUnknown:
				return nil, facts.JavaConstant{}, false
			}
		}
		i := strings.LastIndexByte(owner, '.')
		if i < 0 {
			break
		}
		owner = owner[:i]
	}
	var hit *springType
	var value facts.JavaConstant
	for _, star := range []bool{false, true} {
		for _, imp := range l.importsOf(t.file) {
			typ := imp.Name
			if !imp.Static || imp.Star != star {
				continue
			}
			if !star {
				i := strings.LastIndexByte(typ, '.')
				if i < 0 || typ[i+1:] != name {
					continue
				}
				typ = typ[:i]
			}
			d, ok := l.declared(t.file, typ)
			if !ok || d.typ == nil {
				if !star {
					return nil, facts.JavaConstant{}, false
				}
				continue
			}
			at, v, state := l.member(d.typ, name, 0)
			if state == memberFound {
				if hit != nil && hit != at {
					return nil, facts.JavaConstant{}, false
				}
				hit, value = at, v
			}
		}
		if hit != nil {
			return hit, value, true
		}
	}
	return nil, facts.JavaConstant{}, false
}

const (
	memberAbsent = iota
	memberFound
	memberUnknown
)

// member looks a field up in a type, then in its supertypes; unknown when
// a supertype outside the repository may declare it.
func (l *springLinker) member(t *springType, name string, depth int) (*springType, facts.JavaConstant, int) {
	for _, c := range t.Constants {
		if c.Name == name {
			return t, c, memberFound
		}
	}
	if slices.Contains(t.Fields, name) || depth > 8 {
		return nil, facts.JavaConstant{}, memberUnknown
	}
	state := memberAbsent
	var at *springType
	var value facts.JavaConstant
	for _, super := range t.Supers {
		s := l.resolve(t, super)
		if s.typ == nil {
			if !springPlainSupertype(s.fqn) {
				state = memberUnknown
			}
			continue
		}
		found, v, inner := l.member(s.typ, name, depth+1)
		switch {
		case inner == memberFound && (at == nil || at == found):
			at, value = found, v
		case inner != memberAbsent:
			state = memberUnknown
		}
	}
	if state == memberUnknown {
		return nil, facts.JavaConstant{}, memberUnknown
	}
	if at != nil {
		return at, value, memberFound
	}
	return nil, facts.JavaConstant{}, memberAbsent
}

// springPlainSupertype reports a supertype outside the repository that
// declares no request mapping: the JDK's, and Spring's except the types
// that are controllers themselves.
func springPlainSupertype(fqn string) bool {
	for _, p := range []string{"java.", "javax.", "jakarta.", "org.springframework.web.", "org.springframework.context.", "org.springframework.beans.", "org.springframework.core.", "org.springframework.http."} {
		if strings.HasPrefix(fqn, p) {
			return true
		}
	}
	return false
}

// mapping is one resolved mapping annotation.
type springMapping struct {
	annotation facts.JavaAnnotation
	fqn        string
	methods    []string // nil: none written
	paths      []springPath
	attributes map[string]any
	conditions bool // params or headers
	methodText string
	methodOK   bool
	pathsText  string // set when the paths cannot be listed at all
}

// springPath is one element of a mapping's path list.
type springPath struct {
	text     string // the evaluated path, or the source when it is not read
	constant bool
	ok       bool
}

func springExprText(e facts.JavaExpr) string {
	switch e.Kind {
	case facts.JavaString:
		return fmt.Sprintf("%q", e.Text)
	case facts.JavaConcat, facts.JavaArray:
		parts := make([]string, len(e.Items))
		for i, item := range e.Items {
			parts[i] = springExprText(item)
		}
		if e.Kind == facts.JavaArray {
			return "{" + strings.Join(parts, ", ") + "}"
		}
		return strings.Join(parts, " + ")
	}
	if e.Kind == facts.JavaChoice && len(e.Items) == 3 {
		return springExprText(e.Items[0]) + " ? " + springExprText(e.Items[1]) + " : " + springExprText(e.Items[2])
	}
	if e.Kind == facts.JavaChar {
		return "'" + e.Text + "'"
	}
	return e.Text
}

func springItems(e facts.JavaExpr) []facts.JavaExpr {
	if e.Kind == facts.JavaArray {
		return e.Items
	}
	return []facts.JavaExpr{e}
}

// springSource is an annotation as written, shortened to its name and
// arguments.
func springSource(a facts.JavaAnnotation) string {
	if len(a.Args) == 0 {
		return "@" + a.Name
	}
	parts := make([]string, 0, len(a.Args))
	for _, arg := range a.Args {
		text := springExprText(arg.Value)
		if len(a.Args) > 1 || arg.Name != "value" {
			text = arg.Name + " = " + text
		}
		parts = append(parts, text)
	}
	return "@" + a.Name + "(" + strings.Join(parts, ", ") + ")"
}

// mapping reads a mapping annotation (rows SM-M1, SM-M2, SM-P1, SM-X3).
func (l *springLinker) mapping(t *springType, a facts.JavaAnnotation, fqn string) springMapping {
	m := springMapping{annotation: a, fqn: fqn, methodOK: true, attributes: map[string]any{}}
	if verb, ok := springVerbs[fqn]; ok {
		m.methods = []string{verb}
	}
	seen := 0
	for _, arg := range a.Args {
		switch arg.Name {
		case "value", "path":
			items := springItems(arg.Value)
			if len(items) == 0 {
				continue // an empty array maps no path, as leaving it out
			}
			seen++
			if seen > 1 {
				// Spring refuses value and path with different values.
				m.pathsText = springSource(a)
				continue
			}
			for _, item := range items {
				text, constant, ok := l.text(t, item, 0)
				if !ok {
					text = springExprText(item)
				} else if constant {
					springTag("SM-K1/constant")
				} else {
					springTag("SM-K1/literal")
				}
				m.paths = append(m.paths, springPath{text, constant, ok})
			}
			springTag("SM-P1")
		case "method":
			for _, item := range springItems(arg.Value) {
				verb, ok := l.requestMethod(t, item)
				if !ok {
					m.methodOK, m.methodText = false, springExprText(arg.Value)
					break
				}
				if !slices.Contains(m.methods, verb) {
					m.methods = append(m.methods, verb)
				}
			}
		case "params", "headers", "consumes", "produces", "name", "version":
			var list []string
			for _, item := range springItems(arg.Value) {
				if v, _, ok := l.text(t, item, 0); ok {
					list = append(list, v)
				} else {
					list = append(list, springExprText(item))
				}
			}
			if len(list) > 0 && arg.Name != "name" {
				springTag("SM-X3")
				m.attributes[arg.Name] = list
				m.conditions = m.conditions || arg.Name == "params" || arg.Name == "headers" || arg.Name == "version"
			}
		}
	}
	return m
}

func (l *springLinker) requestMethod(t *springType, e facts.JavaExpr) (string, bool) {
	if e.Kind != facts.JavaName {
		return "", false
	}
	const enum = springWeb + "RequestMethod"
	i := strings.LastIndexByte(e.Text, '.')
	verb := e.Text[i+1:]
	if !slices.Contains(springRequestMethods, verb) {
		return "", false
	}
	if i > 0 {
		return verb, l.resolve(t, e.Text[:i]).fqn == enum
	}
	for _, imp := range l.importsOf(t.file) {
		if imp.Static && (imp.Star && imp.Name == enum || !imp.Star && imp.Name == enum+"."+verb) {
			return verb, true
		}
	}
	return "", false
}

// isMapping reports the fully qualified names of the mapping annotations.
func springIsMapping(fqn string) bool {
	return fqn == springWeb+"RequestMapping" || springVerbs[fqn] != ""
}

// composed says what a repository annotation type carries through its own
// annotations: a mapping, a controller stereotype or a condition.
type springComposed struct{ mapping, controller, conditional bool }

func (l *springLinker) composed(t *springType, seen map[string]bool) (out springComposed) {
	if t.Kind != "annotation" || seen[t.fqn()] {
		return out
	}
	seen[t.fqn()] = true
	for _, a := range t.Annotations {
		r := l.resolve(t, a.Name)
		out.mapping = out.mapping || springIsMapping(r.fqn)
		out.controller = out.controller || r.fqn == springController || r.fqn == springWeb+"RestController"
		out.conditional = out.conditional || springConditional(r.fqn)
		if r.typ != nil {
			inner := l.composed(r.typ, seen)
			out.mapping, out.controller, out.conditional = out.mapping || inner.mapping, out.controller || inner.controller, out.conditional || inner.conditional
		}
	}
	return out
}

func springConditional(fqn string) bool {
	return fqn == "org.springframework.context.annotation.Profile" || fqn == "org.springframework.context.annotation.Conditional" ||
		strings.HasPrefix(fqn, "org.springframework.boot.autoconfigure.condition.ConditionalOn") || strings.HasPrefix(fqn, "org.springframework.cloud.") && strings.Contains(fqn, ".ConditionalOn")
}

// class is what the annotations of a type say.
type springClass struct {
	rest, controller, responseBody, conditional bool
	client                                      bool // a Feign client or an HTTP interface
	status                                      bool // @ResponseStatus
	mapping                                     *springMapping
	composed                                    *facts.JavaAnnotation
}

func (l *springLinker) class(t *springType) springClass {
	var c springClass
	for _, a := range t.Annotations {
		r := l.annotation(t, a.Name)
		switch {
		case r.fqn == springWeb+"RestController":
			c.rest = true
		case r.fqn == springController:
			c.controller = true
		case r.fqn == springWeb+"ResponseBody":
			c.responseBody = true
		case r.fqn == springWeb+"ResponseStatus":
			c.status = true
		case r.fqn == springWeb+"RequestMapping":
			m := l.mapping(t, a, r.fqn)
			c.mapping = &m
		case r.fqn == "org.springframework.cloud.openfeign.FeignClient" || r.fqn == "org.springframework.web.service.annotation.HttpExchange" || strings.HasSuffix(r.fqn, ".FeignClient"):
			c.client = true
		case springConditional(r.fqn):
			c.conditional = true
		case r.typ != nil:
			in := l.composed(r.typ, map[string]bool{})
			c.conditional = c.conditional || in.conditional
			if in.mapping || in.controller {
				at := a
				c.composed = &at
			}
		}
	}
	return c
}

// readType reads one type's mappings (rows SM-C*, SM-R*).
func (l *springLinker) readType(t *springType) {
	if t.Kind == "annotation" {
		return
	}
	var mapped []springHandler
	for i := range t.Methods {
		m := &t.Methods[i]
		h := springHandler{method: m}
		for _, a := range m.Annotations {
			r := l.annotation(t, a.Name)
			switch {
			case springIsMapping(r.fqn):
				h.mappings = append(h.mappings, l.mapping(t, a, r.fqn))
			case r.fqn == springWeb+"ResponseBody":
				h.responseBody = true
			case r.fqn == springWeb+"ResponseStatus":
				h.status = true
			case r.typ != nil && l.composed(r.typ, map[string]bool{}).mapping:
				at := a
				h.composed = &at
			}
		}
		if len(h.mappings) > 0 || h.composed != nil {
			mapped = append(mapped, h)
		}
	}
	c := l.class(t)
	l.hiddenAnnotation(t)
	controller := c.rest || c.controller
	if !controller && c.composed == nil && len(mapped) == 0 {
		return
	}
	if c.client {
		return // a client interface: its mappings are requests it sends
	}
	if t.Kind == "interface" {
		l.refuseAll(t, mapped, "SM-R1", "the route is defined on an interface; Graphvein doesn't read which class serves it")
		return
	}
	if c.composed != nil {
		springTag("SM-R4")
		l.unread(t, springSource(*c.composed)+" "+t.Path, "the repository's own annotation makes this class a controller; Graphvein doesn't read routes defined that way", c.composed.Span)
		return
	}
	if t.Abstract {
		l.refuseAll(t, mapped, "SM-R2/abstract", "the route is defined on an abstract class; Graphvein doesn't read which controllers inherit it")
		return
	}
	if !controller {
		l.refuseAll(t, mapped, "SM-R2/plain", "the class has neither @RestController nor @Controller, so Graphvein doesn't read it as a controller")
		return
	}
	if t.Inner {
		l.refuseAll(t, mapped, "SM-R2/inner", "Spring doesn't register a controller that is a non-static inner class")
		return
	}
	prefix := l.classPrefix(t, c, len(mapped))
	for _, h := range mapped {
		answer, why := l.answers(t, c, h)
		if h.composed != nil {
			springTag("SM-R4")
			l.unread(t, springSource(*h.composed)+" "+h.method.Name, "the route is defined through the repository's own annotation, which Graphvein doesn't read", h.composed.Span)
		}
		for i := range h.mappings {
			if i > 0 {
				// Spring reads one mapping annotation of a method.
				l.unread(t, springSource(h.mappings[i].annotation)+" "+h.method.Name, "the method has more than one mapping annotation, and Spring uses only one of them", h.mappings[i].annotation.Span)
				continue
			}
			if answer != springAPI {
				l.unread(t, springSource(h.mappings[i].annotation)+" "+h.method.Name, why, h.mappings[i].annotation.Span)
				continue
			}
			l.route(t, c, prefix, h, h.mappings[i])
		}
	}
}

// hiddenAnnotation lists a type that uses a Spring annotation by a name a
// file that does not parse may declare: it is then not known to be
// Spring's.
func (l *springLinker) hiddenAnnotation(t *springType) {
	list := append([]facts.JavaAnnotation(nil), t.Annotations...)
	for _, m := range t.Methods {
		list = append(list, m.Annotations...)
	}
	for _, a := range list {
		r := l.resolve(t, a.Name)
		if r.hidden == "" || !slices.Contains(springKnown["org.springframework.web.bind.annotation"], a.Name) && a.Name != "Controller" {
			continue
		}
		springTag("SM-A1/hidden")
		l.unread(t, "@"+a.Name+" "+t.Path, r.hidden+" has a syntax error and may define this annotation, so the routes of this class that use it are not read", a.Span)
		return
	}
}

// What a mapped method answers with (rows SM-C1, SM-C2, SM-R5, SM-R9).
const (
	springAPI = iota
	springPage
	springNotKnown
)

// springBodies are the return types Spring writes to the response itself
// on any controller; springAsync wrap another return type.
var (
	springBodies = []string{"org.springframework.http.ResponseEntity", "org.springframework.http.HttpEntity", "org.springframework.http.HttpHeaders", "org.springframework.http.ProblemDetail",
		"org.springframework.web.ErrorResponse", "org.springframework.web.servlet.mvc.method.annotation.SseEmitter", "org.springframework.web.servlet.mvc.method.annotation.ResponseBodyEmitter",
		"org.springframework.web.servlet.mvc.method.annotation.StreamingResponseBody"}
	springAsync = []string{"java.util.concurrent.Callable", "java.util.concurrent.CompletableFuture", "java.util.concurrent.CompletionStage",
		"org.springframework.web.context.request.async.DeferredResult", "org.springframework.web.context.request.async.WebAsyncTask", "reactor.core.publisher.Mono"}
	springViews = []string{"org.springframework.web.servlet.ModelAndView", "org.springframework.web.servlet.View", "org.springframework.web.servlet.view.RedirectView"}
	// springModels are taken as a model on any controller, before the
	// response body is considered.
	springModels = []string{"org.springframework.ui.Model", "org.springframework.ui.ModelMap"}
	// springWriters are the parameter types a method writes the response
	// through itself.
	springWriters = []string{"javax.servlet.http.HttpServletResponse", "jakarta.servlet.http.HttpServletResponse", "javax.servlet.ServletResponse", "jakarta.servlet.ServletResponse",
		"java.io.OutputStream", "java.io.Writer"}
)

// returns is the known type a return type is or extends, "" when none.
func (l *springLinker) returns(t *springType, name string, depth int) string {
	if name == "" || depth > 8 {
		return ""
	}
	r := l.resolve(t, name)
	if strings.HasPrefix(r.fqn, "org.springframework.web.servlet.view.") && strings.HasSuffix(r.fqn, "View") {
		return "org.springframework.web.servlet.View" // Spring's own views
	}
	for _, list := range [][]string{springBodies, springAsync, springViews, springModels} {
		if slices.Contains(list, r.fqn) {
			return r.fqn
		}
	}
	if r.typ != nil {
		for _, super := range r.typ.Supers {
			if known := l.returns(r.typ, super, depth+1); known != "" {
				return known
			}
		}
	}
	return ""
}

// inheritsBody reports a @ResponseBody on a supertype, which Spring reads as
// one on the class; open is set when a supertype outside the repository may
// carry one.
func (l *springLinker) inheritsBody(t *springType, depth int) (found, open bool) {
	for _, name := range t.Supers {
		s := l.resolve(t, name)
		if s.typ == nil {
			open = open || !springPlainSupertype(s.fqn)
			continue
		}
		if depth > 8 {
			return false, true
		}
		for _, a := range s.typ.Annotations {
			if fqn := l.resolve(s.typ, a.Name).fqn; fqn == springWeb+"ResponseBody" || fqn == springWeb+"RestController" {
				return true, open
			}
		}
		f, o := l.inheritsBody(s.typ, depth+1)
		if f {
			return true, o
		}
		open = open || o
	}
	return false, open
}

// declaredBody reports a method of a supertype with the name and number of
// parameters of m that carries @ResponseBody, which Spring reads as one on
// m; other says that one with another number of parameters does.
func (l *springLinker) declaredBody(t *springType, m *facts.JavaMethod, depth int) (found, other bool) {
	if depth > 8 {
		return false, true
	}
	for _, name := range t.Supers {
		s := l.resolve(t, name)
		if s.typ == nil {
			continue
		}
		for _, declared := range s.typ.Methods {
			if declared.Name != m.Name {
				continue
			}
			for _, a := range declared.Annotations {
				if l.resolve(s.typ, a.Name).fqn == springWeb+"ResponseBody" {
					if len(declared.Params) == len(m.Params) {
						return true, false
					}
					other = true
				}
			}
		}
		f, o := l.declaredBody(s.typ, m, depth+1)
		if f {
			return true, false
		}
		other = other || o
	}
	return false, other
}

// answers decides whether a mapped method is an API route: from its return
// type first, as Spring's return value handlers do, then from
// @ResponseBody. A page is claimed for a closed list of forms only.
func (l *springLinker) answers(t *springType, c springClass, h springHandler) (int, string) {
	page := func() (int, string) {
		springTag("SM-R5")
		return springPage, "this method returns a web page, not an API response"
	}
	unknown := func() (int, string) {
		springTag("SM-R9")
		return springNotKnown, "the return type " + springReturnText(h.method) + " doesn't show whether this method returns a web page or an API response"
	}
	known := l.returns(t, h.method.Returns, 0)
	switch {
	case slices.Contains(springBodies, known):
		springTag("SM-C2/entity")
		return springAPI, ""
	case slices.Contains(springViews, known):
		return page()
	case slices.Contains(springModels, known):
		return unknown()
	case slices.Contains(springAsync, known) && h.method.ReturnArg != "":
		switch inner := l.returns(t, h.method.ReturnArg, 0); {
		case slices.Contains(springBodies, inner):
			springTag("SM-C2/async")
			return springAPI, ""
		case inner != "":
			return unknown()
		}
	}
	inherited, open, different := false, false, false
	if !c.rest && !c.responseBody && !h.responseBody {
		inherited, open = l.inheritsBody(t, 0)
		if found, other := l.declaredBody(t, h.method, 0); found {
			inherited = true
		} else {
			different = other
		}
	}
	switch {
	case c.rest:
		springTag("SM-C1")
		return springAPI, ""
	case c.responseBody:
		springTag("SM-C2/class")
		return springAPI, ""
	case h.responseBody:
		springTag("SM-C2/method")
		return springAPI, ""
	case inherited:
		springTag("SM-C2/inherited")
		return springAPI, ""
	}
	if h.method.Returns == "void" {
		if c.status || h.status {
			springTag("SM-C2/void")
			return springAPI, ""
		}
		for _, param := range h.method.Params {
			r := l.resolve(t, param)
			if slices.Contains(springWriters, r.fqn) || r.fqn == "java.io.PrintWriter" {
				springTag("SM-C2/void")
				return springAPI, ""
			}
			if r.fqn == "" && !springPlainParameter[param] {
				return unknown()
			}
		}
	}
	if open || different {
		return unknown() // an inherited declaration may carry @ResponseBody
	}
	if h.method.Returns == "void" || h.method.Returns == "String" && l.plainString(t) {
		return page()
	}
	return unknown()
}

// springReturnText is a method's return type as a text shows it.
func springReturnText(m *facts.JavaMethod) string {
	switch {
	case m.Returns == "" || m.Returns == "[]":
		return "of this method"
	case m.ReturnArg != "":
		return m.Returns + "<" + m.ReturnArg + ">"
	}
	return m.Returns
}

// springPlainParameter are the parameter type names of java.lang, which no
// import gives, and the primitive types.
var springPlainParameter = map[string]bool{"String": true, "Integer": true, "Long": true, "Boolean": true, "Object": true, "Double": true, "Short": true, "Character": true,
	"int": true, "long": true, "boolean": true, "double": true, "float": true, "short": true, "char": true, "byte": true}

// plainString reports that String means java.lang.String in t's file.
func (l *springLinker) plainString(t *springType) bool { return l.resolve(t, "String").fqn == "" }

// springHandler is one annotated method.
type springHandler struct {
	method       *facts.JavaMethod
	mappings     []springMapping
	responseBody bool
	status       bool // @ResponseStatus
	composed     *facts.JavaAnnotation
}

func (l *springLinker) refuseAll(t *springType, mapped []springHandler, row, reason string) {
	for _, h := range mapped {
		a := h.composed
		if len(h.mappings) > 0 {
			a = &h.mappings[0].annotation
		}
		springTag(row)
		l.unread(t, springSource(*a)+" "+h.method.Name, reason, a.Span)
	}
}

// springPrefix is what comes before the method-level paths of a
// controller.
type springPrefix struct {
	paths []springPath // the class-level paths; none: ""
	// unknown says why no prefix is known; paths is then empty.
	unknown string
	reason  string // unknown, kept for the routes that store it
	// moved is set when something other than a class-level path that is not
	// read makes the prefix unknown: no path below it is a full one.
	moved     bool
	methods   []string
	anyMethod bool
	// application names the modules whose applications serve the
	// controller, its own module when none is seen to.
	application string
	assumptions []string
	texts       map[string]string
	conditional bool
	conditions  bool
	attributes  map[string]any
	context     string
	webVersion  int
	slashHook   bool
}

// classPrefix reads the class-level mapping and everything else that
// moves the controller's paths (rows SM-P2, SM-P4, SM-P5, SM-X1, SM-X2,
// SM-R3, SM-R8).
func (l *springLinker) classPrefix(t *springType, c springClass, mapped int) springPrefix {
	p := springPrefix{conditional: c.conditional, attributes: map[string]any{}}
	if c.conditional {
		springTag("SM-X1")
	}
	unknown := func(why string, span contract.Span, expression string) {
		springTag("SM-R8")
		p.moved = true
		if p.unknown == "" {
			p.unknown, p.reason = why, why
			l.diagnose(t.file, "route_prefix_unresolved", "info", expression+" ("+why+")", span)
		}
	}
	if m := c.mapping; m != nil {
		p.methods, p.conditions = m.methods, m.conditions
		for k, v := range m.attributes {
			p.attributes[k] = v
		}
		if !m.methodOK {
			p.anyMethod = true
		}
		if m.pathsText != "" {
			unknown("both value and path are set", m.annotation.Span, m.pathsText)
		}
		unreadPath := false
		for _, path := range m.paths {
			if !path.ok || !springPlainPrefix(path.text) {
				unreadPath = true
				continue
			}
			p.paths = append(p.paths, path)
		}
		if unreadPath {
			// One of several class-level paths: the paths below the others
			// are full ones.
			known := len(p.paths) > 0 && !p.moved
			unknown("the path on the class is not a fixed text Graphvein can read", m.annotation.Span, springSource(m.annotation))
			if known {
				p.moved, p.unknown = false, ""
			}
		}
		if len(m.paths) > 0 {
			springTag("SM-P2")
		}
	}
	l.supertypes(t, t, c.mapping != nil, &p, unknown, map[string]bool{t.fqn(): true})
	if t.Overrides > 0 || mapped == 0 {
		l.inheritedUnread(t)
	}
	l.application(t, &p, unknown)
	if p.moved {
		p.paths = nil
	}
	return p
}

// springPlainPrefix reports a class-level path the combine rule (SM-P2)
// covers: no pattern characters and no placeholder.
func springPlainPrefix(text string) bool {
	_, ok := springTemplate(text, false)
	return ok && !strings.Contains(text, "*")
}

// supertypes checks the types a controller extends or implements: Spring
// finds a class-level mapping on them too when the class has none, and
// serves their mapped methods.
func (l *springLinker) supertypes(t, at *springType, own bool, p *springPrefix, unknown func(string, contract.Span, string), seen map[string]bool) {
	for _, name := range at.Supers {
		s := l.resolve(at, name)
		if s.typ == nil {
			if !own && !springPlainSupertype(s.fqn) && !slices.Contains(p.assumptions, AssumeSpringSupertype) {
				p.assume(AssumeSpringSupertype, "")
			}
			continue
		}
		if seen[s.typ.fqn()] {
			continue
		}
		seen[s.typ.fqn()] = true
		in := l.class(s.typ)
		if !own && in.mapping != nil {
			unknown("the class takes its path from "+s.typ.Path+", which Graphvein doesn't follow", t.Span, "class "+t.Path)
		}
		if in.rest || in.controller {
			// A controller that extends a controller serves its mapped
			// methods again, below its own prefix.
			if n := l.mappedMethods(s.typ); n > 0 && !s.typ.Abstract {
				springTag("SM-R3/mappings")
				l.unread(t, "class "+t.Path, fmt.Sprintf("inherits %d route%s from %s, which Graphvein doesn't list for this class", n, springPlural(n), s.typ.Path), t.Span)
			}
		}
		if n := l.mappedMethods(s.typ); n > 0 && in.client {
			springTag("SM-R3/client")
			l.unread(t, "class "+t.Path, fmt.Sprintf("serves %d route%s of the client interface %s, which Graphvein doesn't read", n, springPlural(n), s.typ.Path), t.Span)
		}
		l.supertypes(t, s.typ, own || in.mapping != nil, p, unknown, seen)
	}
}

func springPlural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (l *springLinker) mappedMethods(t *springType) int {
	n := 0
	for _, m := range t.Methods {
		for _, a := range m.Annotations {
			if springIsMapping(l.resolve(t, a.Name).fqn) {
				n++
				break
			}
		}
	}
	return n
}

// inheritedUnread lists a controller that may serve mappings of a
// supertype that is not in the repository (an interface generated at build
// time, say).
func (l *springLinker) inheritedUnread(t *springType) {
	for _, name := range t.Supers {
		if s := l.resolve(t, name); s.typ == nil && !s.many && !springPlainSupertype(s.fqn) {
			springTag("SM-R3/unread")
			l.unread(t, "class "+t.Path, "may inherit routes from "+name+", which isn't in the repository", t.Span)
			return
		}
	}
}

// moduleDir is the directory a source file's module is in: what stands
// before src/main or src/test, else the nearest build file's directory.
func (l *springLinker) moduleDir(file string) string {
	for _, mark := range []string{"src/main/", "src/test/"} {
		if strings.HasPrefix(file, mark) {
			return "."
		}
		if i := strings.LastIndex(file, "/"+mark); i >= 0 {
			return file[:i]
		}
	}
	if m := l.builds.Owner(file); m != nil {
		return m.Dir
	}
	return "."
}

// propertySources collects the files @PropertySource adds.
func (l *springLinker) propertySources(t *springType) {
	if l.scope(t.file) == testscope.Test {
		return
	}
	for _, a := range t.Annotations {
		if l.resolve(t, a.Name).fqn != "org.springframework.context.annotation.PropertySource" {
			continue
		}
		dir := l.moduleDir(t.file)
		for _, arg := range a.Args {
			if arg.Name != "value" {
				continue
			}
			for _, item := range springItems(arg.Value) {
				v, _, ok := l.text(t, item, 0)
				if !ok {
					v = "?"
				}
				l.extra[dir] = append(l.extra[dir], springExtra{t.file, t.pkg, v})
			}
		}
	}
}

func (l *springLinker) config(dir string, modules []string) *springModuleConfig {
	key := dir + "\x00" + strings.Join(modules, "\x00")
	c, ok := l.configs[key]
	if !ok {
		c = readSpringConfig(dir, modules, l.sources)
		l.configs[key] = c
	}
	return c
}

// springHook is a file that moves controller paths or configures slash
// matching in code (rows SM-P5, SM-L2).
type springHook struct {
	dir, pkg string
	file     string
	hooks    []facts.JavaHook
}

// springExtra is a property file a class adds with @PropertySource.
type springExtra struct{ file, pkg, location string }

// springApp is one Spring Boot application class and the packages it
// scans.
type springApp struct {
	*springType
	packages []string
	// partial is set when the scan has filters or a package that is not
	// read: which classes it registers is then not known.
	partial bool
}

// scans reports whether the application's component scan reaches a package.
func (a springApp) scans(pkg string) bool {
	for _, p := range a.packages {
		if p == "" || pkg == p || strings.HasPrefix(pkg, p+".") {
			return true
		}
	}
	return false
}

// readApp reads an application class (row SM-X2): it scans its own
// package, or the packages its scanBasePackages or @ComponentScan writes
// as constants.
func (l *springLinker) readApp(t *springType) (springApp, bool) {
	app := springApp{springType: t}
	found, replaced := false, false
	scan := func(a facts.JavaAnnotation, names ...string) {
		written := false
		var packages []string
		for _, arg := range a.Args {
			if slices.Contains([]string{"value", "basePackages", "basePackageClasses", "scanBasePackages", "scanBasePackageClasses"}, arg.Name) {
				written = true
			}
			if slices.Contains([]string{"basePackageClasses", "scanBasePackageClasses", "excludeFilters", "includeFilters", "useDefaultFilters", "resourcePattern"}, arg.Name) {
				app.partial = true
			}
			if !slices.Contains(names, arg.Name) {
				continue
			}
			for _, item := range springItems(arg.Value) {
				if v, _, ok := l.text(t, item, 0); ok && v != "" && !strings.ContainsAny(v, "*${},; ") {
					packages = append(packages, v)
				} else {
					app.partial = true
				}
			}
		}
		if !written {
			packages = []string{t.pkg}
		}
		app.packages = append(app.packages, packages...)
	}
	for _, a := range t.Annotations {
		switch l.annotation(t, a.Name).fqn {
		case "org.springframework.context.annotation.ComponentScan":
			replaced = true
			scan(a, "value", "basePackages")
		case "org.springframework.context.annotation.ComponentScans":
			replaced, app.partial = true, true
		}
	}
	for _, a := range t.Annotations {
		if l.annotation(t, a.Name).fqn == springBoot {
			found = true
			if !replaced {
				scan(a, "scanBasePackages")
			}
		}
	}
	return app, found
}

// application finds the applications that scan the controller's package
// and what they put before every path (rows SM-X2, SM-P4, SM-P5), and the
// Spring version of the module (row SM-L2).
func (l *springLinker) application(t *springType, p *springPrefix, unknown func(string, contract.Span, string)) {
	dir := l.moduleDir(t.file)
	var own, others []springApp
	for _, app := range l.apps {
		d := l.moduleDir(app.file)
		switch {
		case app.partial || !app.scans(t.pkg):
		case d == dir:
			own = append(own, app)
		case l.builds.DependsOn(d, dir):
			others = append(others, app)
		}
	}
	apps := own
	if len(apps) == 0 {
		apps = others
	}
	dirs := []string{dir}
	registered := len(apps) > 0
	if registered {
		dirs = nil
		for _, app := range apps {
			if d := l.moduleDir(app.file); !slices.Contains(dirs, d) {
				dirs = append(dirs, d)
			}
		}
	}
	span, class := t.Span, "class "+t.Path
	modules := append([]string{dir}, dirs...)
	for _, d := range dirs {
		modules = append(modules, l.runtimeModules(d)...)
	}
	for _, h := range l.hooks {
		// A hook counts when it is in the controller's or its application's
		// module or one of that application's, when the application scans
		// it, or when no application is seen to.
		applies := slices.Contains(modules, h.dir) || slices.ContainsFunc(apps, func(a springApp) bool { return a.scans(h.pkg) }) ||
			!slices.ContainsFunc(l.apps, func(a springApp) bool { return a.scans(h.pkg) })
		if !applies {
			continue
		}
		for _, hook := range h.hooks {
			at := h.file + ":" + strconv.Itoa(hook.Line)
			switch {
			case hook.Name == "addPathPrefix" || hook.Name == "setPathPrefixes" || hook.Name == "getMappingForMethod":
				springTag("SM-P5")
				unknown("the app changes the paths of its controllers in code ("+hook.Name+", "+at+")", span, class)
			case hook.Name == "setContextPath" || strings.HasPrefix(hook.Name, "DispatcherServletRegistrationBean") || strings.HasSuffix(hook.Name, "ServletWebServerFactory"):
				springTag("SM-P5")
				unknown("the app sets its path prefix in code ("+hook.Name+", "+at+")", span, class)
			case strings.HasPrefix(hook.Name, "property ") || hook.Name == "profiles":
				// Row SM-P6 places them.
			default:
				p.slashHook = true
			}
		}
	}
	p.application = strings.Join(dirs, ",")
	places := map[string]springApplication{}
	versions := map[int]bool{}
	for _, d := range dirs {
		place := l.decide(d, registered)
		versions[place.framework] = true
		if place.unknown != "" {
			springTag("SM-P6")
			unknown(place.unknown, span, class)
			continue
		}
		places[place.prefix] = place
	}
	if len(places) > 1 {
		unknown("the apps that use this controller have different path prefixes", span, class)
	}
	if len(places) == 1 && !p.moved {
		for _, place := range places {
			p.context = place.prefix
			if place.file != "" {
				springTag("SM-P4/prefix")
				p.assume(AssumeSpringContextPath, strings.Replace(springContextPathText, "<file>", place.file, 1))
			}
			if len(place.others) > 0 {
				springTag("SM-P4/profile")
				var texts []string
				for _, o := range place.others {
					texts = append(texts, strings.NewReplacer("<name>", o.profile, "<profile file>", o.file, "<x>", o.prefix).Replace(springOtherProfileText))
				}
				p.assume(AssumeSpringOtherProfile, strings.Join(texts, "; "))
			}
			if place.server != "" {
				springTag("SM-P4/server")
				p.assume(AssumeSpringServer, strings.Replace(springServerText, "<file>", place.server, 1))
			}
			if len(place.missing) > 0 {
				springTag("SM-P4/missing")
				p.assume(AssumeSpringImport, strings.Replace(springImportText, "<import>", strings.Join(place.missing, " and "), 1))
			}
		}
	}
	if !registered {
		springTag("SM-X2")
		p.assume(AssumeSpringScanned, "")
	}
	if len(versions) == 1 && !p.slashHook {
		for v := range versions {
			p.webVersion = v
		}
	}
}

// assume adds an assumption every path of the controller rests on, with
// its text when it names something.
func (p *springPrefix) assume(id, text string) {
	if !slices.Contains(p.assumptions, id) {
		p.assumptions = append(p.assumptions, id)
	}
	if text != "" {
		if p.texts == nil {
			p.texts = map[string]string{}
		}
		p.texts[id] = text
	}
}

// springJoin is Spring's combination of a class-level and a method-level
// path (row SM-P2): each gets its leading slash, an empty one adds
// nothing, and exactly one slash stands between them.
func springJoin(prefix, own string) string {
	lead := func(s string) string {
		if s != "" && !strings.HasPrefix(s, "/") {
			return "/" + s
		}
		return s
	}
	prefix, own = lead(prefix), lead(own)
	if prefix == "" || own == "" {
		return prefix + own
	}
	return strings.TrimSuffix(prefix, "/") + own
}

// springTemplate reads a Spring path pattern (row SM-P3) as a template
// without its trailing slash. pattern6 says the path pattern parser is
// proven, which alone reads `{*name}`.
func springTemplate(text string, pattern6 bool) (t springTemplated, ok bool) {
	if strings.Contains(text, "${") || strings.Contains(text, "#{") || strings.Contains(text, "//") {
		return t, false
	}
	parts, ok := springSegments(text)
	if !ok {
		return t, false
	}
	var out []string
	for i, s := range parts {
		last := i == len(parts)-1
		switch {
		case s == "*":
			// One segment of any value, without a name.
			name := "wildcard"
			if n := len(t.wildcards) + 1; n > 1 {
				name += strconv.Itoa(n)
			}
			t.wildcards = append(t.wildcards, name)
			out = append(out, "{"+name+"}")
		case s == "**" && last:
			out = append(out, "{*}")
		case strings.HasPrefix(s, "{*") && strings.HasSuffix(s, "}") && last && pattern6 && javaIdentifier(s[2:len(s)-1]):
			out = append(out, s)
		case strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}"):
			name, expression, regex := strings.Cut(s[1:len(s)-1], ":")
			if !javaIdentifier(name) || strings.ContainsAny(name, "{}") || !regex && strings.ContainsAny(expression, "{}") || strings.Contains(expression, "/") || !springOneVariable(s) {
				return springTemplated{}, false
			}
			if regex {
				if t.patterns == nil {
					t.patterns = map[string]string{}
				}
				t.patterns[name] = expression
			}
			out = append(out, "{"+name+"}")
		case strings.ContainsAny(s, "{}*?\\"):
			return springTemplated{}, false
		default:
			out = append(out, s)
		}
	}
	t.slash = len(out) > 0 && strings.HasSuffix(text, "/")
	t.template = "/" + strings.Join(out, "/")
	return t, true
}

// springTemplated is a read path pattern: the template without its trailing
// slash, the expressions of its variables and the names given to its `*`
// segments.
type springTemplated struct {
	template  string
	slash     bool
	patterns  map[string]string
	wildcards []string
}

// narrowed reports a variable whose expression does not take every value.
func (t springTemplated) narrowed() bool {
	for _, e := range t.patterns {
		if e != ".+" && e != ".*" && e != "[^/]+" {
			return true
		}
	}
	return false
}

// springOneVariable reports a segment that is one {...} group.
func springOneVariable(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 && i != len(s)-1 {
				return false
			}
		}
	}
	return depth == 0
}

// springSegments splits a path at the slashes outside braces.
func springSegments(text string) ([]string, bool) {
	var out []string
	depth, start := 0, 0
	add := func(end int) {
		if end > start {
			out = append(out, text[start:end])
		}
	}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return nil, false
			}
		case '/':
			if depth == 0 {
				add(i)
				start = i + 1
			}
		}
	}
	add(len(text))
	return out, depth == 0
}

func javaIdentifier(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c == '$' || c == '-' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return s != ""
}

// route stores the routes of one mapping: one per path and method.
func (l *springLinker) route(t *springType, c springClass, p springPrefix, h springHandler, m springMapping) {
	what := springSource(m.annotation)
	if !m.methodOK || p.anyMethod {
		springTag("SM-R7")
		text := m.methodText
		if m.methodOK {
			text = "the method set on the class " + t.Path
		}
		l.diagnose(t.file, "route_dynamic_methods", "warning", what+" ("+text+" is not an HTTP method Graphvein can read)", m.annotation.Span)
		return
	}
	if m.pathsText != "" {
		springTag("SM-D")
		l.diagnose(t.file, "route_dynamic_pattern", "warning", what+" (both value and path are set)", m.annotation.Span)
		return
	}
	// The method condition is the union of the two levels (SM-M2).
	methods := append([]string(nil), p.methods...)
	for _, v := range m.methods {
		if !slices.Contains(methods, v) {
			methods = append(methods, v)
		}
	}
	sort.Strings(methods)
	switch {
	case len(methods) == 0:
		springTag("SM-M2/any")
		methods = []string{"ANY"}
	case m.fqn == springWeb+"RequestMapping":
		springTag("SM-M2/methods")
	default:
		springTag("SM-M1")
	}
	own := m.paths
	if len(own) == 0 {
		own = []springPath{{ok: true}}
	}
	prefixes := p.paths
	if len(prefixes) == 0 {
		prefixes = []springPath{{ok: true}}
	}
	type built struct {
		pattern string
		entry   *springPathEntry
		unknown *unknownPrefixEntry
	}
	var list []built
	seen := map[string]bool{}
	for _, path := range own {
		_, plain := springTemplate(path.text, p.webVersion >= 6)
		if !path.ok || !plain {
			reason := "the path is not a fixed text Graphvein can read"
			form := "SM-R6/value"
			if path.ok {
				form = "SM-R6/form"
				reason = "the path " + fmt.Sprintf("%q", path.text) + " uses a form Graphvein doesn't read"
				if strings.Contains(path.text, "${") || strings.Contains(path.text, "#{") {
					reason = "the path " + fmt.Sprintf("%q", path.text) + " is filled in from configuration"
				}
			}
			springTag(form)
			l.diagnose(t.file, "route_dynamic_pattern", "warning", what+" "+h.method.Name+" ("+reason+")", m.annotation.Span)
			continue
		}
		for _, prefix := range prefixes {
			if p.unknown != "" {
				read, _ := springTemplate(path.text, p.webVersion >= 6)
				template := read.template
				if path.text == "" {
					template = "" // right at the prefix: UP-10
				}
				if seen[path.text] {
					continue
				}
				seen[path.text] = true
				e := unknownPrefixEntry{Template: template, Prefix: unknownPrefixValue, PrefixReason: "route_prefix_unresolved", TrailingSlash: read.slash, Conditional: p.conditional, VariablePatterns: read.patterns,
					Resolution: springResolution(path.constant), Optional: strings.HasSuffix(template, "}") && strings.Contains(template, "{*"), Scope: l.scope(t.file), Assumptions: springAssume(nil, read.narrowed(), p.conditions || m.conditions)}
				list = append(list, built{pattern: springJoin("", path.text), unknown: &e})
				continue
			}
			pattern := springJoin(prefix.text, path.text)
			if pattern == "" {
				pattern = "/" // Spring serves both forms with one mapping
			}
			if seen[pattern] {
				continue
			}
			seen[pattern] = true
			if prefix.text != "" && path.text != "" && strings.TrimSuffix(springJoin("", path.text), "/") == strings.TrimSuffix(springJoin("", prefix.text), "/") && strings.HasSuffix(path.text, "/") && !strings.HasSuffix(prefix.text, "/") {
				// Spring 5's two matchers combine "/a" and "/a/" in two ways.
				springTag("SM-R6/form")
				l.diagnose(t.file, "route_dynamic_pattern", "warning", what+" "+h.method.Name+" (Spring versions join the class path and the method path differently here)", m.annotation.Span)
				continue
			}
			read, _ := springTemplate(p.context+pattern, p.webVersion >= 6)
			template := read.template
			assumed := springAssume(p.assumptions, false, false)
			e := springPathEntry{Template: template, TrailingSlash: read.slash, Texts: p.texts, VariablePatterns: read.patterns, Wildcards: read.wildcards, Conditional: p.conditional, Resolution: springResolution(prefix.constant || path.constant), Scope: l.scope(t.file),
				Optional: strings.Contains(template, "{*"), Assumptions: assumed}
			switch {
			case strings.Contains(template, "{*"):
				springTag("SM-P3/catchall")
			case len(read.patterns) > 0:
				springTag("SM-P3/regex")
			case strings.Contains(template, "{"):
				springTag("SM-P3/variable")
			}
			list = append(list, built{pattern: pattern, entry: &e})
		}
	}
	for _, b := range list {
		for _, method := range methods {
			q := strings.TrimSpace(method + " " + b.pattern)
			key := t.file + "#" + q
			l.repeats[key]++
			if n := l.repeats[key]; n > 1 {
				q += fmt.Sprintf("@%d", n)
			}
			identity := facts.ID("route", t.file, q)
			paths := []springPathEntry{}
			if b.entry != nil {
				paths = append(paths, *b.entry)
			}
			attrs := map[string]any{"framework": SpringFramework, "method": method, "pattern": b.pattern, "handler": nil, "handler_inline": false, "middleware": []string{}, "paths": paths, SpringApplicationAttribute: p.application}
			if b.unknown != nil {
				springUnknownPrefix(attrs, *b.unknown)
				if p.reason != "" {
					attrs[PrefixReasonAttribute] = p.reason
				}
			}
			for k, v := range p.attributes {
				attrs[k] = v
			}
			for k, v := range m.attributes {
				if outer, ok := p.attributes[k].([]string); ok && (k == "params" || k == "headers") {
					// Both levels' conditions must hold (row SM-X3).
					inner, _ := v.([]string)
					both := slices.Clone(outer)
					for _, c := range inner {
						if !slices.Contains(both, c) {
							both = append(both, c)
						}
					}
					v = both
				}
				attrs[k] = v
			}
			switch {
			case p.webVersion >= 6:
				springTag("SM-L2/6")
				attrs[SpringSlashAttribute] = false
			case p.webVersion > 0:
				springTag("SM-L2/5")
				attrs[SpringSlashAttribute] = true
			default:
				springTag("SM-L2/unknown")
			}
			if l.scope(t.file) == testscope.Test {
				attrs["scope"] = "test"
			}
			template := ""
			if b.entry != nil {
				template = b.entry.Template
			}
			l.shapes.attach(attrs, springShapeInput{t: t, class: c, handler: h, mapping: m, method: method, name: q, template: template, mounted: b.entry != nil}, l)
			l.login.attach(attrs, t, h, p, method, b.pattern, q, b.entry != nil)
			span := m.annotation.Span
			if h.method.Node != "" {
				springTag("SM-H1")
				attrs["handler"] = h.method.Node
				l.edges = append(l.edges, facts.Edge("exposes_route", h.method.Node, identity, t.file, span))
			}
			l.nodes = append(l.nodes, contract.Node{Type: "node", Identity: identity, Kind: "route", Level: 4, Name: q, QualifiedName: q, File: t.file, Span: &span, ContentHash: l.hash(t.file, span), Attributes: attrs})
			owner := t.Node
			if owner == "" {
				owner = facts.ID("file", t.file, t.file)
			}
			l.edges = append(l.edges, facts.Edge("contains", owner, identity, t.file, span))
		}
	}
}

// SpringSlashAttribute says whether a path also answers with a trailing
// slash (row SM-L2): true below Spring 6, false from it, absent when the
// version is not read.
const SpringSlashAttribute = "trailing_slash_match"

// PrefixReasonAttribute is the route attribute saying, in a sentence users
// read, why the start of the route's path is not known.
const PrefixReasonAttribute = "prefix_unknown_reason"

// SpringApplicationAttribute is the route attribute naming the modules
// whose applications serve the route: Spring's order between patterns
// holds inside one application only (row SM-L4).
const SpringApplicationAttribute = "application"

func springResolution(constant bool) string {
	if constant {
		return "constant"
	}
	return "literal"
}

func springAssume(base []string, narrowed, conditions bool) []string {
	out := append([]string(nil), base...)
	if narrowed {
		out = append(out, AssumeSpringRegex)
	}
	if conditions {
		out = append(out, AssumeSpringCondition)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

// hash is the content hash of a span of a file.
func (l *springLinker) hash(file string, span contract.Span) string {
	lines := strings.SplitAfter(string(l.sources[file]), "\n")
	var b strings.Builder
	for n := span.StartLine; n <= span.EndLine && n <= len(lines); n++ {
		line := lines[n-1]
		from, to := 0, len(line)
		if n == span.StartLine {
			from = min(span.StartColumn, len(line))
		}
		if n == span.EndLine {
			to = min(span.EndColumn, len(line))
		}
		b.WriteString(line[from:max(from, to)])
	}
	return contract.ContentHash([]byte(b.String()))
}

// springUnknownPrefix is row UP-11: the path below a prefix that is not
// read. A path right at the prefix ("") gets no entry (UP-10).
func springUnknownPrefix(attrs map[string]any, e unknownPrefixEntry) {
	if e.Template == "" {
		tagUnknownPrefix("UP-10")
		return
	}
	tagUnknownPrefix("UP-11")
	attrs[UnknownPrefixAttribute] = []unknownPrefixEntry{e}
}
