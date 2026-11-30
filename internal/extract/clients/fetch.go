package clients

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// A spread must distinguish an absent own method from an unknown own method.
// Only absence preserves a method written before the spread.
type fetchMethodValue struct {
	present bool
	value   expr
}

// newFetchEvaluation is an evaluation of the fetch method evaluator: its
// object reads follow row CP-1.
func newFetchEvaluation(r *resolver) *evaluation {
	ev := newEvaluation(r)
	ev.fetchGuard = true
	return ev
}

func (r *resolver) applyWrapper(file string, call facts.ClientCall, w wrapper, identity string) request {
	args := append([]expr(nil), call.Expression.Args...)
	if w.request.library == "fetch" {
		for i := range args {
			if args[i].Kind == "undefined" {
				values := newFetchEvaluation(r).expression(evaluationContext{file: file, scope: call.URLScope}, args[i])
				if len(values) != 1 || values[0].kind != "undefined" {
					args[i].Kind, args[i].Name = "identifier", "undefined"
				}
			}
		}
	}
	return w.apply(args, identity)
}

// fetchMethod reads a fetch call's method from its init argument. direct
// reports a direct request (no applied wrapper, no SWR fetcher): only
// there may an init identifier be read (rows FI-1 to FI-4 of
// docs/extract/clients.md, "Fetch init identifier (T085 FI)"). The init
// members of rows FI-5 to FI-14 ("Fetch init members (T096 FIP)") refuse
// the method of a request the Request constructor would not send.
func (r *resolver) fetchMethod(file string, scope int, config expr, direct bool) expr {
	return r.fetchInitRead(file, scope, config, direct, true)
}

// fetchInitRead is fetchMethod; members false skips rows FI-5 to FI-14,
// for a wrapper's recognition (wrapperShape), which asks whether the
// wrapper's own init has a method form, not whether a request is sent.
func (r *resolver) fetchInitRead(file string, scope int, config expr, direct, members bool) expr {
	if config.Kind == "" {
		fetchInitTag("FI-D")
		return defaultMethod()
	}
	ev := newFetchEvaluation(r)
	c := evaluationContext{file: file, scope: scope}
	if config.Kind == "identifier" && direct {
		object, at, ok := ev.fetchInitIdentifier(c, config)
		if !ok {
			return expr{Kind: "dynamic", Text: config.Text}
		}
		method := ev.fetchInitMethod(at, object, true, members)
		// Keep the call's own spelling: the initializer's text is not cached.
		method.Text = config.Text
		return method
	}
	if config.Kind != "object" {
		// Keep the existing direct nonliteral-init boundary. Wrapper options
		// are substituted into object spreads before this point.
		if config.Kind == "identifier" {
			fetchInitTag("FI-4")
		} else {
			fetchInitTag("FI-D")
		}
		return expr{Kind: "dynamic", Text: config.Text}
	}
	if direct {
		fetchInitTag("FI-D")
	} else {
		fetchInitTag("FI-4")
	}
	return ev.fetchInitMethod(c, config, false, members)
}

// fetchInitMethod reads the method of an init object as the Request
// constructor does. identifier marks an object read from an init
// identifier's initializer (rows FI-1, FI-2), where a GET or HEAD method
// with a body that may be present and non-null is refused: the
// constructor throws, so no request is sent. members applies the same
// refusal to every other init (row FI-5) and rows FI-6 to FI-14.
func (ev *evaluation) fetchInitMethod(c evaluationContext, config expr, identifier, members bool) expr {
	method := ev.fetchObjectMethod(c, config)
	if !method.present {
		if (identifier || members) && !ev.fetchBodyAbsent(c, config) {
			fetchInitTag(bodyRow(identifier))
			return expr{Kind: "dynamic", Text: config.Text}
		}
		if members && ev.r.fetchInitRefused(c, config, "GET") {
			return expr{Kind: "dynamic", Text: config.Text}
		}
		return defaultMethod()
	}
	var result string
	values := ev.expression(c, method.value)
	for i, v := range values {
		text := "GET"
		if v.kind != "undefined" {
			if !v.known() || v.kind == "object" {
				return expr{Kind: "dynamic", Text: method.value.Text}
			}
			token, valid := fetchMethodToken(v.text)
			if !valid {
				precisionTag("CP-2")
				return expr{Kind: "dynamic", Text: method.value.Text}
			}
			if token != strings.ToUpper(token) {
				precisionTag("CP-2")
			} else {
				precisionTag("CP-U")
			}
			text = token
		}
		if i > 0 && text != result {
			return expr{Kind: "dynamic", Text: method.value.Text}
		}
		result = text
	}
	if len(values) == 0 || ev.exhausted {
		return expr{Kind: "dynamic", Text: method.value.Text}
	}
	if (identifier || members) && (result == "GET" || result == "HEAD") && !ev.fetchBodyAbsent(c, config) {
		fetchInitTag(bodyRow(identifier))
		return expr{Kind: "dynamic", Text: method.value.Text}
	}
	if members && ev.r.fetchInitRefused(c, config, result) {
		return expr{Kind: "dynamic", Text: method.value.Text}
	}
	return expr{Kind: "literal", Name: result, Text: method.value.Text}
}

// bodyRow is the row of a GET or HEAD init with a body: FI-1 for an init
// identifier's initializer, FI-5 for any other init.
func bodyRow(identifier bool) string {
	if identifier {
		return "FI-1"
	}
	return "FI-5"
}

func (ev *evaluation) fetchObjectMethod(c evaluationContext, object expr) fetchMethodValue {
	return ev.fetchObjectEntry(c, object, "method")
}

// fetchObjectEntry reads the init member key (method, or body for row
// FI-1) of an object as the Request constructor reads it: own entries and
// spreads in source order.
func (ev *evaluation) fetchObjectEntry(c evaluationContext, object expr, key string) fetchMethodValue {
	var method fetchMethodValue
	entries := object.Keywords()
	if len(entries) == 0 {
		// Also admit synthetic objects made from proven evaluator values.
		for _, key := range object.Keys() {
			entries = append(entries, facts.RouteKeyword{Name: key, Value: object.Properties()[key]})
		}
	}
	for _, entry := range entries {
		if !ev.step() {
			return fetchMethodValue{true, expr{Kind: "dynamic", Text: object.Text}}
		}
		if entry.Name != "" && entry.Value.Kind == "" {
			// Without spreads, the last own property is sufficient; do not
			// duplicate those values in the per-file syntax cache.
			entry.Value = object.Properties()[entry.Name]
		}
		switch {
		case entry.Name == key:
			method = fetchMethodValue{true, entry.Value}
		case entry.Name == "__proto__":
			method = fetchMethodValue{true, expr{Kind: "dynamic", Text: object.Text}}
		case entry.Name != "":
			// An ordinary property of another name does not affect key.
		case entry.Value.Kind == "spread_element" && len(entry.Value.Parts()) == 1:
			if next := ev.fetchSpreadEntry(c, entry.Value.Parts()[0], key); next.present {
				method = next
			}
		default:
			// Computed keys and accessors may contribute a method.
			method = fetchMethodValue{true, expr{Kind: "dynamic", Text: entry.Value.Text}}
		}
	}
	return method
}

func (ev *evaluation) fetchSpreadEntry(c evaluationContext, source expr, key string) fetchMethodValue {
	if source.Kind == "object" {
		return ev.fetchObjectEntry(c, source, key)
	}
	values := ev.expression(c, source)
	var result fetchMethodValue
	for i, v := range values {
		next := fetchMethodValue{}
		switch v.kind {
		case "null", "undefined":
		case "object":
			if own, exists := v.properties[key]; exists {
				next = fetchMethodValue{true, fetchValueExpr(own, source.Text)}
			}
		default:
			return fetchMethodValue{true, expr{Kind: "dynamic", Text: source.Text}}
		}
		if i > 0 && (next.present != result.present || next.value.Kind != result.value.Kind || next.value.Name != result.value.Name) {
			return fetchMethodValue{true, expr{Kind: "dynamic", Text: source.Text}}
		}
		result = next
	}
	if ev.exhausted || len(values) == 0 {
		return fetchMethodValue{true, expr{Kind: "dynamic", Text: source.Text}}
	}
	return result
}

func fetchValueExpr(v urlValue, text string) expr {
	if v.kind == "undefined" {
		// This value was already proven in its source scope; a caller's
		// binding named undefined must not capture it after freezing.
		return expr{Kind: "fetch_undefined", Text: text}
	}
	if v.kind == "null" {
		return expr{Kind: v.kind, Text: text}
	}
	if v.known() && v.kind != "object" {
		return expr{Kind: "literal", Name: v.text, Text: text}
	}
	if v.kind == "object" {
		e := expr{Kind: "object", Text: text}.WithKeys(v.keys).WithProperties(map[string]expr{})
		for _, key := range v.keys {
			e.Properties()[key] = fetchValueExpr(v.properties[key], text)
		}
		return e
	}
	return expr{Kind: "dynamic", Text: text}
}

func (r *resolver) freezeFetchConfig(file string, scope int, e expr, params []facts.ClientParameter) expr {
	return r.freezeFetchConfigContext(evaluationContext{file: file, scope: scope}, e, params)
}

func (r *resolver) freezeFetchDefault(c evaluationContext, e expr) expr {
	switch e.Kind {
	case "", "object", "identifier", "undefined", "null", "literal":
		frozen := r.freezeFetchConfigContext(c, e, nil)
		if frozen.Kind == "null" {
			// Preserve proven default provenance through forwarded options;
			// a supplied non-object argument still has the unknown boundary.
			frozen.Kind = "fetch_null"
		}
		return frozen
	default:
		// A declared but unproven default is distinct from no default.
		return expr{Kind: "dynamic", Text: e.Text}
	}
}

func (r *resolver) freezeFetchConfigContext(c evaluationContext, e expr, params []facts.ClientParameter) expr {
	if e.Kind == "identifier" || e.Kind == "undefined" {
		for _, p := range params {
			if p.Name == e.Name {
				return e
			}
		}
		ev := newFetchEvaluation(r)
		if fetchGlobal(e.Name) && ev.unboundInFile(c.file, e.Name) {
			// Rows FI-11 and FI-13 read these globals by name; the
			// name is resolved here, in the wrapper's own file (the
			// evaluator has no value for it, so it stays unknown).
			return expr{Kind: "fetch_global", Name: e.Name, Text: e.Text}
		}
		values := ev.expression(c, e)
		if len(values) == 1 {
			return fetchValueExpr(values[0], e.Text)
		}
		return expr{Kind: "dynamic", Text: e.Text}
	}
	// Clone before freezing: cached facts must survive replay unchanged.
	if e.Object != nil {
		object := r.freezeFetchConfigContext(c, *e.Object, params)
		e.Object = &object
	}
	e.SetParts(append([]expr(nil), e.Parts()...))
	for i := range e.Parts() {
		e.Parts()[i] = r.freezeFetchConfigContext(c, e.Parts()[i], params)
	}
	e.SetKeywords(append([]facts.RouteKeyword(nil), e.Keywords()...))
	for i := range e.Keywords() {
		e.Keywords()[i].Value = r.freezeFetchConfigContext(c, e.Keywords()[i].Value, params)
	}
	if e.Properties() != nil {
		properties := map[string]expr{}
		for key, value := range e.Properties() {
			properties[key] = r.freezeFetchConfigContext(c, value, params)
		}
		e.SetProperties(properties)
	}
	return e
}

func spreadReferences(e expr, name string) bool {
	if e.Kind == "spread_element" && len(e.Parts()) == 1 {
		source := e.Parts()[0]
		if source.Kind == "forwarded_options" && source.Object != nil {
			source = *source.Object
		}
		if source.Kind == "identifier" && source.Name == name {
			return true
		}
	}
	for _, entry := range e.Keywords() {
		if spreadReferences(entry.Value, name) {
			return true
		}
	}
	return false
}

func (r *resolver) freezeEnvironmentBase(file string, scope int, e expr) expr {
	if r.baseShaped(file, scope, e) {
		return expr{Kind: "environment_base", Text: e.Text}
	}
	e.SetParts(append([]expr(nil), e.Parts()...))
	for i := range e.Parts() {
		e.Parts()[i] = r.freezeEnvironmentBase(file, scope, e.Parts()[i])
	}
	return e
}
