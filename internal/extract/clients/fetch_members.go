package clients

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Rows FI-5 to FI-14 of docs/extract/clients.md ("Fetch init members (T096
// FIP)"): init members for which `new Request(u, init)` throws, or the
// request never reaches the server. Each member is read as the method is
// (fetchObjectEntry: own entries and proven spreads in source order); a
// member not proven harmless refuses the method (the unknown default).

// Enumerations of the WebIDL dictionary RequestInit (Fetch standard; the
// priority values come from the same dictionary). A value outside its
// enumeration makes the constructor throw.
var (
	fetchModes        = []string{"same-origin", "no-cors", "cors"}
	fetchCredentials  = []string{"omit", "same-origin", "include"}
	fetchRedirects    = []string{"follow", "error", "manual"}
	fetchPolicies     = []string{"", "no-referrer", "no-referrer-when-downgrade", "same-origin", "origin", "strict-origin", "origin-when-cross-origin", "strict-origin-when-cross-origin", "unsafe-url"}
	fetchPriorities   = []string{"high", "low", "auto"}
	fetchCaches       = []string{"default", "no-store", "reload", "no-cache", "force-cache"}
	fetchReferrers    = []string{"", "about:client"}
	fetchDuplexValues = []string{"half"}
)

// fetchGlobal reports whether name is a global the rows FI-11 and FI-13
// read by name.
func fetchGlobal(name string) bool {
	switch name {
	case "JSON", "String", "FormData", "URLSearchParams", "Blob", "File", "Headers":
		return true
	}
	return false
}

// global reports whether e names the global name: an identifier bound
// nowhere in c's file, or a wrapper's frozen reference that was so in the
// wrapper's file (Kind fetch_global, freezeFetchConfigContext).
func (ev *evaluation) global(c evaluationContext, e *expr, name string) bool {
	if e == nil || e.Name != name {
		return false
	}
	return e.Kind == "fetch_global" || e.Kind == "identifier" && ev.unboundInFile(c.file, name)
}

// fetchInitMember is one init member as the Request constructor reads it.
type fetchInitMember struct {
	// absent: no entry, or every value undefined (WebIDL dictionary
	// conversion treats undefined as a missing member).
	absent bool
	// value is the entry's expression (for the syntactic proofs); values
	// its evaluation, and known whether every value is known.
	value  expr
	values valueSet
	known  bool
}

func (ev *evaluation) fetchInitMember(c evaluationContext, object expr, key string) fetchInitMember {
	entry := ev.fetchObjectEntry(c, object, key)
	if !entry.present {
		return fetchInitMember{absent: true, known: true}
	}
	values := ev.expression(c, entry.value)
	m := fetchInitMember{value: entry.value, values: values, known: len(values) > 0 && !ev.exhausted}
	absent := m.known
	for _, v := range values {
		if !v.known() {
			m.known = false
		}
		if v.kind != "undefined" {
			absent = false
		}
	}
	m.absent = absent && m.known
	return m
}

// oneOf reports whether every value of a present member is a known
// non-object value whose string conversion is one of allowed; undefined
// counts as absent.
func (m fetchInitMember) oneOf(allowed []string) bool {
	if m.absent {
		return true
	}
	if !m.known {
		return false
	}
	for _, v := range m.values {
		if v.kind == "undefined" {
			continue
		}
		if v.kind == "object" || !slices.Contains(allowed, v.text) {
			return false
		}
	}
	return true
}

// mayBe reports whether a member may hold the string s: it is unknown, or
// one of its values is s.
func (m fetchInitMember) mayBe(s string) bool {
	if m.absent {
		return false
	}
	if !m.known {
		return true
	}
	for _, v := range m.values {
		if v.kind != "undefined" && v.kind != "object" && v.text == s {
			return true
		}
	}
	return false
}

// nullish reports whether a member is absent or proven null or undefined.
func (m fetchInitMember) nullish() bool {
	if m.absent {
		return true
	}
	if !m.known {
		return false
	}
	for _, v := range m.values {
		if v.kind != "null" && v.kind != "undefined" {
			return false
		}
	}
	return true
}

// falsy reports whether a member is absent or proven falsy (keepalive).
func (m fetchInitMember) falsy() bool {
	if m.absent {
		return true
	}
	if !m.known {
		return false
	}
	for _, v := range m.values {
		if v.truth() {
			return false
		}
	}
	return true
}

// fetchInitRefused applies rows FI-6 to FI-14 to an init object whose
// method is already known (method, upper-cased for the safelisted names as
// row CP-2 states): it reports whether a member makes the call refused. A
// fresh evaluation reads the members, so the method's evaluation (its
// tier flags) is unchanged.
func (r *resolver) fetchInitRefused(c evaluationContext, object expr, method string) bool {
	ev := newFetchEvaluation(r)
	member := func(key string) fetchInitMember { return ev.fetchInitMember(c, object, key) }
	refuse := func(row string) bool {
		fetchInitTag(row)
		return true
	}
	if w := member("window"); !w.absent {
		if !w.nullish() {
			return refuse("FI-6")
		}
		fetchInitTag("FI-6")
	}
	mode := member("mode")
	if !mode.absent {
		if !mode.oneOf(fetchModes) {
			return refuse("FI-7")
		}
		if mode.mayBe("no-cors") && method != "GET" && method != "HEAD" && method != "POST" {
			return refuse("FI-7")
		}
		fetchInitTag("FI-7")
	}
	noCors := mode.mayBe("no-cors")
	for _, e := range []struct {
		key     string
		allowed []string
	}{{"credentials", fetchCredentials}, {"redirect", fetchRedirects}, {"referrerPolicy", fetchPolicies}, {"priority", fetchPriorities}} {
		if m := member(e.key); !m.absent {
			if !m.oneOf(e.allowed) {
				return refuse("FI-8")
			}
			fetchInitTag("FI-8")
		}
	}
	if m := member("cache"); !m.absent {
		if !m.oneOf(fetchCaches) {
			// only-if-cached included: it throws, or never reaches the server.
			return refuse("FI-9")
		}
		fetchInitTag("FI-9")
	}
	if m := member("referrer"); !m.absent {
		if !m.oneOf(fetchReferrers) {
			return refuse("FI-10")
		}
		fetchInitTag("FI-10")
	}
	duplex := member("duplex")
	if !duplex.absent {
		if !duplex.oneOf(fetchDuplexValues) {
			return refuse("FI-12")
		}
		fetchInitTag("FI-12")
	}
	if body := member("body"); !body.nullish() {
		if !ev.nonStreamBody(c, object, body) {
			// A stream body needs duplex "half", no keepalive and a cors or
			// same-origin mode.
			if duplex.absent || !member("keepalive").falsy() || noCors {
				return refuse("FI-11")
			}
		}
		fetchInitTag("FI-11")
	}
	if h := member("headers"); !h.absent {
		if !ev.harmlessHeaders(c, object, h) {
			return refuse("FI-13")
		}
		fetchInitTag("FI-13")
	}
	if s := member("signal"); !s.absent {
		if notSignal(s) {
			return refuse("FI-14")
		}
		fetchInitTag("FI-14")
	}
	return ev.exhausted
}

// nonStreamBody reports whether a present body is proven no ReadableStream
// and no symbol (row FI-11): a value the evaluator knows to be a string,
// number, boolean or object literal, or one of the closed syntactic forms
// (read through spreads by initMemberForm).
func (ev *evaluation) nonStreamBody(c evaluationContext, object expr, m fetchInitMember) bool {
	if m.known && len(m.values) > 0 {
		proven := true
		for _, v := range m.values {
			switch v.kind {
			case "string", "integer", "boolean", "null", "undefined":
			case "object":
				// T111 Revision 4 (V-2): only an object of plain data
				// entries converts with Object.prototype.toString.
				if v.spread || slices.ContainsFunc(v.keys, conversionKey) {
					proven = false
				}
			default:
				proven = false
			}
		}
		if proven {
			return true
		}
	}
	value, at, ok := ev.initMemberForm(c, object, "body", 4)
	return ok && ev.nonStreamForm(at, value, 4)
}

// initMemberForm reads the expression of init member key syntactically,
// as fetchObjectEntry reads it: own entries in source order, and spreads
// of object literals or of init objects bound as rows FI-1 to FI-3 admit
// (the same guard, so no write can change the member). It reports false
// when the member's expression is not known this way.
func (ev *evaluation) initMemberForm(c evaluationContext, object expr, key string, depth int) (expr, evaluationContext, bool) {
	value, at, ok := expr{}, c, true
	entries := object.Keywords()
	if len(entries) == 0 {
		// A synthetic object made from proven evaluator values (a
		// wrapper's frozen options), as fetchObjectEntry reads it.
		for _, name := range object.Keys() {
			entries = append(entries, facts.RouteKeyword{Name: name, Value: object.Properties()[name]})
		}
	}
	for _, entry := range entries {
		switch {
		case entry.Name == key:
			value, at, ok = entry.Value, c, true
			if value.Kind == "" {
				value = object.Properties()[entry.Name]
			}
		case entry.Name == "__proto__":
			return expr{}, c, false
		case entry.Name != "":
		case entry.Value.Kind == "spread_element" && len(entry.Value.Parts()) == 1:
			source := entry.Value.Parts()[0]
			inner, innerAt := source, c
			if source.Kind == "identifier" {
				bound, boundAt, _, admitted := ev.initObjectBinding(c, source)
				if !admitted {
					return expr{}, c, false
				}
				inner, innerAt = bound, boundAt
			}
			if inner.Kind != "object" || depth == 0 {
				return expr{}, c, false
			}
			if !hasEntry(inner, key) {
				continue
			}
			value, at, ok = ev.initMemberForm(innerAt, inner, key, depth-1)
		default:
			return expr{}, c, false
		}
	}
	return value, at, ok
}

// hasEntry reports whether an object literal may supply key: an own entry
// of that name, or any spread, computed key or accessor.
func hasEntry(object expr, key string) bool {
	for _, entry := range object.Keywords() {
		if entry.Name == key || entry.Name == "" || entry.Name == "__proto__" {
			return true
		}
	}
	return false
}

func (ev *evaluation) nonStreamForm(c evaluationContext, e expr, depth int) bool {
	switch e.Kind {
	case "literal", "number", "true", "false", "null", "undefined", "fetch_null", "fetch_undefined", "template_string":
		return true
	case "object", "array":
		return ev.convertibleLiteral(c, e, depth)
	case "binary_expression":
		return e.Operator() == "+"
	case "unary_expression":
		return e.Operator() == "-" || e.Operator() == "+"
	case "ternary_expression":
		parts := e.Parts()
		return len(parts) == 3 && ev.nonStreamForm(c, parts[1], depth) && ev.nonStreamForm(c, parts[2], depth)
	case "call_expression":
		callee := e.Object
		switch {
		case callee == nil:
			return false
		case ev.global(c, callee, "String"):
			return true
		case callee.Kind == "member_expression" && callee.Name == "stringify":
			return ev.global(c, callee.Object, "JSON")
		}
		return false
	case "new_expression":
		callee := e.Object
		if callee == nil {
			return false
		}
		switch callee.Name {
		case "FormData", "URLSearchParams", "Blob", "File":
			return ev.global(c, callee, callee.Name)
		}
		return false
	case "member_expression":
		value, at, ok := ev.boundMember(c, e, depth)
		return ok && ev.nonStreamForm(at, value, depth-1)
	case "identifier":
		if depth == 0 {
			return false
		}
		b, at, ok, _ := ev.binding(c, e.Name)
		if !ok || b.Module != "" {
			return false
		}
		if ev.mutatedBody(c, b, at) {
			return true
		}
		if !ev.fixedBinding(c, b, at, depth-1) {
			// Not one const declarator with an initializer (nor a `let`
			// row FI-15 admits), a file whose code may rebind any name
			// (row CP-10 marks it mutated), or an object value whose
			// content a reference may change (row CP-1's guard).
			return false
		}
		return ev.nonStreamForm(evaluationContext{file: c.file, scope: at}, b.Evaluation.Value, depth-1)
	}
	return false
}

// conversionKey reports whether an own property of this name takes part
// in a body object's string conversion or its prototype (T111 Revision 4,
// V-2): `toString` and `valueOf` are called by ToString (a non-callable
// `toString` makes it throw), a `__proto__` key may set the prototype.
func conversionKey(name string) bool {
	return name == "__proto__" || name == "toString" || name == "valueOf"
}

// convertibleLiteral reports whether an object or array literal body is
// proven to convert to a string without throwing and to be no stream (row
// FI-11, T111 Revision 4, V-2). The Request constructor reads an object
// with Symbol.asyncIterator as a stream and converts any other object
// with ToString: an object literal qualifies only when every entry is a
// data property with an identifier or string key other than
// conversionKey's (no method, accessor, computed key, numeric key or
// spread), so Object.prototype.toString converts it; an array literal
// only when every element is a primitive form of row FI-11 or such an
// object or array literal (Array.prototype.join converts each element: a
// symbol or an object whose toString throws makes it throw).
func (ev *evaluation) convertibleLiteral(c evaluationContext, e expr, depth int) bool {
	if e.Invalid() || depth < 0 {
		return false
	}
	switch e.Kind {
	case "object":
		for _, entry := range e.Keywords() {
			if entry.Name == "" || conversionKey(entry.Name) {
				return false
			}
		}
		return true
	case "array":
		for _, element := range e.Parts() {
			switch element.Kind {
			case "object", "array":
				if !ev.convertibleLiteral(c, element, depth-1) {
					return false
				}
			default:
				if !ev.primitiveForm(c, element, depth) {
					return false
				}
			}
		}
		return true
	}
	return false
}

// fixedBinding reports whether a local binding b (declared in scope at,
// read from c) holds its initializer's value at every read, as rows FI-11
// and FI-13 read a bound value: a `const` with one declarator and an
// initializer, or (row FI-15, T111) a block `let` with one declarator and
// an initializer that no write site of its block writes (the cached
// URLBinding.Unwritten flag). A file whose code may rebind any name (row
// CP-10) marks either mutated.
//
// A binding that holds the same object at every read does not hold the
// same object content: row CP-1's guard (T111 Revision 1) refuses a
// binding with a reference that may change its object's content (a member
// write, `Object.assign`, passed to a call, stored, exported; the cached
// URLBinding.ContentEscaped flag) unless its initializer is proven to be
// a primitive value, which no reference can change.
func (ev *evaluation) fixedBinding(c evaluationContext, b facts.RouteBinding, at, depth int) bool {
	v := b.Evaluation
	if v == nil || v.Helper != nil || v.Mutated || v.Value.Kind == "" || !v.Single {
		return false
	}
	if (v.ContentEscaped || v.BodyMutated || v.InitBody) && !ev.primitiveForm(evaluationContext{file: c.file, scope: at}, v.Value, depth) {
		return false
	}
	if v.Constant {
		return true
	}
	fetchInitTag("FI-15")
	return v.Unwritten
}

// mutatedBody applies row FI-17 (T111 Part B Revision 2) to a body read
// of a local binding b: a `const` (or a `let` row FI-15 admits) with one
// declarator whose initializer is `new FormData()` or `new
// URLSearchParams()` with no argument and the constructor bound nowhere
// in the file, whose references besides the fetch's own inline init are
// only statements `b.append(x, y)`, `b.set(x, y)` or `b.delete(x)` (the
// cached URLBinding.BodyMutated flag with ContentEscaped unset). Node 24
// sends such a body with the method and URL as written: the built-in
// mutators validate their arguments when called and cannot replace the
// prototype, so the object never reads as a stream. Any other reference
// (row CP-1's guard) leaves the binding to fixedBinding, which refuses it.
//
// T111 Part B Revision 3: on a FormData, `append`/`set` statements may
// also take three arguments whose second is a direct `new Blob(…)` or
// `new File(…)` with the constructor bound nowhere in the file
// (URLBinding.BodyBlobs), and (row FI-18) a reference may be the `body`
// value of a const init object read only as a direct fetch's init
// argument (URLBinding.InitBody), which the Request constructor only
// reads.
func (ev *evaluation) mutatedBody(c evaluationContext, b facts.RouteBinding, at int) bool {
	v := b.Evaluation
	if v == nil || !v.BodyMutated && !v.InitBody || v.ContentEscaped || v.Helper != nil || v.Mutated || !v.Single {
		return false
	}
	init := v.Value
	if init.Kind != "new_expression" || init.Object == nil || init.Object.Kind != "identifier" || len(init.Args) != 0 {
		return false
	}
	declared := evaluationContext{file: c.file, scope: at}
	switch init.Object.Name {
	case "FormData":
	case "URLSearchParams":
		if len(v.BodyBlobs) > 0 {
			// The three-argument form is admitted for FormData only.
			return false
		}
	default:
		return false
	}
	if !ev.global(declared, init.Object, init.Object.Name) {
		return false
	}
	for _, name := range v.BodyBlobs {
		if !ev.unboundInFile(c.file, name) {
			// A Blob or File bound in the file may be anything.
			return false
		}
	}
	if !v.Constant {
		fetchInitTag("FI-15")
		if !v.Unwritten {
			return false
		}
	}
	if v.InitBody {
		fetchInitTag("FI-18")
	}
	fetchInitTag("FI-17")
	return true
}

// primitiveForm reports whether e is one of row FI-11's proven forms that
// yields a string, number, boolean, null or undefined (never an object):
// a literal, a template, a `+` or unary `-`/`+` expression, `String(…)`
// or `JSON.stringify(…)` with the global unbound, a conditional of two
// such forms, or a fixed binding or proven init member read of one.
func (ev *evaluation) primitiveForm(c evaluationContext, e expr, depth int) bool {
	switch e.Kind {
	case "literal", "number", "true", "false", "null", "undefined", "fetch_null", "fetch_undefined", "template_string":
		return true
	case "binary_expression":
		return e.Operator() == "+"
	case "unary_expression":
		return e.Operator() == "-" || e.Operator() == "+"
	case "ternary_expression":
		parts := e.Parts()
		return len(parts) == 3 && ev.primitiveForm(c, parts[1], depth) && ev.primitiveForm(c, parts[2], depth)
	case "call_expression":
		callee := e.Object
		switch {
		case callee == nil:
			return false
		case ev.global(c, callee, "String"):
			return true
		case callee.Kind == "member_expression" && callee.Name == "stringify":
			return ev.global(c, callee.Object, "JSON")
		}
		return false
	case "member_expression":
		value, at, ok := ev.boundMember(c, e, depth)
		return ok && ev.primitiveForm(at, value, depth-1)
	case "identifier":
		if depth == 0 {
			return false
		}
		b, at, ok, _ := ev.binding(c, e.Name)
		if !ok || b.Module != "" || !ev.fixedBinding(c, b, at, depth-1) {
			return false
		}
		return ev.primitiveForm(evaluationContext{file: c.file, scope: at}, b.Evaluation.Value, depth-1)
	}
	return false
}

// boundMember reads a member `O.k` whose object O is an init object rows
// FI-1 to FI-3 admit (no write can replace its member k): the expression
// of k in O's initializer, read as initMemberForm reads an init member.
func (ev *evaluation) boundMember(c evaluationContext, e expr, depth int) (expr, evaluationContext, bool) {
	if depth == 0 || e.Object == nil || e.Object.Kind != "identifier" || e.Name == "" {
		return expr{}, c, false
	}
	object, at, _, ok := ev.initObjectBinding(c, *e.Object)
	if !ok {
		return expr{}, c, false
	}
	return ev.initMemberForm(at, object, e.Name, depth-1)
}

// harmlessHeaders applies row FI-13 to a present headers member.
func (ev *evaluation) harmlessHeaders(c evaluationContext, object expr, m fetchInitMember) bool {
	if value, at, ok := ev.initMemberForm(c, object, "headers", 4); ok && ev.headersForm(at, value, 4) {
		return true
	}
	// A value the evaluator built from an object literal (a wrapper's
	// frozen options, a proven spread).
	if !m.known || len(m.values) == 0 {
		return false
	}
	for _, v := range m.values {
		if v.kind != "object" || !v.literalObject {
			return false
		}
		for _, key := range v.keys {
			if !headerName(key) {
				return false
			}
			if value := v.properties[key]; value.known() && value.kind != "object" && !headerValue(value.text) {
				return false
			}
		}
	}
	return true
}

// headersForm reports whether a headers expression is an object of the
// row FI-13 forms: `new Headers(…)` with Headers unbound, an object
// literal of data entries, or a const bound to one (its identity is fixed;
// its entries are run-time content).
func (ev *evaluation) headersForm(c evaluationContext, e expr, depth int) bool {
	switch e.Kind {
	case "new_expression":
		return ev.global(c, e.Object, "Headers")
	case "object":
		return ev.headersLiteral(c, e)
	case "member_expression":
		value, at, ok := ev.boundMember(c, e, depth)
		return ok && ev.headersForm(at, value, depth-1)
	case "identifier":
		if depth == 0 {
			return false
		}
		b, at, ok, _ := ev.binding(c, e.Name)
		if !ok || b.Module != "" {
			return false
		}
		if !ev.fixedBinding(c, b, at, depth-1) {
			return false
		}
		return ev.headersForm(evaluationContext{file: c.file, scope: at}, b.Evaluation.Value, depth-1)
	}
	return false
}

func (ev *evaluation) headersLiteral(c evaluationContext, object expr) bool {
	for _, entry := range object.Keywords() {
		switch {
		case entry.Name == "__proto__":
			return false
		case entry.Name != "":
			if !headerName(entry.Name) {
				return false
			}
			value := entry.Value
			if value.Kind == "" {
				value = object.Properties()[entry.Name]
			}
			for _, v := range ev.expression(c, value) {
				if v.known() && v.kind != "object" && !headerValue(v.text) {
					return false
				}
			}
		case entry.Value.Kind == "spread_element":
			// A spread source's entries are run-time content.
		default:
			// A method, accessor or computed key.
			return false
		}
	}
	return true
}

// headerName reports whether name is an HTTP token (RFC 9110 tchar).
func headerName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0 {
			continue
		}
		return false
	}
	return true
}

// headerValue reports whether a header value converts to a ByteString and
// holds no NUL, CR or LF (Fetch standard, header value after
// normalisation: leading and trailing HTTP whitespace is removed first).
func headerValue(value string) bool {
	value = strings.Trim(value, " \t\r\n")
	for _, r := range value {
		if r > 0xFF || r == 0 || r == '\r' || r == '\n' {
			return false
		}
	}
	return true
}

// notSignal reports whether a present signal member is proven to be no
// AbortSignal, null or undefined (row FI-14, T096 Revision 2): a value the
// evaluator knows to be a primitive or an object literal, or the syntax
// of a literal, a `+` expression, or a function, arrow or class
// expression. Only such a value makes the constructor throw on every run;
// any other value keeps the claim (an aborted or wrongly typed signal at
// run time is a known gap).
func notSignal(m fetchInitMember) bool {
	if m.known && len(m.values) > 0 {
		for _, v := range m.values {
			if v.kind != "null" && v.kind != "undefined" {
				return true
			}
		}
		return false
	}
	switch m.value.Kind {
	case "literal", "template_string", "number", "true", "false", "object", "array",
		"arrow_function", "function", "function_expression", "generator_function", "class":
		return true
	case "binary_expression":
		return m.value.Operator() == "+"
	}
	return false
}
