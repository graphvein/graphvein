package routes

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/javabuild"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file decides the login check of a Spring MVC route (rows LC-14 to
// LC-16 of docs/contract/claims/login-checks.md, ADR 0139): the rule list
// of the security filter chain that takes it, then the annotations of the
// method and its class. A route a rule opens is "none seen" only when
// nothing else on the way, the handler included, can ask for a login.

// springLogin is the route-independent state.
type springLogin struct {
	l      *springLinker
	chains []*springChain
	// global are the filters, interceptors and aspects of the main sources
	// that may refuse a request, each with its step.
	global []springGlobal
	// enabled are the annotations of method security per module.
	enabled map[string][]springEnabled
	// loaded remembers notLoaded, lists the lists entries read.
	loaded map[string]string
	lists  map[springListedKey]springListRead
}

type springGlobal struct {
	dir  string
	step logincheck.Step
	// signsIn says that it may store a signed-in user.
	signsIn bool
}

type springEnabled struct {
	at                    *springType
	prePost, secured, jsr bool
	conditional           bool
}

func newSpringLogin(l *springLinker, all []*springType) *springLogin {
	s := &springLogin{l: l, chains: l.readSecurity(), enabled: map[string][]springEnabled{}, lists: map[springListedKey]springListRead{}}
	for _, t := range all {
		if l.scope(t.file) == testscope.Test {
			continue
		}
		for _, a := range t.Annotations {
			simple := a.Name[strings.LastIndexByte(a.Name, '.')+1:]
			if simple != "EnableMethodSecurity" && simple != "EnableGlobalMethodSecurity" || !strings.HasPrefix(l.resolve(t, a.Name).fqn, springSecurityWeb) {
				continue
			}
			e := springEnabled{at: t, prePost: simple == "EnableMethodSecurity", conditional: l.class(t).conditional}
			for _, arg := range a.Args {
				on := arg.Value.Kind == facts.JavaBool && arg.Value.Text == "true"
				switch arg.Name {
				case "prePostEnabled":
					e.prePost = on
				case "securedEnabled":
					e.secured = on
				case "jsr250Enabled":
					e.jsr = on
				}
			}
			dir := l.moduleDir(t.file)
			s.enabled[dir] = append(s.enabled[dir], e)
		}
		if t.Kind != "annotation" && springAround.match(newSpringSearched(l.sources[t.file])) && (l.around(t) || l.registers(t)) && l.leadsTo(t, springMayRefuse) {
			s.global = append(s.global, springGlobal{l.moduleDir(t.file), logincheck.Step{Name: t.Path, File: t.file, Line: t.Span.EndLine, Place: logincheck.PlaceServer, Function: t.Node, DefinedFile: t.file, DefinedLine: t.Span.EndLine}, l.leadsTo(t, springSignsIn)})
		}
	}
	for _, file := range l.otherSources() {
		// A filter in Kotlin or Groovy is not read.
		text := springQuoted.ReplaceAll(springImports.ReplaceAll(springComment.ReplaceAll(l.sources[file], nil), nil), []byte(`""`))
		if springAround.match(newSpringSearched(text)) && springMayRefuse.Match(text) {
			name := file[strings.LastIndexByte(file, '/')+1:]
			s.global = append(s.global, springGlobal{l.moduleDir(file), logincheck.Step{Name: name, File: file, Line: 1, Place: logincheck.PlaceServer}, springSignsIn.Match(text)})
		}
	}
	return s
}

// otherSources are the main sources in another language of the JVM.
func (l *springLinker) otherSources() []string {
	var out []string
	for file := range l.sources {
		if (strings.HasSuffix(file, ".kt") || strings.HasSuffix(file, ".groovy")) && l.scope(file) != testscope.Test {
			out = append(out, file)
		}
	}
	sort.Strings(out)
	return out
}

// springRegisters matches the forms in which a class gives a filter,
// interceptor or advice without being one: a lambda in a @Bean method, an
// anonymous class, a registration bean.
var springRegisters = regexp.MustCompile(`\bFilterRegistrationBean\b|\baddInterceptor\s*\(|\bnew\s+[\w.]*(?:Filter|Interceptor)\w*\s*(?:<[^<>;]*>)?\s*\([^;{}]*\)\s*\{|\b(?:Filter|OncePerRequestFilter|HandlerInterceptor|WebRequestInterceptor|Advisor|MethodInterceptor|HandlerMethodArgumentResolver)\s+\w+\s*\([^;{}]*\)\s*(?:throws[\w\s.,]*)?\{`)

// registers reports a class with such a form in its code.
func (l *springLinker) registers(t *springType) bool {
	return springRegisters.Match(springImports.ReplaceAll(springQuoted.ReplaceAll(springComment.ReplaceAll(l.sources[t.file], nil), []byte(`""`)), nil))
}

var (
	springAround = springPattern{regexp.MustCompile(`Filter\b|Interceptor|@Aspect\b|ArgumentResolver|@ModelAttribute\b|@InitBinder\b|FilterRegistrationBean|Advisor\b`), []string{"filter", "interceptor", "@aspect", "argumentresolver", "@modelattribute", "@initbinder", "advisor"}}
	// springMayRefuse are the words without which code of the repository
	// neither reads a login nor refuses a request for want of one.
	springMayRefuse = regexp.MustCompile(`(?i)login|logon|sign_?in|hasRole|hasAuthority|hasPerm|Secret|api_?key|HttpServletRequest|WebRequest|Security|Principal|Authenticat|Authoriz|RemoteUser|isUserInRole|AccessDenied|Unauthori|FORBIDDEN|\b40[13]\b|Session|getHeader|RequestHeader|Cookie|PreAuth|PostAuth|@Secured|RolesAllowed|Token|Credential|Permission|(?:current|login|logged|signed)_?-?(?:in)?_?-?User|getUserId|sendError|setStatus|RequestContextHolder`)
)

// around reports a type that runs before handlers: a filter, interceptor,
// aspect or argument resolver.
func (l *springLinker) around(t *springType) bool {
	for _, n := range t.Supers {
		if strings.HasPrefix(l.resolve(t, n).fqn, "com.alibaba.fastjson") {
			continue // filters the fields of JSON
		}
		if strings.HasSuffix(n, "Filter") || strings.HasSuffix(n, "FilterBean") || strings.Contains(n, "Interceptor") || strings.HasSuffix(n, "ArgumentResolver") {
			return true
		}
	}
	for _, a := range t.Annotations {
		if strings.HasSuffix(a.Name, "Aspect") || strings.HasSuffix(a.Name, "ControllerAdvice") {
			return true
		}
	}
	return false
}

var (
	springWords   = regexp.MustCompile(`\b[A-Z]\w*\b`)
	springComment = regexp.MustCompile(`(?s)/\*.*?\*/|(?m)^[ \t]*//.*$`)
	springQuoted  = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`)
	springImports = regexp.MustCompile(`(?m)^[ \t]*(?:package|import)\b.*$`)
)

// springKnownCode are the packages whose code never refuses a request by
// itself when a handler calls it.
var springKnownCode = []string{"java.", "javax.", "jakarta.", "org.springframework.", "lombok.", "com.fasterxml.", "tools.jackson.", "org.slf4j.", "org.apache.commons.", "org.apache.ibatis.", "org.apache.logging.", "com.google.common.", "org.hibernate.", "io.swagger.", "org.springdoc.", "org.mapstruct.", "org.mybatis.", "com.baomidou.mybatisplus.", "com.github.pagehelper.", "org.joda.time.", "io.micrometer.", "cn.hutool.core.", "cn.hutool.json."}

// leadsTo reports whether the text of a type's file, or of any type of the
// repository it can lead to, holds the words. Types are followed by simple
// name, with their subtypes, so it says yes too often, never too seldom;
// an import of an unknown library counts as yes for springMayRefuse.
func (l *springLinker) leadsTo(t *springType, words *regexp.Regexp) bool {
	key := t.file + "\x00" + words.String()
	if v, ok := l.reached[key]; ok {
		return v
	}
	if l.byName == nil {
		l.byName, l.subtypes, l.plain, l.reached = map[string][]*springType{}, map[string][]*springType{}, map[string][]byte{}, map[string]bool{}
		for _, list := range l.types {
			for _, o := range list {
				if l.scope(o.file) == testscope.Test {
					continue
				}
				name := o.Path[strings.LastIndexByte(o.Path, '.')+1:]
				l.byName[name] = append(l.byName[name], o)
				for _, super := range o.Supers {
					super = super[strings.LastIndexByte(super, '.')+1:]
					l.subtypes[super] = append(l.subtypes[super], o)
				}
			}
		}
	}
	seen := map[string]bool{t.file: true}
	queue := []string{t.file}
	push := func(o *springType) {
		if !seen[o.file] {
			seen[o.file] = true
			queue = append(queue, o.file)
		}
	}
	found := false
	for len(queue) > 0 && !found {
		file := queue[0]
		queue = queue[1:]
		text, ok := l.plain[file]
		if !ok {
			text = springQuoted.ReplaceAll(springImports.ReplaceAll(springComment.ReplaceAll(l.sources[file], nil), nil), []byte(`""`))
			l.plain[file] = text
		}
		if words.Match(text) {
			found = true
			break
		}
		if words == springMayRefuse {
			for _, imp := range l.importsOf(file) {
				if len(l.types[imp.Name]) > 0 || slices.ContainsFunc(springKnownCode, func(p string) bool { return strings.HasPrefix(imp.Name+".", p) }) || l.ownPackage(imp.Name) {
					continue
				}
				found = true
			}
		}
		for _, name := range springWords.FindAll(text, -1) {
			for _, o := range l.byName[string(name)] {
				push(o)
			}
			for _, o := range l.subtypes[string(name)] {
				push(o)
			}
		}
	}
	l.reached[key] = found
	return found
}

// ownPackage reports an import of a package, type member or static member
// of the repository.
func (l *springLinker) ownPackage(name string) bool {
	if l.packages == nil {
		l.packages = map[string]bool{}
		for _, list := range l.types {
			for _, t := range list {
				l.packages[t.pkg] = true
			}
		}
	}
	for name != "" {
		if l.packages[name] || len(l.types[name]) > 0 {
			return true
		}
		i := strings.LastIndexByte(name, '.')
		if i < 0 {
			return false
		}
		if c := name[i+1:]; c != "" && c[0] >= 'a' && c[0] <= 'z' && l.packages[name[:i]] {
			return false // a sub-package nothing declares
		}
		name = name[:i]
	}
	return false
}

// springTake is whether a matcher takes the requests of a route.
type springTake int

const (
	springTakesNone springTake = iota
	springTakesSome
	springTakesAll
)

// springRequest is a route as the matchers see it.
type springRequest struct {
	method string
	// segments of the path below the context path; variables are "{name}".
	segments []string
	// numbers are the variables that take digits only.
	numbers map[string]bool
	// slash is a request with a trailing slash.
	slash bool
	// partial: the start of the path, or what stands before it, is not
	// known.
	partial bool
}

func (q springRequest) by(m springMatch) springTake {
	if m.unread || m.listed != nil {
		return springTakesSome
	}
	take := q.path(m.pattern)
	if take == springTakesNone || m.method == "" || m.method == q.method {
		return take
	}
	if q.method == "ANY" {
		return springTakesSome
	}
	return springTakesNone
}

// path compares a pattern of Spring's path matchers with the route's path.
func (q springRequest) path(pattern string) springTake {
	if pattern == "**" || pattern == "/**" {
		return springTakesAll
	}
	if q.partial {
		return springTakesSome
	}
	parts, ok := springSegments(pattern)
	if !ok || strings.Contains(pattern, "//") {
		return springTakesSome
	}
	end := strings.HasSuffix(pattern, "/") && len(parts) > 0
	take := springTakesAll
	for i, p := range parts {
		last := i == len(parts)-1
		if (p == "**" || strings.HasPrefix(p, "{*")) && last {
			return take
		}
		if p == "**" {
			// `**` before the end: compared only when every segment is known.
			return q.anywhere(parts)
		}
		if i >= len(q.segments) {
			return springTakesNone
		}
		s := q.segments[i]
		if strings.HasPrefix(s, "{*") {
			return springTakesSome
		}
		variable := strings.HasPrefix(s, "{")
		switch {
		case p == "*" || strings.HasPrefix(p, "{") && !strings.Contains(p, ":") && springOneVariable(p):
		case strings.ContainsAny(p, "{}"):
			take = springTakesSome
		case !variable:
			if !springSegment(p).MatchString(s) {
				return springTakesNone
			}
		case q.numbers[strings.Trim(s, "{}")] && !springDigits.MatchString(strings.NewReplacer("*", "", "?", "").Replace(p)):
			return springTakesNone
		default:
			take = springTakesSome
		}
	}
	if len(parts) < len(q.segments) {
		if strings.HasPrefix(q.segments[len(parts)], "{*") {
			return springTakesSome
		}
		return springTakesNone
	}
	if end != q.slash {
		return springTakesNone
	}
	return take
}

var springDigits = regexp.MustCompile(`^[0-9]*$`)

// springSegment is a pattern's segment as an expression: `*` is any text,
// `?` one character.
func springSegment(p string) *regexp.Regexp {
	text := regexp.QuoteMeta(p)
	text = strings.ReplaceAll(strings.ReplaceAll(text, `\*`, `.*`), `\?`, `.`)
	return regexp.MustCompile("^(?:" + text + ")$")
}

// anywhere compares a pattern with `**` before its end by its last segment.
func (q springRequest) anywhere(parts []string) springTake {
	last := parts[len(parts)-1]
	if len(q.segments) == 0 || strings.ContainsAny(last, "{}") || last == "*" {
		return springTakesSome
	}
	s := q.segments[len(q.segments)-1]
	switch {
	case strings.HasPrefix(s, "{*"):
	case strings.HasPrefix(s, "{"):
		if q.numbers[strings.Trim(s, "{}")] && !springDigits.MatchString(strings.NewReplacer("*", "", "?", "").Replace(last)) {
			return springTakesNone
		}
	case !springSegment(last).MatchString(s):
		return springTakesNone
	}
	return springTakesSome
}

func (q springRequest) byAny(list []springMatch) springTake {
	out := springTakesNone
	for _, m := range list {
		out = max(out, q.by(m))
	}
	return out
}

// springAnswer is one rule that may decide the route.
type springAnswer struct {
	chain   *springChain
	rule    *springRule
	outcome springOutcome
	cause   logincheck.Cause
	line    int
}

// answers lists what may decide a request, in order: the last one takes
// every request that is left. A cause says why an entry takes only some.
func (s *springLogin) answers(chains []*springChain, q springRequest) []springAnswer {
	var out []springAnswer
	for _, c := range chains {
		scope := springTakesAll
		if c.scoped {
			scope = q.byAny(c.scope)
		}
		if scope == springTakesNone {
			continue
		}
		cause := logincheck.Cause("")
		if scope == springTakesSome {
			cause = logincheck.CausePath
			if slices.ContainsFunc(c.scope, func(m springMatch) bool { return m.unread }) {
				cause = logincheck.CauseRules
			}
		}
		if c.profile != "" || c.condition != "" {
			cause = logincheck.CauseCondition
		}
		if c.unread > 0 {
			out = append(out, springAnswer{chain: c, outcome: springUndecided, cause: logincheck.CauseRules, line: c.unread})
			if cause == "" {
				return out
			}
			continue
		}
		done := false
		for i := range c.rules {
			r := &c.rules[i]
			take := q.byAny(r.matches)
			if take == springTakesNone {
				continue
			}
			a := springAnswer{chain: c, rule: r, outcome: r.outcome, cause: cause, line: r.line}
			if take == springTakesSome {
				a.cause = logincheck.CausePath
			}
			if r.condition {
				a.cause = logincheck.CauseCondition
			}
			if take == springTakesSome && slices.ContainsFunc(r.matches, func(m springMatch) bool { return m.unread }) {
				a.cause = logincheck.CauseRules
			}
			if r.outcome == springUndecided && a.cause == "" {
				a.cause = logincheck.CauseRules
				if strings.HasPrefix(r.text, "denyAll") || strings.HasPrefix(r.text, "hasIpAddress") || strings.HasPrefix(r.text, "has") {
					a.cause = logincheck.CauseCredential
				}
			}
			out = append(out, a)
			if take == springTakesAll && !r.condition {
				done = true
				break
			}
		}
		if c.ignoring {
			if done && cause == "" {
				return out
			}
			continue
		}
		if !done {
			// authorizeHttpRequests refuses a path without a rule to everyone.
			a := springAnswer{chain: c, outcome: springUndecided, cause: logincheck.CauseCredential, line: c.line}
			if c.open || !c.ruled {
				a.outcome, a.cause = springOpens, cause
			}
			out = append(out, a)
		}
		if cause == "" {
			return out
		}
	}
	// No chain takes the rest: Spring Security leaves it alone.
	return append(out, springAnswer{outcome: springOpens})
}

// file is where the rule or chain stands.
func (a springAnswer) file() string {
	if a.rule != nil && a.rule.file != "" {
		return a.rule.file
	}
	return a.chain.at.file
}

func (a springAnswer) step() logincheck.Step {
	c := a.chain
	return logincheck.Step{Name: c.name, File: a.file(), Line: a.line, Place: logincheck.PlaceRules, Function: c.node, DefinedFile: c.at.file, DefinedLine: c.line}
}

// rulesOf reads the filter chains for a route (row LC-14). open says that a
// request without a login reaches the handler as far as they go.
func (s *springLogin) rulesOf(way *logincheck.Way, chains []*springChain, q springRequest, both bool, path string, registered bool) (open bool) {
	requests := []springRequest{q}
	if q.method == "GET" {
		head := q // Spring answers HEAD with a GET handler
		head.method = "HEAD"
		requests = append(requests, head)
	}
	if both {
		slashed := q // before Spring 6 the route answers this path too
		slashed.slash = true
		requests = append(requests, slashed)
	}
	var list []springAnswer
	for i, r := range requests {
		got := s.answers(chains, r)
		if i > 0 && !slices.ContainsFunc(got, func(a springAnswer) bool { return a.outcome != springDenies }) {
			continue // the variant is refused too
		}
		if i > 0 && slices.ContainsFunc(list, func(a springAnswer) bool { return a.outcome != springDenies }) {
			continue // the route is not a check already
		}
		if i > 0 {
			for j := range got {
				if got[j].cause == "" {
					got[j].cause = logincheck.CausePath
				}
			}
		}
		list = append(list, got...)
	}
	denies, opens, undecided := 0, 0, 0
	for _, a := range list {
		switch a.outcome {
		case springDenies:
			denies++
		case springOpens:
			opens++
		default:
			undecided++
		}
	}
	switch {
	case denies == len(list):
		// The first rule that takes every request, else the first.
		a := list[0]
		for _, b := range list {
			if b.cause == "" {
				a = b
				break
			}
		}
		c := logincheck.Check{Step: a.step(), Rule: "LC-14", Answers: a.chain.answers}
		if a.rule.text != "authenticated()" && a.rule.text != "access(...)" {
			c.Further = []logincheck.Condition{{Text: a.rule.text, File: a.file(), Line: a.rule.line}}
		}
		var filters []string
		for _, b := range list {
			for _, f := range b.chain.filters {
				if !slices.Contains(filters, f) {
					filters = append(filters, f)
				}
			}
			if !slices.Equal(b.chain.answers, c.Answers) || b.chain.dispatched && !s.keepsAnswer(chains, b.chain) {
				c.Answers = nil
			}
		}
		for _, f := range filters {
			c.Assumptions = append(c.Assumptions, logincheck.Assume(logincheck.AssumesFilter, f))
		}
		for _, b := range list {
			for _, a := range append(slices.Clone(b.chain.assumes), b.rule.assumes...) {
				if !slices.Contains(c.Assumptions, a) {
					c.Assumptions = append(c.Assumptions, a)
				}
			}
		}
		if !registered {
			c.Assumptions = append(c.Assumptions, logincheck.Assume(logincheck.AssumesConfiguration, path))
		}
		way.AddCheck(c)
		return false
	case opens == len(list):
		if a := list[0]; a.chain != nil && a.rule != nil {
			way.AddStep(a.step())
			way.Open(logincheck.Opening{Text: a.rule.text, File: a.file(), Line: a.rule.line})
		}
		return true
	}
	for _, a := range list {
		if a.chain == nil || a.cause == "" && a.outcome != springUndecided {
			continue
		}
		detail := ""
		cause := a.cause
		if cause == logincheck.CauseCondition {
			switch {
			case a.chain.profile != "":
				detail = "the profile " + a.chain.profile + " is active"
			case a.chain.condition != "":
				detail = a.chain.condition
			}
		}
		way.AddReason(cause, a.step(), detail)
	}
	return false
}

// annotated reads the annotations of the method, else of the class (rows
// LC-15, LC-16).
func (s *springLogin) annotated(way *logincheck.Way, t *springType, m *facts.JavaMethod, modules []string, registered bool, filters []string) (checked bool) {
	var enabled *springEnabled
	for _, dir := range modules {
		for i := range s.enabled[dir] {
			e := s.enabled[dir][i]
			if why := s.notLoaded(e.at, modules, registered); why != "" {
				e.conditional = true
			}
			if enabled == nil || enabled.conditional {
				enabled = &e
			}
		}
	}
	// The method's annotation stands over the class's of the same kind.
	found := map[string]bool{}
	for i, level := range [][]facts.JavaAnnotation{m.Annotations, t.Annotations} {
		own := map[string]bool{}
		for kind := range found {
			own[kind] = true
		}
		for _, a := range level {
			r := s.l.resolve(t, a.Name)
			simple := r.fqn[strings.LastIndexByte(r.fqn, '.')+1:]
			args := a.Args
			at := t
			if r.typ != nil && r.typ.Kind == "annotation" {
				// An annotation of the application that carries one.
				for _, inner := range r.typ.Annotations {
					if in := s.l.resolve(r.typ, inner.Name); springSecurityAnnotation(in.fqn) != "" {
						simple, args, at, r = in.fqn[strings.LastIndexByte(in.fqn, '.')+1:], inner.Args, r.typ, in
						break
					}
				}
			}
			kind := springSecurityAnnotation(r.fqn)
			if kind == "" || own[kind] {
				continue
			}
			var d springDecision
			on := false
			text := ""
			for _, arg := range args {
				if arg.Name == "value" {
					text = springExprText(arg.Value)
				}
			}
			switch simple {
			case "PreAuthorize":
				on = enabled != nil && enabled.prePost
				for _, arg := range args {
					if v, _, ok := s.l.text(at, arg.Value, 0); ok && arg.Name == "value" {
						text = v
						d = springExpression(v)
					}
				}
			case "Secured", "RolesAllowed":
				on = enabled != nil && (simple == "Secured" && enabled.secured || simple == "RolesAllowed" && enabled.jsr)
				if text != "" && text != "{}" && !strings.Contains(strings.ToUpper(text), "ANONYMOUS") {
					d.value = springFalse
				}
			case "PermitAll", "DenyAll":
				on = enabled != nil && enabled.jsr
				if simple == "PermitAll" {
					d.value = springTrue
				}
			}
			found[kind] = true
			step := logincheck.Step{Name: "@" + a.Name, File: t.file, Line: a.Span.StartLine, Place: logincheck.PlaceAnnotation}
			switch over, unread := s.inherited(t, m.Name, kind); {
			case i == 1 && over != nil:
				// The annotation of the supertype's method stands over it.
				way.AddReason(logincheck.CauseFunction, *over, "")
				continue
			case i == 1 && unread != "":
				step.Name = unread
				way.AddReason(logincheck.CauseFunction, step, "")
				continue
			case m.Closed != "" && d.value != springTrue:
				way.AddReason(logincheck.CauseCondition, step, "Spring weaves it into the class, because "+m.Name+" is "+m.Closed)
				continue
			}
			switch {
			case !on:
				way.AddReason(logincheck.CauseCondition, step, "the app switches on method security, which Graphvein didn't find")
				continue
			case enabled.conditional:
				way.AddReason(logincheck.CauseCondition, step, "the configuration "+enabled.at.Path+" is active")
				continue
			case d.value == springTrue:
				way.AddStep(step)
				continue
			case d.value != springFalse:
				way.AddReason(logincheck.CauseArgument, step, text)
				continue
			}
			c := logincheck.Check{Step: step, Rule: "LC-15", Further: []logincheck.Condition{{Text: text, File: t.file, Line: a.Span.StartLine}}}
			if text == "isAuthenticated()" {
				c.Further = nil
			}
			missing := ""
			for _, b := range d.beans {
				c.Rule = "LC-16"
				name := s.bean(b)
				if name == "" {
					missing = "@" + b.bean + "." + b.method
					break
				}
				c.Assumptions = append(c.Assumptions, logincheck.Assume(logincheck.AssumesMethod, name))
			}
			if missing != "" {
				step.Name = missing
				way.AddReason(logincheck.CauseFunction, step, "")
				continue
			}
			for _, f := range filters {
				c.Assumptions = append(c.Assumptions, logincheck.Assume(logincheck.AssumesFilter, f))
			}
			way.AddCheck(c)
			checked = true
		}
	}
	for _, kind := range []string{"prePost", "secured", "jsr"} {
		if over, _ := s.inherited(t, m.Name, kind); over != nil && !found[kind] {
			// Spring reads the annotation of the supertype too.
			way.AddReason(logincheck.CauseFunction, *over, "")
		}
	}
	return checked
}

// springSecurityAnnotation is the kind of a method security annotation:
// "prePost", "secured" or "jsr"; "" for every other one. Annotations of one
// kind stand over each other, those of two kinds both apply.
func springSecurityAnnotation(fqn string) string {
	simple := fqn[strings.LastIndexByte(fqn, '.')+1:]
	switch {
	case strings.HasPrefix(fqn, springSecurityWeb) && simple == "PreAuthorize":
		return "prePost"
	case strings.HasPrefix(fqn, springSecurityWeb) && simple == "Secured":
		return "secured"
	case strings.HasSuffix(fqn, ".annotation.security."+simple) && (simple == "RolesAllowed" || simple == "PermitAll" || simple == "DenyAll"):
		return "jsr"
	}
	return ""
}

// inherited looks for a method security annotation of a kind on the method
// or class of a supertype. unread names a supertype outside the repository
// that may carry one.
func (s *springLogin) inherited(t *springType, method, kind string) (at *logincheck.Step, unread string) {
	seen := map[*springType]bool{t: true}
	var visit func(t *springType)
	visit = func(t *springType) {
		for _, n := range t.Supers {
			r := s.l.resolve(t, n)
			if r.typ == nil {
				if r.fqn == "" || !slices.ContainsFunc(springKnownCode, func(p string) bool { return strings.HasPrefix(r.fqn, p) }) {
					unread = n
				}
				continue
			}
			if seen[r.typ] {
				continue
			}
			seen[r.typ] = true
			look := func(list []facts.JavaAnnotation) {
				for _, a := range list {
					in := s.l.resolve(r.typ, a.Name)
					if in.typ != nil && in.typ.Kind == "annotation" {
						for _, inner := range in.typ.Annotations {
							if x := s.l.resolve(in.typ, inner.Name); springSecurityAnnotation(x.fqn) == kind {
								in = x
							}
						}
					}
					if springSecurityAnnotation(in.fqn) == kind && at == nil {
						at = &logincheck.Step{Name: "@" + a.Name, File: r.typ.file, Line: a.Span.StartLine, Place: logincheck.PlaceAnnotation}
					}
				}
			}
			for i := range r.typ.Methods {
				if r.typ.Methods[i].Name == method {
					look(r.typ.Methods[i].Annotations)
				}
			}
			look(r.typ.Annotations)
			visit(r.typ)
		}
	}
	visit(t)
	return at, unread
}

// notLoaded is the condition under which the application of a controller
// loads a class of its modules; "" when its component scan takes the class,
// a loaded class imports it, or no application is seen to be the
// controller's (the route then says so itself).
func (s *springLogin) notLoaded(t *springType, modules []string, registered bool) string {
	if !registered {
		return ""
	}
	key := t.file + "\x00" + t.Path + "\x00" + strings.Join(modules, ",")
	if why, ok := s.loaded[key]; ok {
		return why
	}
	why := "the app loads " + t.Path
	scanned := func(pkg string) bool {
		return slices.ContainsFunc(s.l.apps, func(a springApp) bool {
			return !a.partial && slices.Contains(modules, s.l.moduleDir(a.file)) && a.scans(pkg)
		})
	}
	simple := t.Path[strings.LastIndexByte(t.Path, '.')+1:]
	imports := regexp.MustCompile(`@Import\s*\([^)]*\b` + regexp.QuoteMeta(simple) + `\.class`)
	switch {
	case scanned(t.pkg):
		why = ""
	default:
		for _, list := range s.l.types {
			for _, o := range list {
				if why != "" && slices.Contains(modules, s.l.moduleDir(o.file)) && s.l.scope(o.file) != testscope.Test && scanned(o.pkg) && imports.Match(s.l.sources[o.file]) {
					why = ""
				}
			}
		}
		for file, text := range s.l.sources {
			if (strings.HasSuffix(file, ".imports") || strings.HasSuffix(file, "spring.factories")) && slices.Contains(modules, s.l.moduleDir(file)) && strings.Contains(string(text), t.pkg+"."+simple) {
				why = ""
			}
		}
	}
	if s.loaded == nil {
		s.loaded = map[string]string{}
	}
	s.loaded[key] = why
	return why
}

// bean finds the class of a bean with a method and names both; "" when
// there is not exactly one.
func (s *springLogin) bean(b springBeanCall) string {
	var hit []*springType
	for _, list := range s.l.types {
		for _, t := range list {
			if t.Kind != "class" || s.l.scope(t.file) == testscope.Test {
				continue
			}
			simple := t.Path[strings.LastIndexByte(t.Path, '.')+1:]
			for _, a := range t.Annotations {
				switch a.Name[strings.LastIndexByte(a.Name, '.')+1:] {
				case "Component", "Service", "Repository", "Configuration", "Controller", "RestController":
				default:
					continue
				}
				name := strings.ToLower(simple[:1]) + simple[1:]
				for _, arg := range a.Args {
					if v, _, ok := s.l.text(t, arg.Value, 0); arg.Name == "value" && ok && v != "" {
						name = v
					}
				}
				if name == b.bean {
					hit = append(hit, t)
				}
			}
		}
	}
	if len(hit) != 1 || !regexp.MustCompile(`\b`+regexp.QuoteMeta(b.method)+`\s*\(`).Match(s.l.sources[hit[0].file]) {
		return ""
	}
	return hit[0].Path + "." + b.method
}

// springKnownGroups are the dependencies that add nothing before a handler
// that asks for a login, Spring Security itself aside.
var springKnownGroups = []string{"org.springframework", "org.projectlombok", "com.fasterxml", "tools.jackson", "org.slf4j", "ch.qos.logback", "org.apache.commons", "org.apache.httpcomponents", "org.apache.poi", "org.apache.velocity", "org.apache.logging", "commons-", "com.h2database", "mysql", "com.mysql", "org.postgresql", "org.mariadb", "com.oracle", "org.xerial", "com.microsoft.sqlserver",
	"org.liquibase", "org.flywaydb", "org.hibernate", "com.zaxxer", "com.alibaba.druid", "io.micrometer", "io.prometheus", "jakarta.", "javax.", "org.mybatis", "com.baomidou", "com.github.pagehelper", "com.github.jsqlparser", "cn.hutool", "com.google.guava", "com.google.code.gson", "joda-time", "org.webjars", "org.mapstruct", "org.springdoc", "io.springfox", "io.swagger", "io.jsonwebtoken", "org.junit", "org.mockito", "org.assertj", "io.rest-assured", "com.tngtech.archunit", "org.testcontainers", "redis.clients", "org.ehcache", "com.github.ben-manes.caffeine", "org.bouncycastle", "org.jolokia",
	"org.hsqldb", "net.logstash.logback", "org.codehaus.janino", "io.github.resilience4j"}

// springKnownArtifacts are single artifacts, group:artifact, that ask for no
// login before a handler: read in their sources.
var springKnownArtifacts = []string{"de.codecentric:chaos-monkey-spring-boot", "de.codecentric:spring-boot-admin-starter-client", "net.ttddyy.observation:datasource-micrometer-spring-boot"}

// foreign lists the dependencies of the application that may ask for a login
// on their own, each as a step at its build file. unread says that a build is
// not read to its end.
func (s *springLogin) foreign(modules []string) (list []springForeign, unread bool) {
	for _, dir := range modules {
		m := s.l.builds.InDir(dir)
		if m == nil || len(m.Unread) > 0 {
			unread = true
			continue
		}
		if m.Parent != "" && m.ParentFile == "" && !strings.HasPrefix(m.Parent, "org.springframework.boot:") && !strings.HasPrefix(m.Parent, "org.springframework.boot") {
			unread = true
		}
		for _, d := range m.Dependencies {
			scope := strings.ToLower(d.Scope)
			if strings.HasPrefix(scope, "test") || scope == "annotationprocessor" || slices.Contains(springKnownArtifacts, d.Name()) || s.l.builds.Has(d.Name()) {
				continue
			}
			if slices.ContainsFunc(springKnownGroups, func(g string) bool { return strings.HasPrefix(d.Group, g) }) {
				continue
			}
			f := springForeign{artifact: d.Artifact, group: d.Group, file: m.File}
			if !slices.Contains(list, f) {
				list = append(list, f)
			}
		}
	}
	return list, unread
}

type springForeign struct{ artifact, group, file string }

func (s *springLogin) usesSecurity(modules []string) bool {
	for _, dir := range modules {
		if m := s.l.builds.InDir(dir); m != nil && slices.ContainsFunc(m.Dependencies, func(d javabuild.Dependency) bool {
			return d.Group == "org.springframework.security" || strings.Contains(d.Artifact, "-security") || strings.Contains(d.Artifact, "-oauth2-")
		}) {
			return true
		}
	}
	return false
}

// attach decides one route and stores the result; a failure is a warning
// and leaves the route not known.
func (s *springLogin) attach(attrs map[string]any, t *springType, h springHandler, p springPrefix, method, pattern, name string, known bool) {
	defer func() {
		if v := recover(); v != nil {
			s.l.diagnostics = append(s.l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: t.file, Code: "login_check_failed", Severity: "warning", Message: fmt.Sprintf("%s: %v", name, v)})
		}
	}()
	modules := []string{s.l.moduleDir(t.file)}
	for _, d := range strings.Split(p.application, ",") {
		if d != "" && !slices.Contains(modules, d) {
			modules = append(modules, d)
		}
		for _, r := range s.l.runtimeModules(d) {
			if !slices.Contains(modules, r) {
				modules = append(modules, r)
			}
		}
	}
	registered := !slices.Contains(p.assumptions, AssumeSpringScanned)
	way := &logincheck.Way{}
	var global []logincheck.Step
	var signsIn []string
	for _, g := range s.global {
		if slices.Contains(modules, g.dir) {
			global = append(global, g.step)
			if g.signsIn {
				signsIn = append(signsIn, g.step.Name)
			}
		}
	}
	var chains []*springChain
	for _, c := range s.chains {
		if !slices.Contains(modules, s.l.moduleDir(c.at.file)) {
			continue
		}
		if why := s.notLoaded(c.at, modules, registered); why != "" && c.condition == "" && c.profile == "" {
			d := *c
			d.condition = why
			c = &d
		}
		chains = append(chains, s.expand(c, modules))
	}
	// Paths out of every chain first, then the chains by their order.
	sort.SliceStable(chains, func(i, j int) bool {
		if chains[i].ignoring != chains[j].ignoring {
			return chains[i].ignoring
		}
		return chains[i].order < chains[j].order
	})
	q := springRequest{method: method, numbers: map[string]bool{}, partial: !known, slash: strings.HasSuffix(pattern, "/") && pattern != "/"}
	if p.context != "" && slices.ContainsFunc(s.l.mentions, func(m springMention) bool {
		return strings.Contains(strings.ReplaceAll(m.key, "-", ""), "servlet.path") || strings.Contains(m.key, "servletpath")
	}) {
		q.partial = true // the matchers of Spring's versions see other parts of the path
	}
	read, ok := springTemplate(pattern, p.webVersion >= 6)
	if !ok {
		q.partial = true
	}
	for _, segment := range strings.Split(read.template, "/") {
		if segment != "" {
			q.segments = append(q.segments, segment)
		}
	}
	if value, stored := routeshape.Stored(attrs); stored {
		if shape, err := routeshape.FromAttribute(value); err == nil {
			for _, item := range shape.Path.Items {
				if item.Schema != nil && item.Schema.Type == routeshape.TypeInteger {
					q.numbers[item.Name] = true
				}
			}
		}
	}
	open := true
	same := func(a, b *springChain) bool {
		return a.order == b.order && !a.ignoring && !b.ignoring && q.byScope(a) != springTakesNone && q.byScope(b) != springTakesNone
	}
	for i := range chains {
		for j := range chains[:i] {
			// Beans of one class are made in the order of their methods. Of
			// two classes, which comes first is not written.
			if open && same(chains[j], chains[i]) && chains[j].at != chains[i].at {
				way.AddReason(logincheck.CauseRules, springAnswer{chain: chains[i], line: chains[i].line}.step(), "")
				open = false
			}
		}
	}
	filters := []string{}
	for _, c := range chains {
		if q.byScope(c) == springTakesNone {
			global = slices.DeleteFunc(global, func(g logincheck.Step) bool { return c.own[g.Name] && !s.shared(chains, c, g.Name) })
			continue
		}
		for _, f := range c.filters {
			if !slices.Contains(filters, f) {
				filters = append(filters, f)
			}
		}
	}
	real := slices.ContainsFunc(chains, func(c *springChain) bool { return !c.ignoring })
	switch {
	case !open:
	case real:
		open = s.rulesOf(way, chains, q, p.webVersion < 6 && !q.slash && len(q.segments) > 0, pattern, registered)
	case s.usesSecurity(modules):
		// Without a chain of its own the application gets the defaults of
		// the library.
		way.AddReason(logincheck.CauseUnread, logincheck.Step{}, "")
		open = false
	}
	for _, name := range signsIn {
		// It signs users in for the annotations, whichever chain it is in.
		if !slices.Contains(filters, name) && !s.ownElsewhere(chains, q, name) {
			filters = append(filters, name)
		}
	}
	if checked := s.annotated(way, t, h.method, modules, registered, filters); open && !checked {
		for _, g := range global {
			way.AddReason(logincheck.CauseFunction, g, "")
		}
		list, unread := s.foreign(modules)
		for _, f := range list {
			way.AddReason(logincheck.CauseLibrary, logincheck.Step{Name: f.artifact, File: f.file, Place: logincheck.PlaceServer}, f.group)
		}
		if unread {
			way.AddReason(logincheck.CauseUnread, logincheck.Step{}, "")
		}
		if s.l.leadsTo(t, springMayRefuse) {
			way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		}
		way.ReadToEnd()
	}
	logincheck.Store(attrs, way.Result())
}

// ownElsewhere reports a filter that only a chain which does not take the
// route creates.
func (s *springLogin) ownElsewhere(chains []*springChain, q springRequest, name string) bool {
	own := false
	for _, c := range chains {
		if c.own[name] || slices.Contains(c.filters, name) {
			if q.byScope(c) != springTakesNone {
				return false
			}
			own = own || c.own[name]
		}
	}
	return own
}

// keepsAnswer reports whether a status a chain sends as an error reaches
// the caller: the server answers it by a request to /error, which goes
// through the chains again.
func (s *springLogin) keepsAnswer(chains []*springChain, c *springChain) bool {
	list := s.answers(chains, springRequest{method: "GET", segments: []string{"error"}})
	return !slices.ContainsFunc(list, func(a springAnswer) bool { return a.chain != c || a.outcome == springUndecided }) ||
		!slices.ContainsFunc(list, func(a springAnswer) bool { return a.outcome != springOpens })
}

// shared reports a filter another chain has too.
func (s *springLogin) shared(chains []*springChain, not *springChain, name string) bool {
	return slices.ContainsFunc(chains, func(c *springChain) bool { return c != not && slices.Contains(c.filters, name) })
}

// byScope is whether a chain takes the requests of the route.
func (q springRequest) byScope(c *springChain) springTake {
	if !c.scoped {
		return springTakesAll
	}
	return q.byAny(c.scope)
}
