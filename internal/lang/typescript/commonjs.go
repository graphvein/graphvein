package typescript

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// cacheCommonJS records the CommonJS exports a file writes at its top level, or
// at that of one function that runs at once (row CJ-E7, moduleBodies)
// (T036, rows CJ-E1..CJ-E7 of docs/extract/routes.md): `module.exports = E`
// and `exports.n = E` / `module.exports.n = E` as statements of the program
// itself. Every other write of the exports object (inside a function or a
// branch, a second write of one name, `exports = E`, a computed member,
// `Object.assign(module.exports, ...)`, both a module value and members,
// any use of the exports object, `module` or a module-level `this` outside
// the closed list of exportsHandedOn, or an ESM export in the same file) leaves the exports unread: the value a
// `require` returns then depends on what runs, so no row claims it. One
// mix is read (row CJ-E5, Mixed): `module.exports = E`, E no object
// literal, followed by `module.exports.n = E` writes only, each name once.
// Node's require returns E with the members written onto it as
// properties; each reader decides whether a member may replace a property
// it reads.
func cacheCommonJS(root *parse.Node, r *facts.RouteFacts) {
	if root == nil {
		return
	}
	out := &facts.CommonJSExports{}
	written, esm := false, false
	recorded := map[uint32]bool{}
	// mixable stays true while every member write is
	// `module.exports.n = E` after the one module write (row CJ-E5).
	mixable := true
	// in is the function that a statement stands in (row CJ-E7), from the one of
	// the first write: writes in two places are not read.
	var in, from *moduleBody
	statement := func(statement *parse.Node) {
		if statement.Kind == "export_statement" {
			esm = true
			return
		}
		if statement.Kind != "expression_statement" {
			return
		}
		for _, a := range statement.Children {
			if a.Kind != "assignment_expression" {
				continue
			}
			target, member, ok := exportsTarget(a.Fields["left"])
			if !ok {
				continue
			}
			recorded[a.Start] = true
			if written && from != in {
				out.Unread = true
			}
			written, from = true, in
			value := routeExpr(a.Fields["right"])
			switch {
			case target == "module" && member == "":
				if out.Module != nil {
					out.Unread = true
				}
				out.Module = &value
				out.Settled = settledMembers(a.Fields["right"])
			case member != "":
				if target != "module" || out.Module == nil {
					mixable = false
				}
				if out.Members == nil {
					out.Members = map[string]facts.RouteExpr{}
				}
				if _, twice := out.Members[member]; twice {
					out.Unread = true
				}
				out.Members[member] = value
			default:
				// `exports = E` rebinds the local name only.
				out.Unread = true
			}
		}
	}
	for _, c := range root.Children {
		statement(c)
	}
	bodies := moduleBodies(root)
	for i := range bodies {
		in = &bodies[i]
		for _, c := range in.statements {
			statement(c)
		}
	}
	if from != nil {
		out.Scope = slices.IndexFunc(r.Scopes, func(s facts.RouteScope) bool { return s.Function && s.Start == int(from.function.Start) })
		if out.Scope <= 0 {
			out.Scope, out.Unread = 0, true
		}
	}
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		switch n.Kind {
		case "assignment_expression", "augmented_assignment_expression":
			if !recorded[n.Start] && writesExports(n.Fields["left"]) {
				out.Unread = true
				written = true
			}
		case "call_expression":
			// Object.assign(exports, ...), Object.defineProperty(module.exports, ...).
			if callee := n.Fields["function"]; callee != nil && strings.HasPrefix(compact(callee.Text), "Object.") {
				if args := n.Fields["arguments"]; args != nil {
					for _, c := range args.Children {
						if c.Kind == "comment" || c.Kind == "(" {
							continue
						}
						if t := compact(c.Text); t == "exports" || t == "module.exports" {
							out.Unread = true
							written = true
						}
						break
					}
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	switch {
	case esm:
		out.Unread = true
	case out.Module != nil && len(out.Members) > 0:
		if !out.Unread && mixable && out.Module.Kind != "object" {
			// Row CJ-E5: the module value with members written onto it.
			out.Mixed = true
		} else {
			out.Unread = true
		}
	}
	if written && !out.Unread && exportsHandedOn(root, out, recorded, bodies, from) {
		out.Unread = true
	}
	if written {
		r.CommonJS = out
	}
}

// settledMembers are the names an object literal writes after its last
// spread element, nil when it has none.
func settledMembers(object *parse.Node) []string {
	if object == nil || object.Kind != "object" {
		return nil
	}
	var out []string
	spread := false
	for _, c := range object.Children {
		switch c.Kind {
		case "spread_element":
			spread, out = true, nil
		case "shorthand_property_identifier":
			out = append(out, c.Text)
		case "pair":
			if key := c.Fields["key"]; key != nil && (key.Kind == "property_identifier" || key.Kind == "string") {
				out = append(out, strings.Trim(key.Text, "\"'"))
			}
		}
	}
	if !spread {
		return nil
	}
	return out
}

// exportsTarget reads the left side of a top-level assignment: `exports`
// or `module.exports` (member ""), or one named member of either. A
// computed member or a deeper chain is not a target.
func exportsTarget(left *parse.Node) (target, member string, ok bool) {
	if left == nil {
		return "", "", false
	}
	switch t := compact(left.Text); {
	case t == "exports":
		return "exports", "", true
	case t == "module.exports":
		return "module", "", true
	}
	if left.Kind != "member_expression" {
		return "", "", false
	}
	property := left.Fields["property"]
	if property == nil || property.Kind != "property_identifier" {
		return "", "", false
	}
	switch compact(text(left.Fields["object"])) {
	case "exports":
		return "exports", property.Text, true
	case "module.exports":
		return "module", property.Text, true
	}
	return "", "", false
}

// writesExports reports whether an assignment's left side writes the
// exports object or one of its members.
func writesExports(left *parse.Node) bool {
	if left == nil {
		return false
	}
	t := compact(left.Text)
	for _, base := range []string{"exports", "module.exports"} {
		if t == base || strings.HasPrefix(t, base+".") || strings.HasPrefix(t, base+"[") {
			return true
		}
	}
	return false
}

// requireDestructure binds the names of `const { a, b: c } = require("m")`
// to the members they read (T036, row CJ-U3), so a router a module exports
// as a member resolves as `require("m").a` does. Only shorthand and
// `key: identifier` properties are read; a default value, a nested
// pattern, a computed key or a rest element binds the name to nothing.
func requireDestructure(pattern, value *parse.Node, bind func(name string, b facts.RouteBinding)) bool {
	if pattern == nil || pattern.Kind != "object_pattern" || value == nil || value.Kind != "call_expression" {
		return false
	}
	callee := value.Fields["function"]
	if callee == nil || callee.Kind != "identifier" || callee.Text != "require" {
		return false
	}
	if _, ok := loadSpecifier(value); !ok {
		return false
	}
	call := routeExpr(value)
	for _, c := range pattern.Children {
		switch c.Kind {
		case "shorthand_property_identifier_pattern":
			object := call
			bind(c.Text, facts.RouteBinding{Value: facts.RouteExpr{Kind: "member_expression", Text: "require." + c.Text, Name: c.Text, Offset: int(c.Start), Object: &object}})
		case "pair_pattern":
			key, local := c.Fields["key"], c.Fields["value"]
			if key == nil || local == nil || local.Kind != "identifier" || key.Kind != "property_identifier" {
				patternBindings(c, func(name string) { bind(name, facts.RouteBinding{}) })
				continue
			}
			object := call
			bind(local.Text, facts.RouteBinding{Value: facts.RouteExpr{Kind: "member_expression", Text: "require." + key.Text, Name: key.Text, Offset: int(c.Start), Object: &object}})
		default:
			patternBindings(c, func(name string) { bind(name, facts.RouteBinding{}) })
		}
	}
	return true
}

// exportedFunctions keeps the functions that are written as the module value or
// one of its members (row CJ-E6); written are all of the file, by offset.
func exportedFunctions(exports *facts.CommonJSExports, written map[int]facts.ExportedFunction) {
	if exports == nil || exports.Unread {
		return
	}
	keep := func(e facts.RouteExpr) {
		f, ok := written[e.Offset]
		if !ok || e.Kind != "arrow_function" && e.Kind != "function_expression" {
			return
		}
		if exports.Functions == nil {
			exports.Functions = map[int]facts.ExportedFunction{}
		}
		exports.Functions[e.Offset] = f
	}
	if exports.Module != nil {
		keep(*exports.Module)
		for _, e := range exports.Module.Properties() {
			keep(e)
		}
	}
	for _, e := range exports.Members {
		keep(e)
	}
}
