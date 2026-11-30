package clients

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// IncrementalURLRows are the rows of the `client-url-incremental` claim
// contract (docs/extract/clients.md, "Query-only changes keep the path
// (T087 QM)") in table order; QM-D is the single default branch and comes
// last. Every branch that decides one of these rows reports it through
// incrementalTag (or, for the parse-time branches of QM-1, QM-2 and QM-4,
// the typescript package's incremental tag hook), so TestQMContract can
// check that the code, the table and the fixture stay 1:1.
var IncrementalURLRows = []string{"QM-1", "QM-2", "QM-3", "QM-4", "QM-5", "QM-D"}

var incrementalTagHook func(row string)

// SetIncrementalTagHook installs (or, with nil, removes) the hook every
// QM branch reports its row to, the parse-time branches included. Tests
// only; linking is single-threaded.
func SetIncrementalTagHook(hook func(row string)) {
	incrementalTagHook = hook
	typescript.SetIncrementalTagHook(hook)
}

func incrementalTag(row string) {
	if incrementalTagHook != nil {
		incrementalTagHook(row)
	}
}

// incrementalRead reports whether the read e of the `let` binding v (bound
// in URL scope at, nested when the read is in a function nested in the
// binding's) is row QM-1's: the binding's appending-writes proof holds,
// it is no module binding, the read is in the binding's own function, and
// every write ends before it.
func incrementalRead(v *facts.URLBinding, at int, nested bool, e expr) bool {
	if !v.Incremental {
		return false
	}
	if at == 0 || !v.Single || nested || v.Mutated || v.Helper != nil || v.Offset >= e.Offset {
		incrementalTag("QM-D")
		return false
	}
	for _, w := range v.Writes {
		if w.End > e.Offset {
			incrementalTag("QM-D")
			return false
		}
	}
	return true
}

// incrementalValues returns the initializer's alternatives P of a QM-1
// binding v for the read e. A write whose appended text starts with a
// literal other than `?` or `#` keeps the path only when every
// alternative is a string with a literal `?` already; otherwise the read
// is dynamic.
func incrementalValues(v *facts.URLBinding, values valueSet, e expr) valueSet {
	for _, w := range v.Writes {
		if w.Query {
			continue
		}
		for _, value := range values {
			queried := false
			if value.kind == "dynamic" {
				continue
			}
			if value.kind == "string" {
				for _, p := range value.pieces {
					queried = queried || p.literal && strings.Contains(p.text, "?")
				}
			}
			if !queried {
				incrementalTag("QM-D")
				return valueSet{unknownValue(e)}
			}
		}
	}
	for _, value := range values {
		if value.kind != "string" && value.kind != "dynamic" {
			// Only a string value takes the appended text as a URL suffix.
			incrementalTag("QM-D")
			return valueSet{unknownValue(e)}
		}
	}
	incrementalTag("QM-1")
	return values
}

// queryHelper applies row QM-2 to the call e of the helper h (bound in
// target's file): the call's alternatives are the caller's alternatives
// for h's path argument, when h and every helper its returns call keep
// the path. The helpers of the chain join the call's helpers.
func (ev *evaluation) queryHelper(caller, target evaluationContext, e expr, h *facts.URLHelper) valueSet {
	dynamic := func() valueSet {
		incrementalTag("QM-D")
		return valueSet{unknownValue(e)}
	}
	chain, ok := ev.queryChain(target, h, 1, map[string]bool{})
	q := h.Query
	if !ok || q.Position >= len(e.Args) {
		return dynamic()
	}
	for _, a := range e.Args[:q.Position+1] {
		if a.Kind == "spread_element" {
			return dynamic()
		}
	}
	values := ev.expression(caller, e.Args[q.Position])
	for _, v := range values {
		if v.kind != "string" && v.kind != "dynamic" {
			return dynamic()
		}
	}
	ev.evaluated = true
	for _, id := range chain {
		ev.helpers[id] = true
	}
	incrementalTag("QM-2")
	return values
}

// queryChain checks the QM-2 proof of h (read in c's file) and, through
// its calls, of every helper it passes its path parameter to: at most
// three helpers, none twice, each with an unwritten path parameter
// (T082 Written) received at the position it is passed. It returns the
// chain's helper identities.
func (ev *evaluation) queryChain(c evaluationContext, h *facts.URLHelper, depth int, seen map[string]bool) ([]string, bool) {
	q := h.Query
	if q == nil || depth > 3 || h.Identity == "" || seen[h.Identity] {
		return nil, false
	}
	written := true
	for _, p := range h.Parameters {
		if p.Name == q.Parameter {
			written = p.Written
		}
	}
	if written {
		return nil, false
	}
	seen[h.Identity] = true
	defer delete(seen, h.Identity)
	ids := []string{h.Identity}
	for _, call := range q.Calls {
		next, at, ok := ev.queryCallee(evaluationContext{file: c.file, scope: call.Scope}, call.Callee)
		if !ok || next.Query == nil || next.Query.Position != call.Argument {
			return nil, false
		}
		more, ok := ev.queryChain(at, next, depth+1, seen)
		if !ok {
			return nil, false
		}
		ids = append(ids, more...)
	}
	return ids, true
}

// queryCallee resolves the callee of a QM-2 helper's call to a helper
// bound at a module's top level, directly, through an import or a
// namespace import member, and not reassigned.
func (ev *evaluation) queryCallee(c evaluationContext, callee expr) (*facts.URLHelper, evaluationContext, bool) {
	var b facts.RouteBinding
	ok := false
	switch {
	case callee.Kind == "identifier":
		var at int
		b, at, ok, _ = ev.binding(c, callee.Name)
		if ok && b.Module != "" {
			c, b, ok = ev.imported(ev.r.modules.ImportBinding(c.file, b.Module, b.Export, ""))
		} else if ok && at != 0 {
			ok = false
		}
	case callee.Kind == "member_expression" && callee.Object != nil && callee.Object.Kind == "identifier":
		binding, _, found, _ := ev.binding(c, callee.Object.Name)
		if found && binding.Module != "" {
			c, b, ok = ev.imported(ev.r.modules.ImportBinding(c.file, binding.Module, binding.Export, callee.Name))
		}
	}
	if !ok || b.Evaluation == nil || b.Evaluation.Mutated || b.Evaluation.Helper == nil {
		return nil, c, false
	}
	h := b.Evaluation.Helper
	if len(ev.r.files[c.file].Repeated[h.Identity]) > 1 {
		return nil, c, false
	}
	return h, c, true
}
