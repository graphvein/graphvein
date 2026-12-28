package routes

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads what the routes of Spring MVC controllers take and answer
// (ADR 0139): the parameters of the handler as Spring binds them, and the
// type and status it returns. The rows (SH-J*) are those of
// docs/contract/claims/route-shape-spring.md.

// SpringValidationAttribute is the route attribute listing the validation
// annotations of its parameters and body fields, as written (row SH-J22).
const SpringValidationAttribute = "validation"

// springShapes is the route-independent state of shape building.
type springShapes struct {
	l      *springLinker
	depth  int
	app    springAppWide
	models map[string]*springModel
}

func newSpringShapes(l *springLinker, depth int) *springShapes {
	return &springShapes{l: l, depth: depth, app: readSpringAppWide(l.sources, l.rules), models: map[string]*springModel{}}
}

// springShapeInput is what the route pass knows about one route.
type springShapeInput struct {
	t        *springType
	class    springClass
	handler  springHandler
	mapping  springMapping
	method   string
	name     string
	template string
	mounted  bool
}

// springShapeBuild is the state of one route's shape.
type springShapeBuild struct {
	s          *springShapes
	in         springShapeInput
	m          *facts.JavaMethod
	sh         *routeshape.Shape
	parts      []routeshape.Field
	partLine   int
	file       bool
	form       []string // parameters a form may carry too
	pathTypes  map[string]routeshape.Param
	statusOpen bool // the response's status or type may be set in code
	typeOpen   bool
	validation []any
	// reason: @ResponseStatus answers through the server's error page.
	reason bool
}

// attach reads the shape of one route and stores it; a failure is a warning
// and leaves the route without a shape.
func (s *springShapes) attach(attrs map[string]any, in springShapeInput, l *springLinker) {
	refused := func(why any) {
		l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: in.t.file, Code: "route_shape_refused", Severity: "warning", Message: fmt.Sprintf("%s: %v", in.name, why)})
	}
	defer func() {
		if v := recover(); v != nil {
			refused(v)
		}
	}()
	b := &springShapeBuild{s: s, in: in, m: in.handler.method, sh: routeshape.New(s.depth), pathTypes: map[string]routeshape.Param{}}
	if b.m.Result == nil {
		return
	}
	b.request()
	b.path()
	b.response()
	b.assemble()
	value, err := routeshape.ToAttribute(b.sh)
	if err != nil {
		refused(err)
		return
	}
	routeshape.Store(attrs, value)
	routeshape.SetModelUses(attrs, b.sh)
	if len(b.validation) > 0 {
		springShapeTag("validation:attribute")
		attrs[SpringValidationAttribute] = b.validation
	}
}

func (b *springShapeBuild) prov(kind routeshape.Kind, rule string, line int) routeshape.Provenance {
	return routeshape.Provenance{Kind: kind, Rule: rule, File: b.in.t.file, Line: max(line, 1), Chain: []routeshape.Step{}, Confidence: 1}
}

func (b *springShapeBuild) ref(r facts.JavaTypeRef) springRef { return springRef{ref: r, at: b.in.t} }

// other adds a cause in its own words to sections.
func (b *springShapeBuild) other(text string, place *routeshape.Step, sections ...*routeshape.Section) {
	for _, sec := range sections {
		g := routeshape.Gap{Cause: routeshape.CauseOther, Text: text}
		if place != nil {
			g.Places = []routeshape.Step{*place}
		}
		sec.AddGap(g)
	}
}

func (b *springShapeBuild) cause(c routeshape.Cause, line int, sections ...*routeshape.Section) {
	for _, sec := range sections {
		sec.AddGap(routeshape.Gap{Cause: c, Places: []routeshape.Step{{File: b.in.t.file, Line: max(line, 1), Function: b.m.Name}}})
	}
}

// path is row SH-J1.
func (b *springShapeBuild) path() {
	sec := &b.sh.Path
	ev := b.prov(routeshape.Fact, springRowPath, b.in.mapping.annotation.Span.StartLine)
	if !b.in.mounted {
		springShapeTag("path:unknown-prefix")
		b.other("Graphvein doesn't know how this route's path starts, so it may hold other parameters", nil, &sec.Section)
	}
	names := []string{}
	catchAll := false
	for _, segment := range strings.Split(b.in.template, "/") {
		if !strings.HasPrefix(segment, "{") {
			continue
		}
		name := strings.TrimPrefix(strings.Trim(segment, "{}"), "*")
		if name == "" {
			catchAll = true
		} else if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if !b.in.mounted {
		names = names[:0]
		for name := range b.pathTypes {
			names = append(names, name)
		}
		slices.Sort(names)
	}
	for _, name := range names {
		p, typed := b.pathTypes[name]
		if !typed {
			p = routeshape.Param{Name: name, Access: routeshape.Declared, Provenance: ev}
			springShapeTag("path:template")
		} else {
			springShapeTag("path:typed")
		}
		p.Presence = routeshape.Required
		sec.Items = append(sec.Items, p)
	}
	switch {
	case !b.in.mounted:
		sec.State = routeshape.Partial
	case catchAll:
		springShapeTag("path:catch-all")
		sec.State = routeshape.Partial
		b.other("The end of the path takes any text", nil, &sec.Section)
	case len(names) == 0:
		springShapeTag("path:none")
		sec.State, sec.Evidence = routeshape.ProvablyNone, &ev
	default:
		sec.State, sec.Evidence = routeshape.Complete, &ev
	}
}

// springFrameworkTypes are parameter types Spring fills without the caller
// sending anything the shape lists (row SH-J9).
var springFrameworkTypes = map[string]bool{
	"org.springframework.validation.BindingResult": true, "org.springframework.validation.Errors": true, "org.springframework.ui.Model": true, "org.springframework.ui.ModelMap": true,
	"org.springframework.web.util.UriComponentsBuilder": true, "org.springframework.http.HttpMethod": true, "java.security.Principal": true, "org.springframework.security.core.Authentication": true,
	"java.util.Locale": true, "java.util.TimeZone": true, "java.time.ZoneId": true, "javax.servlet.http.HttpSession": true, "jakarta.servlet.http.HttpSession": true,
	"org.springframework.web.bind.support.SessionStatus": true, "org.springframework.web.servlet.mvc.support.RedirectAttributes": true,
}

// springQuietParameter are annotations that leave open where a parameter's
// value comes from.
func (b *springShapeBuild) quiet(a facts.JavaMark) bool {
	r := b.s.l.resolve(b.in.t, a.Name)
	for _, p := range []string{"javax.validation.", "jakarta.validation.", "io.swagger.", "org.springframework.lang.", "org.springframework.format.", "org.springframework.validation.annotation.", "org.hibernate.validator.", "org.jetbrains.annotations.", "org.jspecify.", "org.springframework.data.web.PageableDefault", "org.springframework.data.web.SortDefault", "org.springdoc.", "lombok.NonNull", "java.lang."} {
		if strings.HasPrefix(r.fqn, p) {
			return true
		}
	}
	return a.Name == "SuppressWarnings" || a.Name == "Deprecated"
}

// springBinding is a parameter with what its annotation says.
type springBinding struct {
	facts.JavaParameter
	kind        string // the binding annotation, "" without one
	name        string
	named       bool // the annotation gives the name
	unread      bool // a name or setting that is no constant
	required    string
	defaultText bool
	nullable    bool
}

// binding reads a parameter's annotations.
func (b *springShapeBuild) binding(p facts.JavaParameter) (springBinding, string) {
	out := springBinding{JavaParameter: p, name: p.Name}
	custom := ""
	for _, a := range p.Annotations {
		r := b.s.l.resolve(b.in.t, a.Name)
		simple := a.Name[strings.LastIndexByte(a.Name, '.')+1:]
		if simple == "Nullable" {
			out.nullable = true
		}
		if r.fqn == "org.springframework.security.core.annotation.AuthenticationPrincipal" || r.fqn == "org.springframework.security.core.annotation.CurrentSecurityContext" ||
			r.fqn == springWeb+"RequestAttribute" || r.fqn == springWeb+"SessionAttribute" || r.fqn == "org.springframework.beans.factory.annotation.Value" {
			out.kind = "framework"
			continue
		}
		if r.fqn != springWeb+simple || !slices.Contains([]string{"RequestParam", "PathVariable", "RequestHeader", "CookieValue", "RequestPart", "RequestBody", "ModelAttribute"}, simple) {
			if !b.quiet(a) && custom == "" {
				custom = "@" + a.Name
			}
			continue
		}
		out.kind = simple
		for _, arg := range a.Args {
			switch arg.Name {
			case "value", "name":
				text, _, ok := b.s.l.text(b.in.t, arg.Value, 0)
				if !ok || strings.Contains(text, "${") || strings.Contains(text, "#{") {
					out.unread = true
				} else if text != "" {
					out.name, out.named = text, true
				}
			case "required":
				out.required = arg.Value.Text
				if arg.Value.Kind != facts.JavaBool {
					out.required = "?"
				}
			case "defaultValue":
				// ValueConstants.DEFAULT_NONE is no default.
				out.defaultText = !strings.HasSuffix(arg.Value.Text, "DEFAULT_NONE")
			}
		}
	}
	return out, custom
}

// request reads the handler's parameters (rows SH-J2 to SH-J11, SH-J18).
func (b *springShapeBuild) request() {
	sh, s := b.sh, b.s
	query, header, cookie, body := &sh.Query.Section, &sh.Header.Section, &sh.Cookie.Section, &sh.Body.Section
	all := []*routeshape.Section{query, header, cookie, body}
	reads := []*routeshape.Section{query, header, cookie}
	if s.app.elsewhere != nil {
		b.other("Other code of the app may read the request directly", s.app.elsewhere, all...)
	}
	bodyParameter := slices.ContainsFunc(b.m.Parameters, func(p facts.JavaParameter) bool {
		return slices.ContainsFunc(p.Annotations, func(a facts.JavaMark) bool { return s.l.resolve(b.in.t, a.Name).fqn == springWeb+"RequestBody" })
	})
	for _, parameter := range b.m.Parameters {
		p, custom := b.binding(parameter)
		b.validates("", p.Name, p.Annotations, p.Line)
		r := b.ref(p.Type)
		if p.unread {
			b.other("Graphvein couldn't read the name of the parameter "+p.Name, nil, b.sectionOf(p.kind))
			continue
		}
		n := s.named(r)
		optional := n.fqn == "java.util.Optional"
		if custom != "" && p.kind == "" {
			springShapeTag("param:custom")
			b.other("The app's own code decides what the parameter "+p.Name+" ("+custom+") reads from the request", nil, all...)
			continue
		}
		if p.kind == "" {
			if why := b.inherits(); why != "" && !springFrameworkTypes[n.fqn] && !strings.Contains(n.fqn, ".servlet.") {
				springShapeTag("param:supertype")
				b.other(why, nil, all...)
				continue
			}
		}
		switch p.kind {
		case "framework":
			springShapeTag("param:framework")
		case "PathVariable":
			if slices.Contains(springMaps, n.fqn) {
				continue
			}
			schema := s.schema(r, springText, 0)
			b.pathTypes[p.name] = routeshape.Param{Name: p.name, Access: routeshape.Declared, Presence: routeshape.Required, Schema: &schema, Provenance: b.prov(routeshape.Fact, springRowPath, p.Line)}
		case "RequestParam", "RequestPart":
			if (slices.Contains(springMaps, n.fqn) || n.fqn == "org.springframework.util.MultiValueMap") && p.kind == "RequestParam" && !p.named {
				springShapeTag("query:map")
				b.cause(routeshape.CauseWholeValue, p.Line, query)
				if b.formMethod() {
					b.cause(routeshape.CauseWholeValue, p.Line, body)
				}
				continue
			}
			if b.multipart(p, r, n) {
				continue
			}
			b.param(&sh.Query, p, r, optional, springRowQuery, b.formMethod() && !bodyParameter)
		case "RequestHeader":
			if slices.Contains(springMaps, n.fqn) || n.fqn == "org.springframework.util.MultiValueMap" || n.fqn == "org.springframework.http.HttpHeaders" {
				springShapeTag("header:map")
				b.cause(routeshape.CauseWholeValue, p.Line, header)
				continue
			}
			springShapeTag("header:named")
			b.param(&sh.Header, p, r, optional, springRowHeader, false)
		case "CookieValue":
			springShapeTag("cookie:named")
			if strings.HasSuffix(n.fqn, ".servlet.http.Cookie") {
				p.Type = facts.JavaTypeRef{Name: "java.lang.String"}
				r = b.ref(p.Type)
			}
			b.param(&sh.Cookie, p, r, optional, springRowCookie, false)
		case "RequestBody":
			b.body(p, r, optional || p.required == "false" || p.nullable)
		case "ModelAttribute":
			b.object(p, r, n)
		default:
			b.plain(p, r, n, all, reads)
		}
	}
	b.finishRequest()
}

func (b *springShapeBuild) sectionOf(kind string) *routeshape.Section {
	switch kind {
	case "PathVariable":
		return &b.sh.Path.Section
	case "RequestHeader":
		return &b.sh.Header.Section
	case "CookieValue":
		return &b.sh.Cookie.Section
	case "RequestPart":
		return &b.sh.Body.Section
	}
	return &b.sh.Query.Section
}

// formMethod reports a route whose parameters a form body may carry: the
// Servlet API and Spring's form filter read one for every method with a
// body.
func (b *springShapeBuild) formMethod() bool {
	return b.in.method != "GET" && b.in.method != "HEAD" && b.in.method != "OPTIONS" && b.in.method != "TRACE"
}

// inherits says why a parameter without an annotation may have one: Spring
// also reads those of the method it overrides (row SH-J11).
func (b *springShapeBuild) inherits() string {
	var visit func(t *springType, depth int) string
	visit = func(t *springType, depth int) string {
		for _, name := range t.Supers {
			n := b.s.l.resolve(t, name)
			if n.typ == nil {
				if !springPlainSupertype(n.fqn) && name != "Object" && name != "Comparable" {
					return "The parameters of " + b.m.Name + " may take their annotations from " + name + ", which isn't in the repository"
				}
				continue
			}
			for _, m := range n.typ.Methods {
				if m.Name == b.m.Name && slices.ContainsFunc(m.Parameters, func(p facts.JavaParameter) bool { return len(p.Annotations) > 0 }) {
					return "The parameters of " + b.m.Name + " take their annotations from " + n.typ.Path + ", which Graphvein doesn't read for this route"
				}
			}
			if depth < 8 {
				if why := visit(n.typ, depth+1); why != "" {
					return why
				}
			}
		}
		return ""
	}
	return visit(b.in.t, 0)
}

// param adds one named value (rows SH-J2, SH-J3, SH-J5, SH-J6). form says a
// form body may carry it instead.
func (b *springShapeBuild) param(sec *routeshape.ParamSection, p springBinding, r springRef, optional bool, rule string, form bool) {
	presence := routeshape.Required
	switch {
	case p.required == "?":
		presence = routeshape.PresenceUnknown
	case p.defaultText:
		springShapeTag("query:default")
		presence = routeshape.Optional
	case optional || p.nullable:
		springShapeTag("query:optional")
		presence = routeshape.Optional
	case p.required == "false":
		presence = routeshape.Optional
		if springPrimitive(p.Type) && p.Type.Name != "boolean" {
			// Spring answers a missing value of a primitive type with an
			// error.
			springShapeTag("query:primitive")
			presence = routeshape.PresenceUnknown
		} else {
			springShapeTag("query:optional")
		}
	default:
		springShapeTag("query:required")
	}
	schema := b.s.schema(r, springText, 0)
	b.addParam(sec, routeshape.Param{Name: p.name, Access: routeshape.Declared, Presence: presence, Schema: &schema, Provenance: b.prov(routeshape.Fact, rule, p.Line)}, form)
}

func (b *springShapeBuild) addParam(sec *routeshape.ParamSection, q routeshape.Param, form bool) {
	if form {
		springShapeTag("query:form")
		if q.Presence == routeshape.Required {
			q.Presence = routeshape.PresenceUnknown
		}
		if !slices.Contains(b.form, q.Name) {
			b.form = append(b.form, q.Name)
		}
	}
	for i := range sec.Items {
		o := &sec.Items[i]
		if o.Provenance.Kind != q.Provenance.Kind || o.Name != q.Name && !(sec == &b.sh.Header && strings.EqualFold(o.Name, q.Name)) {
			continue
		}
		// Two parameters read one name: each needs what it needs.
		if q.Presence == routeshape.Required {
			o.Presence = routeshape.Required
		} else if q.Presence == routeshape.PresenceUnknown && o.Presence == routeshape.Optional {
			o.Presence = routeshape.PresenceUnknown
		}
		if o.Schema != nil && q.Schema != nil && !reflect.DeepEqual(*o.Schema, *q.Schema) {
			u := unknownSchema("two parameters read it as different types")
			o.Schema = &u
		}
		return
	}
	sec.Items = append(sec.Items, q)
}

// multipart adds a file or a part of a multipart body (row SH-J8).
func (b *springShapeBuild) multipart(p springBinding, r springRef, n springTypeName) bool {
	item := r
	list := r.ref.Dims == 1
	item.ref.Dims = 0
	if slices.Contains(springLists, n.fqn) || n.fqn == "java.util.Optional" {
		list = n.fqn != "java.util.Optional"
		item = r.arg(0)
	}
	inner := b.s.named(item)
	file := strings.HasSuffix(inner.fqn, ".multipart.MultipartFile") || strings.HasSuffix(inner.fqn, ".servlet.http.Part") || strings.HasSuffix(inner.fqn, ".multipart.FilePart")
	if !file && p.kind != "RequestPart" {
		return false
	}
	f := routeshape.Field{Name: p.name, Presence: routeshape.Required}
	switch {
	case p.required == "?":
		f.Presence = routeshape.PresenceUnknown
	case p.required == "false" || p.nullable || n.fqn == "java.util.Optional" || p.defaultText:
		f.Presence = routeshape.Optional
	}
	if file {
		springShapeTag("multipart:file")
		f.Schema = routeshape.Schema{Type: routeshape.TypeString}
		if list {
			f.Schema = routeshape.Schema{Type: routeshape.TypeArray, Items: &routeshape.Schema{Type: routeshape.TypeString}}
		}
	} else {
		springShapeTag("multipart:part")
		f.Schema = b.s.schema(r, springIn, 0)
	}
	b.addPart(f, p.Line)
	return true
}

func (b *springShapeBuild) addPart(f routeshape.Field, line int) {
	if b.partLine == 0 {
		b.partLine = line
	}
	for _, o := range b.parts {
		if o.Name == f.Name {
			return
		}
	}
	b.parts = append(b.parts, f)
}

// contentType is the media type of consumes or produces, or the fallback
// when neither level names one; nil when it is not one fixed type.
func (b *springShapeBuild) contentType(attribute string, fallback *string) *string {
	list, _ := b.in.mapping.attributes[attribute].([]string)
	if len(list) == 0 && b.in.class.mapping != nil {
		list, _ = b.in.class.mapping.attributes[attribute].([]string)
	}
	if len(list) == 0 {
		return fallback
	}
	if len(list) != 1 {
		return nil
	}
	text := list[0]
	if i := strings.Index(text, "MediaType."); i >= 0 {
		text = springMediaTypes[strings.TrimSuffix(text[i+len("MediaType."):], "_VALUE")]
	} else if t, ok := springMediaTypes[strings.TrimSuffix(text, "_VALUE")]; ok {
		text = t
	}
	if text == "" || !strings.Contains(text, "/") || strings.ContainsAny(text, "!*$ ") && !strings.Contains(text, "; ") {
		return nil
	}
	return &text
}

// springMediaTypes are the constants of MediaType.
var springMediaTypes = map[string]string{"APPLICATION_JSON": "application/json", "APPLICATION_JSON_UTF8": "application/json;charset=UTF-8", "APPLICATION_XML": "application/xml", "APPLICATION_FORM_URLENCODED": "application/x-www-form-urlencoded",
	"MULTIPART_FORM_DATA": "multipart/form-data", "TEXT_PLAIN": "text/plain", "TEXT_HTML": "text/html", "TEXT_XML": "text/xml", "TEXT_EVENT_STREAM": "text/event-stream", "APPLICATION_OCTET_STREAM": "application/octet-stream",
	"APPLICATION_PDF": "application/pdf", "IMAGE_PNG": "image/png", "IMAGE_JPEG": "image/jpeg", "IMAGE_GIF": "image/gif", "APPLICATION_PROBLEM_JSON": "application/problem+json", "APPLICATION_NDJSON": "application/x-ndjson"}

func isJSONType(ct *string) bool {
	if ct == nil {
		return true
	}
	base, _, _ := strings.Cut(*ct, ";")
	return base == "application/json" || strings.HasSuffix(base, "+json")
}

func (b *springShapeBuild) json() *string {
	if b.s.app.formats != nil {
		return nil
	}
	return strp("application/json")
}

// body adds the request body (row SH-J7).
func (b *springShapeBuild) body(p springBinding, r springRef, optional bool) {
	sec := &b.sh.Body
	if a := b.s.app.requestAdvice; a != nil {
		b.other("The app changes request bodies before the handler reads them", a, &sec.Section)
	}
	if optional {
		springShapeTag("body:optional")
		b.other("The body may be left out", nil, &sec.Section)
	}
	if b.s.named(r).fqn == "java.util.Optional" {
		r = r.arg(0)
	}
	n := b.s.named(r)
	c := routeshape.Content{Provenance: b.prov(routeshape.Fact, springRowBody, p.Line)}
	switch {
	case r.ref.Dims == 0 && n.fqn == "java.lang.String" || r.ref.Dims == 1 && n.fqn == "byte":
		springShapeTag("body:text")
		c.ContentType = b.contentType("consumes", nil)
		c.Schema = &routeshape.Schema{Type: routeshape.TypeString}
	case n.fqn == "org.springframework.util.MultiValueMap" || strings.HasPrefix(n.fqn, "org.springframework.core.io.") || strings.HasPrefix(n.fqn, "java.io.") || strings.HasPrefix(n.fqn, "javax.xml.") || strings.HasPrefix(n.fqn, "jakarta.xml."):
		c.ContentType = b.contentType("consumes", nil)
		u := unknownSchema("Graphvein doesn't read a body of the type " + p.Type.Name)
		c.Schema = &u
	default:
		c.ContentType = b.contentType("consumes", b.json())
		if !isJSONType(c.ContentType) {
			u := unknownSchema("Graphvein reads the fields of JSON bodies only")
			c.Schema = &u
			break
		}
		springShapeTag("body:json")
		schema := b.s.schema(r, springIn, 0)
		if b.s.app.requestAdvice != nil {
			schema = unknownSchema("the app changes request bodies before the handler reads them (" + at(b.s.app.requestAdvice) + ")")
		}
		c.Schema = &schema
		if n.typ != nil {
			for _, m := range n.typ.Members {
				if name := springMemberProperty(m); name != "" && m.Kind != facts.JavaSetter {
					b.validatesIn(n.typ, "body", b.s.jsonName(n.typ, name), m.Annotations, m.Line)
				}
			}
		}
	}
	sec.Items = append(sec.Items, c)
}

// springMemberProperty is the property a field, record component, getter or
// setter belongs to, "" when its name is not certain.
func springMemberProperty(m facts.JavaMember) string {
	rest := ""
	switch m.Kind {
	case facts.JavaField, facts.JavaComponent:
		return m.Name
	case facts.JavaGetter:
		if rest = strings.TrimPrefix(m.Name, "get"); rest == m.Name {
			rest = m.Name[2:]
		}
	case facts.JavaSetter:
		rest = m.Name[3:]
	default:
		return ""
	}
	name, _ := springPropertyName(rest)
	return name
}

// jsonName is the name of a property in JSON, as the body's schema lists it.
func (s *springShapes) jsonName(t *springType, property string) string {
	for _, m := range t.Members {
		if springMemberProperty(m) != property {
			continue
		}
		if a := s.jackson(t, m.Annotations); a.name != "" && !a.ignored && a.other == "" {
			return a.name
		}
	}
	return property
}

// object adds the fields of an object Spring fills from the query or a form
// (row SH-J4).
func (b *springShapeBuild) object(p springBinding, r springRef, n springTypeName) {
	sections := []*routeshape.Section{&b.sh.Query.Section}
	if b.formMethod() {
		sections = append(sections, &b.sh.Body.Section)
	}
	unread := func(why string, place *routeshape.Step) {
		springShapeTag("object:not-read")
		b.other(why, place, sections...)
	}
	name := p.Type.Name
	if a := b.s.app.binder; a != nil {
		unread("The app chooses which fields of "+name+" a request can set", a)
		return
	}
	if n.typ == nil || n.typ.Kind != "class" && n.typ.Kind != "record" || r.ref.Dims > 0 {
		unread("Graphvein didn't read the fields of "+name+", which Spring fills from the request", nil)
		return
	}
	// The binder sets bean properties: Jackson's annotations say nothing.
	fields, why := b.s.beanFields(n.typ, 0)
	if why != "" {
		unread(why, nil)
		return
	}
	var nested []string
	for _, f := range fields {
		item := springRef{ref: f.Type, at: f.at}
		list := item.ref.Dims == 1 || slices.Contains(springLists, b.s.named(item).fqn)
		inner := item
		if item.ref.Dims == 1 {
			inner.ref.Dims = 0
		} else if list {
			inner = item.arg(0)
		}
		if file := strings.HasSuffix(b.s.named(inner).fqn, ".multipart.MultipartFile"); file {
			b.addPart(routeshape.Field{Name: f.Name, Presence: routeshape.PresenceUnknown, Schema: routeshape.Schema{Type: routeshape.TypeString}}, p.Line)
			continue
		}
		if !b.s.simple(inner) {
			nested = append(nested, f.Name)
			continue
		}
		springShapeTag("object:fields")
		schema := b.s.schema(item, springText, 0)
		presence := routeshape.Optional
		if f.checked {
			presence = routeshape.PresenceUnknown
		}
		prov := b.prov(routeshape.Fact, springRowObject, f.Line)
		prov.File = f.at.file
		b.addParam(&b.sh.Query, routeshape.Param{Name: f.Name, Access: routeshape.Declared, Presence: presence, Schema: &schema, Provenance: prov}, b.formMethod())
		b.validatesIn(f.at, "query", f.Name, f.Annotations, f.Line)
	}
	if len(nested) > 0 {
		unread("Graphvein doesn't list the names of the nested values in "+routeshape.NamesText(nested)+" of "+name, nil)
	}
}

type springBeanField struct {
	facts.JavaMember
	at      *springType
	checked bool
}

// beanFields are the properties data binding can set: the components of a
// record, or those with a setter of a class it can create without values.
func (s *springShapes) beanFields(t *springType, depth int) ([]springBeanField, string) {
	why := "Graphvein didn't read the fields of " + t.Path + ", which Spring fills from the request"
	if depth > 8 || len(t.TypeParams) > 0 || t.Abstract && depth == 0 || s.openSupertypes(t) != "" {
		return nil, why
	}
	if t.Kind == "record" {
		var out []springBeanField
		for _, m := range t.Members {
			if m.Kind == facts.JavaComponent {
				if slices.ContainsFunc(m.Annotations, func(a facts.JavaMark) bool { return strings.HasSuffix(a.Name, "BindParam") }) {
					return nil, why
				}
				out = append(out, springBeanField{m, t, t.Constructors != "" || springPrimitive(m.Type) || s.constrained(t, m.Annotations)})
			}
		}
		return out, ""
	}
	if depth == 0 && s.noDefaultConstructor(t) != "" {
		return nil, why
	}
	var p springPropertySet
	lombok := s.lombok(t, &p)
	if p.why != "" {
		return nil, why
	}
	var out []springBeanField
	for _, name := range t.Supers {
		if n := s.l.resolve(t, name); n.typ != nil && n.typ.Kind == "class" {
			if len(n.typ.TypeParams) > 0 {
				return nil, why
			}
			up, inner := s.beanFields(n.typ, depth+1)
			if inner != "" {
				return nil, why
			}
			out = append(out, up...)
		}
	}
	put := func(f springBeanField) {
		for i := range out {
			if out[i].Name == f.Name {
				out[i] = f
				return
			}
		}
		out = append(out, f)
	}
	custom := s.repositoryAnnotation(t)
	setters := map[string]bool{}
	for _, m := range t.Members {
		if m.Kind == facts.JavaSetter {
			setters[strings.ToLower(m.Name)] = true
		}
	}
	for _, m := range t.Members {
		switch m.Kind {
		case facts.JavaSetter:
			// The rule of java.beans: "URL" keeps its capitals.
			name, ok := springPropertyName(m.Name[3:])
			if !ok {
				return nil, why
			}
			if !m.Public {
				continue
			}
			m.Name = name
			checked := custom || s.constrained(t, m.Annotations)
			for _, g := range t.Members {
				// A constraint on the getter checks the value too.
				if g.Kind == facts.JavaGetter && springMemberProperty(g) == name {
					checked = checked || s.constrained(t, g.Annotations)
					m.Annotations = append(slices.Clone(m.Annotations), g.Annotations...)
				}
			}
			for _, f := range t.Members {
				if f.Kind == facts.JavaField && f.Name == name {
					checked = checked || s.constrained(t, f.Annotations)
					m.Annotations = append(slices.Clone(m.Annotations), f.Annotations...)
				}
			}
			put(springBeanField{m, t, checked})
		case facts.JavaField:
			before := len(p.list)
			s.lombokAccessors(t, m, springAccessor{ref: springRef{ref: m.Type, at: t}}, lombok, map[string]bool{}, setters, &p)
			if p.why != "" || p.omitted {
				return nil, why
			}
			for _, q := range p.list[before:] {
				if slices.ContainsFunc(q.accessors, func(a springAccessor) bool { return a.kind == facts.JavaSetter }) {
					f := m
					f.Name = q.name
					put(springBeanField{f, t, custom || s.constrained(t, m.Annotations)})
				}
			}
		}
	}
	return out, ""
}

// plain reads a parameter without a binding annotation (rows SH-J3, SH-J4,
// SH-J9 to SH-J11).
func (b *springShapeBuild) plain(p springBinding, r springRef, n springTypeName, all, reads []*routeshape.Section) {
	switch {
	case strings.HasSuffix(n.fqn, ".servlet.http.HttpServletRequest") || strings.HasSuffix(n.fqn, ".servlet.ServletRequest"):
		b.servletRequest(p, all, reads)
	case strings.HasSuffix(n.fqn, ".servlet.http.HttpServletResponse") || strings.HasSuffix(n.fqn, ".servlet.ServletResponse"):
		b.servletResponse(p)
	case springFrameworkTypes[n.fqn]:
		springShapeTag("param:framework")
	case n.fqn == "org.springframework.http.HttpHeaders":
		springShapeTag("header:map")
		b.cause(routeshape.CauseWholeValue, p.Line, &b.sh.Header.Section)
	case n.fqn == "org.springframework.http.HttpEntity" || n.fqn == "org.springframework.http.RequestEntity":
		springShapeTag("body:entity")
		b.cause(routeshape.CauseWholeValue, p.Line, &b.sh.Header.Section)
		b.body(p, r.arg(0), true)
	case n.fqn == "org.springframework.data.domain.Pageable":
		if a := b.s.app.page; a != nil {
			b.other("The app chooses which query parameters ask for a page", a, &b.sh.Query.Section)
			return
		}
		springShapeTag("object:pageable")
		for _, f := range []string{"page", "size", "sort"} {
			schema := routeshape.Schema{Type: routeshape.TypeInteger}
			if f == "sort" {
				schema = routeshape.Schema{Type: routeshape.TypeArray, Items: &routeshape.Schema{Type: routeshape.TypeString}}
			}
			b.addParam(&b.sh.Query, routeshape.Param{Name: f, Access: routeshape.Declared, Presence: routeshape.Optional, Schema: &schema, Provenance: b.prov(routeshape.Fact, springRowObject, p.Line)}, b.formMethod())
		}
	case b.multipart(p, r, n):
		if f := len(b.parts); f > 0 && b.parts[f-1].Name == p.name {
			b.parts[f-1].Presence = routeshape.Optional
		}
	case b.s.simple(r) || r.ref.Dims == 1 && b.s.simple(springRef{ref: facts.JavaTypeRef{Name: r.ref.Name}, at: r.at}):
		springShapeTag("query:implicit")
		if p.required == "" {
			p.required = "false"
		}
		b.param(&b.sh.Query, p, r, false, springRowImplicit, b.formMethod())
	case n.typ != nil && r.ref.Dims == 0:
		b.object(p, r, n)
	default:
		springShapeTag("param:custom")
		b.other("Graphvein didn't read what the parameter "+p.Name+" ("+springTypeText(p.Type)+") takes from the request", nil, all...)
	}
}

func springTypeText(r facts.JavaTypeRef) string {
	text := r.Name
	if len(r.Args) > 0 {
		parts := make([]string, len(r.Args))
		for i, a := range r.Args {
			parts[i] = springTypeText(a)
		}
		text += "<" + strings.Join(parts, ", ") + ">"
	}
	return text + strings.Repeat("[]", r.Dims)
}

// springQuietRequest are the methods of a servlet request that read nothing
// the shape lists.
var springQuietRequest = map[string]bool{"getAttribute": true, "setAttribute": true, "removeAttribute": true, "getSession": true, "getRemoteAddr": true, "getRemoteHost": true, "getRemotePort": true, "getMethod": true, "getRequestURI": true, "getRequestURL": true,
	"getContextPath": true, "getServletPath": true, "getLocale": true, "getServerName": true, "getServerPort": true, "getScheme": true, "getProtocol": true, "isSecure": true, "getUserPrincipal": true, "getRemoteUser": true, "isUserInRole": true,
	"getServletContext": true, "logout": true, "getLocalAddr": true, "getLocalPort": true, "getLocalName": true, "changeSessionId": true, "isRequestedSessionIdValid": true}

// servletRequest reads what the handler asks a servlet request for (row
// SH-J10).
func (b *springShapeBuild) servletRequest(p springBinding, all, reads []*routeshape.Section) {
	for _, u := range b.m.Uses {
		if u.Parameter != p.Name || springQuietRequest[u.Method] {
			continue
		}
		name, ok := "", false
		if u.Argument != nil {
			name, _, ok = b.s.l.text(b.in.t, *u.Argument, 0)
		}
		q := routeshape.Param{Name: name, Access: routeshape.ReadByHandler, Presence: routeshape.PresenceUnknown, Provenance: b.prov(routeshape.ReadInHandler, springRowServlet, u.Line)}
		switch {
		case (u.Method == "getHeader" || u.Method == "getHeaders" || u.Method == "getIntHeader" || u.Method == "getDateHeader") && ok && name != "":
			springShapeTag("servlet:header")
			if strings.EqualFold(name, "cookie") {
				b.cause(routeshape.CauseWholeValue, u.Line, &b.sh.Cookie.Section)
			}
			b.addParam(&b.sh.Header, q, false)
		case (u.Method == "getParameter" || u.Method == "getParameterValues") && ok && name != "":
			springShapeTag("servlet:parameter")
			b.addParam(&b.sh.Query, q, b.formMethod())
		case strings.HasPrefix(u.Method, "getHeader"):
			b.cause(routeshape.CauseWholeValue, u.Line, &b.sh.Header.Section, &b.sh.Cookie.Section)
		case u.Method == "getCookies":
			b.cause(routeshape.CauseWholeValue, u.Line, &b.sh.Cookie.Section)
		default:
			springShapeTag("servlet:other")
			b.cause(routeshape.CauseRequestUse, u.Line, all...)
		}
	}
}

// servletResponse notes what the handler does with a servlet response.
func (b *springShapeBuild) servletResponse(p springBinding) {
	for _, u := range b.m.Uses {
		if u.Parameter != p.Name {
			continue
		}
		switch u.Method {
		case "addCookie", "isCommitted", "getStatus", "setLocale", "setBufferSize", "setContentLength", "setContentLengthLong":
		case "setHeader", "addHeader", "setDateHeader", "setIntHeader", "addDateHeader", "addIntHeader", "setContentType", "setCharacterEncoding":
			b.typeOpen = true
		default:
			springShapeTag("response:written")
			b.statusOpen = true
			b.cause(routeshape.CauseResponseUse, u.Line, &b.sh.Responses.Section)
		}
	}
}

// finishRequest writes the multipart body and the states (row SH-J21).
func (b *springShapeBuild) finishRequest() {
	sh := b.sh
	if len(b.parts) > 0 {
		fields := b.parts
		// The other parameters of a multipart request arrive as fields.
		for i := range sh.Query.Items {
			q := &sh.Query.Items[i]
			if q.Provenance.Kind != routeshape.Fact || !slices.Contains(b.form, q.Name) || q.Schema == nil {
				continue
			}
			f := routeshape.Field{Name: q.Name, Presence: q.Presence, Schema: *q.Schema}
			if !slices.ContainsFunc(fields, func(o routeshape.Field) bool { return o.Name == f.Name }) {
				fields = append(fields, f)
			}
		}
		schema := routeshape.Schema{Type: routeshape.TypeObject, Fields: fields, Additional: routeshape.AdditionalAllowed}
		sh.Body.Items = append(sh.Body.Items, routeshape.Content{ContentType: strp("multipart/form-data"), Schema: &schema, Provenance: b.prov(routeshape.Fact, springRowMultipart, b.partLine)})
	} else if len(b.form) > 0 {
		b.other("A form may carry "+routeshape.NamesText(b.form)+" in the body instead of the query", nil, &sh.Body.Section)
	}
	line := b.in.mapping.annotation.Span.StartLine
	state := func(sec *routeshape.Section, items int, facts bool, rule string) {
		switch {
		case len(sec.Gaps) > 0 || items > 0 && !facts:
			if len(sec.Gaps) == 0 {
				b.causeUnread(sec)
			}
			sec.State = routeshape.Partial
			springShapeTag("state:partial")
			if items == 0 {
				sec.State = routeshape.NotRead
			}
		case items > 0:
			ev := b.prov(routeshape.Fact, rule, line)
			sec.State, sec.Evidence = routeshape.Complete, &ev
			springShapeTag("state:complete")
		default:
			sec.State, sec.Reason = routeshape.NoneFound, routeshape.NoneInHandler
			springShapeTag("state:none_found")
		}
	}
	declared := func(list []routeshape.Param) bool {
		return !slices.ContainsFunc(list, func(p routeshape.Param) bool { return p.Provenance.Kind != routeshape.Fact })
	}
	state(&sh.Query.Section, len(sh.Query.Items), declared(sh.Query.Items), springRowQuery)
	state(&sh.Cookie.Section, len(sh.Cookie.Items), declared(sh.Cookie.Items), springRowCookie)
	if len(sh.Header.Items) > 0 {
		// Filters and interceptors read headers too.
		b.causeUnread(&sh.Header.Section)
	}
	state(&sh.Header.Section, len(sh.Header.Items), declared(sh.Header.Items), springRowHeader)
	state(&sh.Body.Section, len(sh.Body.Items), true, springRowBody)
}

func (b *springShapeBuild) causeUnread(sec *routeshape.Section) {
	sec.AddGap(routeshape.Gap{Cause: routeshape.CauseUnread})
}

// validates lists the validation annotations of a parameter as written (row
// SH-J22).
func (b *springShapeBuild) validates(section, name string, marks []facts.JavaMark, line int) {
	b.validatesIn(b.in.t, section, name, marks, line)
}

func (b *springShapeBuild) validatesIn(t *springType, section, name string, marks []facts.JavaMark, line int) {
	var list []string
	for _, a := range marks {
		r := b.s.l.resolve(t, a.Name)
		if strings.HasPrefix(r.fqn, "javax.validation.constraints.") || strings.HasPrefix(r.fqn, "jakarta.validation.constraints.") || strings.HasPrefix(r.fqn, "org.hibernate.validator.constraints.") {
			list = append(list, springSource(facts.JavaAnnotation{Name: a.Name, Args: a.Args}))
		}
	}
	if len(list) == 0 {
		return
	}
	entry := map[string]any{"name": name, "annotations": list, "file": t.file, "line": line}
	if section == "" {
		section = "parameter"
	}
	entry["section"] = section
	for _, o := range b.validation {
		if reflect.DeepEqual(o, entry) {
			return
		}
	}
	b.validation = append(b.validation, entry)
}

// assemble names the models the shape refers to and adds them.
func (b *springShapeBuild) assemble() {
	names := map[string]string{} // by key
	taken := map[string]bool{}
	var order []string
	var visit func(sc *routeshape.Schema)
	visit = func(sc *routeshape.Schema) {
		if sc == nil {
			return
		}
		if sc.Type == routeshape.TypeRef && names[sc.Ref] == "" {
			m := b.s.models[sc.Ref]
			name := m.name
			if taken[name] && m.view == springOut {
				name = m.name + "_Response"
			}
			for i := 2; taken[name]; i++ {
				name = fmt.Sprintf("%s_%d", m.name, i)
			}
			taken[name] = true
			names[sc.Ref] = name
			order = append(order, sc.Ref)
			for i := range m.schema.Fields {
				visit(&m.schema.Fields[i].Schema)
			}
		}
		for i := range sc.Fields {
			visit(&sc.Fields[i].Schema)
		}
		visit(sc.Items)
	}
	each := func(f func(sc *routeshape.Schema)) {
		for _, sec := range []*routeshape.ParamSection{&b.sh.Path, &b.sh.Query, &b.sh.Header, &b.sh.Cookie} {
			for i := range sec.Items {
				f(sec.Items[i].Schema)
			}
		}
		for i := range b.sh.Body.Items {
			f(b.sh.Body.Items[i].Schema)
		}
		for i := range b.sh.Responses.Items {
			f(b.sh.Responses.Items[i].Schema)
		}
	}
	each(visit)
	var rename func(sc routeshape.Schema) routeshape.Schema
	rename = func(sc routeshape.Schema) routeshape.Schema {
		if sc.Type == routeshape.TypeRef {
			m := b.s.models[sc.Ref]
			if m.schema.Type != routeshape.TypeObject {
				// A type that refers to itself and could not be read.
				sc = m.schema
			} else {
				sc.Ref = names[sc.Ref]
			}
		}
		fields := slices.Clone(sc.Fields)
		for i := range fields {
			fields[i].Schema = rename(fields[i].Schema)
		}
		sc.Fields = fields
		if sc.Items != nil {
			items := rename(*sc.Items)
			sc.Items = &items
		}
		return sc
	}
	each(func(sc *routeshape.Schema) {
		if sc != nil {
			*sc = rename(*sc)
		}
	})
	for _, key := range order {
		m := b.s.models[key]
		if m.schema.Type != routeshape.TypeObject {
			continue
		}
		kind := routeshape.Fact
		if m.view == springOut {
			kind = routeshape.Returned
		}
		b.sh.Models = append(b.sh.Models, routeshape.Model{Name: names[key], Schema: rename(m.schema), Provenance: routeshape.Provenance{Kind: kind, Rule: springRowJSON, File: m.file, Line: max(m.line, 1), Chain: []routeshape.Step{}, Confidence: 1}})
	}
}
