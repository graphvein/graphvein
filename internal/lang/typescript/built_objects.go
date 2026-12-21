package typescript

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Rows DO-1 to DO-4 of docs/extract/clients.md, "Destructured options
// wrappers (T125 DO)": the parse-time syntax of a fetch wrapper that reads
// its method from a destructured options parameter and builds its init
// object with member assignments (owncast's `fetchData`).

// patternElement is one shorthand element of an object pattern: its name
// and its default (nil when it has none).
type patternElement struct {
	name string
	def  *parse.Node
}

// patternElements returns the elements of an object pattern whose every
// element is a shorthand name (`{ method }`) or a shorthand name with a
// default (`{ method = 'GET' }`), and false for any other pattern (a
// `key: target` pair, a nested pattern, a rest element, a computed key).
func patternElements(p *parse.Node) ([]patternElement, bool) {
	if p == nil || p.Kind != "object_pattern" {
		return nil, false
	}
	var out []patternElement
	for _, c := range p.Children {
		switch c.Kind {
		case "comment":
		case "shorthand_property_identifier_pattern":
			out = append(out, patternElement{name: c.Text})
		case "object_assignment_pattern":
			left := c.Fields["left"]
			if left == nil || left.Kind != "shorthand_property_identifier_pattern" || c.Fields["right"] == nil {
				return nil, false
			}
			out = append(out, patternElement{name: left.Text, def: c.Fields["right"]})
		default:
			return nil, false
		}
	}
	return out, len(out) > 0
}

// Kinds of a built-object reference (builtReference).
const (
	builtOther = iota
	builtWriteTarget
	builtWriteValue
	builtFetchInit
)

// builtRef is one reference of a name, classified for row DO-2: at is the
// reference, kind its role, write the assignment statement it is the
// target object of (builtWriteTarget), function the function node that
// contains it (nil at the top level).
type builtRef struct {
	at       scopedName
	kind     int
	write    facts.URLMemberWrite
	function *parse.Node
}

// builtReference classifies the identifier reference at the end of stack
// (rows DO-2 to DO-4): the object of a statement `O.k = v` or `O[k] = v`,
// the right side `v` of such a statement (an identifier, directly), or the
// second argument of a direct fetch call (directly), each inside a
// function, at its body's level or inside `if` statements without `else`;
// anything else is builtOther. scopes gives the URL scope of each
// statement the walk entered.
func builtReference(stack []*parse.Node, m *exprMemo, scope int) builtRef {
	at := len(stack) - 1
	ref := builtRef{kind: builtOther}
	id := stack[at]
	if id.Kind != "identifier" || at < 2 {
		return ref
	}
	parent := stack[at-1]
	// The second argument of a direct fetch.
	if parent.Kind == "arguments" && stack[at-2].Kind == "call_expression" && directFetchCallee(stack[at-2].Fields["function"]) != "" {
		var args []*parse.Node
		for _, c := range parent.Children {
			if c.Kind != "comment" {
				args = append(args, c)
			}
		}
		if len(args) == 2 && args[1] == id {
			ref.kind = builtFetchInit
			ref.function = enclosingFunction(stack[:at-1])
		}
		return ref
	}
	var statement int
	switch {
	case (parent.Kind == "member_expression" || parent.Kind == "subscript_expression") && parent.Fields["object"] == id && !modelOptional(parent):
		if at < 3 || stack[at-2].Kind != "assignment_expression" || stack[at-2].Fields["left"] != parent || stack[at-3].Kind != "expression_statement" {
			return ref
		}
		write := facts.URLMemberWrite{Value: m.url(stack[at-2].Fields["right"]), Scope: scope, Offset: int(stack[at-3].Start)}
		if parent.Kind == "member_expression" {
			property := parent.Fields["property"]
			if property == nil || property.Kind != "property_identifier" {
				return ref
			}
			write.Key = property.Text
		} else {
			index := parent.Fields["index"]
			if index == nil {
				return ref
			}
			key := m.url(index)
			write.KeyExpr = &key
		}
		ref.write = write
		ref.kind = builtWriteTarget
		statement = at - 3
	case parent.Kind == "assignment_expression" && parent.Fields["right"] == id && stack[at-2].Kind == "expression_statement":
		left := parent.Fields["left"]
		if left == nil || left.Kind != "member_expression" && left.Kind != "subscript_expression" {
			return ref
		}
		ref.kind = builtWriteValue
		statement = at - 2
	default:
		return ref
	}
	guards, function, ok := statementGuards(stack[:statement+1], m)
	if !ok {
		return builtRef{kind: builtOther}
	}
	ref.write.Guards = guards
	ref.function = function
	return ref
}

// statementGuards walks from the statement at the end of stack to its
// function: every ancestor must be a statement block or an `if` statement
// without `else` holding the statement in its consequence (whose
// condition becomes a guard, outermost first). It reports false for any
// other ancestor (a loop, `try`, `switch`, label, `else`, class body or
// the top level).
func statementGuards(stack []*parse.Node, m *exprMemo) ([]facts.RouteExpr, *parse.Node, bool) {
	var guards []facts.RouteExpr
	for i := len(stack) - 2; i >= 0; i-- {
		n, child := stack[i], stack[i+1]
		switch n.Kind {
		case "statement_block":
			if i > 0 && functionKind(stack[i-1].Kind) && stack[i-1].Fields["body"] == n {
				return guards, stack[i-1], true
			}
		case "if_statement":
			if n.Fields["alternative"] != nil || n.Fields["consequence"] != child {
				return nil, nil, false
			}
			guards = append([]facts.RouteExpr{m.url(n.Fields["condition"])}, guards...)
		default:
			return nil, nil, false
		}
	}
	return nil, nil, false
}

func functionKind(k string) bool {
	switch k {
	case "function_declaration", "function_expression", "arrow_function", "method_definition", "generator_function_declaration":
		return true
	}
	return false
}

// enclosingFunction is the innermost function node of stack, or nil.
func enclosingFunction(stack []*parse.Node) *parse.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		if functionKind(stack[i].Kind) {
			return stack[i]
		}
	}
	return nil
}

// markBuiltObjects applies rows DO-2 to DO-4 to the bindings: a `const`
// of one identifier declarator with an object literal initializer, in a
// function, whose every reference resolves to it from the same function
// and is a classified write, write value or fetch init argument, is
// Built with its writes in source order. declared maps each such binding
// to the function node that declares it.
func markBuiltObjects(r *facts.RouteFacts, refs []builtRef, declared map[scopedName]*parse.Node) {
	type entry struct {
		refs  []builtRef
		other bool
	}
	byBinding := map[scopedName]*entry{}
	for _, ref := range refs {
		_, at, ok := urlBinding(r, ref.at.scope, ref.at.name)
		if !ok {
			continue
		}
		key := scopedName{at, ref.at.name}
		if _, candidate := declared[key]; !candidate {
			continue
		}
		e := byBinding[key]
		if e == nil {
			e = &entry{}
			byBinding[key] = e
		}
		if ref.kind == builtOther || ref.function == nil || ref.function != declared[key] {
			e.other = true
			continue
		}
		e.refs = append(e.refs, ref)
	}
	for key, e := range byBinding {
		if e.other {
			continue
		}
		b := r.URLScopes[key.scope].Bindings[key.name]
		v := b.Evaluation
		if v == nil || !v.Constant || !v.Single || v.Value.Kind != "object" {
			continue
		}
		v.Built = true
		v.BuiltWrites, v.BuiltFetches, v.BuiltValues = nil, 0, 0
		for _, ref := range e.refs {
			switch ref.kind {
			case builtWriteTarget:
				v.BuiltWrites = append(v.BuiltWrites, ref.write)
			case builtWriteValue:
				v.BuiltValues++
			case builtFetchInit:
				v.BuiltFetches++
			}
		}
		for i := 1; i < len(v.BuiltWrites); i++ {
			for j := i; j > 0 && v.BuiltWrites[j].Offset < v.BuiltWrites[j-1].Offset; j-- {
				v.BuiltWrites[j], v.BuiltWrites[j-1] = v.BuiltWrites[j-1], v.BuiltWrites[j]
			}
		}
	}
}
