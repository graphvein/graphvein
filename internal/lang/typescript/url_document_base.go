package typescript

import (
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Parse-time proofs of rows WO-1 and BU-1 of docs/extract/clients.md,
// "Wrapper objects, URL builders and document bases (T125)".

// documentBaseHook receives the row of the parse-time refusal of row BU-U
// (docs/extract/clients.md, "Wrapper objects, URL builders and document
// bases (T125)"); the clients package installs it
// (clients.SetDocumentBaseTagHook). Files parse on several workers, so
// calls are serialised. Nil in production.
var (
	documentBaseHook   func(row string)
	documentBaseHookMu sync.Mutex
)

// SetDocumentBaseTagHook installs (or, with nil, removes) the hook the
// parse-time BU branch reports to. Tests only.
func SetDocumentBaseTagHook(hook func(row string)) {
	documentBaseHookMu.Lock()
	defer documentBaseHookMu.Unlock()
	documentBaseHook = hook
}

func documentBaseTag(row string) {
	documentBaseHookMu.Lock()
	defer documentBaseHookMu.Unlock()
	if documentBaseHook != nil {
		documentBaseHook(row)
	}
}

// plainObjectLiteral reports whether n is an object literal whose members
// are only `key: value` pairs with an identifier or string key and
// shorthand properties, each key once (row WO-1). A spread, a method, an
// accessor, a computed or numeric key or a repeated key refuses it: the
// cached object value (exprMemo.route) keeps only pairs and shorthands.
func plainObjectLiteral(n *parse.Node) bool {
	if n == nil || n.Kind != "object" {
		return false
	}
	seen := map[string]bool{}
	for _, c := range n.Children {
		var key string
		switch c.Kind {
		case "comment":
			continue
		case "pair":
			k := c.Fields["key"]
			if k == nil {
				return false
			}
			switch k.Kind {
			case "property_identifier":
				key = k.Text
			case "string":
				if len(k.Text) < 2 {
					return false
				}
				key = k.Text[1 : len(k.Text)-1]
				if strings.ContainsAny(key, "\\'\"") {
					return false
				}
			default:
				return false
			}
		case "shorthand_property_identifier":
			key = c.Text
		default:
			return false
		}
		if key == "" || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

// cacheDocumentBases applies row BU-1 at parse time: a module-level `let
// B = ”` (one identifier declarator) whose writes in the whole file are
// exactly, in source order, one assignment of the document's `<base href>`
// (BU-W1) and one guarded trailing-slash removal (BU-W2), both at the
// module's top level (no loop, no function), is marked DocumentBase. Any
// other write, a write site with an unknown target, or a binding of
// `document` anywhere in the file refuses it (row BU-U).
func cacheDocumentBases(root *parse.Node, r *facts.RouteFacts, sites []pwSite) {
	if root == nil || len(r.URLScopes) == 0 || bindsDocument(r) {
		return
	}
	for _, s := range sites {
		if s.name == "" && s.row != "PW-8" {
			// eval, with, a recovered node or an unknown target.
			return
		}
	}
	for _, statement := range root.Children {
		decl := statement
		if decl.Kind == "export_statement" {
			decl = decl.Fields["declaration"]
		}
		if decl == nil || decl.Kind != "lexical_declaration" || !hasToken(decl, "let") {
			continue
		}
		var declarators []*parse.Node
		for _, c := range decl.Children {
			if c.Kind == "variable_declarator" {
				declarators = append(declarators, c)
			}
		}
		if len(declarators) != 1 {
			continue
		}
		d := declarators[0]
		name := d.Fields["name"]
		if name == nil || name.Kind != "identifier" || !emptyString(d.Fields["value"]) {
			continue
		}
		b, ok := r.URLScopes[0].Bindings[name.Text]
		if !ok || b.Evaluation == nil || b.Evaluation.Constant || b.Evaluation.Helper != nil || b.Evaluation.Offset != int(d.Start) {
			continue
		}
		end, ok := documentBaseWrites(root, d, name.Text, sites)
		if !ok {
			documentBaseTag("BU-U")
			continue
		}
		b.Evaluation.DocumentBase = true
		b.Evaluation.DocumentBaseEnd = end
		r.URLScopes[0].Bindings[name.Text] = b
	}
}

// documentBaseWrites checks the writes of the module-level let name
// (declared by d): exactly one BU-W1 assignment followed by exactly one
// BU-W2 removal, both after the declaration and at the module's top level.
// It returns the end offset of the last write.
func documentBaseWrites(root, d *parse.Node, name string, sites []pwSite) (int, bool) {
	var read, slice *parse.Node
	for _, s := range sites {
		if s.name != name || s.target == d.Fields["name"] {
			continue
		}
		if s.row != "PW-1" || s.node == nil || s.node.Kind != "assignment_expression" || s.node.Fields["left"] != s.target || s.node.Start < d.End || repeated(root, s.node) {
			return 0, false
		}
		path := ancestors(root, s.node)
		switch {
		case read == nil && slice == nil && baseHrefRead(s.node.Fields["right"], path):
			read = s.node
		case read != nil && slice == nil && s.node.Start > read.End && trailingSlashRemoval(s.node.Fields["right"], name) && guardedByTrailingSlash(path, s.node, name):
			slice = s.node
		default:
			return 0, false
		}
	}
	if read == nil || slice == nil {
		return 0, false
	}
	return int(slice.End), true
}

// emptyString reports the literal ”, "" or “.
func emptyString(n *parse.Node) bool {
	n = unwrapTransparent(n)
	return n != nil && (n.Kind == "string" || n.Kind == "template_string") && len(n.Text) == 2 && len(n.Children) == 0
}

// isStringLiteral reports a plain string literal with the given content.
func isStringLiteral(n *parse.Node, value string) bool {
	n = unwrapTransparent(n)
	return n != nil && n.Kind == "string" && len(n.Text) >= 2 && n.Text[1:len(n.Text)-1] == value
}

// baseHrefRead reports BU-W1's right-hand side:
// `E.getAttribute('href') || '/'` (optional chaining allowed), E being
// `document.querySelector('base')` or a `const` of the same block declared
// before the assignment with that initializer.
func baseHrefRead(n *parse.Node, path []*parse.Node) bool {
	n = unwrapTransparent(n)
	if n == nil || n.Kind != "binary_expression" || !hasToken(n, "||") && text(n.Fields["operator"]) != "||" || !isStringLiteral(n.Fields["right"], "/") {
		return false
	}
	call := unwrapTransparent(n.Fields["left"])
	if !methodCall(call, "getAttribute") || !singleStringArgument(call, "href") {
		return false
	}
	receiver := unwrapTransparent(call.Fields["function"].Fields["object"])
	if baseElementQuery(receiver) {
		return true
	}
	if receiver == nil || receiver.Kind != "identifier" {
		return false
	}
	// The nearest statement block holding the assignment declares the
	// element as a const before it.
	for i := len(path) - 1; i >= 0; i-- {
		block := path[i]
		if block.Kind != "statement_block" && block.Kind != "program" {
			continue
		}
		for _, c := range block.Children {
			if c.Start >= n.Start {
				break
			}
			if c.Kind != "lexical_declaration" || !hasToken(c, "const") {
				continue
			}
			for _, v := range c.Children {
				if v.Kind == "variable_declarator" && text(v.Fields["name"]) == receiver.Text && v.Fields["name"].Kind == "identifier" {
					return baseElementQuery(unwrapTransparent(v.Fields["value"]))
				}
			}
		}
		return false
	}
	return false
}

// baseElementQuery reports `document.querySelector('base')`.
func baseElementQuery(n *parse.Node) bool {
	if !methodCall(n, "querySelector") || !singleStringArgument(n, "base") {
		return false
	}
	object := unwrapTransparent(n.Fields["function"].Fields["object"])
	return object != nil && object.Kind == "identifier" && object.Text == "document"
}

// methodCall reports a call `O.method(...)` or `O?.method(...)`.
func methodCall(n *parse.Node, method string) bool {
	if n == nil || n.Kind != "call_expression" {
		return false
	}
	f := n.Fields["function"]
	return f != nil && f.Kind == "member_expression" && text(f.Fields["property"]) == method && f.Fields["object"] != nil
}

// singleStringArgument reports a call with exactly one argument, the
// string literal value.
func singleStringArgument(call *parse.Node, value string) bool {
	args := callArguments(call)
	return len(args) == 1 && isStringLiteral(args[0], value)
}

// callArguments lists a call's argument nodes (comments skipped).
func callArguments(call *parse.Node) []*parse.Node {
	list := call.Fields["arguments"]
	if list == nil {
		return nil
	}
	var out []*parse.Node
	for _, c := range list.Children {
		if c.Kind != "comment" {
			out = append(out, c)
		}
	}
	return out
}

// trailingSlashRemoval reports BU-W2's right-hand side `B.slice(0, -1)`.
func trailingSlashRemoval(n *parse.Node, name string) bool {
	n = unwrapTransparent(n)
	if !methodCall(n, "slice") {
		return false
	}
	object := unwrapTransparent(n.Fields["function"].Fields["object"])
	if object == nil || object.Kind != "identifier" || object.Text != name {
		return false
	}
	args := callArguments(n)
	return len(args) == 2 && compact(args[0].Text) == "0" && compact(args[1].Text) == "-1"
}

// guardedByTrailingSlash reports that the assignment is the only statement
// of the consequence of an `if` without `else` whose condition is
// `B.endsWith('/')` or `B && B.endsWith('/')`, so it removes exactly one
// trailing slash.
func guardedByTrailingSlash(path []*parse.Node, assignment *parse.Node, name string) bool {
	for i := len(path) - 1; i >= 0; i-- {
		n := path[i]
		if n.Kind != "if_statement" {
			continue
		}
		if n.Fields["alternative"] != nil {
			return false
		}
		consequence := n.Fields["consequence"]
		statement := consequence
		if consequence != nil && consequence.Kind == "statement_block" {
			var statements []*parse.Node
			for _, c := range consequence.Children {
				if c.Kind != "comment" {
					statements = append(statements, c)
				}
			}
			if len(statements) != 1 {
				return false
			}
			statement = statements[0]
		}
		if statement == nil || statement.Kind != "expression_statement" || len(statement.Children) == 0 || unwrapTransparent(statement.Children[0]) != assignment {
			return false
		}
		condition := strings.ReplaceAll(compact(text(n.Fields["condition"])), `"`, "'")
		return condition == "("+name+".endsWith('/'))" || condition == "("+name+"&&"+name+".endsWith('/'))"
	}
	return false
}

// ancestors returns the nodes from root down to node's parent.
func ancestors(root, node *parse.Node) []*parse.Node {
	var out []*parse.Node
	at := root
	for at != nil && at != node {
		out = append(out, at)
		var next *parse.Node
		for _, c := range at.Children {
			if c.Start <= node.Start && node.End <= c.End && (c.Start < c.End || c == node) {
				next = c
				break
			}
		}
		at = next
	}
	return out
}

// bindsDocument reports a binding named document in any scope of the file:
// the global document is then not proven at every BU-W1 read (row BU-U).
func bindsDocument(r *facts.RouteFacts) bool {
	for _, s := range r.URLScopes {
		if _, ok := s.Bindings["document"]; ok {
			return true
		}
	}
	for _, s := range r.Scopes {
		if _, ok := s.Bindings["document"]; ok {
			return true
		}
	}
	return false
}
