package routes

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file reads the rule lists of Spring Security (row LC-14 of
// docs/contract/claims/login-checks.md) from the calls on HttpSecurity.

// springOutcome is what a rule does with a request without a login.
type springOutcome int

const (
	springDenies    springOutcome = iota // refuses it, lets a signed-in user through
	springOpens                          // lets it through
	springUndecided                      // not read or not decided
)

// springMatch is one matcher: the requests of a method (""; any) to a path
// pattern. Pattern "" with unread set may take any request.
type springMatch struct {
	method, pattern string
	unread          bool
	// listed is a list of the configuration whose entries are the patterns.
	listed *springListed
}

// springRule is one entry of a rule list.
type springRule struct {
	matches   []springMatch
	outcome   springOutcome
	text      string // the access as written: hasRole("ADMIN")
	line      int
	condition bool // it stands under an if or in a loop
	// assumes is what its outcome rests on.
	assumes []logincheck.Assumption
	// file is where line is, when that is not the chain's file.
	file string
}

// springChain is one security filter chain.
type springChain struct {
	at   *springType
	node string
	name string
	// method is the configuring method.
	method string
	line   int
	order  int64
	// ordered says the chain names its place.
	ordered bool
	// profile and condition say when the chain exists.
	profile, condition string
	// scope is what the chain takes when it is scoped; else it takes every
	// request.
	scope  []springMatch
	scoped bool
	rules  []springRule
	// open is what happens to a request no rule takes.
	open bool
	// ruled says the chain has a rule list at all.
	ruled bool
	// unread is a line of code whose effect is not read, 0 when none.
	unread int
	// ignoring marks paths web.ignoring() takes out of every chain.
	ignoring bool
	// filters sign users in; their names.
	filters []string
	// own are those the chain creates itself: no other request meets them.
	own map[string]bool
	// answers is what a request without a login gets, nil: not shown.
	answers []string
	// dispatched says the answer is sent as an error.
	dispatched bool
	// assumes is what the rule list rests on.
	assumes []logincheck.Assumption
}

const springLowest = int64(1)<<31 - 1

// springChainReader follows the statements of one configuring method.
type springChainReader struct {
	l *springLinker
	c *springChain
	// at is the type whose code is read: the chain's, or that of a
	// configurer of the application.
	at *springType
	// depth counts the configurers read inside each other.
	depth int
	// loops are the variables that take the entries of a list.
	loops map[string]*springListed
	// roles gives names their role: "http", "rules", "web", "scope".
	roles map[string]string
	entry struct {
		form, basic, resource, other, custom bool
		page                                 string
		custom401                            bool
	}
	opened []springRule // pages formLogin().permitAll() opens
}

// readSecurity reads every chain of the main sources, in no order yet.
func (l *springLinker) readSecurity() []*springChain {
	var out []*springChain
	for _, file := range facts.Paths(l.files) {
		f := l.files[file]
		if !f.Java.Valid() || !f.BestEffort.Valid() || l.scope(file) == testscope.Test {
			continue
		}
		for i := range f.Java.Security {
			s := &f.Java.Security[i]
			d, ok := l.declared(file, facts.Join(f.BestEffort.Package, s.Type))
			if !ok || d.typ == nil {
				continue
			}
			if c := l.chain(d.typ, s); c != nil {
				out = append(out, c)
			}
		}
	}
	return out
}

const springSecurityWeb = "org.springframework.security."

// chain reads one configuring method; nil for one that configures nothing
// by itself.
func (l *springLinker) chain(t *springType, s *facts.JavaSecurity) *springChain {
	c := &springChain{at: t, node: s.Node, method: s.Name, name: t.Path + "." + s.Name, line: s.Line, order: springLowest, ignoring: s.Web}
	bean := slices.ContainsFunc(s.Annotations, func(a facts.JavaMark) bool {
		return l.resolve(t, a.Name).fqn == "org.springframework.context.annotation.Bean" || a.Name == "Bean"
	})
	adapter := slices.ContainsFunc(t.Supers, func(n string) bool { return strings.HasSuffix(n, "WebSecurityConfigurerAdapter") })
	returns := s.Returns[strings.LastIndexByte(s.Returns, '.')+1:]
	switch {
	case adapter && s.Name == "configure" && s.Parameter != "":
		c.order, c.ordered = 100, true
	case bean && (returns == "SecurityFilterChain" || returns == "WebSecurityCustomizer"):
	default:
		return nil // a helper: a call of it is not read where it stands
	}
	if !slices.ContainsFunc(t.Annotations, func(a facts.JavaAnnotation) bool {
		n := a.Name[strings.LastIndexByte(a.Name, '.')+1:]
		return n == "Configuration" || strings.HasPrefix(n, "EnableWebSecurity") || n == "SpringBootApplication" || n == "Component" || n == "AutoConfiguration"
	}) {
		c.condition = "the app loads " + t.Path
	}
	set := func(name string, args []facts.JavaArgument) {
		switch name[strings.LastIndexByte(name, '.')+1:] {
		case "Order":
			c.ordered = true
			c.order = springLowest
			for _, a := range args {
				if n, ok := l.order(t, a.Value); ok {
					c.order = n
				} else {
					c.unread = s.Line
				}
			}
		case "Profile":
			for _, a := range args {
				var names []string
				for _, item := range springItems(a.Value) {
					names = append(names, item.Text)
				}
				c.profile = strings.Join(names, " or ")
			}
			if c.profile == "" {
				c.condition = "its profile is active"
			}
		default:
			r := l.resolve(t, name)
			if springConditional(r.fqn) || r.typ != nil && l.composed(r.typ, map[string]bool{}).conditional {
				c.condition = "the condition of @" + name + " holds"
			}
		}
	}
	for _, a := range t.Annotations {
		if bean && strings.HasSuffix(a.Name, "Order") {
			continue // the order of the class is not the bean's
		}
		set(a.Name, a.Args)
	}
	for _, a := range s.Annotations {
		set(a.Name, a.Args)
	}
	r := &springChainReader{l: l, c: c, at: t, roles: map[string]string{}}
	if s.Parameter != "" {
		r.roles[s.Parameter] = "http"
		if s.Web {
			r.roles[s.Parameter] = "web"
		}
	}
	body := s.Body
	if n := len(body); n == 2 && body[1].Kind == facts.JavaReturnCode {
		body = body[:1]
	}
	if s.Web && s.Parameter == "" && len(body) == 1 && body[0].Kind == facts.JavaLambdaCode {
		r.roles[body[0].Name] = "web"
		body = body[0].Body
	}
	r.run(body, false)
	if c.ignoring {
		return c
	}
	c.rules = append(r.opened, c.rules...)
	e := r.entry
	switch {
	case e.custom401:
		c.answers = []string{"401"}
	case e.custom, e.other, e.form && (e.basic || e.resource), e.basic && e.resource:
	case e.form:
		c.answers = []string{logincheck.Redirect(e.page)}
	case e.basic, e.resource:
		c.answers, c.dispatched = []string{"401"}, !e.resource
	default:
		c.answers, c.dispatched = []string{"403"}, true
	}
	return c
}

// order is the constant of @Order.
func (l *springLinker) order(t *springType, e facts.JavaExpr) (int64, bool) {
	kind, value, _ := l.constant(t, e, 0)
	var n int64
	if kind == facts.JavaInt {
		_, err := fmt.Sscan(value, &n)
		return n, err == nil
	}
	if n, err := strconv.ParseInt(strings.ReplaceAll(e.Text, " ", ""), 10, 32); err == nil {
		return n, true
	}
	switch strings.TrimPrefix(e.Text, "Ordered.") {
	case "HIGHEST_PRECEDENCE":
		return -springLowest - 1, true
	case "LOWEST_PRECEDENCE":
		return springLowest, true
	}
	return 0, false
}

func (r *springChainReader) lost(line int) {
	if r.c.unread == 0 {
		r.c.unread = max(line, 1)
	}
}

// mentions reports a name with a role anywhere in the code.
func (r *springChainReader) mentions(c *facts.JavaCode) bool {
	if c == nil {
		return false
	}
	if c.Kind == facts.JavaValueCode && c.Value != nil && r.names(*c.Value) {
		return true
	}
	if r.mentions(c.Object) {
		return true
	}
	return slices.ContainsFunc(c.Args, func(a facts.JavaCode) bool { return r.mentions(&a) }) || slices.ContainsFunc(c.Body, func(a facts.JavaCode) bool { return r.mentions(&a) })
}

// names reports a name with a role in an expression as written.
func (r *springChainReader) names(e facts.JavaExpr) bool {
	for name := range r.roles {
		if e.Text == name || regexp.MustCompile(`(^|[^\w.])`+regexp.QuoteMeta(name)+`\b`).MatchString(e.Text) {
			return true
		}
	}
	return slices.ContainsFunc(e.Items, r.names)
}

// run follows statements in order. What it does not know ends the reading of
// the chain (lost) as soon as the configuration takes part in it.
func (r *springChainReader) run(list []facts.JavaCode, condition bool) {
	for i := range list {
		c := &list[i]
		switch c.Kind {
		case facts.JavaWhenCode:
			if list := r.listOf(c.Object); c.Name != "" && list != nil {
				r.each(c.Name, list, c.Body, condition)
				continue
			}
			r.run(c.Body, true)
		case facts.JavaLetCode:
			if r.mentions(c.Object) {
				if c.Object.Kind == facts.JavaCallCode && slices.Contains([]string{"getSharedObject", "build"}, c.Object.Name) {
					if c.Object.Name == "build" {
						r.call(c.Object, condition)
					}
				} else {
					r.lost(c.Line)
				}
			}
		case facts.JavaCallCode:
			r.call(c, condition)
		case facts.JavaValueCode:
			// return http; and a name alone do nothing.
			if c.Value != nil && r.roles[c.Value.Text] == "" && r.names(*c.Value) {
				r.lost(c.Line)
			}
		case facts.JavaReturnCode:
			if condition {
				// What stands below is skipped in some runs.
				r.lost(c.Line)
			}
		default:
			if r.mentions(c) {
				r.lost(c.Line)
			}
		}
	}
}

// call follows one chain of calls.
func (r *springChainReader) call(c *facts.JavaCode, condition bool) {
	var steps []*facts.JavaCode
	at := c
	for at != nil && at.Kind == facts.JavaCallCode {
		steps = append(steps, at)
		at = at.Object
	}
	slices.Reverse(steps)
	role := ""
	if at != nil && at.Kind == facts.JavaValueCode && at.Value != nil {
		role = r.roles[at.Value.Text]
	}
	switch role {
	case "http":
		r.http(steps, condition)
	case "rules":
		r.rules(steps, condition)
	case "web":
		r.web(steps, condition)
	case "scope":
		for _, s := range steps {
			r.scope(r.matches(s.Name, s.Args), s.Line, condition)
		}
	default:
		if at != nil && at.Kind != facts.JavaValueCode && r.mentions(at) {
			r.lost(c.Line)
			return
		}
		// Another call that is given the configuration, or whose lambda uses
		// it: `urls.forEach(url -> rules.requestMatchers(url).permitAll())`.
		for _, s := range steps {
			for i := range s.Args {
				a := &s.Args[i]
				if a.Kind == facts.JavaLambdaCode {
					if list := r.listOf(s.Object); s.Name == "forEach" && len(s.Args) == 1 && a.Name != "" && list != nil {
						r.each(a.Name, list, a.Body, condition)
						continue
					}
					r.run(a.Body, true)
				} else if r.mentions(a) {
					if a.Kind == facts.JavaValueCode && r.roles[a.Value.Text] == "rules" {
						r.c.ruled = true
						r.c.rules = append(r.c.rules, springRule{matches: []springMatch{{unread: true}}, outcome: springUndecided, text: s.Name, line: s.Line})
					} else {
						r.lost(s.Line)
					}
				}
			}
		}
	}
}

// each runs a loop over a list of the configuration.
func (r *springChainReader) each(name string, list *springListed, body []facts.JavaCode, condition bool) {
	if r.loops == nil {
		r.loops = map[string]*springListed{}
	}
	old := r.loops[name]
	r.loops[name] = list
	r.run(body, condition)
	r.loops[name] = old
}

// scope adds to the requests the chain takes.
func (r *springChainReader) scope(list []springMatch, line int, condition bool) {
	r.c.scoped, r.c.scope = true, append(r.c.scope, list...)
	if condition {
		r.lost(line)
	}
}

// under runs a lambda with its parameter in a role.
func (r *springChainReader) under(c *facts.JavaCode, role string, condition bool) {
	old, had := r.roles[c.Name]
	r.roles[c.Name] = role
	r.run(c.Body, condition)
	delete(r.roles, c.Name)
	if had {
		r.roles[c.Name] = old
	}
}

// springNeutral are the parts of HttpSecurity that decide nothing about a
// request without a login.
var springNeutral = map[string]bool{"csrf": true, "cors": true, "headers": true, "sessionManagement": true, "requestCache": true, "rememberMe": true, "securityContext": true, "servletApi": true, "portMapper": true,
	"requiresChannel": true, "redirectToHttps": true, "authenticationProvider": true, "authenticationManager": true, "userDetailsService": true, "setSharedObject": true, "passwordManagement": true, "build": true, "and": true, "disable": true, "oauth2Client": true}

// http follows the calls on HttpSecurity. With the older form a part
// without an argument is followed by its own calls until and().
func (r *springChainReader) http(steps []*facts.JavaCode, condition bool) {
	for i := 0; i < len(steps); i++ {
		s := steps[i]
		// own are the calls that belong to the part this call opens.
		own := func() []*facts.JavaCode {
			from := i + 1
			for i+1 < len(steps) {
				i++
				if steps[i].Name == "and" || steps[i].Name == "disable" {
					break
				}
			}
			end := i + 1
			if from >= end {
				return nil
			}
			return steps[from:end]
		}
		// part gives the calls of a part in either form.
		part := func() []*facts.JavaCode {
			if len(s.Args) == 0 {
				return own()
			}
			var out []*facts.JavaCode
			switch a := &s.Args[0]; {
			case a.Kind == facts.JavaLambdaCode:
				for j := range a.Body {
					var list []*facts.JavaCode
					at := &a.Body[j]
					for ; at != nil && at.Kind == facts.JavaCallCode; at = at.Object {
						list = append(list, at)
					}
					if at == nil || at.Kind != facts.JavaValueCode && at.Kind != facts.JavaReturnCode || at.Kind == facts.JavaValueCode && (at.Value == nil || at.Value.Text != a.Name) {
						// A branch, or a call of something else.
						r.lost(a.Body[j].Line)
					}
					slices.Reverse(list)
					out = append(out, list...)
				}
			case a.Kind == facts.JavaValueCode && a.Value != nil && strings.HasSuffix(a.Value.Text, "::disable"):
				out = append(out, &facts.JavaCode{Kind: facts.JavaCallCode, Name: "disable"})
			case a.Kind == facts.JavaCallCode && a.Name == "withDefaults" && len(a.Args) == 0:
			default:
				// What another function does with the part is not read.
				r.lost(s.Line)
			}
			return out
		}
		has := func(list []*facts.JavaCode, name string) *facts.JavaCode {
			for _, c := range list {
				if c.Name == name {
					return c
				}
			}
			return nil
		}
		switch s.Name {
		case "authorizeHttpRequests", "authorizeRequests":
			r.c.ruled = true
			r.c.open = s.Name == "authorizeRequests"
			switch {
			case len(s.Args) == 0:
				from := i + 1
				for i+1 < len(steps) && steps[i+1].Name != "and" {
					i++
				}
				r.rules(steps[from:i+1], condition)
			case s.Args[0].Kind == facts.JavaLambdaCode && s.Args[0].Name != "":
				r.under(&s.Args[0], "rules", condition)
			default:
				r.lost(s.Line)
			}
		case "securityMatcher", "antMatcher", "mvcMatcher", "regexMatcher", "requestMatcher":
			// It replaces what an earlier call set.
			r.c.scope = nil
			r.scope(r.matches(s.Name, s.Args), s.Line, condition)
		case "securityMatchers", "requestMatchers":
			if condition {
				r.lost(s.Line)
			}
			if len(s.Args) == 1 && s.Args[0].Kind == facts.JavaLambdaCode {
				r.under(&s.Args[0], "scope", condition)
				continue
			}
			if len(s.Args) > 0 {
				r.lost(s.Line)
				continue
			}
			for _, c := range own() {
				if c.Name != "and" {
					r.scope(r.matches(c.Name, c.Args), c.Line, condition)
				}
			}
		case "addFilterBefore", "addFilterAfter", "addFilterAt", "addFilter", "apply", "with":
			if len(s.Args) == 0 {
				r.lost(s.Line)
				continue
			}
			if s.Name == "apply" || s.Name == "with" {
				r.configurer(s, condition)
				if s.Name == "apply" {
					own()
				}
				continue
			}
			r.filter(&s.Args[0])
		case "formLogin", "oauth2Login", "httpBasic", "oauth2ResourceServer", "x509", "saml2Login", "jee":
			list := part()
			if has(list, "disable") != nil {
				continue
			}
			switch s.Name {
			case "formLogin":
				r.entry.form, r.entry.page = true, "/login"
				if p := has(list, "loginPage"); p != nil {
					r.entry.page = r.address(p)
				}
			case "httpBasic":
				r.entry.basic = true
			case "oauth2ResourceServer":
				r.entry.resource = true
			default:
				r.entry.other = true
			}
			if has(list, "authenticationEntryPoint") != nil || condition {
				r.entry.custom = true
			}
			if s.Name == "formLogin" || s.Name == "oauth2Login" || s.Name == "saml2Login" {
				r.openPages(list, has, []string{"loginPage", "loginProcessingUrl", "failureUrl"}, "/login", condition)
			}
		case "logout":
			if list := part(); has(list, "disable") == nil {
				r.openPages(list, has, []string{"logoutSuccessUrl"}, "", condition)
			}
		case "exceptionHandling":
			list := part()
			if p := has(list, "authenticationEntryPoint"); p != nil && len(p.Args) == 1 {
				a := p.Args[0]
				r.entry.custom = true
				r.entry.custom401 = a.Kind == facts.JavaNewCode && (strings.HasSuffix(a.Name, "BearerTokenAuthenticationEntryPoint") && len(a.Args) == 0 && r.l.resolve(r.at, a.Name).typ == nil ||
					strings.HasSuffix(a.Name, "HttpStatusEntryPoint") && len(a.Args) == 1 && a.Args[0].Value != nil && strings.HasSuffix(a.Args[0].Value.Text, "HttpStatus.UNAUTHORIZED"))
			} else if has(list, "defaultAuthenticationEntryPointFor") != nil {
				r.entry.custom = true
			}
		case "anonymous":
			// A visitor may be given authorities here.
			for _, c := range part() {
				if c.Name != "disable" && c.Name != "and" {
					r.lost(c.Line)
				}
			}
		default:
			if !springNeutral[s.Name] {
				r.lost(s.Line)
				return
			}
			if len(s.Args) == 0 && s.Name != "build" && s.Name != "and" && s.Name != "disable" {
				own()
			}
		}
	}
}

// address is the literal address a call gives, "" when it is not read.
func (r *springChainReader) address(c *facts.JavaCode) string {
	if len(c.Args) != 1 || c.Args[0].Value == nil {
		return ""
	}
	text, _, ok := r.l.text(r.at, *c.Args[0].Value, 0)
	if !ok {
		return ""
	}
	return text
}

// openPages adds the pages that permitAll() of a login or logout opens: the
// addresses the named calls give, or the usual one of the first call.
func (r *springChainReader) openPages(list []*facts.JavaCode, has func([]*facts.JavaCode, string) *facts.JavaCode, names []string, usual string, condition bool) {
	p := has(list, "permitAll")
	if p == nil {
		return
	}
	if len(p.Args) > 0 && (p.Args[0].Value == nil || p.Args[0].Value.Text != "true") {
		if p.Args[0].Value != nil && p.Args[0].Value.Text == "false" {
			return
		}
		r.lost(p.Line)
		return
	}
	for i, name := range names {
		c := has(list, name)
		page := usual
		switch {
		case c != nil:
			page = r.address(c)
		case i > 0 || usual == "":
			// The usual address of the others is the login page with a query.
			continue
		}
		rule := springRule{matches: []springMatch{{pattern: page, unread: page == ""}}, outcome: springOpens, text: "permitAll()", line: p.Line, condition: condition}
		if path, _, query := strings.Cut(page, "?"); query {
			// It opens the address with this query alone.
			rule.matches[0].pattern, rule.outcome = path, springUndecided
		}
		r.opened = append(r.opened, rule)
	}
}

// configurer reads what a configurer of the application does with the
// configuration it is given. One that is not read may add rules.
func (r *springChainReader) configurer(s *facts.JavaCode, condition bool) {
	a := &s.Args[0]
	typeName := ""
	switch a.Kind {
	case facts.JavaNewCode:
		typeName = a.Name
	case facts.JavaCallCode:
		if a.Object == nil {
			typeName = r.l.returnsType(r.at, a.Name)
		}
	case facts.JavaValueCode:
		if a.Value != nil {
			for _, m := range r.at.Members {
				if m.Kind == facts.JavaField && m.Name == strings.TrimPrefix(a.Value.Text, "this.") {
					typeName = m.Type.Name
				}
			}
		}
	}
	d := javaName{}
	if typeName != "" {
		d = r.l.resolve(r.at, typeName)
	}
	if d.typ == nil || r.depth > 3 {
		r.lost(s.Line)
		return
	}
	read := 0
	f := r.l.files[d.typ.file]
	for i := range f.Java.Security {
		m := &f.Java.Security[i]
		if m.Type != d.typ.Path || m.Parameter == "" || m.Name != "configure" && m.Name != "init" {
			continue
		}
		read++
		at, roles := r.at, r.roles
		r.at, r.roles, r.depth = d.typ, map[string]string{m.Parameter: "http"}, r.depth+1
		r.run(m.Body, condition)
		r.at, r.roles, r.depth = at, roles, r.depth-1
	}
	if read == 0 {
		r.lost(s.Line)
	}
}

// web follows web.ignoring().
func (r *springChainReader) web(steps []*facts.JavaCode, condition bool) {
	if len(steps) == 0 || steps[0].Name != "ignoring" {
		return
	}
	for _, s := range steps[1:] {
		if s.Name == "and" {
			return
		}
		r.c.rules = append(r.c.rules, springRule{matches: r.matches(s.Name, s.Args), outcome: springOpens, text: "ignoring()", line: s.Line, condition: condition})
	}
}

var springAccess = map[string]springOutcome{"authenticated": springDenies, "fullyAuthenticated": springDenies, "rememberMe": springDenies, "hasRole": springDenies, "hasAnyRole": springDenies, "hasAuthority": springDenies, "hasAnyAuthority": springDenies,
	"hasAllRoles": springDenies, "hasAllAuthorities": springDenies, "permitAll": springOpens, "anonymous": springOpens, "denyAll": springUndecided, "hasIpAddress": springUndecided, "access": springUndecided}

// rules follows the calls on a rule list.
func (r *springChainReader) rules(steps []*facts.JavaCode, condition bool) {
	var pending []springMatch
	waiting := false
	for _, s := range steps {
		switch s.Name {
		case "requestMatchers", "antMatchers", "mvcMatchers", "regexMatchers", "anyRequest", "dispatcherTypeMatchers":
			if waiting {
				r.lost(s.Line)
			}
			pending, waiting = r.matches(s.Name, s.Args), true
			continue
		case "and", "withObjectPostProcessor", "expressionHandler", "shouldFilterAllDispatcherTypes", "filterSecurityInterceptorOncePerRequest":
			continue
		}
		outcome, known := springAccess[s.Name]
		if !known || !waiting {
			// not(), servletPath(), accessDecisionManager() and their like.
			r.lost(s.Line)
			return
		}
		rule := springRule{matches: pending, outcome: outcome, text: springCallText(s), line: s.Line, condition: condition}
		if strings.HasPrefix(s.Name, "has") && strings.Contains(strings.ToUpper(rule.text), "ANONYMOUS") {
			rule.outcome = springUndecided
		}
		if s.Name == "access" && len(s.Args) == 1 {
			a := s.Args[0]
			if assumes, ok := r.manager(&a); ok {
				rule.outcome, rule.assumes = springDenies, assumes
			}
			if a.Kind == facts.JavaNewCode && strings.HasSuffix(a.Name, "WebExpressionAuthorizationManager") && len(a.Args) == 1 {
				a = a.Args[0]
			}
			if a.Value != nil && rule.outcome == springUndecided {
				if text, _, ok := r.l.text(r.at, *a.Value, 0); ok {
					switch d := springExpression(text); {
					case len(d.beans) > 0:
					case d.value == springFalse:
						rule.outcome = springDenies
					case d.value == springTrue:
						rule.outcome = springOpens
					}
				}
			}
		}
		if r.at != r.c.at {
			rule.file = r.at.file
		}
		if len(pending) > 0 {
			r.c.rules = append(r.c.rules, rule)
		}
		pending, waiting = nil, false
	}
	if waiting {
		r.lost(steps[len(steps)-1].Line)
	}
}

// springCallText is a call as written: hasAnyRole("A", "B").
func springCallText(c *facts.JavaCode) string {
	parts := make([]string, len(c.Args))
	for i, a := range c.Args {
		parts[i] = "..."
		if a.Value != nil {
			parts[i] = springExprText(*a.Value)
		}
	}
	return c.Name + "(" + strings.Join(parts, ", ") + ")"
}

// springStatic are the paths of PathRequest.toStaticResources().
var springStatic = []string{"/css/**", "/js/**", "/images/**", "/webjars/**", "/favicon.*", "/*/icons/*"}

// matches reads the arguments of a matcher call.
func (r *springChainReader) matches(name string, args []facts.JavaCode) []springMatch {
	unread := []springMatch{{unread: true}}
	switch name {
	case "anyRequest":
		return []springMatch{{pattern: "/**"}}
	case "regexMatchers", "regexMatcher":
		return unread
	case "dispatcherTypeMatchers":
		for _, a := range args {
			if a.Value == nil || !slices.Contains([]string{"FORWARD", "ERROR", "ASYNC", "INCLUDE"}, a.Value.Text[strings.LastIndexByte(a.Value.Text, '.')+1:]) {
				return unread
			}
		}
		return nil // no request of a client
	}
	var out []springMatch
	method, unknown, endpoints := "", false, false
	pattern := func(e facts.JavaExpr) bool {
		if list := r.loops[e.Text]; e.Kind == facts.JavaName && list != nil {
			out = append(out, springMatch{method: method, listed: list})
			return true
		}
		if e.Kind == facts.JavaName {
			if at, c, ok := r.l.field(r.at, e.Text); ok && c.Type == "String[]" && c.Value.Kind == facts.JavaArray {
				for _, item := range c.Value.Items {
					text, _, ok := r.l.text(at, item, 0)
					if !ok {
						return false
					}
					out = append(out, springMatch{method: method, pattern: text})
				}
				return true
			}
		}
		if e.Kind == facts.JavaArray {
			for _, item := range e.Items {
				text, _, ok := r.l.text(r.at, item, 0)
				if !ok {
					return false
				}
				out = append(out, springMatch{method: method, pattern: text})
			}
			return true
		}
		text, _, ok := r.l.text(r.at, e, 0)
		out = append(out, springMatch{method: method, pattern: text})
		return ok
	}
	for i := range args {
		a := &args[i]
		switch a.Kind {
		case facts.JavaValueCode:
			if a.Value == nil {
				unknown = true
				continue
			}
			text := a.Value.Text
			verb := text[strings.LastIndexByte(text, '.')+1:]
			if i == 0 && a.Value.Kind == facts.JavaName && (strings.HasSuffix(text, "HttpMethod."+verb) && slices.Contains(springRequestMethods, verb)) {
				method = verb
				if len(args) == 1 {
					out = append(out, springMatch{method: method, pattern: "/**"})
				}
				continue
			}
			unknown = !pattern(*a.Value) || unknown
		case facts.JavaCallCode:
			base := a.Object
			for base != nil && base.Kind == facts.JavaCallCode {
				base = base.Object
			}
			from := ""
			if base != nil && base.Value != nil {
				from = base.Value.Text
			}
			switch {
			case strings.HasSuffix(from, "EndpointRequest"):
				// The endpoints of Actuator are no routes of a controller.
				endpoints = true
			case strings.HasSuffix(from, "PathRequest") && a.Name == "atCommonLocations" && len(a.Args) == 0:
				for _, p := range springStatic {
					out = append(out, springMatch{pattern: p})
				}
			case a.Name == "toArray" && r.listOf(a.Object) != nil:
				out = append(out, springMatch{method: method, listed: r.listOf(a.Object)})
			case r.plainMatcher(a):
				out = append(out, r.matches("", a.Args)...)
			default:
				unknown = true
			}
		case facts.JavaNewCode:
			inner := a.Args
			switch a.Name[strings.LastIndexByte(a.Name, '.')+1:] {
			case "AntPathRequestMatcher":
				verb := ""
				if len(inner) >= 2 && inner[1].Value != nil {
					verb = inner[1].Value.Text[strings.LastIndexByte(inner[1].Value.Text, '.')+1:]
					if !slices.Contains(springRequestMethods, verb) {
						unknown = true
					}
				}
				if len(inner) == 0 || len(inner) > 2 {
					unknown = true
					continue
				}
				for _, m := range r.matches("", inner[:1]) {
					m.method = verb
					out = append(out, m)
				}
			case "MvcRequestMatcher":
				if len(inner) != 2 || r.setsBase() {
					unknown = true
					continue
				}
				out = append(out, r.matches("", inner[1:])...)
			case "OrRequestMatcher":
				out = append(out, r.matches("", inner)...)
			default:
				unknown = true
			}
		default:
			unknown = true
		}
	}
	for _, m := range out {
		unknown = unknown || !m.unread && m.listed == nil && !strings.HasPrefix(m.pattern, "/") && m.pattern != "**"
	}
	if unknown || len(args) == 0 || len(out) == 0 && !endpoints {
		out = append(slices.DeleteFunc(out, func(m springMatch) bool { return m.listed == nil && !strings.HasPrefix(m.pattern, "/") }), unread...)
	}
	return out
}

// plainMatcher reports a call that makes a matcher of the path it is given
// and of nothing else: a builder may add a base path.
func (r *springChainReader) plainMatcher(a *facts.JavaCode) bool {
	o := a.Object
	switch {
	case o == nil:
		if a.Name != "antMatcher" && a.Name != "pathPattern" {
			return false
		}
		// Imported by name from the matcher's class.
		return slices.ContainsFunc(r.l.importsOf(r.at.file), func(i facts.BestEffortImport) bool {
			return strings.HasSuffix(i.Name, "AntPathRequestMatcher."+a.Name) || strings.HasSuffix(i.Name, "PathPatternRequestMatcher."+a.Name)
		})
	case o.Kind == facts.JavaValueCode && o.Value != nil:
		class := o.Value.Text[strings.LastIndexByte(o.Value.Text, '.')+1:]
		return class == "AntPathRequestMatcher" && a.Name == "antMatcher" || class == "PathPatternRequestMatcher" && a.Name == "pathPattern"
	case o.Kind == facts.JavaCallCode && o.Name == "withDefaults" && len(o.Args) == 0 && o.Object != nil && o.Object.Value != nil:
		return strings.HasSuffix(o.Object.Value.Text, "PathPatternRequestMatcher") && a.Name == "matcher"
	case o.Kind == facts.JavaNewCode && strings.HasSuffix(o.Name, "MvcRequestMatcher.Builder"):
		return a.Name == "pattern"
	}
	return false
}

// returnsType is the return type of the type's one method of a name without
// parameters, as written; "" when there is none or more than one.
func (l *springLinker) returnsType(t *springType, name string) string {
	re := regexp.MustCompile(`\b([A-Za-z_][\w.]*)(?:<[^;(){}]*>)?\s+` + regexp.QuoteMeta(name) + `\s*\(\s*\)\s*(?:throws[\w\s.,]*)?\{`)
	hits := re.FindAllStringSubmatch(string(springComment.ReplaceAll(l.sources[t.file], nil)), -1)
	if len(hits) != 1 || hits[0][1] == "return" || hits[0][1] == "new" {
		return ""
	}
	return hits[0][1]
}

// setsBase reports that the file gives a matcher another base path.
func (r *springChainReader) setsBase() bool {
	return strings.Contains(string(r.l.sources[r.at.file]), "setServletPath")
}

var springSignsIn = regexp.MustCompile(`SecurityContext|setAuthentication\b`)

// filter notes a filter or configurer of the application that signs users
// in: whether it does so without credentials is not read (LC-V5).
func (r *springChainReader) filter(a *facts.JavaCode) {
	name, typeName := "", ""
	switch {
	case a.Kind == facts.JavaNewCode:
		name, typeName = a.Name, a.Name
	case a.Kind == facts.JavaCallCode:
		name = a.Name + "()"
		if a.Object == nil {
			typeName = r.l.returnsType(r.at, a.Name)
		}
	case a.Value != nil:
		name = a.Value.Text
		for _, m := range r.at.Members {
			if m.Kind == facts.JavaField && m.Name == strings.TrimPrefix(name, "this.") {
				typeName = m.Type.Name
			}
		}
	}
	if typeName != "" {
		d := r.l.resolve(r.at, typeName)
		if d.typ == nil && strings.HasPrefix(d.fqn, "org.springframework.") {
			return
		}
		if d.typ != nil {
			if !r.l.leadsTo(d.typ, springSignsIn) {
				return
			}
			name = d.typ.Path
			if a.Kind == facts.JavaNewCode && len(d.typ.Annotations) == 0 {
				if r.c.own == nil {
					r.c.own = map[string]bool{}
				}
				r.c.own[name] = true
			}
		}
	}
	if name != "" && !slices.Contains(r.c.filters, name) {
		r.c.filters = append(r.c.filters, name)
	}
}
