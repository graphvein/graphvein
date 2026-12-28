package clients

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds the user-declared HTTP client wrappers of graphvein.yaml
// (ADR 0097, docs/extract/clients.md "User-declared wrappers (T088)"): a
// declaration replaces only the syntactic wrapper proof; the URL and the
// method are still evaluated at each invocation, and every call it gives
// carries the assumption user_declared_wrapper.

// UserWrapperRows are the rows of the user-declared wrapper claim contract
// in table order; UD-U is the single default branch and comes last. Every
// branch that decides a row reports it through udTag, so TestUDContract
// keeps the code, the table and the fixture 1:1.
var UserWrapperRows = []string{"UD-C1", "UD-C2", "UD-C3", "UD-R1", "UD-R2", "UD-R3", "UD-I1", "UD-I2", "UD-I3", "UD-I4", "UD-I5", "UD-P1", "UD-P2", "UD-E1", "UD-E2", "UD-M1", "UD-M2", "UD-M3", "UD-M4", "UD-M5", "UD-L1", "UD-L2", "UD-U"}

var udTagHook func(row string)

// SetUserWrapperTagHook installs (or, with nil, removes) the hook every
// user-declared wrapper branch reports its row to. Tests only; linking is
// single-threaded.
func SetUserWrapperTagHook(hook func(row string)) { udTagHook = hook }

func udTag(row string) {
	if udTagHook != nil {
		udTagHook(row)
	}
}

// AssumeUserDeclaredWrapper is the assumption id of every call (and link)
// that exists only because graphvein.yaml declares its callee an HTTP
// client wrapper (row UD-L1).
const AssumeUserDeclaredWrapper = "user_declared_wrapper"

// Diagnostic codes of declarations that are not used (rows UD-C2, UD-C3,
// UD-R1..UD-R3).
const (
	WrapperInvalidDiagnostic  = "client_wrapper_invalid"
	WrapperNotFoundDiagnostic = "client_wrapper_not_found"
	WrapperRefusedDiagnostic  = "client_wrapper_refused"
	WrapperProvenDiagnostic   = "client_wrapper_proven"
)

// declaredLibrary is the library of a declared wrapper's call: the
// transport is the user's statement, so no library's base rules apply.
const declaredLibrary = "declared"

// declaredWrapper is one admitted declaration with its resolved function.
type declaredWrapper struct {
	decl     config.ClientWrapper
	identity string
	file     string
	// pattern says that the function unpacks an argument the declaration
	// names a property of in its parameter list (row UD-I5).
	pattern bool
}

// DeclaredWrapperText is the shown text of the user_declared_wrapper
// assumption of a call whose stored declared_wrapper attribute names the
// declaration; "" when attrs names none.
func DeclaredWrapperText(attrs map[string]any) string {
	d, ok := declaredAttribute(attrs)
	if !ok {
		return ""
	}
	name := fmt.Sprintf("%s (%s)", d["function"], d["module"])
	if d["function"] == "default" {
		name = fmt.Sprintf("the default export of %s", d["module"])
	}
	puts := ""
	if prefix, _ := d["prefix"].(string); prefix != "" {
		puts = fmt.Sprintf(" that puts %s in front of the path", prefix)
	}
	return fmt.Sprintf("graphvein.yaml declares %s an HTTP client wrapper%s (clients.wrappers): the source does not prove it sends this request", name, puts)
}

func declaredAttribute(attrs map[string]any) (map[string]any, bool) {
	switch d := attrs["declared_wrapper"].(type) {
	case map[string]any:
		_, f := d["function"].(string)
		_, m := d["module"].(string)
		return d, f && m
	case map[string]string:
		out := map[string]any{}
		for k, v := range d {
			out[k] = v
		}
		return out, d["function"] != "" && d["module"] != ""
	}
	return nil, false
}

func wrapperDiagnostic(severity, code, message string) contract.Diagnostic {
	return contract.Diagnostic{Type: "diagnostic", File: config.File, Severity: severity, Code: code, Message: message}
}

// declaredWrappers resolves the declarations against the module inventory
// (rows UD-C1..UD-R3) and returns the admitted ones by function identity,
// with a diagnostic for each one that is not used. proven are the
// wrappers the source proves.
func (r *resolver) declaredWrappers(options Options, proven map[string]wrapper) (map[string]declaredWrapper, []contract.Diagnostic) {
	var diagnostics []contract.Diagnostic
	for _, p := range options.WrapperProblems {
		if p.Duplicate {
			udTag("UD-C3")
		} else {
			udTag("UD-C2")
		}
		diagnostics = append(diagnostics, wrapperDiagnostic("warning", WrapperInvalidDiagnostic, fmt.Sprintf("clients.wrappers entry at line %d is ignored: %s", p.Line, p.Message)))
	}
	if len(options.Wrappers) == 0 {
		udTag("UD-C1")
		return nil, diagnostics
	}
	// Row UD-C3: entries that name one function, by its file and by a
	// re-export or under two names, contradict each other.
	named := map[string][]config.ClientWrapper{}
	for _, d := range options.Wrappers {
		if _, identity, _, missing := r.declaredFunction(d); missing == "" {
			named[identity] = append(named[identity], d)
		}
	}
	out := map[string]declaredWrapper{}
	for _, d := range options.Wrappers {
		where := fmt.Sprintf("clients.wrappers entry at line %d (%s in %s)", d.Line, d.Function, d.Module)
		params, identity, file, missing := r.declaredFunction(d)
		if missing != "" {
			udTag("UD-R1")
			diagnostics = append(diagnostics, wrapperDiagnostic("warning", WrapperNotFoundDiagnostic, where+": declared wrapper not found: "+missing))
			continue
		}
		if same := named[identity]; len(same) > 1 {
			udTag("UD-C3")
			if same[0].Line == d.Line {
				var places []string
				for _, o := range same {
					places = append(places, fmt.Sprintf("line %d (%s in %s)", o.Line, o.Function, o.Module))
				}
				diagnostics = append(diagnostics, wrapperDiagnostic("warning", WrapperInvalidDiagnostic, "clients.wrappers entries at "+strings.Join(places, " and ")+" name the same function; none of them is used. Keep one."))
			}
			continue
		}
		if refused := declaredParameters(d, params); refused != "" {
			udTag("UD-R2")
			diagnostics = append(diagnostics, wrapperDiagnostic("warning", WrapperRefusedDiagnostic, where+" is not used: "+refused))
			continue
		}
		if _, ok := proven[identity]; ok {
			udTag("UD-R3")
			diagnostics = append(diagnostics, wrapperDiagnostic("info", WrapperProvenDiagnostic, where+" is not used: the source already proves it a wrapper, so its calls link without the declaration's assumption"))
			continue
		}
		w := declaredWrapper{decl: d, identity: identity, file: file}
		for _, a := range []*config.WrapperArgument{&d.URL, d.Method.Argument} {
			w.pattern = w.pattern || a != nil && a.Property != "" && params[a.Argument].Pattern != nil
		}
		out[identity] = w
	}
	return out, diagnostics
}

// declaredFunction resolves a declaration's module and export to one
// repository callable with recorded parameters (row UD-R1); missing says
// why it is not found.
func (r *resolver) declaredFunction(d config.ClientWrapper) (params []facts.ClientParameter, identity, file, missing string) {
	if _, ok := r.files[d.Module]; !ok || r.modules == nil {
		return nil, "", "", d.Module + " is not an indexed TypeScript or JavaScript file"
	}
	b := r.modules.Export(d.Module, d.Function)
	switch {
	case b.External:
		return nil, "", "", d.Module + " exports " + d.Function + " from an external package"
	case b.Ambiguous || b.Namespace || b.Identity == "":
		return nil, "", "", d.Module + " exports no function " + d.Function
	}
	routes := r.files[b.File].Routes
	if routes == nil {
		return nil, "", "", d.Function + " is not a function"
	}
	params, ok := routes.Parameters[b.Identity]
	if !ok {
		return nil, "", "", d.Function + " is not a function"
	}
	return params, b.Identity, b.File, ""
}

// declaredParameters checks the parameters a declaration reads (row
// UD-R2): each must exist, be named or a pattern that takes the property the
// declaration names, and never be written (T082's ClientParameter.Written),
// because the invocation's argument stands for it. "" when they are fine.
func declaredParameters(d config.ClientWrapper, params []facts.ClientParameter) string {
	check := func(what string, a config.WrapperArgument) string {
		i, key := a.Argument, a.Property+a.Attribute
		if a.Attribute != "" && len(params) == 0 {
			return fmt.Sprintf("the component takes no attributes, so it does not read %s", a.Attribute)
		}
		if i >= len(params) {
			return fmt.Sprintf("the %s argument %d is past the function's %d parameters", what, i, len(params))
		}
		p := params[i]
		if p.Name == "" && p.Pattern != nil && key != "" {
			if !p.Pattern.Takes(key) {
				return fmt.Sprintf("the function does not take %s from its parameter %d", key, i)
			}
			if p.Pattern.Written {
				return fmt.Sprintf("the function writes a name it takes from its parameter %d, so %s is not what it sends", i, key)
			}
			return ""
		}
		if p.Name == "" {
			return fmt.Sprintf("the %s parameter %d is a destructuring pattern, which the parameter-write check cannot read", what, i)
		}
		if p.Written {
			return fmt.Sprintf("the %s parameter %s is written in the function (rows PW-1..PW-10), so the argument is not what it sends", what, p.Name)
		}
		return ""
	}
	if refused := check("URL", d.URL); refused != "" {
		return refused
	}
	if d.Method.Argument != nil {
		return check("method", *d.Method.Argument)
	}
	return ""
}

// declaredRequest is the request of one invocation of a declared wrapper
// (rows UD-I1..UD-M5).
func (r *resolver) declaredRequest(file string, c facts.ClientCall, w declaredWrapper) request {
	udTag("UD-I1")
	args := c.Expression.Args
	q := request{library: declaredLibrary, wrapper: w.identity}
	q.url = declaredArgument(args, w.decl.URL)
	q.method = r.declaredMethod(file, c, w.decl.Method)
	return q
}

// declaredArgument is the call's argument a declaration names, or a
// dynamic expression when the call does not show it (rows UD-I2..UD-I4).
func declaredArgument(args []expr, a config.WrapperArgument) expr {
	for i := 0; i <= a.Argument && i < len(args); i++ {
		if args[i].Kind == "spread_element" {
			udTag("UD-I4")
			return expr{Kind: "dynamic", Text: args[i].Text}
		}
	}
	if a.Argument >= len(args) {
		udTag("UD-I4")
		return expr{Kind: "dynamic"}
	}
	v := args[a.Argument]
	if a.Property == "" {
		udTag("UD-I2")
		return v
	}
	value, present, ok := ownProperty(v, a.Property)
	if !ok || !present {
		udTag("UD-I4")
		return expr{Kind: "dynamic", Text: v.Text}
	}
	udTag("UD-I3")
	return value
}

// ownProperty reads object literal o's own property name. ok is false when
// the literal cannot say (no object literal, a spread, a computed key, an
// accessor or method, __proto__); otherwise present says whether it has
// the property.
func ownProperty(o expr, name string) (value expr, present, ok bool) {
	if o.Kind != "object" || o.Spread() || o.Invalid() {
		return expr{}, false, false
	}
	for _, e := range o.Keywords() {
		if e.Name == "" || e.Name == "__proto__" {
			return expr{}, false, false
		}
	}
	for k := range o.Properties() {
		if strings.HasPrefix(k, "[") || k == "__proto__" {
			return expr{}, false, false
		}
	}
	value, present = o.Properties()[name]
	return value, present, true
}

// declaredMethod applies the declaration's method rule at one invocation
// (rows UD-M1..UD-M5).
func (r *resolver) declaredMethod(file string, c facts.ClientCall, m config.WrapperMethod) expr {
	fixed := func(method string) expr {
		if method == config.MethodUnknown {
			udTag("UD-M5")
			return expr{Kind: "dynamic", Text: "unknown"}
		}
		token, ok := fetchMethodToken(method)
		if !ok {
			udTag("UD-M5")
			return expr{Kind: "dynamic", Text: method}
		}
		return expr{Kind: "literal", Name: token, Text: method}
	}
	if m.Argument == nil {
		if m.Fixed == config.MethodUnknown {
			udTag("UD-M2")
			return expr{Kind: "dynamic", Text: "unknown"}
		}
		udTag("UD-M1")
		return fixed(m.Fixed)
	}
	args := c.Expression.Args
	a := *m.Argument
	for i := 0; i <= a.Argument && i < len(args); i++ {
		if args[i].Kind == "spread_element" {
			udTag("UD-M4")
			return expr{Kind: "dynamic", Text: args[i].Text}
		}
	}
	absent := a.Argument >= len(args) || args[a.Argument].Kind == "undefined" && r.provenUndefined(file, c, args[a.Argument])
	if a.Property == "" {
		udTag("UD-M3")
		if absent {
			return fixed(m.Default)
		}
		return r.methodValue(file, c, args[a.Argument], m.Default)
	}
	udTag("UD-M4")
	if absent {
		return fixed(m.Default)
	}
	value, present, ok := ownProperty(args[a.Argument], a.Property)
	if !ok {
		return expr{Kind: "dynamic", Text: args[a.Argument].Text}
	}
	if !present {
		return fixed(m.Default)
	}
	return r.methodValue(file, c, value, m.Default)
}

// provenUndefined reports whether an `undefined` argument is the global
// undefined (not a shadowing binding).
func (r *resolver) provenUndefined(file string, c facts.ClientCall, e expr) bool {
	values := newFetchEvaluation(r).expression(evaluationContext{file: file, scope: c.URLScope}, e)
	return len(values) == 1 && values[0].kind == "undefined"
}

// methodValue evaluates a call-site method value: one known value
// normalised as row CP-2, undefined meaning the default; anything else is
// dynamic (row UD-M5).
func (r *resolver) methodValue(file string, c facts.ClientCall, e expr, def string) expr {
	if e.Kind == "identifier" {
		// A binding without a value (`declare const m: string`, `let m;`)
		// would evaluate as undefined, which is the declared default only
		// when nothing assigns it: unknown here.
		if b, _, ok := r.binding(file, c.Scope, e.Name); ok && b.Value.Kind == "" {
			udTag("UD-M5")
			return expr{Kind: "dynamic", Text: e.Text}
		}
	}
	ev := newFetchEvaluation(r)
	values := ev.expression(evaluationContext{file: file, scope: c.URLScope}, e)
	if len(values) == 0 || ev.exhausted {
		udTag("UD-M5")
		return expr{Kind: "dynamic", Text: e.Text}
	}
	result := ""
	for i, v := range values {
		text := ""
		switch {
		case v.kind == "undefined":
			if def == config.MethodUnknown {
				udTag("UD-M5")
				return expr{Kind: "dynamic", Text: e.Text}
			}
			text = def
		case !v.known() || v.kind == "object":
			udTag("UD-M5")
			return expr{Kind: "dynamic", Text: e.Text}
		default:
			text = v.text
		}
		token, ok := fetchMethodToken(text)
		if !ok || i > 0 && token != result {
			udTag("UD-M5")
			return expr{Kind: "dynamic", Text: e.Text}
		}
		result = token
	}
	return expr{Kind: "literal", Name: result, Text: e.Text}
}

// declaredAttributes marks a declared invocation's stored attributes
// (rows UD-I1, UD-L1): the declaration it rests on, and the assumption id
// after every other the matcher stored.
func declaredAttributes(attrs map[string]any, w declaredWrapper) {
	from := map[string]any{"module": w.decl.Module, "function": w.decl.Function}
	if w.decl.Prefix != "" {
		from["prefix"] = w.decl.Prefix
	}
	attrs["declared_wrapper"] = from
	list, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), list...), AssumeUserDeclaredWrapper)
	if attrs["status"] == "linked" {
		udTag("UD-L1")
	}
}
