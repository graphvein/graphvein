package clients

import "regexp"

// Addresses joined from a list of segments (rows SJ-1 and SJ-U of
// docs/extract/clients.md, "Page addresses, build constants, class fields
// and interceptor writes (T137)"):
//
//	[url, ...ids.map((id) => encodeURIComponent(id))].join('/')

// segmentJoin reads `L.join('/')` where L is a list segmentList reads: the
// elements with a slash between them. ok is false for any other call.
func (ev *evaluation) segmentJoin(c evaluationContext, e expr) (valueSet, bool) {
	callee := e.Object
	if callee == nil || callee.Kind != "member_expression" || callee.Name != "join" || callee.Object == nil || len(e.Args) != 1 {
		return nil, false
	}
	list := *callee.Object
	if list.Kind != "array" && list.Kind != "call_expression" && list.Kind != "identifier" {
		return nil, false
	}
	if e.Args[0].Kind != "literal" || e.Args[0].Name != "/" {
		return nil, false
	}
	items, ok := ev.segmentList(c, list)
	if !ok || len(items) == 0 {
		pageTag("SJ-U")
		return nil, false
	}
	out := stringValue("")
	for i, item := range items {
		if item.kind == "null" || item.kind == "undefined" {
			// Array.prototype.join writes nothing for them.
			item = stringValue("")
		}
		if item.kind == "object" || item.kind == "list" || item.kind == "unknown" || item.pageOrigin || item.queried {
			pageTag("SJ-U")
			return nil, false
		}
		if i > 0 {
			out = concatenate(out, stringValue("/"))
		}
		out = concatenate(out, item)
	}
	pageTag("SJ-1")
	ev.evaluated = true
	return valueSet{out}, true
}

// segmentList reads the elements of an array literal without holes (a
// spread adds those of the list it names), of a rest parameter, and of
// either after `.map(F)` with F encodeURIComponent or String, by name or as
// `(x) => F(x)`.
func (ev *evaluation) segmentList(c evaluationContext, e expr) ([]urlValue, bool) {
	if !ev.step() {
		return nil, false
	}
	switch e.Kind {
	case "array":
		if e.Invalid() {
			return nil, false
		}
		var out []urlValue
		for _, p := range e.Parts() {
			if p.Kind == "spread_element" {
				if len(p.Parts()) != 1 {
					return nil, false
				}
				items, ok := ev.segmentList(c, p.Parts()[0])
				if !ok {
					return nil, false
				}
				out = append(out, items...)
				continue
			}
			values := ev.expression(c, p)
			if len(values) != 1 {
				return nil, false
			}
			out = append(out, values[0])
		}
		return out, true
	case "identifier":
		v, _, ok := c.env.get(e.Name)
		if !ok || len(v.values) != 1 || v.values[0].kind != "list" {
			return nil, false
		}
		return v.values[0].items, true
	case "call_expression":
		callee := e.Object
		if callee == nil || callee.Kind != "member_expression" || callee.Name != "map" || callee.Object == nil || len(e.Args) != 1 {
			return nil, false
		}
		f := e.Args[0]
		if f.Kind != "identifier" && f.Kind != "arrow_function" || f.Name != "encodeURIComponent" && f.Name != "String" {
			return nil, false
		}
		if _, _, bound, _ := ev.binding(c, f.Name); bound {
			return nil, false
		}
		items, ok := ev.segmentList(c, *callee.Object)
		if !ok {
			return nil, false
		}
		out := make([]urlValue, len(items))
		for i, item := range items {
			if item.known() {
				text := item.stringify()
				if len(text) != 1 || !text[0].literal || f.Name == "encodeURIComponent" && !unencoded.MatchString(text[0].text) {
					return nil, false
				}
				item = stringValue(text[0].text)
			} else if item.kind != "dynamic" || len(item.pieces) != 1 || ev.r.baseShaped(c.file, 0, item.pieces[0].expression) {
				// The function changes the written part of the value.
				return nil, false
			}
			out[i] = item
		}
		return out, true
	}
	return nil, false
}

// unencoded matches a text encodeURIComponent leaves as it is.
var unencoded = regexp.MustCompile(`^[A-Za-z0-9_.!~*'()-]*$`)
