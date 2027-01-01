package clients

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

// The values of a base address that is not one written text (rows AB-1 to
// AB-5 of docs/extract/clients.md, "Base addresses that are not read"). A
// base taken to have no path is dropped: `/api/items` below VITE_API_URL
// links to the route `/api/items`. That holds only when no value the source
// writes for the base has a path, so the expression is taken apart into its
// values here: the sides of `||`, `??` and `?:`, the operands of a text and
// every return of a function that is read.

// baseSource is a base expression and where its names are resolved.
type baseSource struct {
	file  string
	scope int
	value expr
	// locals are the values of the names a function that is read binds.
	locals map[string][]baseSource
	// opaque marks locals written in a way that is not read.
	opaque map[string]bool
	// rooted marks the opaque ones that start with a slash (row SO-28).
	rooted map[string]bool
	// union holds the bases of several writes in place of value, whose text
	// names them.
	union []baseSource
	// checked marks the setting of a configuration (row NX-L4): a member of
	// createEnv is read (row ES-1), and a file's commented-out line gives none.
	checked bool
	// loose marks an object whose members other code may write.
	loose bool
}

// baseValues is what a base expression may be.
type baseValues struct {
	// empty: a value that is read and has no path ('', undefined, the origin
	// of the caller's own machine). unread: a value that is not read to its
	// end. never: a value that is built from the variable that holds it.
	empty, unread, never bool
	// open: a value that is not read may name a host (row SO-28).
	open bool
	// several: several writes of which one stands last, not known which.
	several bool
	// settings are values the source does not hold.
	settings []baseSetting
	written  []writtenBase
	// origins are the values without a path that name another host; "" is
	// a host that is not read.
	origins []string
	// local are the hosts of the caller's own machine, with their ports.
	local []string
}

// baseSetting is an environment variable, a member of a configuration, a
// parameter or an imported name; environment tells the first.
type baseSetting struct {
	name        string
	environment bool
}

// writtenBase is a value with a written path; behind says that something
// that is not read stands before it, lead spells the environment variable
// that does. origin is the host before it (named: one is written, "" when it
// is not read). A path a setting has elsewhere names the setting and the file
// that says so.
type writtenBase struct {
	path, lead    string
	behind, named bool
	// page says that the page's own origin stands before it.
	page          bool
	origin        string
	setting, file string
}

func addNew[T comparable](list []T, more ...T) []T {
	for _, m := range more {
		if !slices.Contains(list, m) {
			list = append(list, m)
		}
	}
	return list
}

func (v *baseValues) add(o baseValues) {
	v.empty, v.unread, v.never, v.several, v.open = v.empty || o.empty, v.unread || o.unread, v.never || o.never, v.several || o.several, v.open || o.open
	v.settings = addNew(v.settings, o.settings...)
	v.written = addNew(v.written, o.written...)
	v.origins = addNew(v.origins, o.origins...)
	v.local = addNew(v.local, o.local...)
}

// droppable reports a base an address may be matched without: a value of it
// has no path, or every value is a setting and none has a written one.
func (v baseValues) droppable() bool {
	return !v.never && (v.empty || len(v.settings) > 0 && len(v.written) == 0 && !v.unread)
}

// proven reports a base with nothing to assume about its path: every value
// is read, and those with a path or a host are addresses of their own.
func (v baseValues) proven() bool {
	return !v.unread && !v.never && !v.several && len(v.settings) == 0 && !slices.ContainsFunc(v.written, func(w writtenBase) bool { return w.behind })
}

var unreadBase = baseValues{unread: true, open: true}

func settingBase(e expr) baseValues {
	return baseValues{settings: []baseSetting{{name: settingName(e)}}}
}

// environmentBase is a variable of the environment. When a file of the
// caller's package, or of a directory above it, gives the variable a value
// with a path, that is its path (row AB-2).
func (x *baseReader) environmentBase(s baseSource, name string) baseValues {
	f := x.r.settingFactsOf(s.file, name)
	if s.checked {
		f.path, f.file = f.written, f.writtenFile
	}
	if f.path != "" {
		return baseValues{written: []writtenBase{{path: f.path, setting: name, file: f.file}}}
	}
	return baseValues{settings: []baseSetting{{name: name, environment: true}}}
}

// settingName spells a setting that is not read, which in a cached value has
// no source text.
func settingName(e expr) string {
	text := e.Text
	if text == "" {
		text = spelling(e)
	}
	if text == "" {
		return "the base address"
	}
	return baseName(text)
}

// baseName spells a setting: the variable of an environment read, any other
// expression as it is written.
func baseName(text string) string {
	text = compact(text)
	for _, prefix := range []string{"import.meta.env.", "process.env.", "import.meta.env?.", "process.env?."} {
		if rest, ok := strings.CutPrefix(text, prefix); ok && outerName.MatchString(rest) {
			return rest
		}
	}
	return text
}

var outerName = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)

// maxBaseSteps bounds the expressions read for one base.
const maxBaseSteps = 400

// baseReader takes one base apart.
type baseReader struct {
	r     *resolver
	steps int
}

func (r *resolver) baseValuesOf(s baseSource) baseValues {
	key := fmt.Sprint(s.checked, s.file, ":", s.scope, ":", s.value.Offset, ":", s.value.Kind, ":", s.value.Text, ":", spelling(s.value))
	for _, u := range s.union {
		key += fmt.Sprint("+", u.file, ":", u.value.Offset, ":", u.value.Text)
	}
	if out, ok := r.baseMemo[key]; ok {
		return out
	}
	x := &baseReader{r: r}
	out := x.values(s, 0)
	slices.SortFunc(out.written, func(a, b writtenBase) int {
		return strings.Compare(a.path+" "+a.lead+" "+a.origin, b.path+" "+b.lead+" "+b.origin)
	})
	slices.Sort(out.origins)
	if r.baseMemo == nil {
		r.baseMemo = map[string]baseValues{}
	}
	r.baseMemo[key] = out
	return out
}

func (s baseSource) of(e expr) baseSource { s.value, s.union, s.loose = e, nil, false; return s }

func (x *baseReader) values(s baseSource, depth int) baseValues {
	if x.steps++; x.steps > maxBaseSteps || depth > 24 {
		return unreadBase
	}
	if len(s.union) > 0 {
		out := baseValues{several: len(s.union) > 1}
		for _, u := range s.union {
			out.add(x.values(u, depth+1))
		}
		return out
	}
	e := s.value
	if e.Kind == "ternary_expression" && len(e.Parts()) != 3 || e.Kind == "subscript_expression" && e.Object == nil {
		// The facts keep only the text of some forms.
		if e = x.r.expressionAt(s); e.Kind == "" {
			return unreadBase
		}
		s.value = e
	}
	switch e.Kind {
	case "literal":
		return writtenValue(e.Name)
	case "null", "undefined", "":
		return baseValues{empty: true}
	case "environment_base":
		return x.environmentBase(s, settingName(e))
	case pageSettingKind:
		// Row ES-2: a setting that is no environment variable.
		return settingBase(e)
	case "binary_expression":
		if len(e.Parts()) != 2 {
			return unreadBase
		}
		switch e.Operator() {
		case "||", "??":
			if text, none, ok := x.knownText(s.of(e.Parts()[0]), 0); ok {
				if none || text == "" && e.Operator() == "||" {
					return x.values(s.of(e.Parts()[1]), depth+1)
				}
				return x.values(s.of(e.Parts()[0]), depth+1)
			}
			out := x.values(s.of(e.Parts()[0]), depth+1)
			out.add(x.values(s.of(e.Parts()[1]), depth+1))
			return out
		case "&&":
			// The left side decides only whether there is a value.
			out := baseValues{empty: true}
			out.add(x.values(s.of(e.Parts()[1]), depth+1))
			return out
		case "+":
			return x.text(s, e.Parts(), depth)
		}
		return unreadBase
	case "template_string":
		if e.Invalid() {
			return unreadBase
		}
		return x.text(s, e.Parts(), depth)
	case "ternary_expression":
		if len(e.Parts()) != 3 {
			return unreadBase
		}
		if truth, ok := x.truth(s.of(e.Parts()[0]), 0); ok {
			if truth {
				return x.values(s.of(e.Parts()[1]), depth+1)
			}
			return x.values(s.of(e.Parts()[2]), depth+1)
		}
		out := x.values(s.of(e.Parts()[1]), depth+1)
		out.add(x.values(s.of(e.Parts()[2]), depth+1))
		return out
	case "identifier":
		return x.name(s, depth)
	case "member_expression", "subscript_expression":
		return x.member(s, depth)
	case "call_expression":
		return x.call(s, depth)
	}
	return unreadBase
}

// knownText is the text an argument of a constructor holds, or none for null
// and undefined.
func (x *baseReader) knownText(s baseSource, depth int) (text string, none, ok bool) {
	switch s.value.Kind {
	case "literal":
		return s.value.Name, false, true
	case "null", "undefined", "":
		return "", true, true
	case "identifier":
		if list, local := s.locals[s.value.Name]; local {
			if len(list) != 1 || depth > maxClassDepth {
				return "", false, false
			}
			return x.knownText(list[0], depth+1)
		}
		if s.value.Name == "undefined" {
			return "", true, true
		}
		if s.file == "" {
			return "", false, false
		}
		if k, ok := x.r.constructorParameterOf(s); ok {
			out := x.r.parameterText(k)
			return out.text, out.none, out.ok
		}
		text, ok := x.r.literal(s.file, s.scope, s.value, nil)
		return text, false, ok
	case "member_expression":
		if s.value.Object != nil && s.value.Object.Kind == "this" {
			values, ok := newEvaluation(x.r).classField(evaluationContext{file: s.file}, s.value)
			if ok && len(values) == 1 && values[0].kind == "string" && allLiteral(values[0].pieces) {
				return values[0].text, false, true
			}
		}
	}
	return "", false, false
}

// truth decides a condition over texts that are known.
func (x *baseReader) truth(s baseSource, depth int) (truth, ok bool) {
	e := s.value
	if depth > maxClassDepth {
		return false, false
	}
	switch e.Kind {
	case "binary_expression":
		if len(e.Parts()) != 2 {
			return false, false
		}
		switch op := e.Operator(); op {
		case "&&", "||":
			for _, p := range e.Parts() {
				if truth, ok = x.truth(s.of(p), depth+1); !ok || truth == (op == "||") {
					return truth, ok
				}
			}
			return truth, true
		case "===", "!==":
			a, noA, okA := x.knownText(s.of(e.Parts()[0]), depth+1)
			b, noB, okB := x.knownText(s.of(e.Parts()[1]), depth+1)
			if !okA || !okB || noA && noB {
				// null and undefined are not told apart here.
				return false, false
			}
			return (a == b && noA == noB) == (op == "==="), true
		}
		return false, false
	case "member_expression":
		if e.Name == "length" && e.Object != nil {
			text, none, ok := x.knownText(s.of(*e.Object), depth+1)
			return text != "", ok && !none
		}
	}
	text, none, ok := x.knownText(s, depth+1)
	return !none && text != "", ok
}

// constructorParameterOf is the constructor parameter a name is.
func (r *resolver) constructorParameterOf(s baseSource) (parameterKey, bool) {
	d := r.declared(s, s.value)
	if d.node == nil || !d.parameter {
		return parameterKey{}, false
	}
	return r.declaredParameter(s.file, d)
}

// declaredParameter is the constructor parameter a declaration is.
func (r *resolver) declaredParameter(file string, d declaration) (parameterKey, bool) {
	if !d.plain || d.function == nil {
		return parameterKey{}, false
	}
	r.classes()
	i, ok := r.fileClasses(file).constructors[int(d.function.Start)]
	if !ok {
		return parameterKey{}, false
	}
	c := classRef{file, i}
	index := slices.IndexFunc(r.constructorParameters(c), func(p facts.ClientParameter) bool { return p.Name == d.node.Text })
	return parameterKey{c, index}, index >= 0
}

// constructorParameter is the base address a constructor parameter holds:
// one that every construction gives, else not read. ok is false for the
// parameter of any other function.
func (x *baseReader) constructorParameter(s baseSource, d declaration) (base baseValues, ok bool) {
	if d.function == nil || d.function.Kind != "method_definition" || text(d.function.Fields["name"]) != "constructor" {
		return baseValues{}, false
	}
	k, ok := x.r.declaredParameter(s.file, d)
	if !ok {
		// A pattern, or a class without a name: the constructions of the
		// file must agree.
		list, ok, _ := x.r.argumentsOf(d)
		for i := 1; ok && i < len(list); i++ {
			if !reflect.DeepEqual((&baseReader{r: x.r}).values(s.of(list[i]), 1), (&baseReader{r: x.r}).values(s.of(list[0]), 1)) {
				return unreadBase, true
			}
		}
		return baseValues{}, false
	}
	if out, ok := x.r.parameterBases[k]; ok {
		return out, true
	}
	if x.r.parameterBases == nil {
		x.r.parameterBases = map[parameterKey]baseValues{}
	}
	x.r.parameterBases[k] = unreadBase
	list, known := x.r.constructorArguments(k.class, k.index, 0)
	if !known {
		return unreadBase, true
	}
	for i, v := range list {
		classTag("KC-2")
		next := (&baseReader{r: x.r}).values(baseSource{file: v.file, scope: v.scope, value: v.value}, 0)
		if i > 0 && !reflect.DeepEqual(next, base) {
			return unreadBase, true
		}
		base = next
	}
	x.r.parameterBases[k] = base
	return base, true
}

// parameterText is the text every construction gives a parameter.
func (r *resolver) parameterText(k parameterKey) textValue {
	if out, ok := r.parameterTexts[k]; ok {
		return out
	}
	if r.parameterTexts == nil {
		r.parameterTexts = map[parameterKey]textValue{}
	}
	r.parameterTexts[k] = textValue{}
	list, ok := r.constructorArguments(k.class, k.index, 0)
	if !ok {
		return textValue{}
	}
	out, ok := sameValue(list, func(v classValue) (textValue, bool) {
		text, none, ok := (&baseReader{r: r}).knownText(baseSource{file: v.file, scope: v.scope, value: v.value}, 0)
		return textValue{text, none, ok}, ok
	})
	if ok {
		r.parameterTexts[k] = out
	}
	return out
}

// expressionAt reads an expression of a call's options again from the
// syntax tree.
func (r *resolver) expressionAt(s baseSource) expr {
	e := s.value
	if e.Text == "" || s.locals != nil {
		return expr{}
	}
	src := r.source(s.file).src
	if e.Offset < 0 || e.Offset+len(e.Text) > len(src) || src[e.Offset:e.Offset+len(e.Text)] != e.Text {
		return expr{}
	}
	t := r.tree(s.file)
	if t == nil || t.broken {
		return expr{}
	}
	start, end := uint32(e.Offset), uint32(e.Offset+len(e.Text))
	for n := t.root; n != nil; {
		if n.Start == start && n.End == end {
			return typescript.URLExpression(n)
		}
		var next *parse.Node
		for _, c := range n.Children {
			if c.Start <= start && c.End >= end {
				next = c
				break
			}
		}
		n = next
	}
	return expr{}
}

// writtenValue is a base that is a written text.
func writtenValue(text string) baseValues {
	if m := absolute.FindString(text); m != "" {
		end := strings.IndexAny(text[len(m):], "/?#")
		if end < 0 {
			end = len(text) - len(m)
		}
		return behindOrigin(text[:len(m)+end], text[len(m)+end:])
	}
	if text != "" && !strings.HasPrefix(text, "/") {
		// Relative to the page.
		return baseValues{unread: true, open: strings.ContainsAny(text, ":\\")}
	}
	return pathValue(text, writtenBase{})
}

// behindOrigin is a text behind an origin, "" for one that is not read. Only
// the caller's own machine is no host to name.
func behindOrigin(origin, text string) baseValues {
	w := writtenBase{named: true, origin: origin}
	if _, authority, ok := strings.Cut(origin, "//"); ok {
		host := authority[strings.LastIndexByte(authority, '@')+1:]
		if i := strings.LastIndexByte(host, ':'); i > strings.LastIndexByte(host, ']') {
			host = host[:i]
		}
		if outbound.LoopbackHost(strings.ToLower(strings.Trim(host, "[]"))) {
			out := pathValue(text, writtenBase{})
			out.local = []string{authority[strings.LastIndexByte(authority, '@')+1:]}
			return out
		}
	}
	return pathValue(text, w)
}

// pathValue is a value whose path is the text; w says what stands before.
func pathValue(text string, w writtenBase) baseValues {
	if strings.ContainsAny(text, "?#") {
		if w != (writtenBase{}) {
			return unreadBase
		}
		return unreadPath(text)
	}
	if strings.Trim(text, "/") == "" {
		if w.named {
			return baseValues{origins: []string{w.origin}}
		}
		return baseValues{empty: true}
	}
	if !strings.HasPrefix(text, "/") {
		return unreadBase
	}
	w.path = strings.TrimRight(text, "/")
	return baseValues{written: []writtenBase{w}}
}

// text reads a concatenation. What stands before the first written `/`
// after the scheme is the origin, or a base of its own.
func (x *baseReader) text(s baseSource, parts []expr, depth int) baseValues {
	var flat []baseSource
	var flatten func(s baseSource, parts []expr, depth int)
	flatten = func(s baseSource, parts []expr, depth int) {
		for _, p := range parts {
			if depth < 24 && (p.Kind == "binary_expression" && p.Operator() == "+" && len(p.Parts()) == 2 || p.Kind == "template_string" && !p.Invalid()) {
				flatten(s, p.Parts(), depth+1)
				continue
			}
			if text, ok := x.r.literal(s.file, s.scope, p, nil); ok && p.Kind != "literal" {
				if _, local := s.locals[p.Name]; !local {
					p = expr{Kind: "literal", Name: text, Text: p.Text}
				}
			}
			if p.Kind != "literal" || p.Name != "" {
				flat = append(flat, s.of(p))
			}
		}
	}
	flatten(s, parts, depth)
	if len(flat) == 0 {
		return baseValues{empty: true}
	}
	if len(flat) == 1 {
		return x.values(flat[0], depth+1)
	}
	written := func(list []baseSource) (string, bool) {
		var b strings.Builder
		for _, p := range list {
			if p.value.Kind != "literal" {
				return "", false
			}
			b.WriteString(p.value.Name)
		}
		return b.String(), true
	}
	if text, ok := written(flat); ok {
		return writtenValue(text)
	}
	first, ok := flat[0].value, false
	if first.Kind == "literal" && absolute.MatchString(first.Name) || len(flat) > 1 && flat[1].value.Kind == "literal" && strings.HasPrefix(flat[1].value.Name, "://") {
		// `https://${host}:${port}/api`: the path starts at the first `/`
		// written after the host.
		authority := ""
		for i, p := range flat {
			if p.value.Kind != "literal" {
				if authority == "" || i > 0 && !strings.Contains(authority, ":") {
					// The host, or a part of it.
					authority += "\x00"
				}
				continue
			}
			text := p.value.Name
			if i == 0 {
				text = text[len(absolute.FindString(text)):]
			} else if i == 1 {
				if text, ok = strings.CutPrefix(text, "://"); ok {
					authority = ""
				}
			}
			at := strings.IndexByte(text, '/')
			if at < 0 {
				authority += text
				continue
			}
			authority += text[:at]
			rest, ok := written(flat[i+1:])
			if !ok {
				return unreadBase
			}
			return behindOrigin(readOrigin(authority), text[at:]+rest)
		}
		return behindOrigin(readOrigin(authority), "")
	}
	if first.Kind == "literal" {
		return unreadPath(first.Name)
	}
	rest, ok := written(flat[1:])
	if !ok {
		return unreadBase
	}
	head := x.values(flat[0], depth+1)
	if strings.Trim(rest, "/") == "" {
		return head
	}
	if !strings.HasPrefix(rest, "/") || strings.ContainsAny(rest, "?#") {
		return unreadBase
	}
	out := baseValues{never: head.never, local: head.local}
	if head.empty {
		out.add(pathValue(rest, writtenBase{}))
	}
	for _, o := range head.origins {
		out.add(pathValue(rest, writtenBase{named: true, origin: o}))
	}
	for _, n := range head.settings {
		w := writtenBase{behind: true, page: !n.environment && pageOrigins[n.name]}
		if n.environment {
			w.lead = n.name
		}
		out.add(pathValue(rest, w))
	}
	if head.unread {
		out.add(pathValue(rest, writtenBase{behind: true}))
	}
	for _, w := range head.written {
		w.path += strings.TrimRight(rest, "/")
		out.add(baseValues{written: []writtenBase{w}})
	}
	return out
}

// readOrigin is the origin of an authority, "" when its host is not read
// (a zero byte stands for a part that is not).
func readOrigin(authority string) string {
	host, _, _ := strings.Cut(authority, ":")
	if host == "" || strings.Contains(host, "\x00") {
		return ""
	}
	return "http://" + host
}

// name reads an identifier: a name of a function that is read, a constant,
// a variable by every value the file writes to it, a parameter.
func (x *baseReader) name(s baseSource, depth int) baseValues {
	e := s.value
	if s.opaque[e.Name] {
		return baseValues{unread: true, never: true, open: !s.rooted[e.Name]}
	}
	if list, ok := s.locals[e.Name]; ok {
		var out baseValues
		for _, v := range list {
			out.add(x.values(v, depth+1))
		}
		return out
	}
	if e.Name == "undefined" {
		return baseValues{empty: true}
	}
	d := x.r.declared(s, e)
	if d.node != nil {
		return x.local(s, d, depth)
	}
	if d.none {
		if text, ok := x.r.literal(s.file, s.scope, e, nil); ok {
			return writtenValue(text)
		}
		if x.r.ambientConstant(e.Name) {
			return x.environmentBase(s, e.Name)
		}
		return unreadBase
	}
	if d.unread {
		return unreadBase
	}
	ev := newEvaluation(x.r)
	b, _, _, _ := ev.binding(evaluationContext{file: s.file}, e.Name)
	file, name := s.file, e.Name
	if b.Module != "" {
		target := x.r.modules.ImportBinding(s.file, b.Module, b.Export, "")
		c, v, found := ev.imported(target)
		if !found {
			if v, ok := x.r.importedJSON(s.file, b.Module, b.Export, nil); ok {
				return v
			}
			// An imported name whose module is not here.
			return settingBase(e)
		}
		file, b, name = c.file, v, target.Name
	}
	v := b.Evaluation
	switch {
	case v == nil || v.Helper != nil:
		if values, ok := x.r.patternValue(file, name); ok && v == nil {
			return x.values(baseSource{file: file, value: values}, depth+1)
		}
		return unreadBase
	case v.Constant && !v.Mutated && v.Value.Kind != "" || v.Unwritten:
		return x.values(baseSource{file: file, value: v.Value}, depth+1)
	case v.Constant && v.Value.Kind == "":
		if text, ok := x.r.buildConstant(file, name); ok {
			return writtenValue(text)
		}
		return x.environmentBase(baseSource{file: file}, name)
	}
	t := x.r.tree(file)
	if t == nil || t.broken {
		return unreadBase
	}
	return x.writes(baseSource{file: file}, t, name, nil, depth)
}

// member reads `O.K`: a property of an object that is read, or a setting.
func (x *baseReader) member(s baseSource, depth int) baseValues {
	e := s.value
	if e.Object == nil {
		return unreadBase
	}
	if envMember(e) || x.environment(s.of(*e.Object), depth+1) {
		if e.Kind == "member_expression" && e.Name != "" {
			return x.environmentBase(s, e.Name)
		}
		if parts := e.Parts(); len(parts) == 1 && parts[0].Kind == "literal" {
			return x.environmentBase(s, parts[0].Name)
		}
		return settingBase(e)
	}
	if e.Kind == "member_expression" && e.Object.Kind == "identifier" {
		// A constant of a namespace import.
		if _, local := s.locals[e.Object.Name]; !local {
			if text, ok := x.r.literal(s.file, s.scope, e, nil); ok {
				return writtenValue(text)
			}
		}
	}
	if e.Object.Kind == "this" {
		values, ok := newEvaluation(x.r).classField(evaluationContext{file: s.file, scope: s.scope}, e)
		if !ok {
			return unreadBase
		}
		var out baseValues
		for _, v := range values {
			switch {
			case v.kind == "string" && allLiteral(v.pieces):
				out.add(writtenValue(leadingText(v.pieces)))
			case len(v.pieces) == 1 && !v.pieces[0].literal && v.pieces[0].expression.Kind == "environment_base":
				out.add(settingBase(e))
			default:
				// Row KC-5: the value of the field, or the arguments of
				// the constructor parameter it holds.
				return x.field(s, e, depth)
			}
		}
		return out
	}
	if s.checked && e.Kind == "member_expression" && e.Object.Kind == "identifier" {
		// Row ES-1: a variable that createEnv checks.
		if v, at, ok := newEvaluation(x.r).createdEnv(evaluationContext{file: s.file, scope: s.scope}, e, true); ok {
			return x.values(baseSource{file: at.file, scope: at.scope, value: v, checked: true}, depth+1)
		}
	}
	names, root := memberPath(e)
	if root.Kind == "identifier" {
		if v, ok := x.jsonMember(s, root.Name, names); ok {
			return v
		}
	}
	objects, ok := x.objects(s.of(*e.Object), names, depth+1)
	if !ok {
		if root.Kind == "identifier" && x.settingRoot(s, root.Name, depth+1) {
			return settingBase(e)
		}
		return unreadBase
	}
	var out baseValues
	for _, o := range objects {
		if e.Kind == "member_expression" {
			v, found := o.value.Properties()[e.Name]
			if found {
				out.add(x.values(o.of(v), depth+1))
			} else if !o.value.Spread() && !o.loose {
				out.add(baseValues{empty: true})
			}
			if o.loose || o.value.Spread() || x.r.memberWritten(e.Name) {
				// Other code writes it, or may.
				out.add(settingBase(e))
			}
			continue
		}
		for _, k := range slices.Sorted(maps.Keys(o.value.Properties())) {
			out.add(x.values(o.of(o.value.Properties()[k]), depth+1))
		}
		if o.loose || o.value.Spread() {
			out.add(settingBase(e))
		}
	}
	return out
}

// field reads the value a class field holds. A value that reads parameters
// of the constructor is read once for every construction, and all must give
// the same: which object sends a request is not read.
func (x *baseReader) field(s baseSource, e expr, depth int) baseValues {
	v, ok := x.r.memberValue(s.file, 0, e, 0)
	if !ok {
		return unreadBase
	}
	source := baseSource{file: v.file, scope: v.scope, value: v.value}
	if !v.constructor {
		return x.values(source, depth+1)
	}
	if out, ok := x.r.fieldBases[v.field]; ok {
		return out
	}
	if x.r.fieldBases == nil {
		x.r.fieldBases = map[classMember]baseValues{}
	}
	x.r.fieldBases[v.field] = unreadBase
	out := x.r.constructed(source, v.field.class)
	x.r.fieldBases[v.field] = out
	return out
}

// constructed reads an expression of a class's constructor.
func (r *resolver) constructed(source baseSource, c classRef) baseValues {
	var names []string
	for _, p := range r.constructorParameters(c) {
		if p.Name != "" {
			names = append(names, p.Name)
		}
	}
	source.locals = map[string][]baseSource{}
	rows := []map[string]classValue{nil}
	if len(names) > 0 {
		known := names[:0:0]
		for _, name := range names {
			if _, ok := r.constructionsOf(c, []string{name}); ok {
				known = append(known, name)
			} else {
				// Not every place that constructs the class is known.
				source.locals[name] = []baseSource{{value: expr{Kind: "unread"}}}
			}
		}
		if list, ok := r.constructionsOf(c, known); ok {
			rows = list
		} else {
			for _, name := range known {
				source.locals[name] = []baseSource{{value: expr{Kind: "unread"}}}
			}
		}
	}
	var out baseValues
	for i, row := range rows {
		at := source
		at.locals = maps.Clone(source.locals)
		for name, v := range row {
			at.locals[name] = []baseSource{{file: v.file, scope: v.scope, value: v.value}}
		}
		next := (&baseReader{r: r}).values(at, 0)
		if i > 0 && !reflect.DeepEqual(next, out) {
			return unreadBase
		}
		out = next
	}
	return out
}

// objects are the object literals an expression may be. path are the names
// of the members read from the value of the whole expression, which tell
// whether other code may hold the object.
func (x *baseReader) objects(s baseSource, path []string, depth int) ([]baseSource, bool) {
	if x.steps++; x.steps > maxBaseSteps || depth > 24 {
		return nil, false
	}
	e := s.value
	switch e.Kind {
	case "object":
		return []baseSource{s}, !e.Invalid()
	case "identifier":
		if s.opaque[e.Name] {
			return nil, false
		}
		if list, ok := s.locals[e.Name]; ok {
			return x.allObjects(list, path, depth)
		}
		d := x.r.declared(s, e)
		if d.node != nil {
			if d.parameter {
				if k, ok := x.r.declaredParameter(s.file, d); ok {
					list, ok := x.r.constructorArguments(k.class, k.index, 0)
					if !ok || len(list) != 1 {
						// Not known, or one object for each construction.
						return nil, false
					}
					return x.objects(baseSource{file: list[0].file, scope: list[0].scope, value: list[0].value}, path, depth+1)
				}
				list, ok, open := x.r.argumentsOf(d)
				if !ok || len(list) == 0 {
					return nil, false
				}
				out, ok := x.allObjects(sourcesIn(s, list), path, depth)
				return loosened(out, open), ok
			}
			values, self, ok := d.tree.writesOf(e.Name, d.scope)
			if !ok || self || len(values) != 1 || !d.plain {
				return nil, false
			}
			out, ok := x.objects(s.of(values[0]), path, depth+1)
			return loosened(out, !d.tree.kept(e.Name, d.scope, path, true)), ok
		}
		if d.none || d.unread {
			return nil, false
		}
		ev := newEvaluation(x.r)
		b, _, ok, _ := ev.binding(evaluationContext{file: s.file}, e.Name)
		file, name := s.file, e.Name
		if ok && b.Module != "" {
			target := x.r.modules.ImportBinding(s.file, b.Module, b.Export, "")
			var c evaluationContext
			c, b, ok = ev.imported(target)
			file, name = c.file, target.Name
		}
		if !ok || b.Evaluation == nil || !b.Evaluation.Constant || b.Evaluation.Value.Kind == "" {
			return nil, false
		}
		out, ok := x.objects(baseSource{file: file, value: b.Evaluation.Value}, path, depth+1)
		return loosened(out, !x.r.moduleObjectKept(file, name, b.Evaluation, path)), ok
	case "member_expression":
		if e.Object == nil {
			return nil, false
		}
		list, ok := x.objects(s.of(*e.Object), path, depth+1)
		if !ok {
			return nil, false
		}
		var out []baseSource
		for _, o := range list {
			v, found := o.value.Properties()[e.Name]
			if !found {
				return nil, false
			}
			more, ok := x.objects(o.of(v), path, depth+1)
			if !ok {
				return nil, false
			}
			out = append(out, loosened(more, o.loose || o.value.Spread() || x.r.memberWritten(e.Name))...)
		}
		return out, true
	case "call_expression":
		if e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Name == "freeze" && e.Object.Object != nil && e.Object.Object.Name == "Object" && len(e.Args) == 1 {
			return x.objects(s.of(e.Args[0]), path, depth+1)
		}
		list, ok := x.returns(s)
		if !ok {
			return nil, false
		}
		out, ok := x.allObjects(list, path, depth)
		// Another caller may hold an object that is not made anew.
		return out, ok
	}
	return nil, false
}

func loosened(list []baseSource, loose bool) []baseSource {
	if loose {
		list = slices.Clone(list)
		for i := range list {
			list[i].loose = true
		}
	}
	return list
}

func sourcesIn(s baseSource, list []expr) []baseSource {
	out := make([]baseSource, 0, len(list))
	for _, e := range list {
		out = append(out, s.of(e))
	}
	return out
}

func (x *baseReader) allObjects(list []baseSource, path []string, depth int) ([]baseSource, bool) {
	var out []baseSource
	for _, v := range list {
		more, ok := x.objects(v, path, depth+1)
		if !ok {
			return nil, false
		}
		out = append(out, more...)
	}
	return out, len(out) > 0
}

// call reads a call: one that keeps the value or cuts slashes and blanks at
// its end, an environment read by name, a function by all its returns.
func (x *baseReader) call(s baseSource, depth int) baseValues {
	e := s.value
	if e.Object == nil {
		return unreadBase
	}
	callee := *e.Object
	if callee.Kind == "identifier" && callee.Name == "String" && len(e.Args) == 1 {
		return x.values(s.of(e.Args[0]), depth+1)
	}
	if callee.Kind == "member_expression" && callee.Object != nil {
		switch callee.Name {
		case "trim", "trimEnd", "trimStart", "toString":
			if len(e.Args) == 0 {
				return x.values(s.of(*callee.Object), depth+1)
			}
		case "replace":
			if len(e.Args) == 2 && trailingSlashPattern(e.Args[0]) && e.Args[1].Kind == "literal" && e.Args[1].Name == "" {
				return x.values(s.of(*callee.Object), depth+1)
			}
		case "get":
			if len(e.Args) == 1 && e.Args[0].Kind == "literal" && strings.HasSuffix(compact(callee.Object.Text), ".env") {
				return x.environmentBase(s, e.Args[0].Name)
			}
		}
	}
	list, ok := x.returns(s)
	if !ok {
		return unreadBase
	}
	var out baseValues
	for _, v := range list {
		out.add(x.values(v, depth+1))
	}
	return out
}

// returns are the values a called function returns, with the names it binds.
func (x *baseReader) returns(s baseSource) ([]baseSource, bool) {
	e := s.value
	if e.Object == nil || e.Object.Kind != "identifier" || s.opaque[e.Object.Name] {
		return nil, false
	}
	if _, local := s.locals[e.Object.Name]; local || !x.r.moduleName(s, *e.Object) {
		return nil, false
	}
	fn, file := x.r.functionNode(s.file, e.Object.Name)
	if fn == nil || slices.Contains(fn.Tokens, "async") || slices.Contains(fn.Tokens, "*") {
		return nil, false
	}
	in := baseSource{file: file, locals: map[string][]baseSource{}, opaque: map[string]bool{}, rooted: map[string]bool{}}
	parameters := uncommented(fn.Fields["parameters"])
	if p := fn.Fields["parameter"]; p != nil {
		parameters = []*parse.Node{p}
	}
	for i, p := range parameters {
		var initial *parse.Node
		if p.Kind == "required_parameter" || p.Kind == "optional_parameter" {
			initial, p = p.Fields["value"], p.Fields["pattern"]
		} else if p.Kind == "assignment_pattern" {
			initial, p = p.Fields["right"], p.Fields["left"]
		}
		if p == nil || p.Kind != "identifier" {
			for _, n := range patternNames(p) {
				in.opaque[n] = true
			}
			continue
		}
		switch {
		case i < len(e.Args):
			in.locals[p.Text] = []baseSource{s.of(e.Args[i])}
		case initial != nil:
			in.locals[p.Text] = []baseSource{in.of(typescript.URLExpression(initial))}
		default:
			in.locals[p.Text] = []baseSource{in.of(expr{Kind: "undefined"})}
		}
	}
	body := fn.Fields["body"]
	if body == nil {
		return nil, false
	}
	if body.Kind != "statement_block" {
		return []baseSource{in.of(typescript.URLExpression(body))}, true
	}
	var results []*parse.Node
	falls := true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if functionKind(n) || n.Kind == "method_definition" || classKindNode(n) {
			return
		}
		switch n.Kind {
		case "return_statement":
			if list := uncommented(n); len(list) == 1 {
				results = append(results, list[0])
			} else {
				results = append(results, nil)
			}
		case "assignment_expression":
			if left := unwrapped(n.Fields["left"]); left != nil && left.Kind == "identifier" {
				if _, local := in.locals[left.Text]; local {
					right := typescript.URLExpression(n.Fields["right"])
					if references(right, left.Text) {
						in.opaque[left.Text] = true
					}
					in.locals[left.Text] = append(in.locals[left.Text], in.of(right))
				}
			}
		case "augmented_assignment_expression", "update_expression":
			for _, c := range n.Children[:1] {
				if c.Kind == "identifier" {
					in.opaque[c.Text] = true
				}
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(body)
	for name := range in.opaque {
		if _, local := in.locals[name]; local && madeRooted(body, x.r.source(file).src, name) {
			in.rooted[name] = true
		}
	}
	if list := uncommented(body); len(list) > 0 {
		falls = !leavesAlways(list[len(list)-1])
	}
	out := make([]baseSource, 0, len(results)+1)
	for _, n := range results {
		if n == nil {
			out = append(out, in.of(expr{Kind: "undefined"}))
		} else {
			out = append(out, in.of(typescript.URLExpression(n)))
		}
	}
	if falls {
		out = append(out, in.of(expr{Kind: "undefined"}))
	}
	return out, true
}

func classKindNode(n *parse.Node) bool {
	return n.Kind == "class_declaration" || n.Kind == "abstract_class_declaration" || n.Kind == "class"
}

// leavesAlways reports a statement after which nothing of its block runs.
func leavesAlways(n *parse.Node) bool {
	if n == nil {
		return false
	}
	last := func(b *parse.Node) bool {
		list := uncommented(b)
		return len(list) > 0 && leavesAlways(list[len(list)-1])
	}
	switch n.Kind {
	case "return_statement", "throw_statement":
		return true
	case "statement_block":
		return last(n)
	case "else_clause":
		return last(n)
	case "if_statement":
		return n.Fields["alternative"] != nil && leavesAlways(n.Fields["consequence"]) && leavesAlways(n.Fields["alternative"])
	case "try_statement":
		h := n.Fields["handler"]
		return leavesAlways(n.Fields["body"]) && (h == nil || leavesAlways(h.Fields["body"]))
	}
	return false
}

// patternNames are the names a binding pattern binds.
func patternNames(n *parse.Node) []string {
	if n == nil {
		return nil
	}
	if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier_pattern" {
		return []string{n.Text}
	}
	var out []string
	for _, c := range n.Children {
		out = append(out, patternNames(c)...)
	}
	return out
}

// Attributes of a call's address whose base is not read. A base with a
// droppable value names what the link assumes to have no path; any other
// base refuses an exact match (row AB-3).
const (
	openBase   = "base_setting"
	closedBase = "base_not_dropped"
	// basePath is the path the source writes in place of the setting
	// openBase names.
	basePath = "base_path"
	// writtenSibling is, until the addresses are matched, the address
	// before its base, shared by those of all the values of the base.
	writtenSibling = "written_sibling"
	// ownAddress marks, until then, the call's own one of them.
	ownAddress = "own_address"
	// neverSent marks one that no value of the base gives.
	neverSent = "never_sent"
	// ownBase is, until then, the base kind of an address behind an origin of
	// its own, whatever the base of the same address is.
	ownBase = "own_base"
	// basePathFile is the file that gives the setting openBase names the
	// path.
	basePathFile = "base_path_file"
	// basePathRemoved is the file of a proxy that takes the path off again.
	basePathRemoved = "base_path_removed"
	// baseForm is "expression" for a base that is no environment variable.
	baseForm = "base_form"
	// otherServer marks, until the address is matched, a base some file
	// gives another host than the calling application's own.
	otherServer = "other_server"
	// outsideServer marks, until the address is matched, a base that the code
	// or a committed file gives a host other than the caller's own machine
	// (row UP-24).
	outsideServer = "outside_server"
	// exactOnly marks, until the address is matched, one that only the whole
	// path of a route matches (row EH-Q6).
	exactOnly = "whole_path_only"
	// documentBased marks, among a call's attributes, a base that is the
	// page's <base> (row BU-1).
	documentBased = "document_based"
	// routesWithoutBase are the routes the address matches when a base that
	// is not dropped is left out (row AB-3), what a clients.base_paths entry
	// would link.
	routesWithoutBase = "routes_without_base"
	// callerApplication is, until the address is matched, the directory of
	// the calling application (row AB-4).
	callerApplication = "caller_application"
)

// baseAlternatives applies rows AB-1 to AB-3 to one address of a call: the
// entry's own address, and the addresses below the paths the source writes
// for the base.
func (r *resolver) baseAlternatives(entry, a map[string]any) []map[string]any {
	source, _ := a[baseSourceKey].(*baseSource)
	delete(a, baseSourceKey)
	template, _ := entry["template"].(string)
	if template == "" || a["base"] != "unresolved" || a["base_expression"] == "page-relative" || a[documentBased] == true || entry["origin_resolution"] == "unresolved" || entry[openBase] != nil {
		return nil
	}
	if source == nil {
		// Nothing says what the base is.
		baseTag("AB-3")
		entry[closedBase] = true
		return nil
	}
	v := r.baseValuesOf(*source)
	var names []string
	for _, s := range v.settings {
		names = addNew(names, s.name)
	}
	for _, w := range v.written {
		if w.setting != "" || len(v.settings) == 0 {
			names = addNew(names, w.setting)
		}
	}
	if len(names) == 1 && !v.unread && !v.never && !v.several && len(v.origins) == 0 {
		entry[callSettings] = names
	}
	if v.ownServer() && !(v.proven() && v.empty) {
		entry[ownServer] = true
	}
	var out []map[string]any
	another := func(p string) map[string]any {
		more := maps.Clone(entry)
		more["template"], more["conditional"] = p, true
		return more
	}
	// at puts an address behind an origin (row AB-5).
	at := func(entry map[string]any, origin string) {
		baseTag("AB-5")
		delete(entry, ownServer)
		entry[ownBase] = "none"
		delete(entry, "base_join")
		if origin == "" {
			entry["origin_resolution"] = "unresolved"
		} else {
			entry["origin"] = origin
		}
	}
	for _, w := range v.written {
		p, ok := outbound.RemoveDots(w.path + "/" + strings.TrimLeft(template, "/"))
		if !ok {
			v.unread = true
			continue
		}
		baseTag("AB-2")
		more := another(p)
		if !w.behind {
			// Nothing stands before the path: there is no base to join.
			delete(more, "base_join")
		}
		switch {
		case w.setting != "":
			more[openBase], more[basePath], more[basePathFile] = w.setting, w.path, w.file
		case w.behind:
			more[openBase] = w.lead
			if w.lead == "" {
				more[openBase], more[baseForm] = "the address before "+w.path, "expression"
			}
		case len(v.settings) > 0 || v.unread || v.several:
			// The path stands in for a setting that is not there.
			more[openBase], more[basePath] = v.spelled(source.value), w.path
		}
		if w.named {
			at(more, w.origin)
		}
		out = append(out, more)
	}
	origins := v.origins
	switch {
	case v.proven() && v.empty:
		baseTag("AB-1")
		a["base"] = "constant"
		delete(a, "base_expression")
	case v.proven() && len(v.written) == 0 && len(origins) > 0:
		// Every value names a host.
		at(entry, origins[0])
		origins = origins[1:]
		a["base"] = "none"
		delete(a, "base_expression")
	case v.droppable():
		baseTag("AB-1")
		entry[openBase] = v.spelled(source.value)
	default:
		baseTag("AB-3")
		entry[closedBase] = true
	}
	if r.anotherServer(source.file, v) {
		entry[otherServer] = true
	}
	if r.outsideHost(source.file, v) {
		entry[outsideServer] = true
	}
	if len(out) > 0 && entry[closedBase] == true {
		for _, w := range v.written {
			if f := r.removesPath(w.path); f != "" && !w.named {
				// A proxy takes the path off again.
				delete(entry, closedBase)
				entry[openBase], entry[basePath], entry[basePathRemoved] = v.spelled(source.value), w.path, f
				if w.setting != "" {
					entry[openBase], entry[basePathFile] = w.setting, w.file
				}
				break
			}
		}
	}
	if name, ok := entry[openBase]; ok && entry[basePath] == nil && (v.unread || slices.ContainsFunc(v.settings, func(s baseSetting) bool { return !s.environment })) && name != nil {
		entry[baseForm] = "expression"
	}
	for _, o := range origins {
		more := another(template)
		delete(more, closedBase)
		if len(v.settings) > 0 || v.unread || v.several {
			// The host stands in for a setting that is not there.
			more[openBase] = v.spelled(source.value)
		}
		at(more, o)
		out = append(out, more)
	}
	for i := range out {
		out[i][writtenSibling] = template
		if entry[otherServer] == true {
			out[i][otherServer] = true
		}
		if entry[outsideServer] == true {
			out[i][outsideServer] = true
		}
	}
	if len(out) > 0 {
		entry[writtenSibling], entry[ownAddress] = template, true
		if entry[closedBase] == true && v.proven() {
			// Every value has a path: the bare address is never sent.
			entry[neverSent] = true
		}
	}
	return out
}

// droppedSiblings leaves out the addresses of one base that match no route
// when another of them does: they are the values the base has elsewhere. An
// address below a written path that reaches the route the call's own address
// reaches as a suffix adds nothing to it.
func droppedSiblings(paths []map[string]any) []map[string]any {
	linked, own := map[any]bool{}, map[any][]string{}
	// picked are the routes an address below a written path or behind a host
	// links to, sure those of a base that is read, or of an environment
	// variable with the path behind it.
	picked, sure := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		if p[writtenSibling] != nil && p[ownAddress] != true && p["status"] == "linked" {
			for _, c := range p["candidates"].([]string) {
				picked[c] = true
				sure[c] = sure[c] || p[openBase] == nil || p[basePath] == nil && p[baseForm] == nil
			}
		}
	}
	for _, p := range paths {
		of, ok := p[writtenSibling]
		if !ok || p["status"] != "linked" && p["status"] != "ambiguous" {
			continue
		}
		linked[of] = true
		if p[ownAddress] == true && p["status"] == "linked" && p["match"] == "suffix" {
			list, _ := p["candidates"].([]string)
			if len(list) == 1 && sure[list[0]] {
				// The address with the base's path is the route's own.
				p["status"] = "unmatched"
				continue
			}
			own[of] = list
		}
	}
	out := paths[:0:0]
	for _, p := range paths {
		of, ok := p[writtenSibling]
		itself, never := p[ownAddress] == true, p[neverSent] == true
		delete(p, neverSent)
		delete(p, writtenSibling)
		delete(p, ownAddress)
		if never && slices.Contains(slices.Collect(maps.Values(sure)), true) {
			continue
		}
		if list, _ := p["candidates"].([]string); itself && p["status"] == "ambiguous" && slices.ContainsFunc(list, func(c string) bool { return picked[c] }) {
			// The path picks one of the routes the suffix leaves open.
			continue
		}
		if !ok || !linked[of] || p["status"] != "unmatched" && p["status"] != "linked" || p["status"] == "linked" && (itself || !reflect.DeepEqual(own[of], p["candidates"])) {
			out = append(out, p)
		}
	}
	return out
}

// spelled is what a link names: the environment variables, or the expression
// as the call's base has it.
func (v baseValues) spelled(e expr) string {
	if n := len(v.settings); n > 0 && n <= 3 && !v.unread && !v.several && !slices.ContainsFunc(v.settings, func(s baseSetting) bool { return !s.environment }) {
		names := make([]string, 0, n)
		for _, s := range v.settings {
			names = append(names, s.name)
		}
		return strings.Join(names, " or ")
	}
	return settingName(e)
}

// baseSourceKey hands the base expression from attributes to the paths.
const baseSourceKey = "base_source"

// AssumeOpenBase is the id of the assumption a link rests on when the base
// address before its address is not read and taken to have no path.
const AssumeOpenBase = "AB-V1"

// openBaseConfidence is the confidence of a link that leaves out an
// environment variable in front of the address of a separate server, in the
// client pass, for documentation examples and between repositories. Judged on
// 73 independent bases of 741 public projects (many calls below one base
// count once): 43 decidable of this form, the assumption true for 40, false
// for 2 whose link is right (a proxy removes the path), 1 link wrong. 0.8 is
// the Wilson lower bound of 40 of 43. It changes only with an adjudication of
// real links.
const openBaseConfidence = 0.8

// OpenBaseBand is the confidence of a link under AssumeOpenBase.
func OpenBaseBand() float64 { return openBaseConfidence }

// openPathAdjudicated counts the independent bases behind the judged links
// whose path the source writes in place of the setting. No base that is
// another expression than an environment variable is judged.
const openPathAdjudicated = 3

// OpenPathBand is the confidence of a link under AssumeOpenBase whose text
// names a path, or a base that is no environment variable.
func OpenPathBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "AB-2", Set: AssumeOpenBase, Adjudicated: openPathAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// AssumeOwnServer is the id of the assumption a link rests on when the base
// address of an application's call is a setting and the route is the
// application's own (row AB-6).
const AssumeOwnServer = "AB-V2"

// ownServerConfidence is the confidence of a link under AssumeOwnServer: of
// 8 judged bases 3 links were right and 3 wrong, before the row refused
// another host and a catch-all.
const ownServerConfidence = 0.3

// OwnServerBand is the confidence of a link under AssumeOwnServer.
func OwnServerBand() float64 { return ownServerConfidence }

// openBaseTexts fills a text for each address of a call whose link assumes
// id, joined.
func openBaseTexts(attrs map[string]any, id string, fill func(LeftOutBase, string) string) string {
	var out []string
	for _, p := range objectList(attrs["paths"]) {
		b := StoredBase(p)
		if b.Setting == "" || !containsString(stringValues(p["assumes"]), id) {
			continue
		}
		template, _ := p["template"].(string)
		if text := fill(b, template); !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	return strings.Join(out, "; ")
}

// OpenBaseText is the shown text of AssumeOpenBase for a call's stored
// attributes: one text per address, joined.
func OpenBaseText(attrs map[string]any) string {
	return openBaseTexts(attrs, AssumeOpenBase, LeftOutBase.text)
}

// OwnServerText is that of AssumeOwnServer.
func OwnServerText(attrs map[string]any) string {
	return openBaseTexts(attrs, AssumeOwnServer, func(b LeftOutBase, template string) string {
		return b.Setting + " points to this application itself, so " + template + " is its own route"
	})
}

// LeftOutBase is what a stored address says of the base in front of it: the
// setting, the path that stands in its place, the file that gives the
// setting the path, the proxy that removes it, and the form of the base.
type LeftOutBase struct {
	Setting, Path, File, Removed, Form string
}

// StoredBase reads it from a path entry.
func StoredBase(entry map[string]any) LeftOutBase {
	text := func(key string) string { s, _ := entry[key].(string); return s }
	return LeftOutBase{text(openBase), text(basePath), text(basePathFile), text(basePathRemoved), text(baseForm)}
}

// OwnAddress is the address of a path entry without the path the source
// writes in place of its base: what the call itself writes.
func OwnAddress(entry map[string]any) string {
	template, _ := entry["template"].(string)
	if b := StoredBase(entry); b.Path != "" && b.Removed == "" {
		if own, ok := strings.CutPrefix(template, b.Path); ok && strings.HasPrefix(own, "/") {
			return own
		}
	}
	return template
}

// store puts it on a path entry.
func (b LeftOutBase) store(entry map[string]any) {
	for key, v := range map[string]string{openBase: b.Setting, basePath: b.Path, basePathFile: b.File, basePathRemoved: b.Removed, baseForm: b.Form} {
		if v != "" {
			entry[key] = v
		}
	}
}

func (b LeftOutBase) text(template string) string {
	out := b.Setting + " holds no path"
	switch {
	case b.File != "":
		out = b.Setting + " ends in " + b.Path + ", as in " + b.File
	case b.Path != "":
		out = b.Setting + " is empty or ends in " + b.Path
	}
	if b.Removed != "" {
		// What the server gets is the address without the path.
		out += ", which " + b.Removed + " removes"
		if template != "" {
			out += ", so the server gets " + template
		}
		return out
	}
	if template == "" {
		return out
	}
	return out + ", so " + template + " is the whole address"
}

// ownAddresses are a call's addresses without those below written paths, as
// they were read: what a declared base (clients.env_bases) and the
// server-side pass, which places a call by its base itself, start from.
func ownAddresses(attrs map[string]any, paths []map[string]any) map[string]any {
	out := map[string]any{"base": attrs["base"], "base_expression": attrs["base_expression"]}
	var own []map[string]any
	for _, p := range paths {
		c := maps.Clone(p)
		StripBaseReading(c)
		own = append(own, c)
	}
	out["paths"] = own
	return out
}

// StripBaseReading removes from an address what rows AB-1 to AB-3 put on it.
func StripBaseReading(entry map[string]any) {
	for _, k := range []string{openBase, closedBase, basePath, basePathFile, basePathRemoved, baseForm, otherServer, outsideServer, routesWithoutBase, writtenSibling, ownAddress, neverSent, ownBase, callSettings, possibleList, possibleCount, possibleUnread, possibleMissing, possibleMissingCount, serverAssumption} {
		delete(entry, k)
	}
}

// BasePathOf is the path of a base address as it is written, "" without one.
func BasePathOf(base string) string {
	if w := writtenValue(base).written; len(w) == 1 {
		return w[0].path
	}
	return ""
}

// BaseSettingAttribute names, on a path entry, the base a link leaves out.
const BaseSettingAttribute = openBase

// OpenBaseAssumption is AssumeOpenBase without the address, for a project
// link: views join the texts of the links between two repositories, and one
// base has one text there.
func OpenBaseAssumption(b LeftOutBase) LinkAssumption {
	return LinkAssumption{ID: AssumeOpenBase, Text: b.text("")}
}

// openBaseLink marks a link matched without the base before its address;
// own says that the route is the calling application's own.
func openBaseLink(attrs map[string]any, confidence float64, own bool) float64 {
	b := StoredBase(attrs)
	if b.Setting == "" {
		return confidence
	}
	list, _ := attrs["assumes"].([]string)
	list = slices.Clone(list)
	if own {
		baseTag("AB-6")
		list = append(list, AssumeOwnServer)
		confidence = min(confidence, OwnServerBand())
	}
	if !own || b.Path != "" {
		list = append(list, AssumeOpenBase)
		if band := OpenBaseBand(); b.Path == "" && b.Form == "" {
			confidence = min(confidence, band)
		} else {
			confidence = min(confidence, OpenPathBand())
		}
	}
	attrs["assumes"] = list
	return confidence
}

// applications are the directories of the applications that serve the
// production routes, by route.
type applications struct {
	of     map[string]string
	served int
}

var applicationManifests = []string{"package.json", "go.mod", "pyproject.toml", "requirements.txt", "setup.py", "Pipfile", "pom.xml", "build.gradle", "build.gradle.kts", "Cargo.toml", "composer.json", "Gemfile", "pubspec.yaml"}

// applicationOf is the nearest directory at or above file's with the
// manifest of an application.
func (r *resolver) applicationOf(file string) string {
	dir := file
	for {
		at := strings.LastIndexByte(dir, '/')
		if at < 0 {
			return "."
		}
		dir = dir[:at]
		if out, ok := r.manifests[dir]; ok && out {
			return dir
		}
	}
}

func (r *resolver) setupApplications(routes []contract.Node) {
	r.manifests = map[string]bool{}
	for file := range r.sources {
		dir, base := "", file
		if at := strings.LastIndexByte(file, '/'); at >= 0 {
			dir, base = file[:at], file[at+1:]
		}
		if slices.Contains(applicationManifests, base) || strings.HasSuffix(base, ".csproj") {
			r.manifests[dir] = true
		}
	}
	r.applications = &applications{of: map[string]string{}}
	served := map[string]bool{}
	for _, n := range routes {
		if n.Kind != "route" {
			continue
		}
		app := r.applicationOf(n.File)
		r.applications.of[n.Identity] = app
		if n.Attributes["scope"] != "test" {
			served[app] = true
		}
	}
	r.applications.served = len(served)
}

// otherCatchAll reports a route whose path ends in a catch-all of another
// application than the caller's, while several applications serve routes
// (row AB-4).
func otherCatchAll(attrs map[string]any, identity string, path []string) bool {
	if len(path) == 0 || !strings.HasPrefix(path[len(path)-1], "{*") {
		return false
	}
	if attrs[openBase] == nil && attrs[closedBase] != true {
		// A base with an assumption of its own, such as a document base.
		return false
	}
	if attrs[basePathRemoved] != nil {
		// The proxy that takes the path off says where the request goes.
		return false
	}
	c, ok := attrs[callerApplication].(calledFrom)
	return ok && c.applications.served > 1 && c.applications.of[identity] != c.directory
}

// calledFrom is the calling application among all that serve routes.
type calledFrom struct {
	directory    string
	applications *applications
}

// BasePathDiagnostic is the code of the diagnostic on calls that match
// routes only without their base address (row AB-3).
const BasePathDiagnostic = "base_path_not_known"

// BasePathSuggestions are, for each package and base address, the
// clients.base_paths entry that would link its calls.
func BasePathSuggestions(nodes []contract.Node, sources map[string][]byte) []contract.Diagnostic {
	r := &resolver{sources: sources}
	type place struct{ directory, base string }
	count, first := map[place]int{}, map[place]string{}
	for _, n := range nodes {
		if n.Attributes["scope"] == "test" {
			continue
		}
		if n.Kind != "client_call" {
			continue
		}
		for _, p := range objectList(n.Attributes["paths"]) {
			if p[routesWithoutBase] == nil {
				continue
			}
			base, _ := n.Attributes["base_expression"].(string)
			k := place{r.packageDirectory(n.File), base}
			if count[k]++; count[k] == 1 {
				first[k] = n.File
			}
			break
		}
	}
	var out []contract.Diagnostic
	for k, n := range count {
		calls := "1 call"
		match := "matches"
		if n > 1 {
			calls, match = fmt.Sprintf("%d calls", n), "match"
		}
		base := ""
		if k.base != "" {
			base = " " + k.base
		}
		out = append(out, contract.Diagnostic{Type: "diagnostic", File: first[k], Severity: "info", Code: BasePathDiagnostic,
			Message: fmt.Sprintf("%s in %s %s routes only without the base address%s, which may hold a path. If the server receives these requests without that path, add %q: \"\" under clients.base_paths in graphvein.yaml (a new file starts with version: 1). It applies to every base address in %s; a call that then reaches no route keeps its present reading.", calls, k.directory, match, base, k.directory, k.directory)})
	}
	slices.SortFunc(out, func(a, b contract.Diagnostic) int { return strings.Compare(a.File+a.Message, b.File+b.Message) })
	return out
}
