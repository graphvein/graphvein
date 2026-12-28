package clients

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Class fields in request addresses (rows CF-1 to CF-U of
// docs/extract/clients.md, "Page addresses, build constants, class fields
// and interceptor writes (T137)"). A service often keeps its address in a
// field, its own or its superclass's:
//
//	protected readonly resourceUrl = `${environment.api}/users`;
//	find(id: number) { return this.http.get(`${this.resourceUrl}/${id}`); }
//
// The parser records the fields and what may write them (facts.URLClass);
// here a read `this.K` gets the initializer's value when nothing in the
// repository can have given the field another one.

// classRef names one class declaration.
type classRef struct {
	file string
	at   int
}

type classIndex struct {
	parents map[classRef]classRef
	// unknown are the classes whose superclass is not resolved, by the last
	// name of the superclass expression.
	unknown  map[string][]classRef
	children map[classRef][]classRef
	// written are the member names production code writes on any object,
	// counted.
	written map[string]int
	// templates says that written holds the templates' writes.
	templates bool
	// own are the classes that write a member of a name on their own `this`,
	// once for each write: only an instance of a related class is written.
	own map[string][]classRef
	// open are the classes whose superclass is not resolved.
	open map[classRef]bool
	// news are the constructions `new C(…)` of each class, supers the
	// `super(…)` calls of its constructor.
	news, supers map[classRef][]classValue
	// vague are the names of constructions that are not resolved, vagueFiles
	// the files that hold one, loaded the modules those load at run time.
	vague      map[string]bool
	vagueFiles []string
	loaded     map[string]bool
	// files index the classes of a file by place and name, names the members
	// of a class, below the answers of overridden.
	files map[string]*fileClasses
	names map[classRef]*classNames
	below map[classMember]bool
}

type classMember struct {
	class classRef
	name  string
}

// fileClasses finds the class of a place: bounds are the class bodies and
// the ranges in which `this` is another value, by start; parents name the
// range around each, -1 for none.
type fileClasses struct {
	bounds  []classBound
	parents []int
	// named are the declarations of each name, constructors the class of
	// each constructor, by its start.
	named        map[string][]int
	constructors map[int]int
}

type classBound struct{ start, end, class int }

type classNames struct {
	fields map[string][]int
	others map[string]bool
	// starts and ends are the extents of the values, by place.
	values [][2]int
}

func (r *resolver) fileClasses(file string) *fileClasses {
	x := r.classIndex
	if f, ok := x.files[file]; ok {
		return f
	}
	f := &fileClasses{named: map[string][]int{}, constructors: map[int]int{}}
	x.files[file] = f
	d := r.files[file].Routes
	if d == nil {
		return f
	}
	for i, c := range d.Classes {
		if c.Expression {
			continue
		}
		f.bounds = append(f.bounds, classBound{c.Start, c.End, i})
		f.named[c.Name] = append(f.named[c.Name], i)
		if c.Constructor != [2]int{} {
			f.constructors[c.Constructor[0]] = i
		}
	}
	for _, s := range d.Rebound {
		f.bounds = append(f.bounds, classBound{s[0], s[1], -1})
	}
	sort.SliceStable(f.bounds, func(i, j int) bool {
		a, b := f.bounds[i], f.bounds[j]
		return a.start < b.start || a.start == b.start && a.end > b.end
	})
	var open []int
	for i, b := range f.bounds {
		for len(open) > 0 && f.bounds[open[len(open)-1]].end <= b.start {
			open = open[:len(open)-1]
		}
		parent := -1
		if len(open) > 0 {
			parent = open[len(open)-1]
		}
		f.parents = append(f.parents, parent)
		open = append(open, i)
	}
	return f
}

func (r *resolver) classNames(c classRef) *classNames {
	if n, ok := r.classIndex.names[c]; ok {
		return n
	}
	v := r.class(c)
	n := &classNames{fields: map[string][]int{}, others: map[string]bool{}}
	for i, f := range v.Fields {
		n.fields[f.Name] = append(n.fields[f.Name], i)
		if f.End > f.Start {
			n.values = append(n.values, [2]int{f.Start, f.End})
		}
	}
	for _, o := range v.Others {
		n.others[o] = true
	}
	sort.Slice(n.values, func(i, j int) bool { return n.values[i][0] < n.values[j][0] })
	r.classIndex.names[c] = n
	return n
}

func (r *resolver) class(c classRef) facts.URLClass { return r.files[c.file].Routes.Classes[c.at] }

func (r *resolver) classes() *classIndex {
	if r.classIndex != nil {
		return r.classIndex
	}
	x := &classIndex{parents: map[classRef]classRef{}, unknown: map[string][]classRef{}, vague: map[string]bool{}, children: map[classRef][]classRef{}, written: map[string]int{}, files: map[string]*fileClasses{}, names: map[classRef]*classNames{}, below: map[classMember]bool{},
		own: map[string][]classRef{}, open: map[classRef]bool{}, news: map[classRef][]classValue{}, supers: map[classRef][]classValue{}}
	r.classIndex = x
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil || testscope.Classify(file, r.woRules) == testscope.Test {
			continue
		}
		for i, c := range d.Classes {
			if c.Extends.Kind == "" {
				continue
			}
			self := classRef{file, i}
			named := func(e expr) (classRef, bool, bool) {
				b := r.token(file, 0, e)
				if b.External {
					return classRef{}, false, true
				}
				if b.File == "" && e.Kind == "identifier" {
					b.File, b.Name = file, e.Name
				}
				parent, ok := r.classNamed(b.File, b.Name)
				return parent, ok && !b.Ambiguous, false
			}
			parent, ok, external := named(c.Extends)
			if external {
				continue
			}
			if ok {
				x.parents[self] = parent
				x.children[parent] = append(x.children[parent], self)
				continue
			}
			// A superclass that is not one class, such as a mixin's result:
			// this class may be below every class the expression names.
			x.open[self] = true
			visitExpr(c.Extends, func(e expr) {
				if e.Kind != "identifier" && e.Kind != "member_expression" {
					return
				}
				x.unknown[e.Name] = append(x.unknown[e.Name], self)
				if parent, ok, _ := named(e); ok && parent != self {
					x.children[parent] = append(x.children[parent], self)
				}
			})
		}
		for _, c := range d.Clients {
			if o := c.Expression.Object; c.Expression.Kind == "call_expression" && o != nil && o.Kind == "super" {
				if self, ok := r.classAt(file, c.Expression.Offset); ok {
					x.supers[self] = append(x.supers[self], classValue{file: file, scope: c.Scope, urlScope: c.URLScope, value: c.Expression})
				}
			}
			if c.Expression.Kind != "config_mutation" || len(c.Expression.Parts()) == 0 {
				continue
			}
			target := c.Expression.Parts()[0]
			name := target.Name
			if target.Kind == "subscript_expression" {
				name = ""
				if p := target.Parts(); len(p) == 1 && p[0].Kind == "literal" {
					name = p[0].Name
				}
			}
			if target.Object != nil && target.Object.Kind == "this" {
				if self, ok := r.classAt(file, target.Offset); ok {
					x.own[name] = append(x.own[name], self)
					continue
				}
			}
			x.written[name]++
		}
		for _, n := range d.News {
			if n.Expression.Object == nil {
				continue
			}
			if c, ok := r.classOf(file, n.Scope, *n.Expression.Object); ok {
				x.news[c] = append(x.news[c], classValue{file: file, scope: n.Scope, urlScope: n.URLScope, value: n.Expression})
			} else if name := r.vagueClass(file, n.Scope, *n.Expression.Object); name != "" {
				x.vague[name] = true
				if len(x.vagueFiles) == 0 || x.vagueFiles[len(x.vagueFiles)-1] != file {
					x.vagueFiles = append(x.vagueFiles, file)
				}
			}
		}
	}
	return x
}

// vagueClass is the name of a class that a construction may run without the
// resolver knowing which: "" for a global, and for one of a package.
func (r *resolver) vagueClass(file string, scope int, constructor expr) string {
	if r.token(file, scope, constructor).External {
		return ""
	}
	switch constructor.Kind {
	case "identifier":
		b, _, ok := r.binding(file, scope, constructor.Name)
		switch {
		case !ok:
			return ""
		case b.FromKey != "":
			return b.FromKey
		case b.Module != "" && b.Export != "default" && b.Export != "*" && b.Export != "":
			return b.Export
		}
		return constructor.Name
	case "member_expression":
		if constructor.Object != nil && constructor.Object.Kind == "identifier" {
			if _, _, ok := r.binding(file, scope, constructor.Object.Name); !ok {
				return ""
			}
		}
		return constructor.Name
	}
	return ""
}

// readTemplates adds what templates and component files write to written,
// once a field or method is asked about.
func (r *resolver) readTemplates(x *classIndex) {
	if x.templates {
		return
	}
	x.templates = true
	for file, data := range r.parsedSources() {
		ext := path.Ext(file)
		if (ext == ".vue" || ext == ".svelte" || ext == ".astro") && testscope.Classify(file, r.woRules) != testscope.Test {
			// Their scripts are not parsed as modules.
			src := string(data)
			for _, m := range componentWrite.in(r.texts, src) {
				for i := 2; i < len(m); i += 2 {
					if m[i] >= 0 {
						x.written[src[m[i]:m[i+1]]] += 2
					}
				}
			}
			continue
		}
		if ext != ".html" && ext != ".htm" && !(auditedJS(file) && bytes.Contains(data, []byte("@Component"))) || testscope.Classify(file, r.woRules) == testscope.Test {
			continue
		}
		src := string(data)
		for _, m := range templateTwoWay.in(r.texts, src) {
			x.written[src[m[2]:m[3]]] += 2
		}
		for _, m := range templateEvent.in(r.texts, src) {
			for _, w := range templateWrite.FindAllStringSubmatch(src[m[2]:m[3]], -1) {
				x.written[w[1]] += 2
			}
		}
	}
}

// What an Angular template writes: the target of a two-way binding, and the
// assignments of an event handler.
var (
	// componentWrite is a member before an assignment operator, or the last
	// member of a two-way binding of a component.
	componentWrite = filePattern{re: regexp.MustCompile(`\.\s*([A-Za-z_$][\w$]*)\s*(?:=[^=>]|[+]=|\?\?=|\|\|=|&&=)|(?:\bv-model[\w:.-]*|\bbind:[\w-]+)\s*=\s*["'{]\s*[\w$.?]*?([A-Za-z_$][\w$]*)\s*["'}]`)}
	templateTwoWay = filePattern{re: regexp.MustCompile(`\[\([\w.-]+\)\]\s*=\s*["']\s*(?:this\.)?([A-Za-z_$][\w$]*)\s*["']`)}
	templateEvent  = filePattern{re: regexp.MustCompile(`\([\w.@:-]+\)\s*=\s*"([^"]*)"`)}
	templateWrite  = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*(?:=[^=]|\+=|\?\?=|\|\|=)`)
)

// classNamed is the one class declaration of that name in a file.
func (r *resolver) classNamed(file, name string) (classRef, bool) {
	list := r.fileClasses(file).named[name]
	if name == "" || len(list) != 1 {
		return classRef{}, false
	}
	return classRef{file, list[0]}, true
}

// classAt is the class an instance `this` at offset at of a file belongs
// to: the innermost range around it must be a class body.
func (r *resolver) classAt(file string, at int) (classRef, bool) {
	r.classes()
	f := r.fileClasses(file)
	i := sort.Search(len(f.bounds), func(i int) bool { return f.bounds[i].start > at }) - 1
	for i >= 0 && f.bounds[i].end <= at {
		i = f.parents[i]
	}
	if i < 0 || f.bounds[i].class < 0 {
		return classRef{}, false
	}
	return classRef{file, f.bounds[i].class}, true
}

// field finds the declaration of field K a read in class c sees: the
// nearest class of the superclass chain that declares the name.
func (r *resolver) field(c classRef, name string) (classRef, facts.URLField, bool) {
	x := r.classes()
	for depth := 0; depth < 8; depth++ {
		names := r.classNames(c)
		if r.class(c).Assigned || names.others[name] {
			return classRef{}, facts.URLField{}, false
		}
		found := names.fields[name]
		if len(found) == 1 {
			return c, r.class(c).Fields[found[0]], true
		}
		parent, ok := x.parents[c]
		if len(found) > 1 || !ok {
			return classRef{}, facts.URLField{}, false
		}
		c = parent
	}
	return classRef{}, facts.URLField{}, false
}

// overridden reports whether a class below c may declare the name again or
// write its fields in a way the parser does not follow.
func (r *resolver) overridden(c classRef, name string, depth int) bool {
	x := r.classes()
	key := classMember{c, name}
	if out, ok := x.below[key]; ok && depth == 0 {
		return out
	}
	out := false
	named := func(c classRef) bool {
		names := r.classNames(c)
		return names.others[name] || len(names.fields[name]) > 0
	}
	declares := func(c classRef) bool { return r.class(c).Assigned || named(c) }
	for _, u := range x.unknown[r.class(c).Name] {
		out = out || declares(u)
	}
	for _, child := range x.children[c] {
		out = out || depth > 8 || declares(child) || r.overridden(child, name, depth+1)
	}
	if !out {
		// A mixin (`(Base) => class extends Base {…}`) may extend a class
		// that is handed to code.
		for open := range x.open {
			e := r.class(open).Extends
			if open == c || e.Kind != "identifier" || !named(open) {
				continue
			}
			// A name of the module is no parameter.
			if _, _, module := r.binding(open.file, 0, e.Name); !module && r.classHandedOn(c) {
				out = true
				break
			}
		}
	}
	if depth == 0 {
		x.below[key] = out
	}
	return out
}

// memberWrites counts the writes of a member that may reach an instance of c: on
// any object that is not known to be another, and on the `this` of a class
// above or below c.
func (r *resolver) memberWrites(c classRef, name string) int {
	x := r.classes()
	r.readTemplates(x)
	n := x.written[name]
	above := func(c, d classRef) bool {
		for range maxClassDepth {
			if c == d {
				return true
			}
			parent, ok := x.parents[c]
			if !ok {
				return false
			}
			c = parent
		}
		return true
	}
	for _, d := range x.own[name] {
		if x.open[c] || x.open[d] || above(c, d) || above(d, c) {
			n++
		}
	}
	return n
}

// fieldWritten reports whether production code may write the field of owner
// other than by its one value: a `readonly` or `private` one only its own
// class can, a `protected` or public one any code (`const self = this`).
func (r *resolver) fieldWritten(owner classRef, f facts.URLField) bool {
	own := 0
	if f.Constructor && f.Start == f.Value.Offset {
		// The value itself is a write the parser lists; a parameter
		// property is none.
		own = 1
	}
	switch f.Access {
	case "readonly", "private":
		return f.Writes > 0
	}
	return f.Writes > 0 || r.memberWrites(owner, f.Name) > own
}

// readField finds the field K a read at an offset in class reader sees, when
// nothing can have given it another value than its one. With exact, reader
// is the class of the instance read, and no class below it matters.
func (r *resolver) readField(reader classRef, name string, at int, exact bool) (classRef, facts.URLField, bool) {
	owner, f, ok := r.field(reader, name)
	if !ok || f.Value.Kind == "" || r.fieldWritten(owner, f) || !exact && r.overridden(reader, name, 0) {
		return owner, f, false
	}
	if exact || owner != reader {
		return owner, f, true
	}
	constructor := r.class(reader).Constructor
	// A field that holds a function runs after the construction.
	initializer := r.inInitializer(reader, at) && !r.inFunctionField(reader, at)
	if initializer && f.End > at {
		// Read before the field has its value.
		return owner, f, false
	}
	if f.Constructor && (initializer && (at < constructor[0] || at >= constructor[1]) || at >= constructor[0] && at < constructor[1] && f.End > at) {
		// The constructor has not written it yet.
		return owner, f, false
	}
	return owner, f, true
}

// classField applies rows CF-1 to CF-3 to the member read e: the values of
// `this.K`, or false when no row reads it.
func (ev *evaluation) classField(c evaluationContext, e expr) (valueSet, bool) {
	r := ev.r
	if e.Object == nil || e.Object.Kind != "this" || e.Name == "" || e.Operator() == "?." {
		return nil, false
	}
	reader, ok := r.classAt(c.file, e.Offset)
	if !ok {
		pageTag("CF-U")
		return nil, false
	}
	owner, f, ok := r.readField(reader, e.Name, e.Offset, false)
	if !ok {
		pageTag("CF-U")
		return nil, false
	}
	key := "field:" + owner.file + ":" + e.Name + ":" + r.class(owner).Name
	if ev.active[key] {
		return nil, false
	}
	ev.active[key] = true
	defer delete(ev.active, key)
	switch {
	case owner != reader:
		pageTag("CF-2")
	case f.Constructor:
		pageTag("CF-3")
	default:
		pageTag("CF-1")
	}
	ev.evaluated = true
	from, value := evaluationContext{file: owner.file, scope: f.Scope}, f.Value
	if f.Constructor && len(r.parametersIn(owner, value)) > 0 {
		// Row KC-2: a value of constructor parameters.
		if text, ok := r.fieldText(owner, f); ok {
			return valueSet{stringValue(text)}, true
		}
	}
	values := ev.expression(from, value)
	out := make(valueSet, len(values))
	for i, v := range values {
		if v.kind == "dynamic" && len(v.pieces) == 1 && !v.pieces[0].literal {
			if inner := v.pieces[0].expression; r.baseShaped(owner.file, 0, inner) {
				// An environment base held by the field: spelled as the
				// request site reads it.
				v.pieces = []piece{{expression: expr{Kind: "environment_base", Text: e.Text}}}
			} else {
				v = unknownValue(e)
			}
		}
		out[i] = v
	}
	return out, true
}

// inInitializer reports an offset inside a field's initializer of c.
func (r *resolver) inInitializer(c classRef, at int) bool {
	values := r.classNames(c).values
	i := sort.Search(len(values), func(i int) bool { return values[i][0] > at }) - 1
	return i >= 0 && at < values[i][1]
}

// inFunctionField reports an offset inside a field whose value is an arrow
// function.
func (r *resolver) inFunctionField(c classRef, at int) bool {
	return slices.ContainsFunc(r.class(c).Fields, func(f facts.URLField) bool {
		return f.Value.Kind == "arrow_function" && f.Start <= at && at < f.End
	})
}

// fieldPrefix reads the class fields in the address of a method that hands
// a whole path on (`get(path) { return this.http.get(this.root + path) }`)
// as the literals they hold, so that the method is a wrapper like one with
// a constant prefix. A prefix that ends with a slash belongs to a resource
// (`${this.users}/${id}`): its request stays the method's own.
func (r *resolver) fieldPrefix(file string, scope int, url expr) expr {
	if url.Kind != "template_string" && (url.Kind != "binary_expression" || url.Operator() != "+") {
		return url
	}
	changed := false
	var freeze func(expr) expr
	freeze = func(e expr) expr {
		if e.Kind == "member_expression" && e.Object != nil && e.Object.Kind == "this" {
			values, ok := newEvaluation(r).classField(evaluationContext{file: file}, e)
			if ok && len(values) == 1 && values[0].kind == "string" && allLiteral(values[0].pieces) {
				changed = true
				return expr{Kind: "literal", Name: values[0].text, Text: e.Text}
			}
			return e
		}
		if e.Kind == "template_string" || e.Kind == "binary_expression" {
			parts := make([]expr, len(e.Parts()))
			for i, p := range e.Parts() {
				parts[i] = freeze(p)
			}
			e.SetParts(parts)
		}
		return e
	}
	frozen := freeze(url)
	if !changed {
		return url
	}
	pieces := r.pieces(file, scope, frozen)
	prefix := ""
	for i, p := range pieces {
		if i == len(pieces)-1 && !p.literal && p.expression.Kind == "identifier" && prefix != "" && !strings.HasSuffix(prefix, "/") {
			return frozen
		}
		if !p.literal {
			break
		}
		prefix += p.text
	}
	return url
}
