package typescript

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// tRPC syntax (ADR 0104, docs/extract/trpc.md). The extractor records what
// the route payload does not keep: aliases of a value's type, type
// arguments, declared client types, const object patterns over a member
// chain, and the consts that hold a procedure. It never decides
// what a name is: internal/extract/trpc resolves it at link time.

// trpcTypeNames are the client types of the tRPC packages that name their
// router as the first type argument (row TR-C8).
var trpcTypeNames = map[string]bool{
	"TRPCClient": true, "CreateTRPCClient": true, "CreateTRPCProxyClient": true, "inferRouterProxyClient": true,
	"CreateTRPCReact": true, "CreateTRPCNext": true, "TRPCOptionsProxy": true,
}

// trpcProcedureTypes are the methods that make a procedure of a builder.
var trpcProcedureTypes = map[string]bool{"query": true, "mutation": true, "subscription": true}

// trpcMaker matches the functions of the tRPC packages that take a router's
// type, which a module of the repository may pass on (row TR-C1).
var trpcMaker = regexp.MustCompile(`^(createTRPC[A-Z]\w*|createServerSideHelpers|createProxySSGHelpers|createHydrationHelpers|routerType)$`)

// trpcBuilder matches the text of a procedure builder.
var trpcBuilder = regexp.MustCompile(`rocedure|\.(use|input|output|meta)\(`)

// trpcScoped collects the scope-bound part while extractRoutes walks the
// file, because only that walk knows the index of a scope.
type trpcScoped struct {
	typed    []facts.TRPCTyped
	patterns []facts.TRPCPattern
}

// declarator reads a variable's declared client type and, for a const, the
// names an object pattern takes from a member chain.
func (t *trpcScoped) declarator(n *parse.Node, scope int, constant bool) {
	name := n.Fields["name"]
	if name == nil {
		return
	}
	if name.Kind == "identifier" {
		t.name(name.Text, n.Fields["type"], scope)
		return
	}
	if !constant || name.Kind != "object_pattern" {
		return
	}
	pattern, ok := trpcSource(peelExpression(n.Fields["value"]))
	if !ok {
		return
	}
	pattern.Scope = scope
	add := func(name, key string) {
		p := pattern
		p.Name, p.Key = name, key
		t.patterns = append(t.patterns, p)
	}
	for _, c := range name.Children {
		switch c.Kind {
		case "shorthand_property_identifier_pattern":
			add(c.Text, c.Text)
		case "pair_pattern":
			key, value := c.Fields["key"], c.Fields["value"]
			if key != nil && value != nil && key.Kind == "property_identifier" && value.Kind == "identifier" {
				add(value.Text, key.Text)
			}
		}
	}
}

// trpcSource reads the value of an object pattern: a member chain, an
// awaited call or an awaited import of a literal module.
func trpcSource(n *parse.Node) (facts.TRPCPattern, bool) {
	if source := trpcChain(n); len(source) > 0 {
		return facts.TRPCPattern{Source: source}, true
	}
	if n == nil || n.Kind != "await_expression" || len(n.Children) != 1 {
		return facts.TRPCPattern{}, false
	}
	call := peelExpression(n.Children[0])
	if call == nil || call.Kind != "call_expression" {
		return facts.TRPCPattern{}, false
	}
	if f := call.Fields["function"]; f != nil && f.Kind == "import" {
		module := importCall(call)
		return facts.TRPCPattern{Module: module}, module != ""
	}
	return facts.TRPCPattern{Call: int(call.End)}, true
}

// parameters reads the declared client types of a function's parameters.
func (t *trpcScoped) parameters(n *parse.Node, scope int) {
	p := n.Fields["parameters"]
	if p == nil {
		return
	}
	for _, item := range p.Children {
		if item.Kind != "required_parameter" && item.Kind != "optional_parameter" {
			continue
		}
		if pattern := item.Fields["pattern"]; pattern != nil && pattern.Kind == "identifier" {
			t.name(pattern.Text, item.Fields["type"], scope)
		}
	}
}

func (t *trpcScoped) name(name string, annotation *parse.Node, scope int) {
	if annotation == nil {
		return
	}
	if annotation.Kind == "type_annotation" {
		if len(annotation.Children) != 1 {
			return
		}
		annotation = annotation.Children[0]
	}
	read := trpcType(annotation, 0)
	head := read.Name[strings.LastIndex(read.Name, ".")+1:]
	if trpcTypeNames[head] && len(read.Args) > 0 || head == "ReturnType" && len(read.Args) == 1 && read.Args[0].Typeof != "" {
		t.typed = append(t.typed, facts.TRPCTyped{Scope: scope, Name: name, Type: read})
	}
}

// trpcChain reads `a.b.c` as its names; nil for any other expression.
func trpcChain(n *parse.Node) []string {
	var out []string
	for n != nil && n.Kind == "member_expression" {
		p := n.Fields["property"]
		if p == nil || p.Kind != "property_identifier" {
			return nil
		}
		out = append(out, p.Text)
		n = n.Fields["object"]
	}
	if n == nil || n.Kind != "identifier" {
		return nil
	}
	out = append(out, n.Text)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// trpcType reads a type expression in the forms of facts.TRPCType.
func trpcType(n *parse.Node, depth int) facts.TRPCType {
	if n == nil || depth > 4 {
		return facts.TRPCType{}
	}
	switch n.Kind {
	case "parenthesized_type":
		if len(n.Children) == 1 {
			return trpcType(n.Children[0], depth+1)
		}
	case "type_query":
		if len(n.Children) == 1 {
			return facts.TRPCType{Typeof: strings.Join(trpcChain(n.Children[0]), ".")}
		}
	case "type_identifier", "identifier":
		return facts.TRPCType{Name: n.Text}
	case "nested_type_identifier":
		return facts.TRPCType{Name: compact(n.Text)}
	case "generic_type":
		out := trpcType(n.Fields["name"], depth+1)
		if out.Name == "" || n.Fields["type_arguments"] == nil {
			return facts.TRPCType{}
		}
		for _, a := range n.Fields["type_arguments"].Children {
			if a.Kind != "comment" {
				out.Args = append(out.Args, trpcType(a, depth+1))
			}
		}
		return out
	case "union_type":
		var member facts.TRPCType
		found := false
		for _, c := range n.Children {
			if c.Kind == "comment" || c.Kind == "literal_type" && (c.Text == "null" || c.Text == "undefined") || c.Kind == "predefined_type" && c.Text == "undefined" {
				continue
			}
			if found {
				return facts.TRPCType{}
			}
			member, found = trpcType(c, depth+1), true
		}
		return member
	}
	return facts.TRPCType{}
}

// extractTRPC records the scope-free part and joins it with what the route
// walk collected.
func extractTRPC(source []byte, root *parse.Node, scoped trpcScoped, out *Facts) {
	t := &facts.TRPCSyntax{Types: map[string]string{}, Aliases: map[string]string{}, Results: map[string]facts.TRPCType{}, Records: map[int]facts.RouteExpr{}, TypeArgs: map[int][]facts.TRPCType{}, Typed: scoped.typed, Patterns: scoped.patterns,
		Procedures: map[int]facts.TRPCProcedure{}, Returns: map[int][]facts.RouteExpr{}}
	// packages are the local names of the functions the tRPC packages export.
	packages := map[string]bool{}
	for _, imp := range out.Imports {
		for local, name := range imp.Bindings {
			if strings.HasPrefix(imp.Module, "@trpc/") || trpcMaker.MatchString(name) {
				packages[local] = true
			}
		}
	}
	for _, s := range root.Children {
		if s.Kind == "export_statement" && s.Fields["declaration"] != nil {
			s = s.Fields["declaration"]
		}
		if s.Kind != "type_alias_declaration" || s.Fields["type_parameters"] != nil {
			continue
		}
		if v := trpcType(s.Fields["value"], 0); v.Typeof != "" {
			t.Types[text(s.Fields["name"])] = v.Typeof
		} else if v.Name != "" && len(v.Args) == 0 {
			t.Aliases[text(s.Fields["name"])] = v.Name
		} else if v.ReturnOf() != "" {
			t.Results[text(s.Fields["name"])] = v
		}
	}
	builders := bytes.Contains(source, []byte("rocedure"))
	module := map[*parse.Node]bool{}
	for _, s := range root.Children {
		module[s] = true
		if d := s.Fields["declaration"]; d != nil {
			module[d] = true
			s = d
		}
		if builders && s.Kind == "lexical_declaration" {
			trpcObjectReturns(s, t.Returns)
		}
	}
	inner := map[string]bool{}
	walk(root, func(n *parse.Node) bool {
		switch n.Kind {
		case "type_alias_declaration", "interface_declaration", "type_parameter":
			if name := text(n.Fields["name"]); len(packages) > 0 && !module[n] && name != "" && !inner[name] {
				inner[name] = true
				t.Inner = append(t.Inner, name)
			}
		case "satisfies_expression", "as_expression":
			if o := peelExpression(n); o != nil && o.Kind == "object" && trpcRecord(n, o) {
				t.Records[int(n.Start)] = routeExpr(o)
			}
		case "variable_declarator":
			name, v := n.Fields["name"], peelExpression(n.Fields["value"])
			if name == nil || name.Kind != "identifier" || v == nil || v.Kind != "call_expression" {
				break
			}
			if callee := v.Fields["function"]; callee != nil && callee.Kind == "member_expression" && trpcProcedureTypes[text(callee.Fields["property"])] {
				t.Procedures[int(v.End)] = facts.TRPCProcedure{Name: name.Text, Span: span(n)}
			}
		case "call_expression":
			arguments := n.Fields["type_arguments"]
			if arguments == nil || len(packages) == 0 || !packages[calleeRoot(n)] {
				break
			}
			var args []facts.TRPCType
			for _, a := range arguments.Children {
				if a.Kind != "comment" {
					args = append(args, trpcType(a, 0))
				}
			}
			t.TypeArgs[int(n.End)] = args
		}
		return true
	})
	if !t.Empty() {
		out.TRPC = t
	}
}

// trpcObjectReturns records the returns of the functions a declared object
// holds as entries, where the text of one may be a
// procedure builder.
func trpcObjectReturns(declaration *parse.Node, out map[int][]facts.RouteExpr) {
	for _, d := range declaration.Children {
		object := peelExpression(d.Fields["value"])
		if d.Kind != "variable_declarator" || object == nil || object.Kind != "object" {
			continue
		}
		for _, c := range object.Children {
			f := peelExpression(c.Fields["value"])
			if c.Kind != "pair" || f == nil || f.Kind != "arrow_function" && f.Kind != "function_expression" {
				continue
			}
			var returns []facts.RouteExpr
			named := false
			for _, r := range effectReturns(f.Fields["body"]) {
				returns = append(returns, routeExpr(r))
				named = named || trpcBuilder.MatchString(r.Text)
			}
			if named {
				out[int(f.Start)] = returns
			}
		}
	}
}

// trpcRecord reports an object literal under a type assertion that may hold
// a router's entries: its type says so, it writes a procedure or names a
// router, or all its values are names.
func trpcRecord(n, object *parse.Node) bool {
	if strings.Contains(n.Text[len(object.Text):], "TRPCRouterRecord") {
		return true
	}
	for _, part := range []string{".query(", ".mutation(", ".subscription(", "outer"} {
		if strings.Contains(object.Text, part) {
			return true
		}
	}
	for _, c := range object.Children {
		if c.Kind != "shorthand_property_identifier" && c.Kind != "comment" && (c.Kind != "pair" || c.Fields["value"] == nil || c.Fields["value"].Kind != "identifier") {
			return false
		}
	}
	return len(object.Children) > 0
}

// calleeRoot is the name a call's callee chain starts at.
func calleeRoot(n *parse.Node) string {
	for n != nil {
		switch n.Kind {
		case "call_expression":
			n = n.Fields["function"]
		case "member_expression":
			n = n.Fields["object"]
		case "await_expression":
			if len(n.Children) != 1 {
				return ""
			}
			n = n.Children[0]
		case "identifier":
			return n.Text
		default:
			return ""
		}
	}
	return ""
}
