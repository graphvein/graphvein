package typescript

import (
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// cacheClasses records the class declarations of a file and their instance
// fields (facts.URLClass), for the field rows CF-1 to CF-U of
// docs/extract/clients.md. Which value a read `this.K` has is decided at
// link time, over the whole repository. classScopes and functionScopes are
// the URL scopes of the class declarations and of the functions' parameters.
func cacheClasses(m *exprMemo, root *parse.Node, r *facts.RouteFacts, classScopes, functionScopes map[*parse.Node]int) {
	var found bool
	var look func(*parse.Node)
	look = func(n *parse.Node) {
		found = found || classKind(n)
		for _, c := range n.Children {
			if found {
				return
			}
			look(c)
		}
	}
	if root != nil {
		look(root)
	}
	if !found {
		return
	}
	w := &thisWrites{names: map[string][]int{}}
	w.walk(root)
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if n == nil {
			return
		}
		if classKind(n) {
			if c, ok := urlClass(m, n, classScopes[n], functionScopes, w); ok {
				r.Classes = append(r.Classes, c)
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(root)
	r.Rebound = w.rebound
	markPassedClasses(root, r.Classes)
}

// markPassedClasses marks the classes whose name the file uses as a value in
// any place but those that say what happens to it: `new C`, `extends C`,
// `x instanceof C`, a member read `C.K` and an export.
func markPassedClasses(root *parse.Node, classes []facts.URLClass) {
	named := map[string][]int{}
	for i, c := range classes {
		if c.Name != "" {
			named[c.Name] = append(named[c.Name], i)
		}
	}
	if len(named) == 0 {
		return
	}
	var visit func(n, parent *parse.Node)
	visit = func(n, parent *parse.Node) {
		if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier" {
			if list := named[n.Text]; list != nil && !classUse(n, parent) {
				for _, i := range list {
					classes[i].Passed = true
				}
			}
		}
		for _, c := range n.Children {
			visit(c, n)
		}
	}
	visit(root, root)
}

// ClassHandedOn reports whether a file uses the local name of a class in a
// place that may hand it to other code (facts.URLClass Passed).
func ClassHandedOn(root *parse.Node, name string) bool {
	classes := []facts.URLClass{{Name: name}}
	markPassedClasses(root, classes)
	return classes[0].Passed
}

// classUse reports a use of a class name that hands the class to no code.
func classUse(n, parent *parse.Node) bool {
	switch parent.Kind {
	case "class_declaration", "abstract_class_declaration", "class":
		return parent.Fields["name"] == n
	case "new_expression":
		return parent.Fields["constructor"] == n
	case "extends_clause", "class_heritage", "export_specifier", "export_statement", "import_specifier", "import_clause", "namespace_import", "type_query":
		return true
	case "member_expression":
		return parent.Fields["object"] == n
	case "binary_expression":
		return hasToken(parent, "instanceof") && parent.Fields["right"] == n
	}
	return false
}

// classKind reports a class declaration or a class expression.
func classKind(n *parse.Node) bool {
	return n.Kind == "class_declaration" || n.Kind == "abstract_class_declaration" || n.Kind == "class" && n.Fields["body"] != nil
}

func urlClass(m *exprMemo, n *parse.Node, scope int, functionScopes map[*parse.Node]int, w *thisWrites) (facts.URLClass, bool) {
	body := n.Fields["body"]
	if body == nil {
		return facts.URLClass{}, false
	}
	out := facts.URLClass{Name: text(n.Fields["name"]), Start: int(body.Start), End: int(body.End), Extends: superclass(m, n), Expression: n.Kind == "class"}
	assigned := map[string]*parse.Node{}
	var constructor *parse.Node
	declared := map[string]int{}
	for i, member := range body.Children {
		name := fieldName(member.Fields["name"])
		if name == "" {
			// The JavaScript grammar names the field `property`.
			name = fieldName(member.Fields["property"])
		}
		static := hasToken(member, "static")
		if !strings.Contains(member.Kind, "signature") {
			declared[name]++
		}
		switch member.Kind {
		case "public_field_definition", "field_definition":
			if static || name == "" {
				out.Others = append(out.Others, name)
				w.rebound = append(w.rebound, [2]int{int(member.Start), int(member.End)})
				continue
			}
			f := facts.URLField{Name: name, Scope: scope, Access: access(member)}
			if decorated(body.Children, i) {
				// A decorator may replace the value or let other code set it
				// (Angular's `@Input()`).
				f.Writes = 1
				out.Fields = append(out.Fields, f)
				continue
			}
			if v := member.Fields["value"]; v != nil {
				f.Value, f.Start, f.End = m.url(v), int(v.Start), int(v.End)
			}
			out.Fields = append(out.Fields, f)
		case "method_definition":
			if static {
				w.rebound = append(w.rebound, [2]int{int(member.Start), int(member.End)})
			}
			if name == "constructor" {
				constructor = member
				out.Constructor = [2]int{int(member.Start), int(member.End)}
				out.Fields = append(out.Fields, parameterProperties(member, functionScopes[member])...)
				continue
			}
			out.Others = append(out.Others, name)
			if name != "" && !static && !hasToken(member, "get") && !hasToken(member, "set") && !hasToken(member, "*") && member.Fields["body"] != nil && !decorated(body.Children, i) {
				out.Methods = append(out.Methods, name)
			}
		case "class_static_block":
			w.rebound = append(w.rebound, [2]int{int(member.Start), int(member.End)})
		}
	}
	if constructor != nil {
		if b := constructor.Fields["body"]; b != nil {
			for _, s := range b.Children {
				if name, value := thisAssignment(s); name != "" && value != nil && assigned[name] == nil {
					assigned[name] = value
				}
			}
		}
	}
	out.Assigned = offsetsIn(w.assigned, out.Start, out.End) > 0 || offsetsIn(w.names[""], out.Start, out.End) > 0
	for i := range out.Fields {
		f := &out.Fields[i]
		f.Writes += offsetsIn(w.names[f.Name], out.Start, out.End)
		if v := assigned[f.Name]; v != nil && f.Value.Kind == "" && f.Writes == 1 {
			f.Value, f.Start, f.End, f.Scope, f.Writes = m.url(v), int(v.Start), int(v.End), functionScopes[constructor], 0
			f.Constructor = true
		}
	}
	out.Methods = slices.DeleteFunc(out.Methods, func(name string) bool { return declared[name] != 1 })
	return out, len(out.Fields) > 0 || len(out.Others) > 0 || out.Extends.Kind != ""
}

// decorated reports a class member with a decorator, inside it or before it.
func decorated(members []*parse.Node, i int) bool {
	if i > 0 && members[i-1].Kind == "decorator" {
		return true
	}
	return slices.ContainsFunc(members[i].Children, func(c *parse.Node) bool { return c.Kind == "decorator" })
}

// superclass is the expression after `extends`.
func superclass(m *exprMemo, n *parse.Node) facts.RouteExpr {
	for _, h := range n.Children {
		if h.Kind != "class_heritage" {
			continue
		}
		clause := h
		for _, c := range h.Children {
			if c.Kind == "extends_clause" {
				clause = c
			}
		}
		if v := clause.Fields["value"]; v != nil {
			return m.url(v)
		}
		for _, c := range clause.Children {
			if c.Kind != "comment" && c.Kind != "implements_clause" {
				return m.url(c)
			}
		}
	}
	return facts.RouteExpr{}
}

// fieldName is a plain or private member name, "" for any other.
func fieldName(n *parse.Node) string {
	if n != nil && (n.Kind == "property_identifier" || n.Kind == "private_property_identifier") {
		return n.Text
	}
	return ""
}

func access(n *parse.Node) string {
	if hasToken(n, "readonly") {
		return "readonly"
	}
	if p := n.Fields["name"]; p != nil && p.Kind == "private_property_identifier" {
		return "private"
	}
	if p := n.Fields["property"]; p != nil && p.Kind == "private_property_identifier" {
		return "private"
	}
	for _, c := range n.Children {
		if c.Kind == "accessibility_modifier" && (c.Text == "private" || c.Text == "protected") {
			return c.Text
		}
	}
	return ""
}

// parameterProperties are the fields the constructor's parameters declare,
// each with the parameter as its value.
func parameterProperties(constructor *parse.Node, scope int) []facts.URLField {
	ps := constructor.Fields["parameters"]
	if ps == nil {
		return nil
	}
	var out []facts.URLField
	for _, p := range ps.Children {
		property := hasToken(p, "readonly")
		f := facts.URLField{Scope: scope, Start: int(p.Start), End: int(p.End), Constructor: true}
		for _, c := range p.Children {
			if c.Kind == "accessibility_modifier" {
				property = true
				f.Access = c.Text
			}
			if c.Kind == "decorator" {
				f.Writes = 1
			}
		}
		if f.Access == "public" {
			f.Access = ""
		}
		if hasToken(p, "readonly") {
			f.Access = "readonly"
		}
		if pattern := p.Fields["pattern"]; property && pattern != nil && pattern.Kind == "identifier" {
			f.Name = pattern.Text
			f.Value = facts.RouteExpr{Kind: "identifier", Name: pattern.Text, Text: pattern.Text, Offset: int(pattern.Start)}
			out = append(out, f)
		}
	}
	return out
}

// thisAssignment reads the statement `this.K = V;`.
func thisAssignment(s *parse.Node) (string, *parse.Node) {
	if s.Kind != "expression_statement" || len(s.Children) == 0 || s.Children[0].Kind != "assignment_expression" {
		return "", nil
	}
	left := s.Children[0].Fields["left"]
	if left == nil || left.Kind != "member_expression" || left.Fields["object"] == nil || left.Fields["object"].Kind != "this" {
		return "", nil
	}
	return fieldName(left.Fields["property"]), s.Children[0].Fields["right"]
}

// thisWrites holds, for a whole file, the offsets at which a member of a
// name is written, on any object ("" for a computed member of `this`), those
// at which `this` is handed to a function that writes it, and the ranges in
// which `this` is another value. One walk serves every class of the file.
type thisWrites struct {
	names    map[string][]int
	assigned []int
	rebound  [][2]int
}

// offsetsIn counts the offsets of a sorted list in [start,end).
func offsetsIn(offsets []int, start, end int) int {
	return sort.SearchInts(offsets, end) - sort.SearchInts(offsets, start)
}

func (w *thisWrites) walk(n *parse.Node) {
	at := int(n.Start)
	target := func(t *parse.Node) {
		names := map[string]bool{}
		writtenMembers(t, names)
		for name := range names {
			w.names[name] = append(w.names[name], at)
		}
	}
	switch n.Kind {
	case "assignment_expression", "augmented_assignment_expression", "for_in_statement":
		target(n.Fields["left"])
	case "update_expression":
		target(n.Fields["argument"])
	case "unary_expression":
		if hasToken(n, "delete") {
			target(n.Fields["argument"])
		}
	case "function_declaration", "generator_function_declaration", "function_expression", "generator_function", "class", "class_declaration", "abstract_class_declaration":
		w.rebound = append(w.rebound, [2]int{at, int(n.End)})
	case "object":
		for _, c := range n.Children {
			if c.Kind == "method_definition" {
				w.rebound = append(w.rebound, [2]int{int(c.Start), int(c.End)})
			}
		}
	case "call_expression":
		if f := n.Fields["function"]; f != nil && f.Kind == "member_expression" && len(f.Text) < 64 && thisWriters[compactText(f)] {
			if args := n.Fields["arguments"]; args != nil {
				for _, c := range args.Children {
					if c.Kind == "comment" {
						continue
					}
					if v := unwrapTransparent(c); v != nil && v.Kind == "this" {
						w.assigned = append(w.assigned, at)
					}
					break
				}
			}
		}
	}
	for _, c := range n.Children {
		w.walk(c)
	}
}

// thisWriters are the global functions that write their first argument.
var thisWriters = map[string]bool{
	"Object.assign": true, "Object.defineProperty": true, "Object.defineProperties": true, "Reflect.set": true, "Reflect.defineProperty": true,
}

// writtenMembers adds the member names a write target names: a member, or
// the members inside a pattern. A computed member adds "".
func writtenMembers(t *parse.Node, names map[string]bool) {
	t = unwrapTransparent(t)
	if t == nil {
		return
	}
	switch t.Kind {
	case "member_expression":
		names[fieldName(t.Fields["property"])] = true
	case "subscript_expression":
		if t.Fields["object"] != nil && t.Fields["object"].Kind == "this" {
			names[""] = true
		}
	case "object_pattern", "array_pattern", "rest_pattern", "pair_pattern", "assignment_pattern", "object_assignment_pattern", "array", "object", "pair":
		for _, c := range t.Children {
			if !slices.Contains([]string{"property_identifier", "comment"}, c.Kind) {
				writtenMembers(c, names)
			}
		}
	}
}
