package clients

import "strings"

// Query separators (row UB-4 of docs/extract/clients.md): a conditional
// that asks whether a URL already holds a `?` to choose what to append,
// `url.includes('?') ? '&' : '?'`. Read as two undecided alternatives, the
// `&` one would put the query into the path (`/branch&page=2`), and that
// path can match a parameter route no such request reaches.

// questionTest reads a test of `?` in a string: the string's expression,
// and whether the test holds when it has one.
func (ev *evaluation) questionTest(c evaluationContext, e expr) (expr, bool, bool) {
	constant := func(e expr) string {
		values := ev.expression(c, e)
		if len(values) != 1 || !values[0].known() {
			return ""
		}
		text := ""
		for _, p := range values[0].stringify() {
			text += p.text
		}
		return text
	}
	question := func(call expr, method string) (expr, bool) {
		if call.Kind != "call_expression" || call.Object == nil || call.Object.Kind != "member_expression" || call.Object.Name != method || call.Object.Object == nil || len(call.Args) != 1 {
			return expr{}, false
		}
		return *call.Object.Object, constant(call.Args[0]) == "?"
	}
	if s, ok := question(e, "includes"); ok {
		return s, true, true
	}
	parts := e.Parts()
	switch {
	case e.Kind == "binary_expression" && len(parts) == 2:
		s, ok := question(parts[0], "indexOf")
		if !ok {
			return expr{}, false, false
		}
		switch e.Operator() + constant(parts[1]) {
		case "!==-1", "!=-1", ">-1", ">=0":
			return s, true, true
		case "===-1", "==-1", "<0":
			return s, false, true
		}
	}
	return expr{}, false, false
}

// queryBranch decides such a conditional: by the string's literal text when
// every value of it says the same (a string read whole has a `?` or has
// none), and otherwise, when the branch for a string with a query starts
// with `&`, for the other branch: both send the path before the first `?`,
// and only that branch shows where it ends.
func (ev *evaluation) queryBranch(c evaluationContext, e expr) (int, bool) {
	s, positive, ok := ev.questionTest(c, e.Parts()[0])
	if !ok {
		// Another test (a negation, a regular expression, a flag) that
		// chooses between the two separators.
		for at := 1; at <= 2; at++ {
			if ev.startsWith(c, e.Parts()[at], "?") && ev.startsWith(c, e.Parts()[3-at], "&") {
				for _, v := range ev.expression(c, e.Parts()[0]) {
					if v.known() {
						return 0, false
					}
				}
				builderTag("UB-4")
				return at, true
			}
		}
		return 0, false
	}
	with, without := 1, 2
	if !positive {
		with, without = 2, 1
	}
	has, whole := 0, 0
	values := ev.expression(c, s)
	for _, v := range values {
		if v.kind != "string" {
			continue
		}
		text, literal := v.text, true
		if len(v.pieces) > 0 {
			text = ""
			for _, p := range v.pieces {
				if p.literal {
					text += p.text
				} else {
					literal = false
				}
			}
		}
		switch {
		case strings.Contains(text, "?"):
			has++
		case literal:
			whole++
		}
	}
	builderTag("UB-4")
	switch len(values) {
	case has:
		return with, len(values) > 0
	case whole:
		return without, true
	}
	if ev.startsWith(c, e.Parts()[with], "&") {
		return without, true
	}
	return 0, false
}

// startsWith reports whether every value of e is text that starts with
// prefix.
func (ev *evaluation) startsWith(c evaluationContext, e expr, prefix string) bool {
	values := ev.expression(c, e)
	for _, v := range values {
		text := v.text
		if len(v.pieces) > 0 {
			if !v.pieces[0].literal {
				return false
			}
			text = v.pieces[0].text
		}
		if v.kind != "string" || !strings.HasPrefix(text, prefix) {
			return false
		}
	}
	return len(values) > 0
}
