package schema

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads fixed for loops (row AL-C5) and the revision module's own
// helper functions (row AL-C6) of an upgrade() body (T101 unit ALD, ADR
// 0111 Revision 3). Both bind names to literal values while their body is
// read: the loop target to each element in turn, a helper's parameters to
// the call's literal arguments. Python binds them the same way, so the
// body's operations are read as if written out with those literals.

// literalValue is a value AL-C5 and AL-C6 bind a name to: a literal, or a
// list or tuple of such values.
func literalValueTree(e facts.PythonModelExpr) bool {
	return literalTree(e)
}

// boundValue returns the literal a loop target or helper parameter is bound
// to while its body is read.
func (r *alembicRun) boundValue(name string) (facts.PythonModelExpr, bool) {
	v, ok := r.bound[name]
	return v, ok
}

// loopSequence reads a for statement's iterable: a list or tuple of literal
// values written inline, or the name of a tuple the revision module binds
// once, unconditionally and outside a try body, and that the function does
// not assign (a list constant is not read: module code may change it).
func (r *alembicRun) loopSequence(v *facts.PythonModelExpr) ([]facts.PythonModelExpr, string) {
	if v == nil {
		return nil, "a for statement whose iterable the payload does not keep"
	}
	switch v.Kind {
	case "list", "tuple":
		// Module constants (AL-K4) written as elements read as their value.
		sub := r.substitute(*v)
		v = &sub
		if !literalValueTree(*v) {
			return nil, "a for statement over a list or tuple whose elements are not literals"
		}
		return v.Args, ""
	case "name":
		if r.bindsLocal(v.Name) {
			return nil, "a for statement over a name the function binds"
		}
		if b, ok := r.moduleName(v.Name); !ok || b.Value.Kind != "tuple" {
			return nil, "a for statement over a name that is not a tuple constant of the module"
		}
		var found []facts.PythonAlembicBinding
		if p := r.python[r.rev.file]; p != nil && p.Alembic != nil {
			for _, c := range p.Alembic.Constants {
				if c.Name == v.Name {
					found = append(found, c)
				}
			}
		}
		if len(found) != 1 || found[0].Conditional || found[0].Value.Kind != "tuple" || !literalValueTree(found[0].Value) {
			return nil, "a for statement over a constant whose elements are not literals"
		}
		r.set.rows["AL-K4"]++
		return found[0].Value.Args, ""
	}
	return nil, "a for statement over an iterable that is not a literal list or tuple"
}

// loopTarget reads a for target: a name, or a tuple of names.
func loopTarget(text string) ([]string, bool) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")") {
		text = text[1 : len(text)-1]
	}
	var names []string
	for _, part := range strings.Split(text, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !identifierText.MatchString(part) {
			return nil, false
		}
		names = append(names, part)
	}
	return names, len(names) > 0
}

// loopExits reports a break or continue anywhere in a loop body (a nested
// loop's included): the pass reads every element's body to its end.
func loopExits(list []facts.PythonAlembicStmt) bool {
	for _, st := range list {
		if st.Kind == "other" && (st.Detail == "break_statement" || st.Detail == "continue_statement") {
			return true
		}
		if loopExits(st.Body) || loopExits(st.Else) {
			return true
		}
		for _, c := range st.Clauses {
			if loopExits(c.Body) {
				return true
			}
		}
	}
	return false
}

// forStmt applies AL-C5: a for loop over a literal sequence is read as its
// body once per element, in order, with the target bound to the element
// (a tuple target to the element's items), then its else block (no break
// leaves the loop early). The target keeps the last element's value after
// the loop, as in Python.
func (r *alembicRun) forStmt(st facts.PythonAlembicStmt, batch string) {
	elems, why := r.loopSequence(st.Value)
	names, ok := loopTarget(st.Target)
	switch {
	case why != "":
	case !ok:
		why = "a for statement whose target is not a name or a tuple of names"
	case loopExits(st.Body):
		why = "a for statement with break or continue"
	}
	if why == "" {
		assigned := map[string]bool{}
		assignedNames(st.Body, assigned)
		for _, n := range names {
			if assigned[n] {
				why = "a for statement whose body assigns its target"
			}
		}
	}
	values := make([][]facts.PythonModelExpr, len(elems))
	for i, e := range elems {
		if why != "" {
			break
		}
		switch {
		case len(names) == 1:
			values[i] = []facts.PythonModelExpr{e}
		case (e.Kind == "tuple" || e.Kind == "list") && len(e.Args) == len(names):
			values[i] = e.Args
		default:
			why = "a for statement whose elements do not unpack into its target"
		}
	}
	if why != "" {
		r.refuse(st, batch, why)
		return
	}
	r.row = "AL-C5"
	r.set.rows["AL-C5"]++
	if r.bound == nil {
		r.bound = map[string]facts.PythonModelExpr{}
	}
	r.end(st.Binds)
	// The later elements run the whole body again: a block that may end
	// upgrade() part-way makes what it may change partial too (AL-C7).
	r.rest = append(r.rest, alembicRest{list: st.Body, batch: batch, ends: append(slices.Clone(names), boundNames(st.Body)...)}, alembicRest{list: st.Else, batch: batch})
	defer func() { r.rest = r.rest[:len(r.rest)-2] }()
	for _, vals := range values {
		for j, n := range names {
			r.bound[n] = vals[j]
		}
		r.stmts(st.Body, batch)
		if r.failed || r.stopped {
			return
		}
	}
	r.stmts(st.Else, batch)
}

// helperFunction finds the gate AI function a plain-name call names: one
// the revision module defines once, unconditionally, undecorated and
// synchronous, with plain parameters.
func (r *alembicRun) helperFunction(name string) (facts.PythonAlembicHelper, string) {
	if strings.Contains(name, ".") {
		return facts.PythonAlembicHelper{}, "not a function of the revision module"
	}
	if r.bindsLocal(name) {
		return facts.PythonAlembicHelper{}, "a name the function binds"
	}
	if _, ok := r.moduleName(name); !ok {
		return facts.PythonAlembicHelper{}, "not a function the revision module defines once"
	}
	var found []facts.PythonAlembicHelper
	if p := r.python[r.rev.file]; p != nil && p.Alembic != nil {
		for _, f := range p.Alembic.Functions {
			if f.Name == name {
				found = append(found, f)
			}
		}
	}
	if len(found) != 1 {
		return facts.PythonAlembicHelper{}, "not a function the revision module defines once"
	}
	f := found[0]
	switch {
	case f.Async, f.Decorated, f.Conditional:
		return f, "an async, decorated or conditional definition"
	}
	seen := map[string]bool{}
	for _, p := range f.Params {
		if p == "?" || seen[p] {
			return f, "a parameter with a default, a star or another form"
		}
		seen[p] = true
	}
	return f, ""
}

// helperBodyRead reports why a helper body holds a call this front end
// does not read (one level: a helper's own helper calls are not followed),
// or "".
func (r *alembicRun) helperBodyRead(list []facts.PythonAlembicStmt) string {
	for _, st := range list {
		if st.Truncated {
			return "a statement nested deeper than the payload keeps"
		}
		if st.Call != nil && (st.Kind == "call" || st.Kind == "assign") {
			c := *st.Call
			full := r.resolve(c.Name)
			first, method, dotted := strings.Cut(c.Name, ".")
			pure := false
			for _, n := range pureConstructors {
				pure = pure || sqlaName(full, n)
			}
			switch {
			case strings.HasPrefix(full, "alembic.op."), r.readOnly(c), pure:
			case dotted && method != "" && r.withTarget(f0(r), first):
			default:
				return "it calls " + c.Name + ", which this front end does not follow"
			}
		}
		if why := r.helperBodyRead(st.Body); why != "" {
			return why
		}
		if why := r.helperBodyRead(st.Else); why != "" {
			return why
		}
	}
	return ""
}

// withTarget reports a with statement in list (or nested in it) whose
// as-name is name: a batch block's operations are written on it.
func (r *alembicRun) withTarget(list []facts.PythonAlembicStmt, name string) bool {
	for _, st := range list {
		if st.Kind == "with" && st.Target == name {
			return true
		}
		if r.withTarget(st.Body, name) || r.withTarget(st.Else, name) {
			return true
		}
	}
	return false
}

// helperCall applies AL-C6 to a call statement: a call of the revision
// module's own function with literal arguments is read as the function's
// body with its parameters bound to the arguments (one level, the ADR 0019
// precedent). It reports false when the call is not such a call (the
// caller then reads it as before); a refusal makes the set partial as an
// unread call does.
func (r *alembicRun) helperCall(st facts.PythonAlembicStmt, batch string) bool {
	if st.Call == nil || strings.Contains(st.Call.Name, ".") || r.helperDepth > 0 {
		return false
	}
	c := r.substitute(*st.Call)
	f, why := r.helperFunction(c.Name)
	if f.Name == "" {
		return false
	}
	r.row = "AL-C6"
	r.set.rows["AL-C6"]++
	refuse := func(why string) {
		// What the call may change, proven from the function's body
		// (AL-C7): set-level only when it may touch a table the pass
		// cannot name.
		r.counts[r.rev].unread++
		r.set.rows["AL-C7"]++
		r.applyScope(r.scopeOf([]facts.PythonAlembicStmt{st}, batch), fmt.Sprintf("a call of %s (defined at line %d) that the pass does not read (%s)", f.Name, f.Line, why))
	}
	if why != "" {
		refuse(why)
		return true
	}
	if splat(c) || len(c.Args)+len(c.Keywords) != len(f.Params) {
		refuse("its arguments do not match its parameters")
		return true
	}
	args := map[string]facts.PythonModelExpr{}
	for i, a := range c.Args {
		args[f.Params[i]] = a
	}
	for _, k := range c.Keywords {
		if _, dup := args[k.Name]; dup || !hasParamName(f.Params, k.Name) {
			refuse("its arguments do not match its parameters")
			return true
		}
		args[k.Name] = k.Value
	}
	for _, v := range args {
		if !literalValueTree(v) {
			refuse("an argument that is not a literal")
			return true
		}
	}
	r.checking = f.Body
	why = r.helperBodyRead(f.Body)
	r.checking = nil
	if why != "" {
		refuse(why)
		return true
	}
	// Read the body in the helper's own scope: its locals, its parameters
	// bound, the caller's batch blocks and early-return state set aside.
	saved := struct {
		local       map[string]alembicLocal
		shadowed    map[string]bool
		bound       map[string]facts.PythonModelExpr
		batches     map[string]alembicBatch
		stopped     bool
		restAssumes []string
		fn          string
		rest        []alembicRest
		body        []facts.PythonAlembicStmt
		params      []string
	}{r.local, r.shadowed, r.bound, r.batches, r.stopped, r.restAssumes, r.fnName, r.rest, r.body, r.params}
	// A return ends the helper only: the caller's statements are not its
	// rest.
	r.rest = nil
	r.local, r.shadowed, r.bound, r.batches = map[string]alembicLocal{}, map[string]bool{}, args, map[string]alembicBatch{}
	r.body, r.params = f.Body, nil
	for _, p := range f.Params {
		// A parameter is the function's: once its value ends, it is not the
		// module name it hides.
		r.params = append(r.params, p)
		r.shadowed[p] = true
	}
	assignedNames(f.Body, r.shadowed)
	r.stopped, r.restAssumes, r.fnName = false, slices0(r.restAssumes), f.Name
	r.helperDepth++
	r.stmts(f.Body, "")
	r.helperDepth--
	r.local, r.shadowed, r.bound, r.batches, r.rest, r.body, r.params = saved.local, saved.shadowed, saved.bound, saved.batches, saved.rest, saved.body, saved.params
	// A return ends the helper only; the caller goes on.
	r.stopped, r.restAssumes, r.fnName = saved.stopped, saved.restAssumes, saved.fn
	return true
}

func slices0(s []string) []string { return append([]string(nil), s...) }

// f0 is the body of the helper being checked (helperBodyRead looks for the
// batch blocks its operations are written in).
func f0(r *alembicRun) []facts.PythonAlembicStmt { return r.checking }

func hasParamName(params []string, name string) bool {
	for _, p := range params {
		if p == name {
			return true
		}
	}
	return false
}
