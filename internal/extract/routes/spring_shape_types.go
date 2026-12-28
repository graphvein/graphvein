package routes

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the Java types a Spring MVC handler names as schemas (rows
// SH-J12 to SH-J18 of docs/contract/claims/route-shape-spring.md).

// springRef is a type written in the scope of a type declaration, with what
// the type parameters of that declaration stand for.
type springRef struct {
	ref  facts.JavaTypeRef
	at   *springType
	with map[string]springRef
}

func (r springRef) arg(i int) springRef {
	if i >= len(r.ref.Args) {
		return springRef{ref: facts.JavaTypeRef{Name: "?"}, at: r.at}
	}
	return springRef{ref: r.ref.Args[i], at: r.at, with: r.with}
}

// springView is what reads or writes a value.
type springView int

const (
	springIn   springView = iota // JSON of a request
	springOut                    // JSON of a response
	springText                   // text of a path, query, header or cookie
)

// springTypeName is a type name's meaning: a type of the repository, or the
// fully qualified name of another one ("java.lang.String"); why says why
// it has none.
type springTypeName struct {
	typ  *springType
	fqn  string
	name string
	why  string
}

// filled follows type parameters to what they stand for.
func (r springRef) filled() (springRef, bool) {
	for i := 0; i < 16; i++ {
		to, ok := r.with[r.ref.Name]
		if !ok {
			return r, true
		}
		springShapeTag("generic:filled")
		to.ref.Dims += r.ref.Dims
		r = to
	}
	return r, false
}

func (s *springShapes) named(r springRef) springTypeName {
	name := r.ref.Name
	if name == "" || name == "?" {
		return springTypeName{name: name, why: "the code doesn't name the type"}
	}
	if slices.Contains(r.at.TypeParams, name) {
		return springTypeName{name: name, why: "the type " + name + " isn't given a value here"}
	}
	if name[0] >= 'a' && name[0] <= 'z' && !strings.Contains(name, ".") {
		return springTypeName{name: name, fqn: name} // a primitive type
	}
	if lang, ok := strings.CutPrefix(name, "java.lang."); ok {
		return springTypeName{name: lang, fqn: name}
	}
	n := s.l.resolve(r.at, name)
	switch {
	case n.many:
		return springTypeName{name: name, why: name + " is declared more than once"}
	case n.hidden != "":
		return springTypeName{name: name, why: name + " may be declared in " + n.hidden + ", which has a syntax error"}
	case n.typ != nil:
		return springTypeName{name: n.typ.Path, typ: n.typ, fqn: n.fqn}
	case n.fqn != "":
		return springTypeName{name: name, fqn: n.fqn}
	case springJavaLang[name]:
		return springTypeName{name: name, fqn: "java.lang." + name}
	}
	return springTypeName{name: name, why: "Graphvein couldn't find where " + name + " is declared"}
}

var (
	springIntegers = []string{"int", "long", "short", "byte", "java.lang.Integer", "java.lang.Long", "java.lang.Short", "java.lang.Byte", "java.math.BigInteger", "java.util.OptionalInt", "java.util.OptionalLong"}
	springNumbers  = []string{"double", "float", "java.lang.Double", "java.lang.Float", "java.math.BigDecimal", "java.lang.Number", "java.util.OptionalDouble"}
	springStrings  = []string{"char", "java.lang.String", "java.lang.Character", "java.lang.CharSequence", "java.util.UUID", "java.net.URI", "java.net.URL", "java.util.Locale", "java.util.Currency", "java.util.TimeZone", "java.time.ZoneId"}
	springDates    = []string{"java.util.Date", "java.sql.Timestamp", "java.util.Calendar", "java.time.LocalDate", "java.time.LocalDateTime", "java.time.LocalTime", "java.time.Instant", "java.time.ZonedDateTime", "java.time.OffsetDateTime", "java.time.OffsetTime"}
	springLists    = []string{"java.util.List", "java.util.ArrayList", "java.util.LinkedList", "java.util.Collection", "java.util.Set", "java.util.HashSet", "java.util.LinkedHashSet", "java.util.SortedSet", "java.util.TreeSet", "java.lang.Iterable", "java.util.stream.Stream"}
	springMaps     = []string{"java.util.Map", "java.util.HashMap", "java.util.LinkedHashMap", "java.util.TreeMap", "java.util.SortedMap", "java.util.concurrent.ConcurrentMap", "java.util.concurrent.ConcurrentHashMap"}
)

// simple reports the types Spring binds from one text without an
// annotation (BeanUtils.isSimpleProperty).
func (s *springShapes) simple(r springRef) bool {
	r, ok := r.filled()
	if !ok || r.ref.Dims > 1 {
		return false
	}
	n := s.named(r)
	if n.typ != nil {
		return n.typ.Kind == "enum"
	}
	for _, list := range [][]string{springIntegers[:len(springIntegers)-2], springNumbers[:len(springNumbers)-1], springStrings, springDates, {"boolean", "java.lang.Boolean"}} {
		if slices.Contains(list, n.fqn) {
			return true
		}
	}
	return false
}

func at(place *routeshape.Step) string {
	return fmt.Sprintf("%s:%d", place.File, place.Line)
}

// schema is the schema of a type in a view. Types of the repository are
// models, referred to by key until the route's shape is assembled.
func (s *springShapes) schema(r springRef, view springView, depth int) routeshape.Schema {
	if depth > routeshape.MaxSchemaDepth-4 {
		return unknownSchema("the type is nested too deeply")
	}
	r, ok := r.filled()
	if !ok {
		return unknownSchema("the type is nested too deeply")
	}
	if r.ref.Dims > 0 {
		item := r
		item.ref.Dims--
		if item.ref.Dims == 0 && item.ref.Name == "byte" && view != springText {
			springShapeTag("type:scalar")
			return routeshape.Schema{Type: routeshape.TypeString} // Base64
		}
		if item.ref.Dims == 0 && item.ref.Name == "char" && view != springText {
			springShapeTag("type:scalar")
			return routeshape.Schema{Type: routeshape.TypeString} // one text
		}
		springShapeTag("type:list")
		items := s.schema(item, view, depth+1)
		return routeshape.Schema{Type: routeshape.TypeArray, Items: &items}
	}
	n := s.named(r)
	switch {
	case n.why != "":
		if r.ref.Name == "?" || slices.Contains(r.at.TypeParams, r.ref.Name) {
			springShapeTag("generic:open")
		} else {
			springShapeTag("type:not-read")
		}
		return unknownSchema(n.why)
	case view != springText && s.changedType(n, 0) != nil:
		return unknownSchema("the app writes " + n.name + " in its own way (" + at(s.changedType(n, 0)) + ")")
	case n.typ != nil:
		return s.repositoryType(r, n.typ, view, depth)
	case slices.Contains(springIntegers, n.fqn):
		springShapeTag("type:scalar")
		return routeshape.Schema{Type: routeshape.TypeInteger}
	case slices.Contains(springNumbers, n.fqn):
		springShapeTag("type:scalar")
		return routeshape.Schema{Type: routeshape.TypeNumber}
	case n.fqn == "boolean" || n.fqn == "java.lang.Boolean":
		springShapeTag("type:scalar")
		return routeshape.Schema{Type: routeshape.TypeBoolean}
	case slices.Contains(springStrings, n.fqn):
		springShapeTag("type:scalar")
		return routeshape.Schema{Type: routeshape.TypeString}
	case slices.Contains(springDates, n.fqn):
		return s.date(n, view)
	case n.fqn == "java.util.Optional":
		springShapeTag("type:optional")
		out := s.schema(r.arg(0), view, depth+1)
		if view != springText && out.Type != routeshape.TypeUnknown {
			out.Nullable = true
		}
		return out
	case slices.Contains(springLists, n.fqn):
		springShapeTag("type:list")
		items := s.schema(r.arg(0), view, depth+1)
		return routeshape.Schema{Type: routeshape.TypeArray, Items: &items}
	case slices.Contains(springMaps, n.fqn) && view != springText:
		springShapeTag("type:map")
		return routeshape.Schema{Type: routeshape.TypeObject, Fields: []routeshape.Field{}, Additional: routeshape.AdditionalAllowed}
	case n.fqn == "java.lang.Object":
		springShapeTag("type:not-read")
		return unknownSchema("Object holds any value")
	}
	springShapeTag("type:not-read")
	return unknownSchema(n.name + " isn't declared in the repository")
}

// changedType is where the app adds a serializer for a type or one of its
// supertypes, nil when it adds none.
func (s *springShapes) changedType(n springTypeName, depth int) *routeshape.Step {
	if place := s.app.types[springBoxed(n.fqn[strings.LastIndexByte(n.fqn, '.')+1:])]; place != nil {
		return place
	}
	if n.typ == nil || depth > 8 {
		return nil
	}
	for _, name := range n.typ.Supers {
		if up := s.l.resolve(n.typ, name); up.typ != nil {
			if place := s.changedType(springTypeName{fqn: up.fqn, typ: up.typ}, depth+1); place != nil {
				return place
			}
		}
	}
	return nil
}

func (s *springShapes) date(n springTypeName, view springView) routeshape.Schema {
	switch {
	case view == springText:
	case s.app.dates != nil:
		springShapeTag("type:not-read")
		return unknownSchema("the app chooses how dates are written (" + at(s.app.dates) + ")")
	case s.app.mapper != nil:
		springShapeTag("type:not-read")
		return unknownSchema("the app sets up its own JSON mapper (" + at(s.app.mapper) + "), which decides how dates are written")
	case len(s.l.apps) == 0:
		springShapeTag("type:not-read")
		return unknownSchema("a date is text or a number, depending on the app's JSON settings")
	}
	springShapeTag("type:date")
	return routeshape.Schema{Type: routeshape.TypeString}
}

// springModel is a type of the repository read in one view, or with the
// arguments of one use.
type springModel struct {
	key, name string
	view      springView
	schema    routeshape.Schema
	refs      []string
	file      string
	line      int
	done      bool
}

// refText is the canonical text of a type, for a model's key.
func (s *springShapes) refText(r springRef, depth int) string {
	r, ok := r.filled()
	if !ok || depth > 6 {
		return "…"
	}
	n := s.named(r)
	text := n.fqn
	if n.why != "" {
		text = "?"
	}
	if len(r.ref.Args) > 0 {
		parts := make([]string, len(r.ref.Args))
		for i := range r.ref.Args {
			parts[i] = s.refText(r.arg(i), depth+1)
		}
		text += "<" + strings.Join(parts, ",") + ">"
	}
	return text + strings.Repeat("[]", r.ref.Dims)
}

func (s *springShapes) repositoryType(r springRef, t *springType, view springView, depth int) routeshape.Schema {
	if t.Kind == "enum" {
		out := s.enum(t, view)
		out.Decls = springDecl(t)
		return out
	}
	if view != springText && s.app.json == nil {
		switch s.container(t, 0) {
		case "map":
			springShapeTag("type:map")
			return routeshape.Schema{Type: routeshape.TypeObject, Fields: []routeshape.Field{}, Additional: routeshape.AdditionalAllowed, Decls: springDecl(t)}
		case "list":
			springShapeTag("type:list")
			items := unknownSchema("Graphvein doesn't read what " + t.Path + " holds")
			return routeshape.Schema{Type: routeshape.TypeArray, Items: &items, Decls: springDecl(t)}
		}
	}
	if view == springText {
		springShapeTag("type:not-read")
		return unknownSchema("Graphvein doesn't read how text becomes " + t.Path)
	}
	text := s.refText(r, 0)
	if strings.Contains(text, "…") {
		return unknownSchema("the type is nested too deeply")
	}
	key := fmt.Sprintf("%s@%s#%d", text, t.file, view)
	m := s.models[key]
	if m == nil {
		m = &springModel{key: key, name: t.Path[strings.LastIndexByte(t.Path, '.')+1:], view: view, file: t.file, line: t.Span.EndLine}
		for i := range r.ref.Args {
			a, _ := r.arg(i).filled()
			if n := s.named(a); n.why == "" {
				m.name += "_" + n.name[strings.LastIndexByte(n.name, '.')+1:]
			}
		}
		s.models[key] = m
		with := map[string]springRef{}
		for i, p := range t.TypeParams {
			if len(r.ref.Args) > 0 {
				with[p] = r.arg(i)
			}
		}
		m.schema = s.object(t, with, view)
		m.schema.Decls = springDecl(t)
		m.done = true
	}
	if m.done && m.schema.Type != routeshape.TypeObject {
		return m.schema // a reason, or what another type gives, needs no name
	}
	return routeshape.Schema{Type: routeshape.TypeRef, Ref: key}
}

// container is "map" or "list" for a class that extends one of the JDK's:
// Jackson writes its entries, never its fields.
func (s *springShapes) container(t *springType, depth int) string {
	if t.Kind != "class" || t.Extends == nil || depth > 8 || s.jacksonOf(t, t.Annotations) != "" {
		return ""
	}
	n := s.l.resolve(t, t.Extends.Name)
	switch {
	case n.typ != nil:
		return s.container(n.typ, depth+1)
	case slices.Contains(springMaps, n.fqn):
		return "map"
	case slices.Contains(springLists, n.fqn):
		return "list"
	}
	return ""
}

func springDecl(t *springType) []string {
	if t.Node == "" {
		return nil
	}
	return []string{t.Node}
}

func (s *springShapes) enum(t *springType, view springView) routeshape.Schema {
	no := func(why string) routeshape.Schema {
		springShapeTag("enum:not-read")
		return unknownSchema(why)
	}
	if view == springText {
		if s.app.converter != nil {
			return no("the app converts text to its own types (" + at(s.app.converter) + ")")
		}
	} else {
		if s.app.json != nil {
			return no("the app changes how JSON is read and written (" + at(s.app.json) + ")")
		}
		if s.app.enums != nil {
			return no("the app chooses how enums are written (" + at(s.app.enums) + ")")
		}
		if a := s.jacksonOf(t, t.Annotations); a != "" {
			return no("@" + a + " changes how " + t.Path + " is written")
		}
	}
	out := routeshape.Schema{Type: routeshape.TypeEnum}
	for _, m := range t.Members {
		if m.Static {
			// @JsonCreator decides how a request is read, not how a value is
			// written.
			if view == springIn {
				return no("an annotation on " + m.Name + " changes how " + t.Path + " is read")
			}
			continue
		}
		if view != springText && m.Kind != facts.JavaEnumValue {
			if a := s.jackson(t, m.Annotations); a.other != "" || a.named || a.ignored {
				return no("an annotation in " + t.Path + " changes how it is written")
			}
		}
		if m.Kind != facts.JavaEnumValue {
			continue
		}
		name := m.Name
		if view != springText {
			a := s.jackson(t, m.Annotations)
			if a.other != "" || a.ignored || a.named && a.name == "" {
				return no("an annotation in " + t.Path + " changes how it is written")
			}
			if a.name != "" {
				name = a.name
			}
		}
		out.Enum = append(out.Enum, name)
	}
	// An interface may carry @JsonValue.
	if len(out.Enum) == 0 || view != springText && s.openSupertypes(t) != "" {
		return no("Graphvein couldn't read the values of " + t.Path)
	}
	for _, super := range t.Supers {
		if n := s.l.resolve(t, super); n.typ != nil && view != springText {
			for _, m := range n.typ.Members {
				if a := s.jackson(n.typ, m.Annotations); a.other != "" || a.named {
					return no("an annotation in " + n.typ.Path + " changes how " + t.Path + " is written")
				}
			}
			if s.jacksonOf(n.typ, n.typ.Annotations) != "" {
				return no("an annotation on " + n.typ.Path + " changes how " + t.Path + " is written")
			}
		}
	}
	springShapeTag("enum:constants")
	return out
}

// springJackson is what the annotations of a member say to Jackson.
type springJackson struct {
	name    string // @JsonProperty("...")
	named   bool   // an annotation that makes the member a property
	ignored bool
	kept    bool // @JsonIgnore(false)
	access  string
	pattern bool   // @JsonFormat with a pattern
	in, out string // the annotation that changes the value in one view
	other   string // an annotation the rows don't read
}

func isJackson(fqn string) bool {
	return strings.HasPrefix(fqn, "com.fasterxml.jackson.") || strings.HasPrefix(fqn, "tools.jackson.")
}

// springInert are the packages of annotations that say nothing to Jackson.
var springInert = []string{"java.", "javax.", "jakarta.", "lombok.", "org.springframework.", "org.hibernate.", "io.swagger.", "org.springdoc.", "com.baomidou.", "org.mapstruct.", "org.jetbrains.", "org.apache.", "javafx.", "edu.umd.", "com.github.pagehelper.", "com.google.common.", "org.checkerframework.", "org.jspecify.", "tk.mybatis.", "com.alibaba.excel.", "cn.idev.excel.", "org.elasticsearch.", "org.mongodb.", "com.querydsl."}

// jackson reads the annotations of a member (rows SH-J12, SH-J17).
func (s *springShapes) jackson(t *springType, marks []facts.JavaMark) springJackson {
	var out springJackson
	for _, a := range marks {
		r := s.l.resolve(t, a.Name)
		simple := a.Name[strings.LastIndexByte(a.Name, '.')+1:]
		if !isJackson(r.fqn) {
			switch {
			case r.typ != nil && s.carriesJackson(r.typ, 0),
				r.typ == nil && r.fqn == "" && strings.HasPrefix(simple, "Json"):
				out.other = simple
			case r.typ == nil && r.fqn != "" && !slices.ContainsFunc(springInert, func(p string) bool { return strings.HasPrefix(r.fqn, p) }):
				// A library's annotation may carry Jackson's.
				out.in, out.out = simple, simple
			}
			continue
		}
		value := func(name string) (facts.JavaExpr, bool) {
			for _, arg := range a.Args {
				if arg.Name == name {
					return arg.Value, true
				}
			}
			return facts.JavaExpr{}, false
		}
		switch simple {
		case "JsonProperty", "JsonGetter", "JsonSetter":
			out.named = true
			if e, ok := value("value"); ok {
				text, _, read := s.l.text(t, e, 0)
				if !read {
					out.other = simple
				} else if text != "" {
					if out.name != "" && out.name != text {
						out.other = simple
					}
					out.name = text
				}
			}
			if e, ok := value("access"); ok {
				out.access = e.Text[strings.LastIndexByte(e.Text, '.')+1:]
			}
		case "JsonIgnore":
			e, ok := value("value")
			switch {
			case !ok || e.Kind == facts.JavaBool && e.Text == "true":
				out.ignored = true
			case e.Kind != facts.JavaBool:
				out.other = simple
			default:
				out.kept = true
			}
		case "JsonFormat":
			_, pattern := value("pattern")
			_, shape := value("shape")
			if pattern && !shape {
				out.pattern = true
			} else if e, _ := value("shape"); shape && strings.HasSuffix(e.Text, "STRING") {
				out.pattern = true
			} else if shape {
				out.in, out.out = simple, simple
			}
		case "JsonIgnoreProperties", "JsonIncludeProperties":
			out.in, out.out = simple, simple // fewer fields of the value
		case "JsonSerialize":
			out.out = simple
		case "JsonDeserialize":
			out.in = simple
		case "JsonAlias", "JsonInclude", "JsonPropertyDescription", "JsonView", "JsonManagedReference", "JsonMerge", "JsonEnumDefaultValue":
		default:
			out.other = simple
		}
	}
	return out
}

// carriesJackson reports an annotation of the repository that holds one of
// Jackson's.
func (s *springShapes) carriesJackson(t *springType, depth int) bool {
	if depth > 4 {
		return true
	}
	for _, a := range t.Annotations {
		r := s.l.resolve(t, a.Name)
		if isJackson(r.fqn) || r.fqn == "" && strings.Contains(a.Name, "Jackson") || r.typ != nil && r.typ != t && s.carriesJackson(r.typ, depth+1) {
			return true
		}
	}
	return false
}

// springPlainJackson are the class annotations of Jackson that change
// neither the names nor the types of the fields.
var springPlainJackson = map[string]bool{"JsonInclude": true, "JsonPropertyOrder": true, "JsonRootName": true, "JsonTypeName": true, "JsonClassDescription": true, "JsonIgnoreProperties": true}

// jacksonOf is the first class annotation of a type that changes its JSON
// in a way the rows don't read, "" when none does.
func (s *springShapes) jacksonOf(t *springType, list []facts.JavaAnnotation) string {
	for _, a := range list {
		r := s.l.resolve(t, a.Name)
		simple := a.Name[strings.LastIndexByte(a.Name, '.')+1:]
		if isJackson(r.fqn) && !springPlainJackson[simple] || r.typ != nil && r.typ.Kind == "annotation" && s.carriesJackson(r.typ, 0) || r.fqn == "" && r.typ == nil && strings.HasPrefix(simple, "Json") {
			return simple
		}
		if simple == "JsonIgnoreProperties" {
			for _, arg := range a.Args {
				if arg.Name != "value" && arg.Name != "ignoreUnknown" && !((arg.Name == "allowGetters" || arg.Name == "allowSetters") && arg.Value.Kind == facts.JavaBool) {
					return simple
				}
			}
		}
	}
	return ""
}

// openSupertypes is the first supertype outside the repository that may
// carry properties or annotations of its own, "" when there is none.
func (s *springShapes) openSupertypes(t *springType) string {
	for _, name := range t.Supers {
		n := s.l.resolve(t, name)
		if n.typ != nil {
			continue
		}
		switch {
		case n.fqn == "java.io.Serializable" || n.fqn == "" && (name == "Comparable" || name == "Cloneable" || name == "Record" || name == "Object") && !n.many && n.hidden == "":
		default:
			return name
		}
	}
	return ""
}

// springAccessor is one way Jackson reads or writes a property.
type springAccessor struct {
	kind     string // as JavaMember.Kind
	visible  bool
	final    bool
	jackson  springJackson
	ref      springRef
	line     int
	presence routeshape.Presence
}

type springProperty struct {
	name      string // the implicit name
	accessors []springAccessor
}

// springPropertySet collects the properties of a class with its superclasses.
type springPropertySet struct {
	list []*springProperty
	// ignored are the names @JsonIgnoreProperties leaves out.
	ignored []string
	// omitted says that a property was left out because its name or place
	// is not certain.
	omitted bool
	why     string // the type is not read
	form    string
	// included is set when null values are left out of a response.
	included bool
}

func (p *springPropertySet) refuse(form, why string) {
	if p.why == "" {
		p.form, p.why = form, why
	}
}

func (p *springPropertySet) add(name string, a springAccessor) {
	for _, q := range p.list {
		if q.name != name {
			continue
		}
		for i := range q.accessors {
			if q.accessors[i].kind == a.kind {
				a.jackson = a.jackson.over(q.accessors[i].jackson)
				q.accessors[i] = a // the subclass stands
				return
			}
		}
		q.accessors = append(q.accessors, a)
		return
	}
	p.list = append(p.list, &springProperty{name: name, accessors: []springAccessor{a}})
}

// over is what the annotations of an overriding accessor say together with
// those of the one it overrides: Jackson keeps an inherited annotation that
// the accessor does not repeat.
func (a springJackson) over(up springJackson) springJackson {
	if !a.named {
		a.name, a.named, a.access = up.name, up.named, up.access
	}
	a.ignored = a.ignored || up.ignored && !a.kept
	a.pattern = a.pattern || up.pattern
	if a.in == "" {
		a.in = up.in
	}
	if a.out == "" {
		a.out = up.out
	}
	if a.other == "" {
		a.other = up.other
	}
	return a
}

// springPropertyName is the property a getter or setter's rest names
// ("OrderId" is "orderId"); ok is false where Jackson's versions and
// settings disagree ("URL").
func springPropertyName(rest string) (string, bool) {
	upper := func(c byte) bool { return c >= 'A' && c <= 'Z' }
	if rest == "" || rest[0] >= 0x80 || len(rest) > 1 && upper(rest[0]) && upper(rest[1]) {
		return "", false
	}
	if upper(rest[0]) {
		return string(rest[0]+'a'-'A') + rest[1:], true
	}
	return rest, true
}

// object reads a class or record as Jackson does (rows SH-J12, SH-J13).
func (s *springShapes) object(t *springType, with map[string]springRef, view springView) routeshape.Schema {
	refuse := func(form, why string) routeshape.Schema {
		springShapeTag(form)
		return unknownSchema(why)
	}
	if s.app.json != nil {
		return refuse("json:annotation", "the app changes how JSON is read and written ("+at(s.app.json)+")")
	}
	if t.Kind == "interface" || t.Abstract || t.Kind == "annotation" {
		return refuse("json:interface", t.Path+" is implemented by other classes, which decide its fields")
	}
	if view == springIn && t.Inner {
		return refuse("json:constructor", t.Path+" is an inner class, which Jackson can't create")
	}
	var p springPropertySet
	s.collect(t, with, view, &p, 0)
	if p.why != "" {
		return refuse(p.form, p.why)
	}
	if view == springIn && t.Kind != "record" {
		if why := s.noDefaultConstructor(t); why != "" {
			return refuse("json:constructor", why)
		}
	}
	out := routeshape.Schema{Type: routeshape.TypeObject, Fields: []routeshape.Field{}, Additional: routeshape.AdditionalUnknown}
	switch {
	case p.omitted:
	case view == springIn && s.app.mapper == nil && len(s.l.apps) > 0:
		out.Additional = routeshape.AdditionalAllowed
	case view == springOut && t.Kind == "record":
		out.Additional = routeshape.AdditionalForbidden
	}
	seen := map[string]bool{}
	for _, q := range p.list {
		f, keep, why := s.property(t, q, view, &p)
		if why != "" {
			return refuse("json:annotation", why)
		}
		if !keep || slices.Contains(p.ignored, f.Name) || slices.Contains(p.ignored, q.name) {
			continue
		}
		if seen[f.Name] {
			return refuse("json:annotation", "two fields of "+t.Path+" have the name "+f.Name)
		}
		seen[f.Name] = true
		out.Fields = append(out.Fields, f)
	}
	if p.omitted {
		out.Additional = routeshape.AdditionalUnknown
	}
	if len(out.Fields) == 0 {
		return refuse("type:not-read", "Graphvein found no field of "+t.Path+" that JSON holds")
	}
	if t.Kind == "record" {
		springShapeTag("json:record")
	} else {
		springShapeTag("json:class")
	}
	return out
}

// property applies Jackson's order: ignored accessors go first, then those
// of the other direction, then the ones that are not visible.
func (s *springShapes) property(t *springType, q *springProperty, view springView, p *springPropertySet) (routeshape.Field, bool, string) {
	var kept []springAccessor
	visible, ignored, named := false, false, false
	name, access := "", ""
	for _, a := range q.accessors {
		visible = visible || a.visible || a.jackson.named
		ignored = ignored || a.jackson.ignored
		named = named || a.jackson.named && !a.jackson.ignored
		if a.jackson.other != "" {
			return routeshape.Field{}, false, "@" + a.jackson.other + " changes the fields of " + t.Path
		}
	}
	if !visible || ignored && !named {
		if ignored {
			springShapeTag("json:ignored")
		} else {
			springShapeTag("json:hidden")
		}
		return routeshape.Field{}, false, ""
	}
	for _, a := range q.accessors {
		if a.jackson.ignored {
			springShapeTag("json:one-way")
			continue
		}
		if a.jackson.name != "" {
			if name != "" && name != a.jackson.name {
				return routeshape.Field{}, false, "the annotations of " + q.name + " in " + t.Path + " give it two names"
			}
			name = a.jackson.name
		}
		if a.jackson.access != "" && a.jackson.access != "AUTO" {
			access = a.jackson.access
		}
		kept = append(kept, a)
	}
	switch access {
	case "":
	case "READ_ONLY", "WRITE_ONLY":
		springShapeTag("json:one-way")
		if (access == "READ_ONLY") == (view == springIn) {
			return routeshape.Field{}, false, ""
		}
	default:
		return routeshape.Field{}, false, "@JsonProperty changes the fields of " + t.Path
	}
	find := func(kind string, any bool) *springAccessor {
		for i := range kept {
			if kept[i].kind == kind && (any || kept[i].visible || kept[i].jackson.named) {
				return &kept[i]
			}
		}
		return nil
	}
	var use *springAccessor
	getter := find(facts.JavaGetter, false)
	if view == springOut {
		if use = getter; use == nil {
			use = find(facts.JavaComponent, true)
		}
		if use == nil {
			use = find(facts.JavaField, access == "WRITE_ONLY")
		}
	} else {
		if use = find(facts.JavaComponent, true); use == nil {
			use = find(facts.JavaSetter, true)
		}
		if use == nil {
			// A getter makes the private field behind it writable.
			use = find(facts.JavaField, getter != nil || access == "WRITE_ONLY")
			if use != nil && use.final {
				p.omitted = true
				return routeshape.Field{}, false, ""
			}
		}
		if use == nil && getter != nil {
			p.omitted = true // Jackson fills some lists through their getter
		}
	}
	if use == nil {
		springShapeTag("json:one-way")
		return routeshape.Field{}, false, ""
	}
	f := routeshape.Field{Name: q.name, Presence: routeshape.PresenceUnknown}
	if name != "" {
		springShapeTag("json:renamed")
		f.Name = name
	}
	changed, pattern := "", false
	for _, a := range kept {
		pattern = pattern || a.jackson.pattern
		if view == springIn && a.jackson.in != "" {
			changed = a.jackson.in
		} else if view == springOut && a.jackson.out != "" {
			changed = a.jackson.out
		}
	}
	n := s.named(use.ref)
	switch {
	case changed != "":
		springShapeTag("json:annotation")
		f.Schema = unknownSchema("@" + changed + " decides how the value is written")
	case pattern && use.ref.ref.Dims == 0 && slices.Contains(springDates, n.fqn):
		springShapeTag("type:date")
		f.Schema = routeshape.Schema{Type: routeshape.TypeString}
	case pattern && n.fqn != "java.lang.String":
		springShapeTag("json:annotation")
		f.Schema = unknownSchema("@JsonFormat decides how the value is written")
	default:
		f.Schema = s.schema(use.ref, view, 0)
	}
	if view == springIn {
		presence := routeshape.Optional
		for _, a := range kept {
			if a.presence == routeshape.PresenceUnknown {
				presence = routeshape.PresenceUnknown
			}
		}
		if s.app.mapper == nil {
			f.Presence = presence
		}
	} else if p.included {
		f.Presence = routeshape.Optional
	}
	return f, true, ""
}

// collect reads the members of a type and its superclasses.
func (s *springShapes) collect(t *springType, with map[string]springRef, view springView, p *springPropertySet, depth int) {
	if depth > 16 {
		p.refuse("json:outside", t.Path+" has too many superclasses")
		return
	}
	if open := s.openSupertypes(t); open != "" {
		p.refuse("json:outside", t.Path+" builds on "+open+", which isn't in the repository")
		return
	}
	if a := s.jacksonOf(t, t.Annotations); a != "" {
		p.refuse("json:annotation", "@"+a+" changes the fields of "+t.Path)
		return
	}
	for _, name := range t.Supers {
		n := s.l.resolve(t, name)
		if n.typ == nil {
			continue
		}
		if n.typ.Kind == "interface" {
			s.interfaces(n.typ, p, 0)
			continue
		}
		up := map[string]springRef{}
		if t.Extends != nil {
			for i, param := range n.typ.TypeParams {
				if i < len(t.Extends.Args) {
					up[param] = springRef{ref: t.Extends.Args[i], at: t, with: with}
				}
			}
		}
		springShapeTag("json:inherited")
		s.collect(n.typ, up, view, p, depth+1)
	}
	for _, a := range t.Annotations {
		r := s.l.resolve(t, a.Name)
		if !isJackson(r.fqn) {
			continue
		}
		switch a.Name[strings.LastIndexByte(a.Name, '.')+1:] {
		case "JsonIgnoreProperties":
			// allowGetters keeps the names in a response, allowSetters in a
			// request.
			keep := map[springView]string{springOut: "allowGetters", springIn: "allowSetters"}[view]
			if slices.ContainsFunc(a.Args, func(arg facts.JavaArgument) bool { return arg.Name == keep && arg.Value.Text == "true" }) {
				springShapeTag("json:one-way")
				continue
			}
			for _, arg := range a.Args {
				if arg.Name != "value" {
					continue
				}
				for _, item := range springItems(arg.Value) {
					text, _, ok := s.l.text(t, item, 0)
					if !ok {
						p.refuse("json:annotation", "@JsonIgnoreProperties changes the fields of "+t.Path)
						return
					}
					springShapeTag("json:ignored")
					p.ignored = append(p.ignored, text)
				}
			}
		case "JsonInclude":
			p.included = true
		}
	}
	lombok := s.lombok(t, p)
	if p.why != "" {
		return
	}
	custom := s.repositoryAnnotation(t)
	getters, setters := map[string]bool{}, map[string]bool{}
	for _, m := range t.Members {
		switch m.Kind {
		case facts.JavaGetter:
			getters[strings.ToLower(m.Name)] = true
		case facts.JavaSetter:
			setters[strings.ToLower(m.Name)] = true
		}
	}
	for _, m := range t.Members {
		if m.Static {
			if view == springIn {
				p.refuse("json:annotation", "an annotation on "+m.Name+" changes how "+t.Path+" is read")
				return
			}
			continue
		}
		a := springAccessor{kind: m.Kind, jackson: s.jackson(t, m.Annotations), ref: springRef{ref: m.Type, at: t, with: with}, line: m.Line, final: m.Final, presence: routeshape.Optional}
		if custom || s.constrained(t, m.Annotations) || t.Kind == "record" && (t.Constructors != "" || springPrimitive(m.Type)) {
			a.presence = routeshape.PresenceUnknown
		}
		for _, arg := range m.Annotations {
			if strings.HasSuffix(arg.Name, "JsonProperty") {
				for _, v := range arg.Args {
					if v.Name == "required" {
						a.presence = routeshape.PresenceUnknown
					}
				}
			}
			if strings.HasSuffix(arg.Name, "JsonInclude") {
				a.presence = routeshape.PresenceUnknown
			}
		}
		switch m.Kind {
		case facts.JavaAccessor:
			if a.jackson.other != "" || a.jackson.named {
				p.refuse("json:annotation", "an annotation on "+m.Name+" changes the fields of "+t.Path)
				return
			}
		case facts.JavaComponent:
			a.visible = true
			p.add(m.Name, a)
		case facts.JavaField:
			a.visible = m.Public
			if !m.Transient || a.jackson.named {
				p.add(m.Name, a)
			}
			s.lombokAccessors(t, m, a, lombok, getters, setters, p)
		case facts.JavaGetter, facts.JavaSetter:
			rest := strings.TrimPrefix(m.Name, "get")
			if m.Kind == facts.JavaSetter {
				rest = m.Name[3:]
			} else if rest == m.Name {
				rest = m.Name[2:]
			}
			a.visible = m.Public || m.Kind == facts.JavaSetter
			if !a.visible && !a.jackson.named && !a.jackson.ignored {
				continue
			}
			name, ok := springPropertyName(rest)
			if !ok {
				springShapeTag("json:name-by-version")
				p.omitted = true
				continue
			}
			p.add(name, a)
		}
	}
	// A field whose accessors have an uncertain name would show under its
	// own name only: leave it out with them.
	if p.omitted {
		p.list = slices.DeleteFunc(p.list, func(q *springProperty) bool {
			_, ok := springPropertyName(strings.ToUpper(q.name[:1]) + q.name[1:])
			return !ok && !slices.ContainsFunc(q.accessors, func(a springAccessor) bool { return a.kind == facts.JavaComponent })
		})
	}
}

func springPrimitive(r facts.JavaTypeRef) bool {
	return r.Dims == 0 && r.Name != "" && r.Name[0] >= 'a' && r.Name[0] <= 'z' && !strings.Contains(r.Name, ".")
}

// interfaces checks what an interface of the repository adds to the JSON of
// a class: Jackson reads its annotations and its default getters.
func (s *springShapes) interfaces(t *springType, p *springPropertySet, depth int) {
	if a := s.jacksonOf(t, t.Annotations); a != "" || depth > 8 {
		p.refuse("json:annotation", "@"+a+" on "+t.Path+" changes the fields of the classes that implement it")
		return
	}
	if open := s.openSupertypes(t); open != "" {
		p.refuse("json:outside", t.Path+" builds on "+open+", which isn't in the repository")
		return
	}
	for _, m := range t.Members {
		j := s.jackson(t, m.Annotations)
		if m.Default && m.Kind == facts.JavaGetter || j.other != "" || j.named || j.ignored || j.in != "" || j.out != "" || m.Kind == facts.JavaAccessor {
			p.refuse("json:interface", t.Path+" adds fields of its own to the classes that implement it")
			return
		}
	}
	for _, name := range t.Supers {
		if n := s.l.resolve(t, name); n.typ != nil {
			s.interfaces(n.typ, p, depth+1)
		}
	}
}

// constrained reports an annotation that may refuse a missing value: every
// one but those known not to.
func (s *springShapes) constrained(t *springType, marks []facts.JavaMark) bool {
	for _, a := range marks {
		r := s.l.resolve(t, a.Name)
		switch {
		case isJackson(r.fqn), strings.HasPrefix(r.fqn, "io.swagger."), strings.HasPrefix(r.fqn, "lombok.") && r.fqn != "lombok.NonNull",
			strings.HasPrefix(r.fqn, "jakarta.persistence."), strings.HasPrefix(r.fqn, "javax.persistence."), strings.HasPrefix(r.fqn, "org.springframework.format."), strings.HasPrefix(r.fqn, "org.springframework.data."),
			strings.HasPrefix(r.fqn, "com.baomidou."), strings.HasPrefix(r.fqn, "java.lang."), a.Name == "Deprecated", a.Name == "SuppressWarnings", a.Name == "Override":
		default:
			return true
		}
	}
	return false
}

// repositoryAnnotation reports a class annotation of the repository, or one
// that is not resolved, which may check the whole object.
func (s *springShapes) repositoryAnnotation(t *springType) bool {
	for _, a := range t.Annotations {
		if r := s.l.resolve(t, a.Name); r.typ != nil || r.fqn == "" && a.Name != "Deprecated" && a.Name != "SuppressWarnings" {
			return true
		}
	}
	return false
}

// springLombok says which accessors Lombok writes for a type.
type springLombok struct{ getters, setters bool }

func (s *springShapes) lombok(t *springType, p *springPropertySet) springLombok {
	var out springLombok
	used := false
	for _, a := range t.Annotations {
		fqn := s.l.resolve(t, a.Name).fqn
		if !strings.HasPrefix(fqn, "lombok.") {
			continue
		}
		used = true
		switch fqn {
		case "lombok.Data":
			out.getters, out.setters = true, true
		case "lombok.Value":
			out.getters = true
		case "lombok.Getter", "lombok.Setter":
			if len(a.Args) > 0 {
				springShapeTag("lombok:not-read")
				p.refuse("json:annotation", springSource(a)+" on "+t.Path+" isn't read")
				return out
			}
			out.getters = out.getters || fqn == "lombok.Getter"
			out.setters = out.setters || fqn == "lombok.Setter"
		case "lombok.experimental.Accessors":
			for _, arg := range a.Args {
				if arg.Name != "chain" {
					springShapeTag("lombok:not-read")
					p.refuse("json:annotation", "@Accessors changes the methods Lombok writes for "+t.Path)
					return out
				}
			}
		}
	}
	for _, m := range t.Members {
		for _, a := range m.Annotations {
			if fqn := s.l.resolve(t, a.Name).fqn; fqn == "lombok.Getter" || fqn == "lombok.Setter" {
				used = true
			} else if fqn == "lombok.experimental.Delegate" || fqn == "lombok.experimental.Accessors" || fqn == "lombok.Delegate" {
				springShapeTag("lombok:not-read")
				p.refuse("json:annotation", "@"+a.Name+" adds methods to "+t.Path+" that Graphvein doesn't read")
				return out
			}
		}
	}
	if used && s.app.lombok != nil {
		springShapeTag("lombok:not-read")
		p.refuse("json:annotation", "the settings in "+at(s.app.lombok)+" change the methods Lombok writes")
	}
	return out
}

// lombokAccessors adds the getter and setter Lombok writes for a field.
func (s *springShapes) lombokAccessors(t *springType, m facts.JavaMember, field springAccessor, class springLombok, getters, setters map[string]bool, p *springPropertySet) {
	level := func(annotation string, all bool) bool {
		for _, a := range m.Annotations {
			if s.l.resolve(t, a.Name).fqn != annotation {
				continue
			}
			for _, arg := range a.Args {
				if arg.Name != "value" {
					springShapeTag("lombok:not-read")
					p.refuse("json:annotation", "@"+a.Name+" on "+m.Name+" in "+t.Path+" isn't read")
					return false
				}
				word := arg.Value.Text[strings.LastIndexByte(arg.Value.Text, '.')+1:]
				if word != "PUBLIC" {
					return false
				}
			}
			return true
		}
		return all
	}
	get, set := level("lombok.Getter", class.getters), level("lombok.Setter", class.setters) && !m.Final
	if !get && !set {
		return
	}
	springShapeTag("lombok:accessors")
	base := m.Name
	boolean := m.Type.Name == "boolean" && m.Type.Dims == 0
	if boolean && len(base) > 2 && strings.HasPrefix(base, "is") && (base[2] < 'a' || base[2] > 'z') {
		base = strings.ToLower(base[2:3]) + base[3:]
		if field.jackson.named {
			p.refuse("json:annotation", "Graphvein doesn't read which name "+m.Name+" has in the JSON of "+t.Path)
			return
		}
	}
	capital := strings.ToUpper(base[:1]) + base[1:]
	name, ok := springPropertyName(capital)
	if !ok {
		springShapeTag("json:name-by-version")
		p.omitted = true
		return
	}
	a := springAccessor{visible: true, ref: field.ref, line: m.Line, presence: field.presence}
	a.jackson.in, a.jackson.out = field.jackson.in, field.jackson.out
	written := func(names map[string]bool, prefixes ...string) bool {
		for _, x := range prefixes {
			if names[strings.ToLower(x+capital)] || names[strings.ToLower(x+m.Name)] {
				return true
			}
		}
		return false
	}
	if get && !written(getters, "get", "is") {
		a.kind = facts.JavaGetter
		p.add(name, a)
	}
	if set && !written(setters, "set") {
		a.kind = facts.JavaSetter
		p.add(name, a)
	}
}

// noDefaultConstructor says why Jackson can't create a class by setting its
// properties one by one, "" when it can.
func (s *springShapes) noDefaultConstructor(t *springType) string {
	why := "Graphvein doesn't read how " + t.Path + " is created from a request"
	if t.Constructors == "empty" {
		return ""
	}
	all, required, none := false, false, false
	for _, a := range t.Annotations {
		switch s.l.resolve(t, a.Name).fqn {
		case "lombok.NoArgsConstructor":
			none = true
		case "lombok.AllArgsConstructor", "lombok.Value", "lombok.Builder", "lombok.experimental.SuperBuilder":
			all = true
		case "lombok.RequiredArgsConstructor", "lombok.Data":
			required = true
		}
	}
	if none {
		return ""
	}
	if t.Constructors != "" || all {
		return why
	}
	if required {
		for _, m := range t.Members {
			if m.Kind != facts.JavaField || m.Set {
				continue
			}
			nonNull := slices.ContainsFunc(m.Annotations, func(a facts.JavaMark) bool { return a.Name[strings.LastIndexByte(a.Name, '.')+1:] == "NonNull" })
			if m.Final || nonNull {
				return why
			}
		}
	}
	return ""
}
