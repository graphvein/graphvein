package clients

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Client classes (rows KC-1 to KC-U of docs/extract/clients.md, "Client
// classes and SWR fetchers"). A frontend often keeps its request client in a
// class and calls it through the class's methods:
//
//	class Client {
//	  constructor(private http: AxiosInstance) {}
//	  get(url: string) { return this.http.get(url); }
//	}
//	export const api = new Client(axios.create({ baseURL: '/api' }));
//
// Three readings serve this: the value of a field (class_fields.go), with a
// constructor parameter read as the argument of the places that construct the
// class; the class an expression is an instance of; and the method such an
// instance runs. The wrapper rules then apply to the method as to a function.

// classValue is an expression with the scopes its names are resolved in:
// scope in the route scopes, urlScope in the URL scopes.
type classValue struct {
	file            string
	scope, urlScope int
	value           expr
	// field is the class member it is the value of, constructor that the
	// constructor writes it.
	field       classMember
	constructor bool
}

// parameterKey names one constructor parameter of a class.
type parameterKey struct {
	class classRef
	index int
}

// maxClassDepth bounds the superclasses and constructions followed.
const maxClassDepth = 8

// constructorAt is the class whose constructor binds the route scope at.
func (r *resolver) constructorAt(file string, at int) (classRef, bool) {
	d := r.files[file].Routes
	if d == nil || at <= 0 || at >= len(d.Scopes) || !d.Scopes[at].Function {
		return classRef{}, false
	}
	r.classes()
	i, ok := r.fileClasses(file).constructors[d.Scopes[at].Start]
	return classRef{file, i}, ok
}

// resourcePiece reports a method of a client class whose request ends in a
// parameter behind a written `/` (`one(id)` with `/items/${id}`): the
// request is the method's own, not one the method hands on, unless some call
// of a method of that name hands it a path.
func (r *resolver) resourcePiece(q request, owner string, index int, pieces []piece) bool {
	if !q.class || len(pieces) == 0 || !pieces[len(pieces)-1].literal || !strings.HasSuffix(pieces[len(pieces)-1].text, "/") {
		return false
	}
	return !r.handsPath(owner[strings.LastIndexByte(owner, '.')+1:], index)
}

// handsPath reports a call `x.m(…)` in production code that gives the
// argument at index a text or template with a `/` before any `?`.
func (r *resolver) handsPath(name string, index int) bool {
	if r.handedPaths == nil {
		r.handedPaths = map[handedPath]bool{}
		for _, file := range facts.Paths(r.files) {
			d := r.files[file].Routes
			if d == nil || testscope.Classify(file, r.woRules) == testscope.Test {
				continue
			}
			for _, c := range d.Clients {
				callee := c.Expression.Object
				if c.Expression.Kind != "call_expression" || callee == nil || callee.Kind != "member_expression" {
					continue
				}
				for i, a := range c.Expression.Args {
					for _, p := range r.pieces(file, c.Scope, a) {
						if !p.literal {
							continue
						}
						path, _, query := strings.Cut(p.text, "?")
						if strings.Contains(path, "/") {
							r.handedPaths[handedPath{callee.Name, i}] = true
						}
						if query {
							break
						}
					}
				}
			}
		}
	}
	key := handedPath{name, index}
	if out, ok := r.handedPaths[key]; ok || index > 0 {
		return out
	}
	// The scripts of components are no modules of their own.
	call := regexp.MustCompile(`\.\s*` + regexp.QuoteMeta(name) + `\s*(?:<[^()]*>)?\(\s*['"` + "`" + `][^'"` + "`" + `?]*/`)
	r.handedPaths[key] = slices.ContainsFunc(r.componentFiles(), func(file string) bool { return call.Match(r.sources[file]) })
	return r.handedPaths[key]
}

// handedPath is an argument of the calls of a method name.
type handedPath struct {
	name  string
	index int
}

// constructorScope is the route scope of a class's constructor, 0 when the
// class has none.
func (r *resolver) constructorScope(c classRef) int {
	start := r.class(c).Constructor
	if start == [2]int{} {
		return 0
	}
	for i, s := range r.files[c.file].Routes.Scopes {
		if s.Function && s.Start == start[0] {
			return i
		}
	}
	return 0
}

// constructorParameters are the parameters of a class's constructor.
func (r *resolver) constructorParameters(c classRef) []facts.ClientParameter {
	return r.files[c.file].Routes.Parameters[facts.ID("method", c.file, r.class(c).Name+".constructor")]
}

// constructorArguments are the arguments the production code gives one
// constructor parameter (row KC-2): those of every `new C(…)`, and through
// `super(…)` those of the classes below. ok is false when a construction is
// not known: the class is handed to other code, a class of a superclass that
// is not read may be below it, or an argument list has a spread.
func (r *resolver) constructorArguments(c classRef, index, depth int) ([]classValue, bool) {
	key := parameterKey{c, index}
	if old, ok := r.classArguments[key]; ok {
		return old, len(old) > 0
	}
	if r.classArguments == nil {
		r.classArguments = map[parameterKey][]classValue{}
	}
	// A cycle, or a class that is not read, has no arguments.
	r.classArguments[key] = nil
	x := r.classes()
	if len(x.news[c]) == 0 && len(x.children[c]) == 0 {
		// Nothing constructs it here, as with dependency injection.
		return nil, false
	}
	v := r.class(c)
	parameters := r.constructorParameters(c)
	own := v.Constructor != [2]int{}
	if depth > maxClassDepth || v.Expression || v.Name == "" || len(x.unknown[v.Name]) > 0 || x.vague[v.Name] || r.loadedClass(c) || own && (index >= len(parameters) || parameters[index].Name == "" || parameters[index].Written) || r.classHandedOn(c) {
		return nil, false
	}
	var out []classValue
	argument := func(at classValue) bool {
		args := at.value.Args
		for i, a := range args {
			if i <= index && a.Kind == "spread_element" {
				return false
			}
		}
		if index < len(args) && args[index].Kind != "undefined" {
			at.value = args[index]
		} else if own && parameters[index].Default.Kind != "" {
			at = classValue{file: c.file, scope: r.constructorScope(c), value: parameters[index].Default}
		} else {
			at.value = expr{Kind: "undefined"}
		}
		out = append(out, at)
		return true
	}
	for _, at := range x.news[c] {
		if !argument(at) {
			return nil, false
		}
	}
	for _, child := range x.children[c] {
		if x.parents[child] != c || r.class(child).Expression {
			// A mixin's class, or one constructed under a name that is not
			// followed.
			return nil, false
		}
		if r.class(child).Constructor == [2]int{} {
			// The implicit constructor hands its arguments on.
			more, ok := r.constructorArguments(child, index, depth+1)
			if !ok && (len(x.news[child]) > 0 || len(x.unknown[r.class(child).Name]) > 0 || len(x.children[child]) > 0 || r.classHandedOn(child)) {
				return nil, false
			}
			out = append(out, more...)
			continue
		}
		calls := x.supers[child]
		if len(calls) != 1 || !argument(calls[0]) {
			return nil, false
		}
	}
	r.classArguments[key] = out
	return out, len(out) > 0
}

// classHandedOn reports a class some production code uses as a value, or
// names in a component file, whose script is not read as a module: it may be
// constructed there.
func (r *resolver) classHandedOn(c classRef) bool {
	if out, ok := r.handedClasses[c]; ok {
		return out
	}
	name := r.class(c).Name
	out := r.class(c).Passed
	for _, use := range r.escapedImports()[c.file] {
		if out {
			break
		}
		if use.name != "" && use.name != name {
			continue
		}
		t := r.tree(use.file)
		out = t == nil || t.broken || typescript.ClassHandedOn(t.root, use.local)
	}
	if !out {
		for _, file := range r.componentFiles() {
			if out = bytes.Contains(r.sources[file], []byte(name)); out {
				break
			}
		}
	}
	if r.handedClasses == nil {
		r.handedClasses = map[classRef]bool{}
	}
	r.handedClasses[c] = out
	return out
}

// escapedImport is an import a file uses other than by calling it: name is
// the export it binds, "" for the whole module.
type escapedImport struct{ file, local, name string }

// escapedImports lists the escaped imports of the production files, by the
// module they bind.
func (r *resolver) escapedImports() map[string][]escapedImport {
	if r.escaped != nil {
		return r.escaped
	}
	r.escaped = map[string][]escapedImport{}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil || len(d.URLScopes) == 0 || testscope.Classify(file, r.woRules) == testscope.Test {
			continue
		}
		for _, local := range sortedKeys(d.URLScopes[0].Bindings) {
			b := d.URLScopes[0].Bindings[local]
			if b.Module == "" || !b.EscapedBeyondCall {
				continue
			}
			t := r.modules.ImportBinding(file, b.Module, b.Export, "")
			if t.External || t.File == "" {
				continue
			}
			use := escapedImport{file, local, t.Name}
			if t.Namespace {
				use.name = ""
			}
			r.escaped[t.File] = append(r.escaped[t.File], use)
		}
	}
	return r.escaped
}

// componentFiles are the production files whose script is not a module of
// its own.
func (r *resolver) componentFiles() []string {
	if r.components == nil {
		r.components = []string{}
		for file := range r.sources {
			if scriptExtensions[path.Ext(file)] && testscope.Classify(file, r.woRules) != testscope.Test {
				r.components = append(r.components, file)
			}
		}
		slices.Sort(r.components)
	}
	return r.components
}

// fieldValue is the one value of the field K a member read `this.K` in class
// reader sees, or, with exact, of `x.K` with x an instance of reader.
func (r *resolver) fieldValue(reader classRef, name string, at int, exact bool) (classValue, bool) {
	owner, f, ok := r.readField(reader, name, at, exact)
	if !ok {
		return classValue{}, false
	}
	out := classValue{file: owner.file, urlScope: f.Scope, value: f.Value, field: classMember{owner, name}, constructor: f.Constructor}
	if f.Constructor {
		out.scope = r.constructorScope(owner)
		return out, out.scope > 0
	}
	// An initializer stands in the scope of the class.
	return out, f.Scope == 0
}

// memberValue is the value of `this.K`, or of `x.K` with x an instance of a
// class of the repository (row KC-1).
func (r *resolver) memberValue(file string, scope int, e expr, depth int) (classValue, bool) {
	if e.Kind != "member_expression" || e.Object == nil || e.Name == "" || e.Operator() == "?." || depth > maxClassDepth {
		return classValue{}, false
	}
	if e.Object.Kind == "this" {
		c, ok := r.classAt(file, e.Offset)
		if !ok {
			return classValue{}, false
		}
		return r.fieldValue(c, e.Name, e.Offset, false)
	}
	c, ok := r.instanceOf(file, scope, *e.Object, depth+1)
	if !ok {
		return classValue{}, false
	}
	return r.fieldValue(c, e.Name, -1, true)
}

// sameValue applies a reading to every argument of a constructor
// parameter; the outcomes must be equal.
func sameValue[T comparable](list []classValue, read func(classValue) (T, bool)) (T, bool) {
	var first, zero T
	for i, v := range list {
		classTag("KC-2")
		next, ok := read(v)
		if !ok || i > 0 && next != first {
			return zero, false
		}
		first = next
	}
	return first, len(list) > 0
}

// parameterAt is the constructor parameter a name bound in route scope at is.
func (r *resolver) parameterAt(file string, at int, name string) (parameterKey, bool) {
	c, ok := r.constructorAt(file, at)
	if !ok {
		return parameterKey{}, false
	}
	index := slices.IndexFunc(r.constructorParameters(c), func(p facts.ClientParameter) bool { return p.Name == name })
	return parameterKey{c, index}, index >= 0
}

// The arguments of a constructor parameter are often parameters of the class
// that constructs it, and so on: what a parameter is, is kept, so that every
// construction is read once however many ways lead to it. While one is read
// it is unknown, which ends a cycle.

// parameterObject is the axios object a constructor parameter is.
func (r *resolver) parameterObject(k parameterKey) object {
	if out, ok := r.parameterObjects[k]; ok {
		return out
	}
	if r.parameterObjects == nil {
		r.parameterObjects = map[parameterKey]object{}
	}
	r.parameterObjects[k] = object{}
	list, ok := r.constructorArguments(k.class, k.index, 0)
	if !ok {
		return object{}
	}
	var out object
	_, ok = sameValue(list, func(v classValue) (string, bool) {
		out = r.resolve(v.file, v.scope, v.value, 0, nil)
		return objectKey(out), isAxios(out)
	})
	if !ok {
		return object{}
	}
	r.parameterObjects[k] = out
	return out
}

// parameterClass is the class a constructor parameter is an instance of.
func (r *resolver) parameterClass(k parameterKey) (classRef, bool) {
	if out, ok := r.parameterClasses[k]; ok {
		return out, out != classRef{}
	}
	if r.parameterClasses == nil {
		r.parameterClasses = map[parameterKey]classRef{}
	}
	r.parameterClasses[k] = classRef{}
	list, ok := r.constructorArguments(k.class, k.index, 0)
	if !ok {
		return classRef{}, false
	}
	out, ok := sameValue(list, func(v classValue) (classRef, bool) { return r.instanceOf(v.file, v.scope, v.value, 0) })
	if ok {
		r.parameterClasses[k] = out
	}
	return out, ok
}

// optionKey is a key of the options object a constructor parameter holds.
type optionKey struct {
	parameter parameterKey
	key       string
}

// parameterOptions are the steps of the one object a constructor parameter
// is.
func (r *resolver) parameterOptions(k parameterKey, key string) []optionStep {
	at := optionKey{k, key}
	if out, ok := r.optionParameters[at]; ok {
		return out
	}
	if r.optionParameters == nil {
		r.optionParameters = map[optionKey][]optionStep{}
	}
	unread := []optionStep{{}}
	r.optionParameters[at] = unread
	list, ok := r.constructorArguments(k.class, k.index, 0)
	if !ok || r.parameterHandedOn(facts.ID("method", k.class.file, r.class(k.class).Name+".constructor"), k.index, 0) {
		return unread
	}
	var out []optionStep
	_, ok = sameValue(list, func(v classValue) (string, bool) {
		out = marked(r.options(v.file, v.scope, v.value, key, 0))
		site := "none"
		if source, _, known := lastOption(out); !known {
			site = "unread"
		} else if source != nil {
			site = fmt.Sprint(source.file, ":", source.value.Offset, ":", source.value.Name)
		}
		return site, true
	})
	if !ok {
		return unread
	}
	r.optionParameters[at] = out
	return out
}

// constructionsOf are the arguments of a class's constructor parameters, one
// row for each construction; ok is false when they are not all known.
func (r *resolver) constructionsOf(c classRef, names []string) ([]map[string]classValue, bool) {
	var rows []map[string]classValue
	parameters := r.constructorParameters(c)
	for _, name := range names {
		index := slices.IndexFunc(parameters, func(p facts.ClientParameter) bool { return p.Name == name })
		if index < 0 {
			return nil, false
		}
		list, ok := r.constructorArguments(c, index, 0)
		if !ok || rows != nil && len(rows) != len(list) {
			return nil, false
		}
		if rows == nil {
			rows = make([]map[string]classValue, len(list))
		}
		for i, v := range list {
			if rows[i] == nil {
				rows[i] = map[string]classValue{}
			}
			rows[i][name] = v
		}
	}
	return rows, len(rows) > 0
}

// parametersIn are the constructor parameters of c an expression names.
func (r *resolver) parametersIn(c classRef, e expr) []string {
	var out []string
	for _, p := range r.constructorParameters(c) {
		if p.Name != "" && readsName(e, map[string]bool{p.Name: true}) {
			out = append(out, p.Name)
		}
	}
	return out
}

// fieldText is the text a field's value has in every construction of its
// class, when it reads a constructor parameter (row KC-2).
func (r *resolver) fieldText(owner classRef, f facts.URLField) (string, bool) {
	k := classMember{owner, f.Name}
	if out, ok := r.fieldTexts[k]; ok {
		return out.text, out.ok
	}
	if r.fieldTexts == nil {
		r.fieldTexts = map[classMember]textValue{}
	}
	r.fieldTexts[k] = textValue{}
	rows, ok := r.constructionsOf(owner, r.parametersIn(owner, f.Value))
	if !ok {
		return "", false
	}
	single := func(values valueSet) (string, bool) {
		if len(values) != 1 || values[0].kind != "string" || !allLiteral(values[0].pieces) {
			return "", false
		}
		return values[0].text, true
	}
	var out textValue
	for i, row := range rows {
		classTag("KC-2")
		env := &environment{values: map[string]localValue{}}
		for name, v := range row {
			env.values[name] = localValue{values: newEvaluation(r).expression(evaluationContext{file: v.file, scope: v.urlScope}, v.value)}
		}
		text, ok := single(newEvaluation(r).expression(evaluationContext{file: owner.file, scope: f.Scope, env: env}, f.Value))
		if !ok || i > 0 && text != out.text {
			return "", false
		}
		out = textValue{text: text, ok: true}
	}
	r.fieldTexts[k] = out
	return out.text, out.ok
}

// textValue is a text that is known, or not.
type textValue struct {
	text string
	// none stands for null and undefined.
	none, ok bool
}

// loadedClass reports a class of a module that a file with a construction
// it does not resolve loads at run time.
func (r *resolver) loadedClass(c classRef) bool {
	x := r.classes()
	if len(x.vagueFiles) == 0 {
		return false
	}
	if x.loaded == nil {
		x.loaded = map[string]bool{}
		for _, file := range x.vagueFiles {
			if r.files[file].Actions == nil {
				continue
			}
			for _, spec := range r.files[file].Actions.Loads {
				module := r.modules.Resolve(file, spec).File
				if module == "" {
					continue
				}
				x.loaded[module] = true
				for _, name := range r.exportNames(module) {
					if t := r.modules.Export(module, name); t.File != "" && !t.External {
						x.loaded[t.File] = true
					}
				}
			}
		}
	}
	return x.loaded[c.file]
}

// classOf resolves the constructor of a `new` expression to a class.
func (r *resolver) classOf(file string, scope int, constructor expr) (classRef, bool) {
	b := r.token(file, scope, constructor)
	if b.External || b.Ambiguous || b.File == "" {
		return classRef{}, false
	}
	return r.classNamed(b.File, b.Name)
}

// instanceOf is the class of which e is certainly a direct instance: a
// constant bound to `new C(…)`, also imported or a default export, `new C(…)`
// itself, a field or a constructor parameter that holds one.
func (r *resolver) instanceOf(file string, scope int, e expr, depth int) (classRef, bool) {
	if depth > maxClassDepth {
		return classRef{}, false
	}
	r.classes()
	of := func(v classValue) (classRef, bool) { return r.instanceOf(v.file, v.scope, v.value, depth+1) }
	switch e.Kind {
	case "new_expression":
		if e.Object == nil {
			return classRef{}, false
		}
		return r.classOf(file, scope, *e.Object)
	case "member_expression":
		if e.Object != nil && e.Object.Kind == "identifier" {
			// A named export of a namespace import.
			if b, _, ok := r.binding(file, scope, e.Object.Name); ok && b.Module != "" {
				if t := r.modules.ImportBinding(file, b.Module, b.Export, ""); t.Namespace && !t.External {
					t = r.modules.Export(t.File, e.Name)
					if t.File == "" || t.External || t.Ambiguous || t.Name == "" {
						return classRef{}, false
					}
					return r.instanceOf(t.File, 0, expr{Kind: "identifier", Name: t.Name}, depth+1)
				}
			}
		}
		v, ok := r.memberValue(file, scope, e, depth)
		if !ok {
			return classRef{}, false
		}
		return of(v)
	case "identifier":
		b, at, ok := r.binding(file, scope, e.Name)
		if !ok || b.Mutable {
			return classRef{}, false
		}
		if b.Module != "" {
			t := r.modules.ImportBinding(file, b.Module, b.Export, "")
			if t.External || t.Ambiguous || t.Namespace || t.File == "" || t.Name == "" || t.File == file && t.Name == e.Name {
				return classRef{}, false
			}
			return r.instanceOf(t.File, 0, expr{Kind: "identifier", Name: t.Name}, depth+1)
		}
		switch b.Value.Kind {
		case "parameter":
			k, ok := r.parameterAt(file, at, e.Name)
			if !ok {
				return classRef{}, false
			}
			return r.parameterClass(k)
		case "new_expression", "identifier", "member_expression":
			return r.instanceOf(file, at, b.Value, depth+1)
		}
	}
	return classRef{}, false
}

// method finds the declaration of an instance method that an instance of c
// runs, and its identity.
func (r *resolver) method(c classRef, name string) (string, bool) {
	x := r.classes()
	for range maxClassDepth {
		v, names := r.class(c), r.classNames(c)
		if v.Assigned || len(names.fields[name]) > 0 {
			return "", false
		}
		if slices.Contains(v.Methods, name) {
			identity := facts.ID("method", c.file, v.Name+"."+name)
			_, ok := r.files[c.file].Routes.Parameters[identity]
			return identity, ok
		}
		parent, ok := x.parents[c]
		if names.others[name] || !ok {
			return "", false
		}
		c = parent
	}
	return "", false
}

// methodTarget is the method a member call runs (rows KC-3 and KC-4): the
// receiver is `this`, `super` or an instance of a class of the repository,
// and nothing replaces the method.
func (r *resolver) methodTarget(file string, call facts.ClientCall) string {
	callee := call.Expression.Object
	if callee == nil || callee.Kind != "member_expression" || callee.Object == nil || callee.Name == "" || callee.Operator() == "?." {
		return ""
	}
	r.classes()
	row, c, ok := "KC-3", classRef{}, false
	switch callee.Object.Kind {
	case "this":
		if c, ok = r.classAt(file, callee.Offset); !ok || r.overridden(c, callee.Name, 0) {
			return ""
		}
	case "super":
		if c, ok = r.classAt(file, callee.Offset); !ok {
			return ""
		}
		if c, ok = r.classIndex.parents[c]; !ok {
			return ""
		}
	default:
		row = "KC-4"
		if c, ok = r.instanceOf(file, call.Scope, *callee.Object, 0); !ok {
			return ""
		}
	}
	target, ok := r.method(c, callee.Name)
	if !ok || r.memberWrites(c, callee.Name) > 0 {
		classTag("KC-U")
		return ""
	}
	classTag(row)
	return target
}

// classBaseKind is a class field that stands before a path as the base of an
// address and is no written text (row KC-5): Name is the file, Object the
// member read.
const classBaseKind = "class_base"

// classBase reads `this.K` before a path as a base, when the field has one
// value.
func (r *resolver) classBase(file string, e expr) (expr, bool) {
	if e.Kind == classBaseKind {
		return e, true
	}
	if e.Kind != "member_expression" || e.Object == nil || e.Object.Kind != "this" {
		return expr{}, false
	}
	if _, ok := r.memberValue(file, 0, e, 0); !ok {
		return expr{}, false
	}
	return expr{Kind: classBaseKind, Name: file, Text: e.Text, Offset: e.Offset, Object: &e}, true
}

// basePiece reports a piece that may stand as the base of an address.
func (r *resolver) basePiece(file string, scope int, e expr) bool {
	if _, ok := r.classBase(file, e); ok {
		return true
	}
	return r.baseShaped(file, scope, e)
}

// axiosFields are the names of the class fields that hold an axios object
// and that no other file, and no other class of the same file, reads or
// writes: the axios tracking follows every member of such a name (row
// AX-T1).
func (r *resolver) axiosFields(order []string, files map[string]*trackedFile) []string {
	declared := map[string][]string{}
	holds := map[string]bool{}
	r.classes()
	for _, file := range order {
		d := r.files[file].Routes
		if d == nil {
			continue
		}
		for i, c := range d.Classes {
			for _, f := range c.Fields {
				declared[f.Name] = append(declared[f.Name], file)
				if f.Value.Kind == "call_expression" && !strings.HasPrefix(f.Name, "#") && !c.Expression {
					v, ok := r.fieldValue(classRef{file, i}, f.Name, -1, true)
					holds[f.Name] = holds[f.Name] || ok && isAxios(r.resolve(v.file, v.scope, v.value, 0, nil))
				}
			}
		}
	}
	var out []string
	for _, name := range sortedKeys(holds) {
		if !holds[name] || len(declared[name]) != 1 {
			continue
		}
		member := regexp.MustCompile(`\.\s*` + regexp.QuoteMeta(name) + `\b`)
		elsewhere := slices.ContainsFunc(order, func(file string) bool {
			return file != declared[name][0] && strings.Contains(files[file].code, name) && member.MatchString(files[file].code)
		})
		if !elsewhere {
			out = append(out, name)
		}
	}
	return out
}

// throughField reports a receiver that is a field of a class.
func (r *resolver) throughField(file string, scope int, receiver expr) bool {
	_, ok := r.memberValue(file, scope, receiver, 0)
	return ok
}

// replacedTargets lists the call sites whose stored target is a method that a
// class below declares again, where the receiver may be an object of that
// class: `this`, or a value whose class is not known exactly.
func (r *resolver) replacedTargets(targets map[string]string) map[string]bool {
	out := map[string]bool{}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil {
			continue
		}
		for _, c := range d.Clients {
			site := siteKey(file, c.Span)
			target := targets[site]
			if !strings.HasPrefix(target, "method:") {
				continue
			}
			callee := c.Expression.Object
			if callee == nil || callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind == "super" {
				continue
			}
			receiver, ok := classRef{}, false
			if callee.Object.Kind == "this" {
				receiver, ok = r.classAt(file, callee.Offset)
			} else {
				if _, exact := r.instanceOf(file, c.Scope, *callee.Object, 0); exact {
					continue
				}
				if _, at, name, err := contract.ParseIdentity(target); err == nil {
					if i := strings.LastIndexByte(name, '.'); i > 0 {
						receiver, ok = r.classNamed(at, name[:i])
					}
				}
			}
			if ok && r.overridden(receiver, callee.Name, 0) {
				classTag("KC-U")
				out[site] = true
			}
		}
	}
	return out
}
