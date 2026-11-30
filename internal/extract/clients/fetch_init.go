package clients

// fetchInitIdentifier applies rows FI-1 to FI-3 of docs/extract/clients.md
// ("Fetch init identifier (T085 FI)") to the init argument config, a plain
// identifier of a direct fetch: it returns the object-literal initializer
// fetch reads and the context of the binding's scope, or false when no row
// admits the identifier (the method then stays dynamic).
func (ev *evaluation) fetchInitIdentifier(c evaluationContext, config expr) (expr, evaluationContext, bool) {
	object, at, row, ok := ev.initObjectBinding(c, config)
	fetchInitTag(row)
	return object, at, ok
}

// initObjectBinding is fetchInitIdentifier without the row report: it
// also returns the row that decides. Rows FI-11 and FI-13 read a spread
// source's member through it.
func (ev *evaluation) initObjectBinding(c evaluationContext, config expr) (expr, evaluationContext, string, bool) {
	b, at, ok, nested := ev.binding(c, config.Name)
	row := "FI-1"
	if ok && at != 0 || !ok && c.scope != 0 {
		// A function or block binding, or none visible from a nested scope
		// (a declaration in a sibling scope).
		row = "FI-2"
	}
	refuse := func(row string) (expr, evaluationContext, string, bool) {
		return expr{}, evaluationContext{}, row, false
	}
	if !ok || b.Module != "" {
		return refuse(row)
	}
	v := b.Evaluation
	if v == nil || v.Helper != nil || !v.Constant || !v.Single {
		// A parameter, destructuring, function or class binding, let/var,
		// or several declarators.
		return refuse(row)
	}
	if v.Escaped || v.Mutated {
		// Exported bindings are escaped too (row CP-1's flag).
		return refuse("FI-3")
	}
	if v.Offset >= config.Offset && !nested {
		// The reference runs before the declaration and throws.
		return refuse(row)
	}
	if !plainInitObject(v.Value) {
		return refuse(row)
	}
	return v.Value, evaluationContext{file: c.file, scope: at}, row, true
}

// plainInitObject reports whether an initializer is an object literal whose
// entries are data properties and spreads only (row FI-1): no __proto__
// key, no method, accessor or computed key, and no property whose value is
// a function, arrow or class, any of which may change what the Request
// constructor reads through [[Get]].
func plainInitObject(object expr) bool {
	// The cached Invalid flag also marks every object with a spread, so
	// the entries are checked one by one instead.
	if object.Kind != "object" {
		return false
	}
	for _, entry := range object.Keywords() {
		value := entry.Value
		switch {
		case entry.Name == "__proto__":
			return false
		case entry.Name != "":
			if value.Kind == "" {
				value = object.Properties()[entry.Name]
			}
		case value.Kind == "spread_element":
			continue
		default:
			return false
		}
		switch value.Kind {
		case "arrow_function", "function", "function_expression", "generator_function", "class":
			return false
		}
	}
	return true
}

// fetchBodyAbsent reports whether the body the Request constructor reads
// from an init object is absent, undefined or null (row FI-1): with a GET
// or HEAD method any other body throws.
func (ev *evaluation) fetchBodyAbsent(c evaluationContext, object expr) bool {
	body := ev.fetchObjectEntry(c, object, "body")
	if !body.present {
		return true
	}
	values := ev.expression(c, body.value)
	if len(values) == 0 || ev.exhausted {
		return false
	}
	for _, v := range values {
		if v.kind != "null" && v.kind != "undefined" {
			return false
		}
	}
	return true
}
