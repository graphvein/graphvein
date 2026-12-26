package clients

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Destructured builders with conditional appends (row UB-3 of
// docs/extract/clients.md, "Wrapper objects, URL builders and document
// bases (T125)"). An endpoint helper such as
//
//	export const agents = ({ path = '', options }) => {
//	  let url = `${BASE_URL}/api/agents`;
//	  if (path && path !== '') {
//	    url += `/${path}`;
//	  }
//	  if (options && Object.keys(options).length > 0) {
//	    url += `?${new URLSearchParams(options).toString()}`;
//	  }
//	  return url;
//	};
//
// takes an object argument and appends pieces under conditions. Each call
// binds the pattern's names to the properties of the object it passes (a
// default when the property is undefined) and runs the body: a condition
// the evaluator decides picks its branch; one undecided condition runs
// both, each result a conditional alternative, as an undecided
// conditional expression already gives. A second undecided condition on
// the same path refuses the call: two conditions may read one value, and
// their combinations would name requests the code cannot send.
//
// When the undecided condition is only the truth of a value the caller
// passes and the branch it guards appends that value as a whole path
// segment (`agents({ path: id })` above), only that branch is claimed: the
// other one is the request of an empty value, which a caller naming the
// value does not mean to send. A caller whose own text says the value may
// be empty (`id || ''`, `q?.id`, a parameter with the default '') keeps
// both. A literal empty or omitted value decides the condition and takes
// the other branch.

// maxBranchStates bounds the alternatives one UB-3 run may carry.
const maxBranchStates = 8

// branchState is one path through a UB-3 body: its environment and
// whether an undecided condition chose it.
type branchState struct {
	c           evaluationContext
	conditional bool
	// passed holds the names the call's arguments bind (parameters and
	// pattern names).
	passed map[string]bool
	// stated holds the passed names whose value the caller's own text says
	// may be empty (mayBeEmpty).
	stated map[string]bool
}

// invokeDestructured runs helper h's row UB-3 reading for call e.
func (ev *evaluation) invokeDestructured(caller, target evaluationContext, e expr, h *facts.URLHelper) valueSet {
	d := h.Destructuring
	args := make([]valueSet, len(e.Args))
	for i, a := range e.Args {
		if a.Kind == "spread_element" {
			return refusedDestructured(e)
		}
		args[i] = ev.expression(caller, a)
	}
	contexts := []evaluationContext{{file: target.file, scope: h.Scope, env: &environment{values: map[string]localValue{}}}}
	for i, p := range d.Parameters {
		values := valueSet{{kind: "undefined", text: "undefined"}}
		if i < len(args) {
			values = args[i]
		}
		var next []evaluationContext
		for _, c := range contexts {
			for _, v := range values {
				if !ev.step() {
					return refusedDestructured(e)
				}
				env := cloneEnvironment(c.env)
				if p.Name != "" {
					env.values[p.Name] = localValue{values: valueSet{v}}
					next = append(next, evaluationContext{file: c.file, scope: c.scope, env: env})
					continue
				}
				// Destructuring anything but a known object without a
				// spread (undefined throws, a dynamic value may hold any
				// property) is not read.
				if v.kind != "object" || v.spread {
					return refusedDestructured(e)
				}
				bound := []*environment{env}
				for _, q := range p.Properties {
					value, ok := v.properties[q.Key]
					if !ok {
						value = urlValue{kind: "undefined", text: "undefined"}
					}
					property := valueSet{value}
					if value.kind == "undefined" && q.Default.Kind != "" {
						property = ev.expression(c, q.Default)
					}
					var grown []*environment
					for _, b := range bound {
						for _, pv := range property {
							pv.conditional = pv.conditional || v.conditional
							env := cloneEnvironment(b)
							env.values[q.Name] = localValue{values: valueSet{pv}}
							grown = append(grown, env)
						}
					}
					bound = grown
				}
				for _, env := range bound {
					next = append(next, evaluationContext{file: c.file, scope: c.scope, env: env})
				}
			}
		}
		if len(next) > maxBranchStates {
			return refusedDestructured(e)
		}
		contexts = next
	}
	passed := map[string]bool{}
	for _, p := range d.Parameters {
		if p.Name != "" {
			passed[p.Name] = true
		}
		for _, q := range p.Properties {
			passed[q.Name] = true
		}
	}
	var out valueSet
	ev.active[h.Identity] = true
	ev.depth++
	defer func() { ev.depth--; delete(ev.active, h.Identity) }()
	for _, c := range contexts {
		stated := map[string]bool{}
		var statedNames []string
		for name := range passed {
			v, _, ok := c.env.get(name)
			if ok && len(v.values) == 1 && ev.mayBeEmpty(caller.file, v.values[0]) {
				stated[name] = true
				statedNames = append(statedNames, name)
			}
		}
		slices.Sort(statedNames)
		key := fmt.Sprintf("UB-3:%d:%s:%s", ev.depth, strings.Join(statedNames, ","), memoKey(h.Identity, c.env))
		if v, ok := ev.r.memo[key]; ok {
			ev.helpers[h.Identity] = true
			for _, s := range v.evidence {
				ev.evidence[siteKey(s.File, s.Span)] = s
			}
			for _, id := range v.helpers {
				ev.helpers[id] = true
			}
			ev.noteDocumentBases(v.values)
			out = append(out, v.values...)
			continue
		}
		parentHelpers, parentEvidence := ev.helpers, ev.evidence
		ev.helpers = map[string]bool{}
		ev.evidence = map[string]contract.Evidence{}
		values, valid := ev.branchStatements(c, d.Body, passed, stated)
		if valid && !ev.exhausted {
			ev.helpers[h.Identity] = true
		}
		usedHelpers, usedEvidence := ev.helperIDs(), ev.evidenceList()
		for id := range ev.helpers {
			parentHelpers[id] = true
		}
		for k, evidence := range ev.evidence {
			parentEvidence[k] = evidence
		}
		ev.helpers, ev.evidence = parentHelpers, parentEvidence
		if !valid || ev.exhausted {
			return refusedDestructured(e)
		}
		out = append(out, values...)
		if ev.r.memo != nil {
			ev.r.memo[key] = memoValue{values: values, helpers: usedHelpers, evidence: usedEvidence}
		}
	}
	return out
}

// branchStatements runs a UB-3 body: declarations, assignments (`=`,
// `+=` to a `let` of the body) and `if` statements in any order, then
// one `return` as its last statement. It reports false for any other
// form, a return elsewhere, or more than maxBranchStates paths.
func (ev *evaluation) branchStatements(c evaluationContext, body []facts.URLStatement, passed, stated map[string]bool) (valueSet, bool) {
	if len(body) == 0 || body[len(body)-1].Kind != "return_statement" {
		return nil, false
	}
	states, ok := ev.branchBlock([]branchState{{c: c, passed: passed, stated: stated}}, body[:len(body)-1])
	if !ok {
		return nil, false
	}
	last := body[len(body)-1]
	var out valueSet
	for _, s := range states {
		values := ev.expression(s.c, last.Expression)
		for i := range values {
			values[i].conditional = values[i].conditional || s.conditional
		}
		out = append(out, values...)
	}
	ev.addEvidence(c.file, &last.Span)
	return out, true
}

// branchBlock runs statements on every state.
func (ev *evaluation) branchBlock(states []branchState, body []facts.URLStatement) ([]branchState, bool) {
	for _, s := range body {
		if !ev.step() {
			return nil, false
		}
		switch s.Kind {
		case "declaration", "assignment":
			for _, st := range states {
				if !ev.branchAssign(st.c, s) {
					return nil, false
				}
			}
		case "if_statement":
			var next []branchState
			for _, st := range states {
				truth, known := ev.condition(st.c, s.Expression)
				if known {
					branch := s.Else
					if truth {
						branch = s.Body
					}
					taken, ok := ev.branchScope(st, branch)
					if !ok {
						return nil, false
					}
					next = append(next, taken...)
					continue
				}
				if st.conditional {
					// A second undecided condition: its outcome may hang on
					// the first one's (the same value read twice), so the
					// combinations are not all requests the code can send.
					return nil, false
				}
				branches := [][]facts.URLStatement{s.Body, s.Else}
				if appended, ok := ev.appendedSegment(st, s); ok {
					branches = [][]facts.URLStatement{appended}
				}
				for _, branch := range branches {
					forked := branchState{c: st.c, conditional: true, passed: st.passed, stated: st.stated}
					forked.c.env = cloneEnvironment(st.c.env)
					taken, ok := ev.branchScope(forked, branch)
					if !ok {
						return nil, false
					}
					next = append(next, taken...)
				}
			}
			if len(next) > maxBranchStates {
				return nil, false
			}
			states = next
		default:
			return nil, false
		}
	}
	return states, true
}

// mayBeEmpty reports a passed value the caller of file states as possibly
// empty: an expression other than a plain name or a member read without
// `?.` (a logical, conditional or unary one), or a name some declaration of
// the file may leave empty (RouteFacts.EmptyNames).
func (ev *evaluation) mayBeEmpty(file string, v urlValue) bool {
	if v.kind != "dynamic" || len(v.pieces) != 1 {
		return false
	}
	switch e := v.pieces[0].expression; e.Kind {
	case "identifier":
		d := ev.r.files[file].Routes
		return d != nil && slices.Contains(d.EmptyNames, e.Name)
	case "member_expression":
		return strings.Contains(e.Text, "?.")
	case "call_expression", "await_expression", "subscript_expression", "template_string":
		return false
	}
	return true
}

// appendedSegment returns the branch of an undecided `if` statement that
// alone is claimed: the condition is only the truth of one name the call
// binds to an unknown value (with that value non-empty it is decided one
// way, with it empty the other way), and the branch of the non-empty value
// is one `X += E` whose text is that value as one whole path segment
// (after a literal ending in `/`, then nothing or a literal starting with
// `/`, `?` or `#`).
func (ev *evaluation) appendedSegment(st branchState, s facts.URLStatement) ([]facts.URLStatement, bool) {
	for _, name := range conditionNames(s.Expression, nil) {
		if !st.passed[name] || st.stated[name] {
			continue
		}
		v, _, ok := st.c.env.get(name)
		if !ok || len(v.values) != 1 || v.values[0].kind != "dynamic" || len(v.values[0].pieces) != 1 {
			continue
		}
		with := func(value urlValue) (bool, bool) {
			c := st.c
			c.env = &environment{parent: st.c.env, values: map[string]localValue{name: {values: valueSet{value}}}}
			return ev.condition(c, s.Expression)
		}
		// Some non-empty string: its text stays unknown, so a comparison
		// with a literal other than '' stays undecided.
		filled, known := with(urlValue{kind: "string", pieces: []piece{{literal: true, text: "x"}, v.values[0].pieces[0]}})
		empty, decided := with(stringValue(""))
		if !known || !decided || filled == empty {
			continue
		}
		branch := s.Else
		if filled {
			branch = s.Body
		}
		if len(branch) != 1 || branch[0].Kind != "assignment" || branch[0].Operator != "+=" {
			return nil, false
		}
		// The value under a marker of its own, so its place in the
		// appended text is found whatever its expression.
		c := st.c
		marker := piece{expression: expr{Kind: "unknown", Name: "\x00segment"}}
		c.env = &environment{parent: st.c.env, values: map[string]localValue{name: {values: valueSet{{kind: "dynamic", pieces: []piece{marker}}}}}}
		values := ev.expression(c, branch[0].Expression)
		if len(values) != 1 || values[0].kind != "string" {
			return nil, false
		}
		return branch, wholeSegment(values[0].pieces, marker.expression.Name)
	}
	return nil, false
}

// wholeSegment reports whether the pieces hold the marked piece once, as a
// whole path segment.
func wholeSegment(ps []piece, marker string) bool {
	at, before := -1, ""
	for i, p := range ps {
		if p.literal {
			if at < 0 {
				before += p.text
			}
			continue
		}
		if p.expression.Name != marker {
			continue
		}
		if at >= 0 {
			return false
		}
		at = i
	}
	if at < 0 || !strings.HasSuffix(before, "/") || strings.ContainsAny(before, "?#") || at > 0 && !ps[at-1].literal {
		return false
	}
	for _, p := range ps[at+1:] {
		if !p.literal {
			return false
		}
		if p.text != "" {
			return strings.ContainsAny(p.text[:1], "/?#")
		}
	}
	return true
}

// conditionNames lists the plain names a condition reads as operands of
// its logical, equality and negation operators.
func conditionNames(e expr, names []string) []string {
	switch e.Kind {
	case "identifier":
		if !slices.Contains(names, e.Name) {
			names = append(names, e.Name)
		}
	case "binary_expression":
		for _, p := range e.Parts() {
			names = conditionNames(p, names)
		}
	}
	return names
}

// branchScope runs a branch's statements in a block scope of its own.
func (ev *evaluation) branchScope(st branchState, body []facts.URLStatement) ([]branchState, bool) {
	st.c.env = &environment{parent: st.c.env, values: map[string]localValue{}}
	states, ok := ev.branchBlock([]branchState{st}, body)
	if !ok {
		return nil, false
	}
	for i := range states {
		states[i].c.env = states[i].c.env.parent
	}
	return states, true
}

// branchAssign applies a declaration or an assignment, as
// ev.statements does.
func (ev *evaluation) branchAssign(c evaluationContext, s facts.URLStatement) bool {
	if s.Kind == "declaration" {
		if _, exists := c.env.values[s.Name]; exists {
			return false
		}
		c.env.values[s.Name] = localValue{values: ev.expression(c, s.Expression), mutable: !s.Constant}
		return true
	}
	v, env, ok := c.env.get(s.Name)
	if !ok || !v.mutable || s.Operator != "=" && s.Operator != "+=" {
		return false
	}
	values := ev.expression(c, s.Expression)
	if s.Operator == "+=" {
		values = ev.combine(v.values, values, func(a, b urlValue) urlValue {
			if a.kind != "string" && b.kind != "string" {
				return unknownValue(s.Expression)
			}
			return concatenate(a, b)
		})
	}
	env.values[s.Name] = localValue{values: values, mutable: true}
	return true
}

// condition decides a UB-3 `if` condition: `&&`, `||`, the four equality
// operators over values the evaluator knows, and the truth of a value
// (a string with a non-empty literal piece is true however its other
// pieces turn out). known is false for anything else.
func (ev *evaluation) condition(c evaluationContext, e expr) (truth, known bool) {
	if e.Kind == "binary_expression" && len(e.Parts()) == 2 {
		left, right := e.Parts()[0], e.Parts()[1]
		switch e.Operator() {
		case "&&", "||":
			l, lk := ev.condition(c, left)
			if lk && (l == (e.Operator() == "||")) {
				return l, true
			}
			r, rk := ev.condition(c, right)
			if lk {
				return r, rk
			}
			if rk && r == (e.Operator() == "||") {
				return r, true
			}
			return false, false
		case "===", "!==", "==", "!=":
			equal, ok := ev.equality(c, left, right, e.Operator() == "===" || e.Operator() == "!==")
			if !ok {
				return false, false
			}
			return equal == (e.Operator() == "===" || e.Operator() == "=="), true
		}
		return false, false
	}
	values := ev.expression(c, e)
	if len(values) == 0 {
		return false, false
	}
	first, decided := truthOf(values[0])
	if !decided {
		return false, false
	}
	for _, v := range values[1:] {
		if t, ok := truthOf(v); !ok || t != first {
			return false, false
		}
	}
	return first, true
}

// truthOf is urlValue.truth for a known value, and true for a string with
// a non-empty literal piece.
func truthOf(v urlValue) (truth, known bool) {
	if v.known() {
		return v.truth(), true
	}
	if v.kind == "string" {
		for _, p := range v.pieces {
			if p.literal && p.text != "" {
				return true, true
			}
		}
	}
	return false, false
}

// equality compares two single values: strict compares kind and text,
// loose also takes null and undefined as equal. A known empty string and
// a string with a non-empty literal piece differ.
func (ev *evaluation) equality(c evaluationContext, left, right expr, strict bool) (equal, known bool) {
	a, b := ev.expression(c, left), ev.expression(c, right)
	if len(a) != 1 || len(b) != 1 {
		return false, false
	}
	x, y := a[0], b[0]
	if x.known() && y.known() {
		if x.kind == "object" || y.kind == "object" {
			return false, false
		}
		nullish := func(v urlValue) bool { return v.kind == "null" || v.kind == "undefined" }
		if !strict && nullish(x) && nullish(y) {
			return true, true
		}
		if x.kind != y.kind {
			if strict || nullish(x) || nullish(y) {
				return false, true
			}
			return false, false
		}
		return x.text == y.text, true
	}
	for _, pair := range [][2]urlValue{{x, y}, {y, x}} {
		if pair[0].known() && pair[0].kind == "string" && pair[0].text == "" {
			if t, ok := truthOf(pair[1]); ok && t && pair[1].kind == "string" {
				return false, true
			}
		}
	}
	return false, false
}

// cloneEnvironment copies an environment chain, so a fork's writes stay
// its own.
func cloneEnvironment(e *environment) *environment {
	if e == nil {
		return &environment{values: map[string]localValue{}}
	}
	out := &environment{values: make(map[string]localValue, len(e.values))}
	for k, v := range e.values {
		out.values[k] = v
	}
	if e.parent != nil {
		out.parent = cloneEnvironment(e.parent)
	}
	return out
}

// refusedDestructured is row UB-R3: the call is dynamic.
func refusedDestructured(e expr) valueSet {
	builderTag("UB-R3")
	return valueSet{unknownValue(e)}
}

// destructuredHelper reports whether callee (a name, or a namespace
// member `ns.f`) resolves to a helper row UB-3 reads.
func (ev *evaluation) destructuredHelper(c evaluationContext, callee expr) bool {
	var b facts.RouteBinding
	ok := false
	switch {
	case callee.Kind == "identifier":
		if _, _, local := c.env.get(callee.Name); local {
			return false
		}
		b, _, ok, _ = ev.binding(c, callee.Name)
		if ok && b.Module != "" {
			_, b, ok = ev.imported(ev.r.modules.ImportBinding(c.file, b.Module, b.Export, ""))
		}
	case callee.Kind == "member_expression" && callee.Object != nil && callee.Object.Kind == "identifier":
		var namespace facts.RouteBinding
		namespace, _, ok, _ = ev.binding(c, callee.Object.Name)
		if !ok || namespace.Module == "" {
			return false
		}
		_, b, ok = ev.imported(ev.r.modules.ImportBinding(c.file, namespace.Module, namespace.Export, callee.Name))
	}
	return ok && b.Evaluation != nil && !b.Evaluation.Mutated && b.Evaluation.Helper != nil && b.Evaluation.Helper.Destructuring != nil
}
