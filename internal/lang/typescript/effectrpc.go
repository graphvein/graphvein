package typescript

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Effect RPC syntax (ADR 0137, docs/extract/effect-rpc.md). The extractor
// records what the route payload does not keep; internal/extract/effectrpc
// decides at link time what a name is.

// effectScoped collects the payload while extractRoutes walks the file,
// because only that walk knows the index of a scope; nil for a file that
// cannot take part.
type effectScoped struct {
	memo *exprMemo
	out  *facts.EffectSyntax
	// outer are the offsets of the module's own type declarations.
	outer map[uint32]bool
	// arrays keeps the elements of every array literal.
	arrays bool
	// keep keeps every object, whatever its values are.
	keep bool
	// blocks are the scopes of the statement blocks by their offset.
	blocks map[uint32]int
}

// effectRelevant matches the texts of types worth keeping.
var effectRelevant = regexp.MustCompile(`(?i)client|rpc|group`)

// effectModules are the modules of the library that a file of an RPC group, its
// handlers or its clients names.
var effectModules = map[string]bool{"Effect": true, "Rpc": true, "RpcGroup": true, "RpcClient": true, "RpcServer": true, "RpcTest": true,
	"HttpClient": true, "HttpClientRequest": true, "HttpApi": true, "HttpApiGroup": true, "HttpApiEndpoint": true, "HttpApiBuilder": true, "HttpApiClient": true, "HttpRouter": true}

// effectListNames are the modules of commands and tools by a call of them, for a
// file that takes them from a module of the repository.
var effectListNames = map[string]string{"Command": "Command.make(", "Tool": "Tool.make(", "Toolkit": "Toolkit.make(", "McpServer": "McpServer."}

// effectWords are the texts of a file that takes part: it names an RPC, the
// HTTP client, an HTTP server, or a group of tools (ADR 0137, ADR 0153).
var effectWords = regexp.MustCompile(`rpc|Rpc|RPC|HttpClient|HttpApi|HttpRouter|HttpLayerRouter`)

// effectListModules are the modules of commands and tools (ADR 0153): a file
// that imports one takes part, with its array literals.
var effectListModules = []string{"effect/cli", "effect/unstable/cli", "@effect/cli", "effect/ai", "effect/unstable/ai", "@effect/ai"}

// effectScopedFor returns the collector of a file that has one of effectWords in
// its text and imports an Effect package or writes handlers.
func effectScopedFor(m *exprMemo, source []byte, out *Facts) *effectScoped {
	// A file that only holds handlers may import Effect for its types alone.
	imported := bytes.Contains(source, []byte(".toLayer(")) || bytes.Contains(source, []byte(".toHandlers"))
	for _, imp := range out.Imports {
		if imp.Module == "effect" || strings.HasPrefix(imp.Module, "effect/") || strings.HasPrefix(imp.Module, "@effect/") {
			imported = true
			break
		}
		// A module of the repository may pass the library's own on.
		for _, name := range imp.Bindings {
			imported = imported || effectModules[name]
		}
	}
	lists := false
	for _, imp := range out.Imports {
		for _, name := range imp.Bindings {
			if call := effectListNames[name]; call != "" && bytes.Contains(source, []byte(call)) {
				imported, lists = true, true
			}
		}
		for _, module := range effectListModules {
			lists = lists || imp.Module == module || strings.HasPrefix(imp.Module, module+"/")
		}
	}
	if !imported || !lists && !effectWords.Match(source) {
		return nil
	}
	// The routes of HttpRouter.addAll([...]) are a list, too.
	lists = lists || bytes.Contains(source, []byte("addAll("))
	return &effectScoped{memo: m, arrays: lists, blocks: map[uint32]int{}, outer: map[uint32]bool{}, out: &facts.EffectSyntax{Supers: map[string]facts.RouteExpr{}, Shapes: map[string][]facts.EffectType{}, Returns: map[int][]facts.RouteExpr{}, Generators: map[int]facts.EffectGenerator{},
		Objects: map[int][]facts.EffectEntry{}, Lists: map[int][]facts.RouteExpr{}, Types: map[string]facts.EffectType{}, Guards: map[int][]facts.EffectGuard{}}}
}

// block records the scope of a statement block.
func (e *effectScoped) block(n *parse.Node, scope int) {
	if e != nil {
		e.blocks[n.Start] = scope
	}
}

func (e *effectScoped) typed(name string, annotation *parse.Node, scope int) {
	if annotation == nil {
		return
	}
	if t := effectType(annotation, 0); t.Known() && (t.Name != "" || effectRelevant.MatchString(annotation.Text)) {
		e.out.Typed = append(e.out.Typed, facts.EffectTyped{Scope: scope, Name: name, Type: t})
	}
}

// declarator reads a variable's declared type and a constant's computed
// member reads.
func (e *effectScoped) declarator(n *parse.Node, scope int, constant bool) {
	name := n.Fields["name"]
	if e == nil || name == nil {
		return
	}
	if name.Kind == "object_pattern" && constant && n.Fields["value"] != nil {
		e.parts(name, n.Fields["value"], scope)
	}
	if name.Kind != "identifier" {
		return
	}
	e.typed(name.Text, n.Fields["type"], scope)
	if constant {
		e.keyed(name.Text, n.Fields["value"], scope, false)
	}
}

// parts reads the names an object pattern takes from a value; one with a
// default may hold something else.
func (e *effectScoped) parts(pattern, v *parse.Node, scope int) {
	for _, c := range pattern.Children {
		part := facts.EffectPart{Scope: scope, Name: c.Text, Key: c.Text}
		if c.Kind == "pair_pattern" && c.Fields["value"] != nil && c.Fields["value"].Kind == "identifier" && c.Fields["key"] != nil && c.Fields["key"].Kind == "property_identifier" {
			part.Name, part.Key = c.Fields["value"].Text, c.Fields["key"].Text
		} else if c.Kind != "shorthand_property_identifier_pattern" {
			continue
		}
		part.Source = e.memo.route(v)
		e.out.Parts = append(e.out.Parts, part)
	}
}

func (e *effectScoped) keyed(name string, v *parse.Node, scope int, conditional bool) {
	v = peelExpression(v)
	switch {
	case v == nil:
	case v.Kind == "ternary_expression":
		e.keyed(name, v.Fields["consequence"], scope, true)
		e.keyed(name, v.Fields["alternative"], scope, true)
	case v.Kind == "subscript_expression" && v.Fields["index"] != nil:
		e.out.Keyed = append(e.out.Keyed, facts.EffectKeyed{Scope: scope, Name: name, Object: e.memo.route(v.Fields["object"]), Key: e.memo.route(v.Fields["index"]), Conditional: conditional})
	}
}

// parameters reads the declared types of a function's parameters.
func (e *effectScoped) parameters(n *parse.Node, scope int) {
	p := n.Fields["parameters"]
	if e == nil || p == nil {
		return
	}
	for _, item := range p.Children {
		if item.Kind != "required_parameter" && item.Kind != "optional_parameter" {
			continue
		}
		if pattern := item.Fields["pattern"]; pattern != nil && pattern.Kind == "identifier" {
			e.typed(pattern.Text, item.Fields["type"], scope)
		}
	}
}

// finish reads the part that needs no scope.
func (e *effectScoped) finish(root *parse.Node) *facts.EffectSyntax {
	if e == nil {
		return nil
	}
	for _, s := range root.Children {
		if s.Kind == "export_statement" && s.Fields["declaration"] != nil {
			s = s.Fields["declaration"]
		}
		e.outer[s.Start] = true
		switch s.Kind {
		case "class_declaration", "abstract_class_declaration":
			e.class(s)
		case "lexical_declaration":
			for _, d := range s.Children {
				if list := peelExpression(d.Fields["value"]); d.Kind == "variable_declarator" && list != nil && list.Kind == "array" {
					e.list(list)
				}
			}
		case "type_alias_declaration":
			if v := s.Fields["value"]; v != nil && effectRelevant.MatchString(s.Text) {
				if t := effectType(v, 0); t.Known() {
					e.out.Types[text(s.Fields["name"])] = t
				}
			}
		case "interface_declaration":
			if body := s.Fields["body"]; body != nil {
				if props := effectProps(body, 0); len(props) > 0 {
					e.out.Types[text(s.Fields["name"])] = facts.EffectType{Props: props}
				}
			}
		}
	}
	e.walk(root, nil)
	slices.Sort(e.out.Inner)
	e.out.Inner = slices.Compact(e.out.Inner)
	return e.out
}

// list records the elements of an array that may hold procedures or groups.
func (e *effectScoped) list(n *parse.Node) {
	var out []facts.RouteExpr
	for _, c := range n.Children {
		switch c.Kind {
		case "comment":
		case "call_expression", "identifier", "member_expression", "spread_element":
			out = append(out, e.memo.route(c))
		default:
			return
		}
	}
	if len(out) > 0 {
		e.out.Lists[int(n.Start)] = out
	}
}

// class records the superclass expression of a module's class.
func (e *effectScoped) class(n *parse.Node) {
	name := text(n.Fields["name"])
	for _, h := range n.Children {
		if h.Kind != "class_heritage" || name == "" {
			continue
		}
		for _, c := range h.Children {
			if c.Kind != "extends_clause" {
				continue
			}
			v := c.Fields["value"]
			if v == nil {
				continue
			}
			e.out.Supers[name] = e.memo.route(v)
			for v != nil && v.Kind == "call_expression" {
				if args := v.Fields["type_arguments"]; args != nil {
					e.out.Shapes[name] = effectTypes(args, 0)
				}
				v = v.Fields["function"]
			}
		}
	}
}

// walk records returns, objects and guards. guards are the conditions
// around n, across the functions between.
func (e *effectScoped) walk(n *parse.Node, guards []facts.EffectGuard) {
	if n == nil {
		return
	}
	guard := func(c *parse.Node, left *facts.RouteExpr) []facts.EffectGuard {
		return append(guards[:len(guards):len(guards)], facts.EffectGuard{At: int(c.Start), Left: left})
	}
	if e.arrays && n.Kind == "ternary_expression" {
		if e.out.Choices == nil {
			e.out.Choices = map[int][]facts.RouteExpr{}
		}
		e.out.Choices[int(n.Start)] = []facts.RouteExpr{e.memo.route(n.Fields["consequence"]), e.memo.route(n.Fields["alternative"])}
	}
	switch n.Kind {
	case "arrow_function", "function_expression", "generator_function":
		if returns := effectReturns(n.Fields["body"]); len(returns) > 0 {
			out := make([]facts.RouteExpr, len(returns))
			for i, r := range returns {
				out[i] = e.memo.route(r)
			}
			e.out.Returns[int(n.Start)] = out
		}
		if body := n.Fields["body"]; n.Kind == "generator_function" && body != nil {
			if scope, ok := e.blocks[body.Start]; ok {
				params := routeParams(n)
				for i := range params {
					if effectWrites(body, params[i].Name) {
						params[i] = facts.RouteParam{}
					}
				}
				e.out.Generators[int(n.Start)] = facts.EffectGenerator{Scope: scope, Params: params}
				e.parameters(n, scope)
			}
		}
	case "object":
		e.object(n)
	case "array":
		if e.arrays {
			elements := []facts.RouteExpr{}
			for _, c := range n.Children {
				if c.Kind != "comment" {
					elements = append(elements, e.memo.route(c))
				}
			}
			if e.out.Arrays == nil {
				e.out.Arrays = map[int][]facts.RouteExpr{}
			}
			e.out.Arrays[int(n.Start)] = elements
		}
	case "type_parameter":
		e.out.Inner = append(e.out.Inner, text(n.Fields["name"]))
	case "type_alias_declaration", "interface_declaration":
		if !e.outer[n.Start] {
			e.out.Inner = append(e.out.Inner, text(n.Fields["name"]))
		}
	case "call_expression":
		if len(guards) > 0 {
			e.out.Guards[int(n.End)] = guards
		}
	case "if_statement", "ternary_expression", "while_statement", "for_statement", "for_in_statement", "do_statement", "switch_statement", "catch_clause":
		condition := n.Fields["condition"]
		for _, c := range n.Children {
			if c == condition {
				e.walk(c, guards)
			} else {
				e.walk(c, guard(c, nil))
			}
		}
		return
	case "binary_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		for _, token := range n.Tokens {
			if left == nil || right == nil || token != "??" && token != "||" && token != "&&" {
				continue
			}
			e.walk(left, guards)
			if token == "??" {
				l := e.memo.route(left)
				e.walk(right, guard(right, &l))
			} else {
				e.walk(right, guard(right, nil))
			}
			return
		}
	case "statement_block", "program":
		// A statement after one that may leave the block runs under a
		// condition too.
		for _, c := range n.Children {
			e.walk(c, guards)
			if c.Kind == "if_statement" && effectLeaves(c) {
				guards = guard(c, nil)
			}
		}
		return
	}
	for _, c := range n.Children {
		e.walk(c, guards)
	}
}

// effectWrites reports an assignment to a name in a body.
func effectWrites(n *parse.Node, name string) bool {
	left := n.Fields["left"]
	if n.Kind == "update_expression" {
		left = n.Fields["argument"]
	}
	if left != nil && left.Kind == "identifier" && left.Text == name && (n.Kind == "assignment_expression" || n.Kind == "augmented_assignment_expression" || n.Kind == "update_expression") {
		return true
	}
	for _, c := range n.Children {
		if effectWrites(c, name) {
			return true
		}
	}
	return false
}

// effectLeaves reports a return or throw in a statement, outside the
// functions in it.
func effectLeaves(n *parse.Node) bool {
	switch n.Kind {
	case "return_statement", "throw_statement":
		return true
	case "arrow_function", "function_expression", "generator_function", "function_declaration", "generator_function_declaration", "method_definition":
		return false
	}
	for _, c := range n.Children {
		if effectLeaves(c) {
			return true
		}
	}
	return false
}

// effectReturns lists the values a function body returns; nil when it may
// end without a return.
func effectReturns(body *parse.Node) []*parse.Node {
	if body == nil {
		return nil
	}
	if body.Kind != "statement_block" {
		return []*parse.Node{body}
	}
	var last *parse.Node
	for _, c := range body.Children {
		if c.Kind != "comment" {
			last = c
		}
	}
	if last == nil || last.Kind != "return_statement" {
		return nil
	}
	var out []*parse.Node
	complete := true
	var collect func(*parse.Node)
	collect = func(n *parse.Node) {
		switch n.Kind {
		case "arrow_function", "function_expression", "generator_function", "function_declaration", "generator_function_declaration", "method_definition", "class_declaration", "class":
			return
		case "return_statement":
			for _, c := range n.Children {
				if c.Kind != "comment" {
					out = append(out, c)
					return
				}
			}
			complete = false
			return
		}
		for _, c := range n.Children {
			collect(c)
		}
	}
	collect(body)
	if !complete {
		return nil
	}
	return out
}

// leastKeys is how many keys of a constant object are a text or computed for
// it to be kept as a possible table.
const leastKeys = 3

// keyedObjects reads the constant objects of a module that may be a table of
// procedures or routes (ADR 0154).
func keyedObjects(m *exprMemo, root *parse.Node) map[string][]facts.EffectEntry {
	var out map[string][]facts.EffectEntry
	for _, s := range root.Children {
		if s.Kind == "export_statement" && s.Fields["declaration"] != nil {
			s = s.Fields["declaration"]
		}
		if s.Kind != "lexical_declaration" || !hasToken(s, "const") {
			continue
		}
		for _, d := range s.Children {
			v := peelExpression(d.Fields["value"])
			if d.Kind != "variable_declarator" || v == nil || v.Kind != "object" {
				continue
			}
			keys, spreads := 0, 0
			for _, c := range v.Children {
				if k := c.Fields["key"]; c.Kind == "pair" && k != nil && (k.Kind == "string" || k.Kind == "computed_property_name") {
					keys++
				} else if c.Kind == "spread_element" {
					spreads++
				}
			}
			// A small part may be spread into the table.
			if keys < leastKeys && !(keys > 0 && len(v.Children) == keys) && spreads == 0 {
				continue
			}
			e := effectScoped{memo: m, out: &facts.EffectSyntax{Objects: map[int][]facts.EffectEntry{}}, keep: true}
			e.object(v)
			if entries := e.out.Objects[int(v.Start)]; len(entries) > 0 {
				if out == nil {
					out = map[string][]facts.EffectEntry{}
				}
				out[text(d.Fields["name"])] = entries
			}
		}
	}
	return out
}

// object records the entries of an object literal that may hold handlers.
func (e *effectScoped) object(n *parse.Node) {
	var entries []facts.EffectEntry
	useful := e.keep
	for _, c := range n.Children {
		entry := facts.EffectEntry{}
		s := span(c)
		entry.Line, entry.Column, entry.EndLine, entry.EndColumn = s.StartLine, s.StartColumn, s.EndLine, s.EndColumn
		switch c.Kind {
		case "comment":
			continue
		case "spread_element":
			entry.Spread = true
			if v := substitutionValue(c); v != nil {
				entry.Value = e.memo.route(v)
			}
		case "shorthand_property_identifier":
			entry.Key, useful = c.Text, true
			entry.Value = facts.RouteExpr{Kind: "identifier", Name: c.Text, Text: c.Text, Offset: int(c.Start)}
		case "method_definition":
			entry.Value = facts.RouteExpr{Kind: "method_definition", Offset: int(c.Start)}
			e.key(&entry, c.Fields["name"])
			useful = true
		case "pair":
			v := c.Fields["value"]
			e.key(&entry, c.Fields["key"])
			entry.Value = e.memo.route(v)
			if e.keep {
				// A table: what the value is, without a type beside it.
				entry.Value = e.memo.route(peelExpression(v))
			}
			switch peeled := peelExpression(v); {
			case entry.Computed != nil:
				useful = true
			case peeled != nil:
				switch peeled.Kind {
				case "arrow_function", "function_expression", "generator_function", "identifier", "member_expression", "call_expression":
					useful = true
				}
			}
		default:
			// A form this list does not know may set any key.
			entry.Spread = true
		}
		entries = append(entries, entry)
	}
	if useful {
		e.out.Objects[int(n.Start)] = entries
	}
}

// key reads the key of a pair or method.
func (e *effectScoped) key(entry *facts.EffectEntry, k *parse.Node) {
	switch {
	case k == nil:
		entry.Spread = true
	case k.Kind == "property_identifier" || k.Kind == "identifier" || k.Kind == "number":
		entry.Key = k.Text
	case k.Kind == "string":
		if s, ok := jsString(k.Text); ok {
			entry.Key = s
		} else {
			entry.Spread = true
		}
	case k.Kind == "computed_property_name" && len(k.Children) == 1:
		v := e.memo.route(k.Children[0])
		entry.Computed = &v
	default:
		entry.Spread = true
	}
}

func effectTypes(n *parse.Node, depth int) []facts.EffectType {
	var out []facts.EffectType
	for _, a := range n.Children {
		if a.Kind != "comment" {
			out = append(out, effectType(a, depth+1))
		}
	}
	return out
}

// effectType reads a type expression in the forms of facts.EffectType.
func effectType(n *parse.Node, depth int) facts.EffectType {
	if n == nil || depth > 8 {
		return facts.EffectType{}
	}
	switch n.Kind {
	case "type_annotation", "parenthesized_type", "readonly_type":
		if len(n.Children) == 1 {
			return effectType(n.Children[0], depth+1)
		}
	case "type_query":
		if len(n.Children) == 1 {
			return facts.EffectType{Typeof: strings.Join(trpcChain(n.Children[0]), ".")}
		}
	case "type_identifier", "identifier":
		return facts.EffectType{Name: n.Text}
	case "nested_type_identifier":
		return facts.EffectType{Name: compact(n.Text)}
	case "generic_type":
		out := effectType(n.Fields["name"], depth+1)
		if out.Name == "" || n.Fields["type_arguments"] == nil {
			return facts.EffectType{}
		}
		out.Args = effectTypes(n.Fields["type_arguments"], depth)
		return out
	case "infer_type":
		for _, c := range n.Children {
			if c.Kind == "type_identifier" {
				return facts.EffectType{Infer: c.Text}
			}
		}
	case "conditional_type":
		parts := []facts.EffectType{effectType(n.Fields["left"], depth+1), effectType(n.Fields["right"], depth+1), effectType(n.Fields["consequence"], depth+1)}
		if otherwise := n.Fields["alternative"]; otherwise == nil || otherwise.Text != "never" {
			return facts.EffectType{}
		}
		return facts.EffectType{Conditional: parts}
	case "function_type":
		out := facts.EffectType{Function: true}
		if p := n.Fields["parameters"]; p != nil {
			for _, item := range p.Children {
				if item.Kind == "required_parameter" || item.Kind == "optional_parameter" {
					out.Params = append(out.Params, effectType(item.Fields["type"], depth+1))
				}
			}
		}
		return out
	case "object_type":
		if props := effectProps(n, depth); len(props) > 0 {
			return facts.EffectType{Props: props}
		}
	}
	return facts.EffectType{}
}

// effectProps reads the properties of an interface body or object type that
// name a client, a group or an RPC.
func effectProps(body *parse.Node, depth int) map[string]facts.EffectType {
	props := map[string]facts.EffectType{}
	for _, c := range body.Children {
		name, annotation := c.Fields["name"], c.Fields["type"]
		if c.Kind != "property_signature" || name == nil || annotation == nil || name.Kind != "property_identifier" || !effectRelevant.MatchString(c.Text) {
			continue
		}
		if t := effectType(annotation, depth+1); t.Known() {
			props[name.Text] = t
		}
	}
	return props
}
