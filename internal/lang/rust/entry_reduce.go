package rust

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Reduced expressions, patterns and types of the entry capture.

// reduce reduces an expression of record fr (its closures, blocks, calls
// and macros must have been walked).
func (c *entryCapture) reduce(fr *entryFrame, n *parse.Node) facts.RsExpr {
	return c.reduceAt(fr, n, 0)
}

// reducePtr reduces an expression, nil for nil.
func (c *entryCapture) reducePtr(fr *entryFrame, n *parse.Node) *facts.RsExpr {
	if n == nil {
		return nil
	}
	e := c.reduce(fr, n)
	return &e
}

// constPtr reduces an expression outside any record (a discriminant, an
// attribute's value): blocks and closures in it are unknown.
func (c *entryCapture) constPtr(n *parse.Node) *facts.RsExpr {
	if n == nil {
		return nil
	}
	e := c.reduceAt(nil, n, 0)
	return &e
}

func (c *entryCapture) reduceList(fr *entryFrame, list []*parse.Node, depth int) []facts.RsExpr {
	n := 0
	for _, ch := range list {
		if !trivia(ch) && ch.Kind != "attribute_item" && ch.Kind != "label" {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	out := make([]facts.RsExpr, 0, n)
	for _, ch := range list {
		if trivia(ch) || ch.Kind == "attribute_item" || ch.Kind == "label" {
			continue
		}
		out = append(out, c.reduceAt(fr, ch, depth+1))
	}
	return out
}

func (c *entryCapture) reduceAt(fr *entryFrame, n *parse.Node, depth int) facts.RsExpr {
	if n == nil {
		return facts.RsExpr{Kind: facts.RsUnknown}
	}
	if depth > facts.RsMaxDepth {
		return facts.RsExpr{Kind: facts.RsUnknown, Name: "depth"}
	}
	ptr := func(x *parse.Node) *facts.RsExpr {
		if x == nil {
			return nil
		}
		e := c.reduceAt(fr, x, depth+1)
		return &e
	}
	if fr != nil {
		if ref := c.callRef[n]; ref > 0 && n != c.self {
			return facts.RsExpr{Kind: facts.RsRef, Ref: ref}
		}
	}
	switch n.Kind {
	case "identifier", "self":
		return facts.RsExpr{Kind: facts.RsIdent, Name: entryIdent(n.Text)}
	case "super", "crate", "metavariable":
		return facts.RsExpr{Kind: facts.RsIdent, Name: n.Text}
	case "scoped_identifier", "generic_function":
		return facts.RsExpr{Kind: facts.RsPath, Name: pathText(n), Args: c.turbofish(n, depth)}
	case "field_expression":
		return facts.RsExpr{Kind: facts.RsFieldX, Name: entryIdent(facts.Text(n.Fields["field"])), Object: ptr(n.Fields["value"])}
	case "index_expression":
		kids := c.reduceList(fr, n.Children, depth)
		e := facts.RsExpr{Kind: facts.RsIndex}
		if len(kids) > 0 {
			e.Object = &kids[0]
		}
		if len(kids) > 1 {
			e.Index = &kids[1]
		}
		return e
	case "call_expression":
		fn := n.Fields["function"]
		var args []facts.RsExpr
		if a := n.Fields["arguments"]; a != nil {
			args = c.reduceList(fr, a.Children, depth)
		}
		callee := fn
		var targs *facts.RsExpr
		if callee != nil && callee.Kind == "generic_function" && callee.Fields["function"] != nil && callee.Fields["function"].Kind == "field_expression" {
			targs = &facts.RsExpr{Kind: facts.RsTypeArgs, Args: c.turbofish(callee, depth)}
			callee = callee.Fields["function"]
		}
		if callee != nil && callee.Kind == "field_expression" {
			return facts.RsExpr{Kind: facts.RsMethod, Name: entryIdent(facts.Text(callee.Fields["field"])), Object: ptr(callee.Fields["value"]), Index: targs, Args: args}
		}
		return facts.RsExpr{Kind: facts.RsCall, Object: ptr(fn), Args: args}
	case "macro_invocation":
		return facts.RsExpr{Kind: facts.RsMacro, Name: pathText(n.Fields["macro"]), Ref: c.macros[n]}
	case "struct_expression":
		e := facts.RsExpr{Kind: facts.RsStruct, Name: pathText(n.Fields["name"])}
		if body := n.Fields["body"]; body != nil {
			for _, f := range body.Children {
				switch f.Kind {
				case "field_initializer":
					v := c.reduceAt(fr, f.Fields["value"], depth+1)
					e.Args = append(e.Args, facts.RsExpr{Kind: facts.RsInit, Name: entryIdent(facts.Text(f.Fields["field"])), Object: &v})
				case "shorthand_field_initializer":
					x := firstExpr(f)
					v := c.reduceAt(fr, x, depth+1)
					e.Args = append(e.Args, facts.RsExpr{Kind: facts.RsInit, Name: entryIdent(facts.Text(x)), Object: &v})
				case "base_field_initializer":
					v := c.reduceAt(fr, firstExpr(f), depth+1)
					e.Args = append(e.Args, facts.RsExpr{Kind: facts.RsBase, Object: &v})
				}
			}
		}
		return e
	case "string_literal", "raw_string_literal":
		text, prefix := n.Text, ""
		for _, p := range []string{"b", "c"} {
			if rest, ok := strings.CutPrefix(text, p); ok && (strings.HasPrefix(rest, "\"") || strings.HasPrefix(rest, "r")) {
				text, prefix = rest, p
			}
		}
		v, ok := StringLiteral(text)
		if !ok {
			return facts.RsExpr{Kind: facts.RsUnknown, Name: n.Kind, Value: n.Text}
		}
		e := facts.RsExpr{Kind: facts.RsString, Value: v}
		if i := strings.IndexAny(text, "\"#"); i > 0 {
			prefix += text[:i]
		}
		e.Name = prefix
		return e
	case "char_literal":
		return facts.RsExpr{Kind: facts.RsChar, Value: n.Text}
	case "integer_literal":
		return facts.RsExpr{Kind: facts.RsInt, Value: n.Text}
	case "float_literal":
		return facts.RsExpr{Kind: facts.RsFloat, Value: n.Text}
	case "boolean_literal":
		return facts.RsExpr{Kind: facts.RsBool, Value: strings.TrimSpace(n.Text)}
	case "negative_literal":
		return facts.RsExpr{Kind: facts.RsInt, Value: compact(n.Text)}
	case "unit_expression":
		return facts.RsExpr{Kind: facts.RsUnit}
	case "tuple_expression":
		return facts.RsExpr{Kind: facts.RsTuple, Args: c.reduceList(fr, n.Children, depth)}
	case "array_expression":
		if l := n.Fields["length"]; l != nil {
			var elem *parse.Node
			for _, ch := range n.Children {
				if ch != l && !trivia(ch) && ch.Kind != "attribute_item" {
					elem = ch
					break
				}
			}
			return facts.RsExpr{Kind: facts.RsRepeat, Object: ptr(elem), Index: ptr(l)}
		}
		return facts.RsExpr{Kind: facts.RsArray, Args: c.reduceList(fr, n.Children, depth)}
	case "parenthesized_expression":
		if x := firstExpr(n); x != nil {
			return c.reduceAt(fr, x, depth)
		}
	case "reference_expression":
		name := "&"
		for _, ch := range n.Children {
			if ch.Kind == "mutable_specifier" {
				name = "&mut"
			}
		}
		for _, t := range n.Tokens {
			if t == "raw" {
				name = "&raw"
			}
		}
		return facts.RsExpr{Kind: facts.RsRefExpr, Name: name, Object: ptr(n.Fields["value"])}
	case "unary_expression":
		return facts.RsExpr{Kind: facts.RsUnary, Name: strings.Join(n.Tokens, ""), Object: ptr(firstExpr(n))}
	case "binary_expression":
		return facts.RsExpr{Kind: facts.RsBinary, Name: strings.Join(n.Tokens, ""), Args: []facts.RsExpr{c.reduceAt(fr, n.Fields["left"], depth+1), c.reduceAt(fr, n.Fields["right"], depth+1)}}
	case "assignment_expression", "compound_assignment_expr":
		name := ""
		if n.Kind == "compound_assignment_expr" {
			name = strings.Join(n.Tokens, "")
		}
		return facts.RsExpr{Kind: facts.RsAssign, Name: name, Args: []facts.RsExpr{c.reduceAt(fr, n.Fields["left"], depth+1), c.reduceAt(fr, n.Fields["right"], depth+1)}}
	case "try_expression":
		return facts.RsExpr{Kind: facts.RsTry, Object: ptr(firstExpr(n)), Ref: c.tryRef[n]}
	case "await_expression":
		return facts.RsExpr{Kind: facts.RsAwait, Object: ptr(firstExpr(n))}
	case "type_cast_expression":
		t := c.reduceType(n.Fields["type"], depth+1)
		return facts.RsExpr{Kind: facts.RsCast, Object: ptr(n.Fields["value"]), Index: &t}
	case "range_expression":
		e := facts.RsExpr{Kind: facts.RsRange, Name: strings.Join(n.Tokens, "")}
		var parts []*parse.Node
		for _, ch := range n.Children {
			if !trivia(ch) {
				parts = append(parts, ch)
			}
		}
		switch {
		case len(parts) == 2:
			e.Object, e.Index = ptr(parts[0]), ptr(parts[1])
		case len(parts) == 1 && parts[0].Start == n.Start:
			e.Object = ptr(parts[0])
		case len(parts) == 1:
			e.Index = ptr(parts[0])
		}
		return e
	case "closure_expression":
		if fr != nil {
			if f := c.funcs[n]; f > 0 {
				return facts.RsExpr{Kind: facts.RsClosure, Ref: f}
			}
		}
	case "async_block":
		if fr != nil {
			if f := c.funcs[n]; f > 0 {
				return facts.RsExpr{Kind: facts.RsAsync, Ref: f}
			}
		}
	case "block", "unsafe_block", "if_expression", "match_expression", "loop_expression", "while_expression", "for_expression":
		if fr != nil {
			if b := c.blocks[n]; b > 0 {
				return facts.RsExpr{Kind: facts.RsBlockX, Name: n.Kind, Ref: b}
			}
		}
	case "return_expression", "break_expression", "continue_expression":
		e := facts.RsExpr{Kind: map[string]string{"return_expression": facts.RsReturn, "break_expression": facts.RsBreak, "continue_expression": facts.RsCont}[n.Kind]}
		for _, ch := range n.Children {
			switch {
			case ch.Kind == "label":
				e.Name = labelName(ch)
			case !trivia(ch):
				e.Object = ptr(ch)
			}
		}
		return e
	case "let_condition":
		p := c.reducePattern(n.Fields["pattern"], depth+1)
		return facts.RsExpr{Kind: facts.RsLet, Object: &p, Index: ptr(n.Fields["value"])}
	case "let_chain":
		return facts.RsExpr{Kind: facts.RsBinary, Name: "&&", Args: c.reduceList(fr, n.Children, depth)}
	}
	if isTypeKind(n.Kind) {
		return c.reduceType(n, depth)
	}
	return facts.RsExpr{Kind: facts.RsUnknown, Name: n.Kind}
}

// turbofish reduces a path's or generic function's generic arguments.
func (c *entryCapture) turbofish(n *parse.Node, depth int) []facts.RsExpr {
	if n.Kind != "generic_function" {
		return nil
	}
	args := n.Fields["type_arguments"]
	if args == nil {
		return nil
	}
	var out []facts.RsExpr
	for _, a := range args.Children {
		if !trivia(a) {
			out = append(out, c.reduceType(a, depth+1))
		}
	}
	return out
}

// typePtr reduces a type, nil for nil.
func (c *entryCapture) typePtr(n *parse.Node) *facts.RsExpr {
	if n == nil {
		return nil
	}
	t := c.reduceType(n, 0)
	return &t
}

// reduceType reduces a type: paths keep their generic arguments, so the
// link pass sees through wrappers (`Option<Cmd>`, `ToolRouter<S>`).
func (c *entryCapture) reduceType(n *parse.Node, depth int) facts.RsExpr {
	if n == nil {
		return facts.RsExpr{Kind: facts.RsUnknown}
	}
	if depth > facts.RsMaxDepth {
		return facts.RsExpr{Kind: facts.RsUnknown, Name: "depth"}
	}
	sub := func(x *parse.Node) *facts.RsExpr {
		if x == nil {
			return nil
		}
		e := c.reduceType(x, depth+1)
		return &e
	}
	switch n.Kind {
	case "type_identifier", "primitive_type", "identifier", "scoped_type_identifier", "scoped_identifier", "self", "super", "crate":
		return facts.RsExpr{Kind: facts.RsType, Name: pathText(n)}
	case "generic_type", "generic_type_with_turbofish":
		e := facts.RsExpr{Kind: facts.RsType, Name: pathText(n.Fields["type"])}
		if args := n.Fields["type_arguments"]; args != nil {
			for _, a := range args.Children {
				if !trivia(a) {
					e.Args = append(e.Args, c.reduceType(a, depth+1))
				}
			}
		}
		return e
	case "reference_type":
		name := "&"
		for _, ch := range n.Children {
			if ch.Kind == "mutable_specifier" {
				name = "&mut"
			}
		}
		return facts.RsExpr{Kind: facts.RsRefType, Name: name, Object: sub(n.Fields["type"])}
	case "pointer_type":
		name := "*const"
		for _, ch := range n.Children {
			if ch.Kind == "mutable_specifier" {
				name = "*mut"
			}
		}
		return facts.RsExpr{Kind: facts.RsPtrType, Name: name, Object: sub(n.Fields["type"])}
	case "array_type":
		e := facts.RsExpr{Kind: facts.RsArrType, Object: sub(n.Fields["element"])}
		if l := n.Fields["length"]; l != nil {
			x := c.reduceAt(nil, l, depth+1)
			e.Index = &x
		}
		return e
	case "tuple_type":
		e := facts.RsExpr{Kind: facts.RsTuple}
		for _, ch := range n.Children {
			if !trivia(ch) {
				e.Args = append(e.Args, c.reduceType(ch, depth+1))
			}
		}
		return e
	case "function_type":
		e := facts.RsExpr{Kind: facts.RsFnType, Name: "fn"}
		if t := n.Fields["trait"]; t != nil {
			e.Name = pathText(t)
		}
		if ps := n.Fields["parameters"]; ps != nil {
			for _, p := range ps.Children {
				switch {
				case p.Kind == "parameter":
					e.Args = append(e.Args, c.reduceType(p.Fields["type"], depth+1))
				case !trivia(p) && p.Kind != "attribute_item":
					e.Args = append(e.Args, c.reduceType(p, depth+1))
				}
			}
		}
		e.Object = sub(n.Fields["return_type"])
		return e
	case "dynamic_type":
		return facts.RsExpr{Kind: facts.RsDynType, Object: sub(firstTypeChild(n))}
	case "abstract_type":
		return facts.RsExpr{Kind: facts.RsImplType, Object: sub(firstTypeChild(n))}
	case "never_type":
		return facts.RsExpr{Kind: facts.RsNever}
	case "unit_type":
		return facts.RsExpr{Kind: facts.RsUnit}
	case "bracketed_type", "qualified_type":
		return facts.RsExpr{Kind: facts.RsType, Name: compactType(n.Text)}
	case "type_binding":
		return facts.RsExpr{Kind: facts.RsTypeBind, Name: entryIdent(facts.Text(n.Fields["name"])), Object: sub(n.Fields["type"])}
	case "macro_invocation":
		return facts.RsExpr{Kind: facts.RsMacro, Name: pathText(n.Fields["macro"]), Ref: c.macros[n]}
	case "block":
		return facts.RsExpr{Kind: facts.RsUnknown, Name: "block"}
	}
	if EntryGrammar[n.Kind] == "inert" {
		return facts.RsExpr{Kind: facts.RsType, Name: compactType(n.Text)}
	}
	return c.reduceAt(nil, n, depth)
}

// firstTypeChild is a dyn or impl type's trait (field trait, else the
// first type child).
func firstTypeChild(n *parse.Node) *parse.Node {
	if t := n.Fields["trait"]; t != nil {
		return t
	}
	for _, ch := range n.Children {
		if !trivia(ch) {
			return ch
		}
	}
	return nil
}

// pattern reduces a pattern and records the paths in it as occurrences
// (context pattern or struct) in block b.
func (c *entryCapture) pattern(fr *entryFrame, n *parse.Node, b int) facts.RsExpr {
	c.patternUses(fr, n, b)
	return c.reducePattern(n, 0)
}

// patternUses records the paths a pattern names (variants, constants,
// unit structs, struct and tuple struct paths), the macros in it, and the
// expressions a range pattern or a constant block holds.
func (c *entryCapture) patternUses(fr *entryFrame, n *parse.Node, b int) {
	if n == nil || fr == nil {
		return
	}
	switch n.Kind {
	case "tuple_struct_pattern", "struct_pattern":
		if t := n.Fields["type"]; t != nil {
			c.use(fr, t, pathText(t), nil, facts.RsCtxStruct, b)
		}
	case "scoped_identifier", "generic_pattern":
		c.use(fr, n, pathText(n), nil, facts.RsCtxPattern, b)
		return
	case "macro_invocation":
		c.macro(fr, n, b, facts.RsMacroPattern)
		return
	}
	for _, ch := range n.Children {
		if ch == n.Fields["type"] {
			continue
		}
		c.patternUses(fr, ch, b)
	}
}

// reducePattern reduces a pattern.
func (c *entryCapture) reducePattern(n *parse.Node, depth int) facts.RsExpr {
	if n == nil {
		return facts.RsExpr{Kind: facts.RsUnknown}
	}
	if depth > facts.RsMaxDepth {
		return facts.RsExpr{Kind: facts.RsUnknown, Name: "depth"}
	}
	kids := func() []facts.RsExpr {
		var out []facts.RsExpr
		for _, ch := range n.Children {
			if ch == n.Fields["type"] || trivia(ch) || ch.Kind == "attribute_item" {
				continue
			}
			out = append(out, c.reducePattern(ch, depth+1))
		}
		return out
	}
	switch n.Kind {
	case "identifier":
		return facts.RsExpr{Kind: facts.RsBind, Name: entryIdent(n.Text)}
	case "self":
		return facts.RsExpr{Kind: facts.RsBind, Name: "self"}
	case "mut_pattern":
		x := c.reducePattern(firstPattern(n), depth+1)
		if x.Kind == facts.RsBind {
			x.Value = strings.TrimSpace(x.Value + " mut")
			return x
		}
		return x
	case "ref_pattern":
		x := c.reducePattern(firstPattern(n), depth+1)
		if x.Kind == facts.RsBind {
			if x.Value == "mut" {
				x.Value = "ref mut"
			} else {
				x.Value = "ref"
			}
		}
		return x
	case "captured_pattern":
		var name string
		var rest *parse.Node
		for _, ch := range n.Children {
			if trivia(ch) {
				continue
			}
			if name == "" && ch.Kind == "identifier" {
				name = entryIdent(ch.Text)
				continue
			}
			rest = ch
		}
		e := facts.RsExpr{Kind: facts.RsAt, Name: name}
		if rest != nil {
			r := c.reducePattern(rest, depth+1)
			e.Object = &r
		}
		return e
	case "or_pattern":
		var out []facts.RsExpr
		for _, ch := range n.Children {
			if trivia(ch) {
				continue
			}
			x := c.reducePattern(ch, depth+1)
			if x.Kind == facts.RsOr {
				out = append(out, x.Args...)
			} else {
				out = append(out, x)
			}
		}
		return facts.RsExpr{Kind: facts.RsOr, Args: out}
	case "tuple_pattern":
		return facts.RsExpr{Kind: facts.RsTuple, Args: kids()}
	case "slice_pattern":
		return facts.RsExpr{Kind: facts.RsSlice, Args: kids()}
	case "tuple_struct_pattern":
		return facts.RsExpr{Kind: facts.RsTStruct, Name: pathText(n.Fields["type"]), Args: kids()}
	case "struct_pattern":
		e := facts.RsExpr{Kind: facts.RsSStruct, Name: pathText(n.Fields["type"])}
		for _, f := range n.Children {
			switch f.Kind {
			case "field_pattern":
				name := entryIdent(facts.Text(f.Fields["name"]))
				var sub facts.RsExpr
				if p := f.Fields["pattern"]; p != nil {
					sub = c.reducePattern(p, depth+1)
				} else {
					sub = facts.RsExpr{Kind: facts.RsBind, Name: name}
					for _, ch := range f.Children {
						if ch.Kind == "mutable_specifier" {
							sub.Value = "mut"
						}
					}
					for _, t := range f.Tokens {
						if t == "ref" {
							sub.Value = strings.TrimSpace("ref " + sub.Value)
						}
					}
				}
				e.Args = append(e.Args, facts.RsExpr{Kind: facts.RsFPat, Name: name, Object: &sub})
			case "remaining_field_pattern":
				e.Args = append(e.Args, facts.RsExpr{Kind: facts.RsRest})
			}
		}
		return e
	case "reference_pattern":
		name := "&"
		for _, ch := range n.Children {
			if ch.Kind == "mutable_specifier" {
				name = "&mut"
			}
		}
		x := c.reducePattern(firstPattern(n), depth+1)
		return facts.RsExpr{Kind: facts.RsRefPat, Name: name, Object: &x}
	case "remaining_field_pattern":
		return facts.RsExpr{Kind: facts.RsRest}
	case "range_pattern":
		e := facts.RsExpr{Kind: facts.RsRange, Name: strings.Join(n.Tokens, "")}
		if l := n.Fields["left"]; l != nil {
			x := c.reducePattern(l, depth+1)
			e.Object = &x
		}
		if r := n.Fields["right"]; r != nil {
			x := c.reducePattern(r, depth+1)
			e.Index = &x
		}
		return e
	case "scoped_identifier", "generic_pattern":
		return facts.RsExpr{Kind: facts.RsPath, Name: pathText(n)}
	case "macro_invocation":
		return facts.RsExpr{Kind: facts.RsMacro, Name: pathText(n.Fields["macro"]), Ref: c.macros[n]}
	case "string_literal", "raw_string_literal", "char_literal", "integer_literal", "float_literal", "boolean_literal", "negative_literal":
		return c.reduceAt(nil, n, depth)
	}
	if strings.TrimSpace(n.Text) == "_" {
		return facts.RsExpr{Kind: facts.RsWild}
	}
	return facts.RsExpr{Kind: facts.RsUnknown, Name: n.Kind}
}

// firstPattern is the first named child of a wrapper pattern that is not
// a mutability marker.
func firstPattern(n *parse.Node) *parse.Node {
	for _, ch := range n.Children {
		if !trivia(ch) && ch.Kind != "mutable_specifier" {
			return ch
		}
	}
	return nil
}

// entryPatternNames are the names a pattern binds (and those bound mutably),
// in order. A bare name is listed even where link time may read it as a
// unit variant or constant (`None`).
func entryPatternNames(n *parse.Node) (names, muts []string) {
	var walk func(n *parse.Node, mut bool)
	walk = func(n *parse.Node, mut bool) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "identifier":
			names = append(names, entryIdent(n.Text))
			if mut {
				muts = append(muts, entryIdent(n.Text))
			}
			return
		case "scoped_identifier", "generic_pattern", "string_literal", "raw_string_literal", "char_literal",
			"integer_literal", "float_literal", "boolean_literal", "negative_literal", "range_pattern", "macro_invocation":
			return
		case "mut_pattern":
			for _, ch := range n.Children {
				walk(ch, true)
			}
			return
		case "captured_pattern":
			first := true
			for _, ch := range n.Children {
				if first && ch.Kind == "identifier" {
					names = append(names, entryIdent(ch.Text))
					first = false
					continue
				}
				walk(ch, false)
			}
			return
		case "field_pattern":
			if p := n.Fields["pattern"]; p != nil {
				walk(p, false)
				return
			}
			name := entryIdent(facts.Text(n.Fields["name"]))
			names = append(names, name)
			for _, ch := range n.Children {
				if ch.Kind == "mutable_specifier" {
					muts = append(muts, name)
				}
			}
			return
		case "tuple_struct_pattern", "struct_pattern":
			for _, ch := range n.Children {
				if ch != n.Fields["type"] {
					walk(ch, false)
				}
			}
			return
		}
		for _, ch := range n.Children {
			walk(ch, mut)
		}
	}
	walk(n, false)
	return names, muts
}
