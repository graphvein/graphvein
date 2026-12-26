package typescript

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// cacheURLSyntax caches the bounded URL syntax of a file. writes and sites
// are the file's parameter-write classification (T082, parameterWriteSites):
// helper parameters get their Written flags from writes, and row QM-1 reads
// the write sites of `let` bindings.
func cacheURLSyntax(m *exprMemo, root *parse.Node, r *facts.RouteFacts, out *Facts, writes map[pwKey]*paramWrites, sites []pwSite) {
	r.URLScopes = []facts.RouteScope{{Parent: -1, Bindings: map[string]facts.RouteBinding{}}}
	for name, b := range r.Scopes[0].Bindings {
		if b.Module != "" {
			r.URLScopes[0].Bindings[name] = b
		}
	}
	// Every call of a chain (db.select().from(t)) starts at the same byte,
	// so per-call maps are keyed by the call's whole span: start byte and
	// end position (T018h Revision 4).
	callScopes := map[callKey]int{}
	urlScopes := map[int]int{}
	hasURL := false
	type mutation = scopedName
	var mutations []mutation
	// escapes are the references row CP-1 does not admit (and the
	// exported declarations): each marks the binding it resolves to
	// Escaped. stack holds the ancestors of the node being walked.
	escapes := map[mutation]bool{}
	// leaks are the escapes that are no export form (row CP-11): only
	// they mark a binding Leaked, which the URL evaluator reads.
	leaks := map[mutation]bool{}
	// contentEscapes are the escapes that are no property value of a
	// direct fetch's inline init object (rows FI-11, FI-13): only they
	// mark a binding ContentEscaped. initValues are those property values,
	// escapes of content only when the fetch name is bound at the call.
	contentEscapes := map[mutation]bool{}
	// bodyMutators are the escapes that are a statement `O.append(x, y)`,
	// `O.set(x, y)` or `O.delete(x)` (row FI-17): they mark a binding
	// BodyMutated instead of ContentEscaped.
	bodyMutators := map[mutation]bool{}
	// bodyBlobs are the Blob and File constructors of three-argument
	// mutator statements (row FI-17, BodyBlobs). heldBodies are the
	// references that are the `body` property value of a const init
	// object's initializer (row FI-18): once every reference is known,
	// each marks its binding InitBody when the init object has no
	// reference but direct fetch init arguments, else ContentEscaped.
	// otherUses are the references that are no such init argument.
	bodyBlobs := map[mutation][]string{}
	type heldBody struct {
		at, holder mutation
	}
	var heldBodies []heldBody
	otherUses := map[mutation]bool{}
	// aliasUses are the member read chains and spread sources row CP-9
	// reads as an alias of a member path (aliasUse); dynamicCode are the
	// references to an unbound eval or Function (by name, or as a member
	// of the global object named by the mutation), and withStatement
	// marks a with statement: either marks the whole file (row CP-10).
	var aliasUses []aliasUse
	// unsafeImports are the references of row CP-8 (T094) that mark an
	// import binding member-written; timers are row CP-10's timer calls
	// whose first argument may be a code string.
	var unsafeImports []unsafeImport
	var timers []timerCall
	// executors are the function arguments of `new Promise(...)` with the
	// scope of the new expression; resolvers their first two parameters,
	// the resolving functions (row CP-10's timer check).
	executors := map[*parse.Node]int{}
	// builderMembers are the arrow function members of a `const` bound to
	// a plain object literal (row UB-2): each arrow's helper is stored on
	// that binding under its key.
	builderMembers := map[*parse.Node]builderMember{}
	var resolvers []resolverParam
	var dynamicCode []mutation
	withStatement := false
	// viaFetch are the second arguments of a call of the global fetch
	// name: admitted only when that name is unbound at the call.
	type fetchArgument struct {
		at       mutation
		receiver string
	}
	var viaFetch []fetchArgument
	var initValues []fetchArgument
	// aliases are parameters whose default is a plain identifier; frames
	// record which functions read `arguments` (an alias of every
	// parameter), open the frames enclosing the node being walked.
	type parameterAlias struct {
		source, parameter mutation
		frame             int
	}
	var aliases []parameterAlias
	var frames []bool
	var open []int
	var stack []*parse.Node
	// references are the identifier references the walk visits with their
	// scope, for the URL-object reference check (row CP-4).
	var references []urlReference
	// lets are the single-declarator `let` statements of blocks, for row
	// QM-1 (cacheIncrementalLets).
	var lets []letDeclaration
	// builtRefs are the classified references of rows DO-2 to DO-4 and
	// builtDecls the function-local `const` object declarations they may
	// build (markBuiltObjects).
	var builtRefs []builtRef
	builtDecls := map[scopedName]*parse.Node{}
	// nodeScope records the URL scope of each name node the walk visits
	// and forOuter the scope enclosing each for-in/of statement, to
	// resolve the write sites of reassigned helpers.
	nodeScope := map[*parse.Node]int{}
	forOuter := map[*parse.Node]int{}
	// classScopes and functionScopes are the URL scopes a class declaration
	// stands in and a function's parameters are bound in (cacheClasses).
	classScopes := map[*parse.Node]int{}
	functionScopes := map[*parse.Node]int{}
	// newSites are the constructions with the URL scope they stand in.
	type newSite struct {
		node  *parse.Node
		scope int
	}
	newSites := map[int]newSite{}
	// elementScopes are the URL scopes the JSX elements stand in, by offset.
	elementScopes := map[int]int{}
	newScope := func(parent int, function bool) int {
		r.URLScopes = append(r.URLScopes, facts.RouteScope{Parent: parent, Function: function, Bindings: map[string]facts.RouteBinding{}})
		return len(r.URLScopes) - 1
	}
	var rootName func(*parse.Node) string
	rootName = func(n *parse.Node) string {
		if n == nil {
			return ""
		}
		if n.Kind == "identifier" {
			return n.Text
		}
		if n.Kind == "parenthesized_expression" || n.Kind == "as_expression" || n.Kind == "satisfies_expression" || n.Kind == "non_null_expression" || n.Kind == "type_assertion" {
			for _, c := range n.Children {
				if !strings.Contains(c.Kind, "type") && c.Kind != "comment" {
					return rootName(c)
				}
			}
		}
		if n.Kind == "member_expression" || n.Kind == "subscript_expression" {
			return rootName(n.Fields["object"])
		}
		return ""
	}
	var walk func(*parse.Node, int, string, bool, bool)
	// patternValues walks the expressions a destructuring pattern
	// evaluates (defaults and computed keys), not the names it binds.
	var patternValues func(*parse.Node, int)
	patternValues = func(p *parse.Node, scope int) {
		if p == nil {
			return
		}
		switch p.Kind {
		case "assignment_pattern", "object_assignment_pattern":
			patternValues(p.Fields["left"], scope)
			walk(p.Fields["right"], scope, "", false, false)
			return
		case "pair_pattern":
			if key := p.Fields["key"]; key != nil && key.Kind == "computed_property_name" {
				walk(key, scope, "", false, false)
			}
			patternValues(p.Fields["value"], scope)
			return
		}
		if strings.Contains(p.Kind, "type") {
			return
		}
		for _, c := range p.Children {
			patternValues(c, scope)
		}
	}
	walk = func(n *parse.Node, scope int, boundName string, constant, single bool) {
		if n == nil {
			return
		}
		stack = append(stack, n)
		defer func() { stack = stack[:len(stack)-1] }()
		if n.Kind == "identifier" && n.Text == "arguments" {
			for _, f := range open {
				frames[f] = true
			}
		}
		if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier" || n.Kind == "shorthand_property_identifier_pattern" {
			nodeScope[n] = scope
		}
		if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier" {
			references = append(references, urlReference{n, scope})
			// Rows DO-2 to DO-4: the role of each reference of a built
			// init object (markBuiltObjects).
			ref := builtReference(stack, m, scope)
			ref.at = mutation{scope, n.Text}
			builtRefs = append(builtRefs, ref)
			safe, receiver := fetchSafeReference(stack)
			if !safe {
				escapes[mutation{scope, n.Text}] = true
				if receiver, ok := fetchInitValue(stack); ok {
					initValues = append(initValues, fetchArgument{mutation{scope, n.Text}, receiver})
				} else if ok, blob := bodyMutatorStatement(stack); ok {
					bodyMutators[mutation{scope, n.Text}] = true
					if blob != "" && !slices.Contains(bodyBlobs[mutation{scope, n.Text}], blob) {
						bodyBlobs[mutation{scope, n.Text}] = append(bodyBlobs[mutation{scope, n.Text}], blob)
					}
				} else if holder, ok := initObjectBody(stack); ok {
					heldBodies = append(heldBodies, heldBody{mutation{scope, n.Text}, mutation{scope, holder}})
				} else {
					contentEscapes[mutation{scope, n.Text}] = true
				}
				if !exportReference(stack) {
					leaks[mutation{scope, n.Text}] = true
					if path, ok := receiverPath(stack); ok {
						// Row CP-8: the receiver of a member call O.k.m(...)
						// is an alias of the object at O.k.
						aliasUses = append(aliasUses, aliasUse{at: mutation{scope, n.Text}, path: path, importOnly: true})
					} else if call := callKind(stack); call != "direct" {
						unsafeImports = append(unsafeImports, unsafeImport{mutation{scope, n.Text}, call == "member", memberCallName(stack)})
					}
				}
			} else if receiver != "" {
				viaFetch = append(viaFetch, fetchArgument{mutation{scope, n.Text}, receiver})
			}
			if !safe || receiver == "" {
				otherUses[mutation{scope, n.Text}] = true
			}
			if safe {
				if use, ok := memberAlias(stack); ok {
					use.at = mutation{scope, n.Text}
					aliasUses = append(aliasUses, use)
				}
			}
			if (n.Text == "eval" || n.Text == "Function") && n.Kind == "identifier" && dynamicCodeReference(stack) {
				dynamicCode = append(dynamicCode, mutation{scope, n.Text})
			}
		}
		if global := globalDynamicCode(n); global != "" {
			dynamicCode = append(dynamicCode, mutation{scope, global})
		}
		if n.Kind == "with_statement" {
			withStatement = true
		}
		if n.Kind == "member_expression" && text(n.Fields["property"]) == "href" {
			urlScopes[int(n.Start)] = scope
		}
		if n.Kind == "new_expression" && text(n.Fields["constructor"]) == "Promise" {
			if args := n.Fields["arguments"]; args != nil {
				for _, c := range args.Children {
					if c.Kind == "comment" {
						continue
					}
					if f := unwrapTransparent(c); f != nil && (f.Kind == "arrow_function" || f.Kind == "function_expression") {
						executors[f] = scope
					}
					break
				}
			}
		}
		if n.Kind == "new_expression" && text(n.Fields["constructor"]) == "URL" {
			hasURL = true
		}
		if n.Kind == "new_expression" {
			newSites[int(n.Start)] = newSite{n, scope}
		}
		if n.Kind == "jsx_opening_element" || n.Kind == "jsx_self_closing_element" {
			elementScopes[int(n.Start)] = scope
		}
		switch n.Kind {
		case "import_statement":
			return
		case "lexical_declaration", "variable_declaration":
			isConst := false
			count := 0
			for _, t := range n.Tokens {
				isConst = isConst || t == "const"
			}
			for _, c := range n.Children {
				if c.Kind == "variable_declarator" {
					count++
				}
			}
			if len(stack) > 1 && stack[len(stack)-2].Kind == "export_statement" {
				// An importing module may write an exported binding
				// (row CP-1).
				for _, c := range n.Children {
					if name := c.Fields["name"]; c.Kind == "variable_declarator" && name != nil && name.Kind == "identifier" {
						escapes[mutation{scope, name.Text}] = true
						contentEscapes[mutation{scope, name.Text}] = true
					}
				}
			}
			if n.Kind == "lexical_declaration" && count == 1 && hasToken(n, "let") && len(stack) > 1 && stack[len(stack)-2].Kind == "statement_block" {
				for _, c := range n.Children {
					if c.Kind == "variable_declarator" {
						lets = append(lets, letDeclaration{declarator: c, block: stack[len(stack)-2], scope: scope})
					}
				}
			}
			for _, c := range n.Children {
				walk(c, scope, "", isConst, count == 1)
			}
			return
		case "variable_declarator":
			name := n.Fields["name"]
			v := n.Fields["value"]
			if name != nil && (name.Kind == "identifier" || name.Kind == "undefined") {
				r.URLScopes[scope].Bindings[name.Text] = facts.RouteBinding{Evaluation: &facts.URLBinding{Value: m.url(v), Constant: constant, Single: single, Offset: int(n.Start)}}
				if constant && single && name.Kind == "identifier" {
					if f := enclosingFunction(stack); f != nil {
						builtDecls[scopedName{scope, name.Text}] = f
					}
				}
				if constant {
					for arrow, key := range plainObjectArrows(v) {
						builderMembers[arrow] = builderMember{scope: scope, name: name.Text, key: key, owner: variableIdentity(out, n)}
					}
				}
				if v != nil && (v.Kind == "arrow_function" || v.Kind == "function_expression") {
					walk(v, scope, name.Text, constant, single)
				} else {
					walk(v, scope, "", false, false)
				}
			} else {
				var shadow func(*parse.Node)
				shadow = func(v *parse.Node) {
					if v == nil {
						return
					}
					if v.Kind == "identifier" || v.Kind == "undefined" || v.Kind == "shorthand_property_identifier_pattern" {
						r.URLScopes[scope].Bindings[v.Text] = facts.RouteBinding{}
						return
					}
					if !strings.Contains(v.Kind, "type") && v.Kind != "property_identifier" {
						for _, c := range v.Children {
							shadow(c)
						}
					}
				}
				shadow(name)
				if elements, ok := patternElements(name); ok && constant && single && v != nil {
					// Row DO-1: the property each shorthand name reads.
					source := m.url(v)
					for _, e := range elements {
						p := &facts.PatternProperty{Source: source, Key: e.name}
						if e.def != nil {
							d := m.url(e.def)
							p.Default = &d
						}
						r.URLScopes[scope].Bindings[e.name] = facts.RouteBinding{Pattern: p}
					}
				} else if constant && single && v != nil {
					for name, e := range patternEntries(m, name, v) {
						r.URLScopes[scope].Bindings[name] = facts.RouteBinding{Entry: e}
					}
				}
				patternValues(name, scope)
				walk(v, scope, "", false, false)
			}
			return
		case "function_declaration", "generator_function_declaration", "function_expression", "arrow_function", "method_definition":
			child := newScope(scope, true)
			functionScopes[n] = child
			name := boundName
			if name == "" {
				name = text(n.Fields["name"])
			}
			identity := ""
			for _, v := range out.Nodes {
				if v.Span != nil && v.Span.StartLine <= span(n).StartLine && v.Span.EndLine == span(n).EndLine && v.Span.EndColumn == span(n).EndColumn && (v.Kind == "function" || v.Kind == "method") {
					identity = v.Identity
					break
				}
			}
			p := n.Fields["parameters"]
			if p == nil {
				p = n.Fields["parameter"]
			}
			var helper *facts.URLHelper
			var parameters []facts.ClientParameter
			// positional is row UB-3's parameter list (destructured stays
			// false when a parameter is no plain name or simple pattern).
			var positional []facts.URLPatternParameter
			destructured, patterned := true, false
			rest := ""
			member, isMember := builderMembers[n]
			if isMember && name == "" {
				// Row UB-2: the helper of an object member, keyed by the
				// evaluator (no node carries it).
				identity = "builder"
			}
			eligible := identity != "" && n.Kind != "generator_function_declaration" && n.Kind != "method_definition"
			for _, t := range n.Tokens {
				if t == "async" || t == "*" {
					eligible = false
				}
			}
			if p != nil {
				items := p.Children
				if p.Kind == "identifier" {
					items = []*parse.Node{p}
				}
				for i, item := range items {
					if item.Kind == "comment" {
						continue
					}
					if name := restParameter(item); name != "" && i == len(items)-1 && !writtenParameter(writes[pwKey{n.Start, n.Kind}], name) {
						// Row SJ-1: the arguments after the others, as a list.
						rest, destructured = name, false
						r.URLScopes[child].Bindings[name] = facts.RouteBinding{}
						continue
					}
					pn := item.Fields["pattern"]
					if pn == nil {
						pn = item.Fields["name"]
					}
					if item.Kind == "identifier" {
						pn = item
					}
					if pn == nil || pn.Kind != "identifier" && pn.Kind != "undefined" {
						if properties, ok := builderObjectPattern(item, pn, m); ok {
							positional = append(positional, facts.URLPatternParameter{Properties: properties})
							patterned = true
						} else {
							destructured = false
						}
						eligible = false
						// Row CP-7: every name a parameter pattern declares
						// (destructuring, a JavaScript default's left side, a
						// rest parameter) is an opaque binding that shadows
						// outer names.
						pattern := pn
						if pattern == nil {
							pattern = item
						}
						bindPatternNames(r.URLScopes[child].Bindings, pattern)
						continue
					}
					if outer, ok := executors[n]; ok && len(parameters) < 2 && item.Fields["value"] == nil && !writtenParameter(writes[pwKey{n.Start, n.Kind}], pn.Text) {
						resolvers = append(resolvers, resolverParam{at: scopedName{child, pn.Text}, promise: outer})
					}
					parameters = append(parameters, facts.ClientParameter{Name: pn.Text, Default: m.url(item.Fields["value"])})
					positional = append(positional, facts.URLPatternParameter{Name: pn.Text})
					destructured = destructured && item.Fields["value"] == nil
					r.URLScopes[child].Bindings[pn.Text] = facts.RouteBinding{Value: facts.RouteExpr{Kind: "parameter"}}
				}
				// Default values and destructuring defaults are references
				// too (row CP-1), evaluated in the function's scope. A
				// default that is a plain identifier O makes the parameter
				// an alias of O: O escapes only when the parameter does.
				for _, item := range items {
					if item.Kind == "comment" || item.Kind == "identifier" {
						continue
					}
					name, value := item.Fields["pattern"], item.Fields["value"]
					if item.Kind == "assignment_pattern" {
						name, value = item.Fields["left"], item.Fields["right"]
					}
					if source := unwrapTransparent(value); source != nil && source.Kind == "identifier" && name != nil && name.Kind == "identifier" {
						aliases = append(aliases, parameterAlias{source: mutation{child, source.Text}, parameter: mutation{child, name.Text}, frame: len(frames)})
					} else if value != nil {
						walk(value, child, "", false, false)
					}
					if name != nil && name.Kind != "identifier" {
						patternValues(name, child)
					}
				}
			}
			frames = append(frames, false)
			frame := len(frames) - 1
			open = append(open, frame)
			defer func() { open = open[:len(open)-1] }()
			body := n.Fields["body"]
			statements := m.urlStatements(body)
			if body != nil && body.Kind != "statement_block" {
				statements = []facts.URLStatement{{Kind: "return_statement", Expression: m.url(body), Span: span(body)}}
			}
			eligible = eligible && eligibleURLStatements(statements)
			if isMember && name == "" {
				if b, _, found := urlBinding(r, member.scope, member.name); found && b.Evaluation != nil {
					markWritten(parameters, writes[pwKey{n.Start, n.Kind}])
					h := &facts.URLHelper{Owner: member.owner, Scope: child, Eligible: eligible, Parameters: parameters, Rest: rest, Body: statements}
					if !eligible {
						h.Body = nil
					}
					if b.Evaluation.Builders == nil {
						b.Evaluation.Builders = map[string]*facts.URLHelper{}
					}
					b.Evaluation.Builders[member.key] = h
				}
			}
			if name != "" && n.Kind != "method_definition" {
				old := r.URLScopes[scope].Bindings[name]
				if old.Evaluation == nil {
					old.Evaluation = &facts.URLBinding{Constant: true, Single: true, Offset: int(n.Start)}
				}
				if old.Evaluation.Helper != nil || boundName == "" && old.Evaluation.Offset != int(n.Start) {
					// A redeclaration of the name in the same scope (a
					// second function, or a `var` of the name) may replace
					// the function a call runs.
					old.Evaluation.Mutated = true
				}
				// Rows PW-1..PW-10 (T082): the helper's own parameter
				// write flags, which row QM-2 reads.
				markWritten(parameters, writes[pwKey{n.Start, n.Kind}])
				old.Evaluation.Helper = &facts.URLHelper{Identity: identity, Scope: child, Eligible: eligible, BoundConst: boundName != "", Parameters: parameters, Rest: rest, Body: statements}
				helper = old.Evaluation.Helper
				if destructured && patterned && identity != "" && n.Kind != "generator_function_declaration" && n.Kind != "method_definition" && !slices.Contains(n.Tokens, "async") && !slices.Contains(n.Tokens, "*") && eligibleURLStatements(statements) && !patternWritten(positional, writes[pwKey{n.Start, n.Kind}]) && (boundName == "" || constant) {
					// Row UB-3: plain names and simple object patterns.
					helper.Destructuring = &facts.URLDestructuring{Parameters: positional, Body: statements}
				}
				old.Value = orvalTransportSyntax(n, identity, parameters, r, out)
				old.Evaluation.Value = facts.RouteExpr{}
				if !eligible {
					old.Evaluation.Helper.Body = nil
				}
				if boundName != "" && !constant {
					old.Evaluation.Helper.Eligible = false
				}
				r.URLScopes[scope].Bindings[name] = old
			}
			walk(body, child, "", false, false)
			if helper != nil && identity != "" && (boundName == "" || constant) {
				// Row QM-2 reads the call scopes of the body's calls.
				helper.Query = queryHelperProof(n, callScopes)
			}
			return
		case "statement_block":
			scope = newScope(scope, false)
		case "for_in_statement":
			forOuter[n] = scope
			scope = newScope(scope, false)
			if left := n.Fields["left"]; left != nil {
				if left.Kind == "identifier" {
					r.URLScopes[scope].Bindings[left.Text] = facts.RouteBinding{}
				} else {
					// Row CP-7: a head pattern's names.
					bindPatternNames(r.URLScopes[scope].Bindings, left)
				}
			}
		case "for_statement", "switch_body":
			scope = newScope(scope, false)
		case "catch_clause":
			scope = newScope(scope, false)
			if p := n.Fields["parameter"]; p != nil && p.Kind == "identifier" {
				r.URLScopes[scope].Bindings[p.Text] = facts.RouteBinding{}
			} else if p != nil {
				// Row CP-7: a catch pattern's names.
				bindPatternNames(r.URLScopes[scope].Bindings, p)
			}
		case "class_declaration", "abstract_class_declaration", "enum_declaration":
			classScopes[n] = scope
			if name := text(n.Fields["name"]); name != "" {
				r.URLScopes[scope].Bindings[name] = facts.RouteBinding{}
			}
		case "call_expression":
			callScopes[keyOfCall(n)] = scope
			if t, ok := timerCallOf(n, scope); ok {
				timers = append(timers, t)
			}
			callee := n.Fields["function"]
			if callee != nil {
				s := strings.ReplaceAll(callee.Text, " ", "")
				if s == "Object.assign" || s == "Object.defineProperty" || s == "Object.defineProperties" || s == "Object.setPrototypeOf" {
					if args := n.Fields["arguments"]; args != nil && len(args.Children) > 0 {
						mutations = append(mutations, mutation{scope, rootName(args.Children[0])})
					}
				}
			}
		case "assignment_expression", "augmented_assignment_expression", "update_expression":
			left := n.Fields["left"]
			if left == nil {
				left = n.Fields["argument"]
			}
			if left != nil && (left.Kind == "member_expression" || left.Kind == "subscript_expression") {
				mutations = append(mutations, mutation{scope, rootName(left)})
			}
		case "unary_expression":
			if strings.HasPrefix(n.Text, "delete") {
				mutations = append(mutations, mutation{scope, rootName(n.Fields["argument"])})
			}
		}
		for _, c := range n.Children {
			walk(c, scope, "", false, false)
		}
	}
	walk(root, 0, "", false, false)
	cacheIncrementalLets(r, lets, sites)
	markBuiltObjects(r, builtRefs, builtDecls)
	cacheDocumentBases(root, r, sites)
	cacheClasses(m, root, r, classScopes, functionScopes)
	markReassignedHelpers(r, sites, nodeScope, forOuter)
	for _, f := range viaFetch {
		if _, _, bound := urlBinding(r, f.at.scope, f.receiver); bound {
			escapes[f.at] = true
			leaks[f.at] = true
			contentEscapes[f.at] = true
		}
	}
	for _, f := range initValues {
		if _, _, bound := urlBinding(r, f.at.scope, f.receiver); bound {
			contentEscapes[f.at] = true
		}
	}
	// A parameter alias escapes when a reference resolving to the
	// parameter escapes or its function reads `arguments`; then its
	// source does. Aliases of aliases are followed to a fixed point.
	resolve := func(m mutation) (int, bool) {
		_, at, ok := urlBinding(r, m.scope, m.name)
		return at, ok
	}
	escapedAt := map[mutation]bool{}
	for m := range escapes {
		if at, ok := resolve(m); ok {
			escapedAt[mutation{at, m.name}] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, a := range aliases {
			at, ok := resolve(a.parameter)
			if !ok || !(escapedAt[mutation{at, a.parameter.name}] || frames[a.frame]) || escapes[a.source] {
				continue
			}
			escapes[a.source] = true
			leaks[a.source] = true
			contentEscapes[a.source] = true
			if at, ok := resolve(a.source); ok {
				escapedAt[mutation{at, a.source.name}] = true
			}
			changed = true
		}
	}
	// Row FI-18: a body held by a const init object is read only by the
	// Request constructor when the init object has no reference but the
	// init argument of a direct fetch whose name is unbound at the call
	// (a bound fetch name marks the argument escaped above).
	usedAt := map[mutation]bool{}
	for m := range otherUses {
		if at, ok := resolve(m); ok {
			usedAt[mutation{at, m.name}] = true
		}
	}
	for m := range escapes {
		if at, ok := resolve(m); ok {
			usedAt[mutation{at, m.name}] = true
		}
	}
	initBodies := map[mutation]bool{}
	for _, h := range heldBodies {
		b, at, ok := urlBinding(r, h.holder.scope, h.holder.name)
		v := b.Evaluation
		if !ok || usedAt[mutation{at, h.holder.name}] || v == nil || !v.Constant || !v.Single || v.Value.Kind != "object" {
			contentEscapes[h.at] = true
			continue
		}
		initBodies[h.at] = true
	}
	for m := range escapes {
		for at := m.scope; at >= 0; at = r.URLScopes[at].Parent {
			if b, ok := r.URLScopes[at].Bindings[m.name]; ok {
				if b.Evaluation != nil {
					b.Evaluation.Escaped = true
					b.Evaluation.Leaked = b.Evaluation.Leaked || leaks[m]
					b.Evaluation.ContentEscaped = b.Evaluation.ContentEscaped || contentEscapes[m]
					b.Evaluation.BodyMutated = b.Evaluation.BodyMutated || bodyMutators[m]
					b.Evaluation.InitBody = b.Evaluation.InitBody || initBodies[m]
					for _, blob := range bodyBlobs[m] {
						if !slices.Contains(b.Evaluation.BodyBlobs, blob) {
							b.Evaluation.BodyBlobs = append(b.Evaluation.BodyBlobs, blob)
							slices.Sort(b.Evaluation.BodyBlobs)
						}
					}
				}
				break
			}
		}
	}
	markAliases(r, aliasUses, escapedAt, resolve)
	markUnsafeImports(r, unsafeImports)
	for _, m := range mutations {
		for at := m.scope; at >= 0; at = r.URLScopes[at].Parent {
			if b, ok := r.URLScopes[at].Bindings[m.name]; ok {
				if at == 0 && b.Evaluation != nil {
					b.Evaluation.Mutated = true
				}
				if at == 0 && b.Module != "" && !b.MemberWritten {
					// Row CP-8: this module writes a member of an imported
					// binding; link time marks the exporting binding.
					urlObjectTag("CP-8")
					b.MemberWritten = true
					r.URLScopes[at].Bindings[m.name] = b
				}
				break
			}
		}
	}
	if withStatement || unboundAny(r, dynamicCode) || codeStringTimer(r, timers, resolvers) {
		markDynamicCode(r)
	}
	for i := range r.Clients {
		c := &r.Clients[i]
		c.URLScope = callScopes[callKey{c.Expression.Offset, c.Span.EndLine, c.Span.EndColumn}]
	}
	for i := range r.News {
		c := &r.News[i]
		if at, ok := newSites[c.Expression.Offset]; ok {
			c.Expression, c.URLScope = m.url(at.node), at.scope
		}
	}
	for i := range r.Elements {
		c := &r.Elements[i]
		c.URLScope = elementScopes[c.Expression.Offset]
	}
	cachePageKeys(m, root, r, functionScopes, func(n *parse.Node) int { return nodeScope[n] })
	// Client-only expressions carry richer values; routes retain their old syntax.
	byOffset := map[callKey]*parse.Node{}
	var calls func(*parse.Node)
	calls = func(n *parse.Node) {
		if n == nil {
			return
		}
		if n.Kind == "call_expression" {
			byOffset[keyOfCall(n)] = n
		}
		for _, c := range n.Children {
			calls(c)
		}
	}
	calls(root)
	for i := range r.Clients {
		c := &r.Clients[i]
		if n := byOffset[callKey{c.Expression.Offset, c.Span.EndLine, c.Span.EndColumn}]; n != nil {
			e := m.url(n)
			e.Object = c.Expression.Object
			c.Expression = e
		}
	}
	if hasURL {
		// URL object uses are keyed by start byte: a chain's start keeps
		// its innermost call's scope, as before.
		innermost := map[int]callKey{}
		for k := range callScopes {
			if prev, ok := innermost[k.start]; !ok || k.endLine < prev.endLine || k.endLine == prev.endLine && k.endColumn < prev.endColumn {
				innermost[k.start] = k
			}
		}
		for start, k := range innermost {
			urlScopes[start] = callScopes[k]
		}
		referenceScopes := make(map[*parse.Node]int, len(references))
		for _, ref := range references {
			referenceScopes[ref.node] = ref.scope
		}
		cacheURLObjects(root, r, urlScopes, referenceScopes)
	}
	compact := m.compactor()
	for _, scope := range r.URLScopes {
		for name, b := range scope.Bindings {
			if p := b.Pattern; p != nil {
				copied := *p
				copied.Source = compact(p.Source)
				if p.Default != nil {
					d := compact(*p.Default)
					copied.Default = &d
				}
				b.Pattern = &copied
				scope.Bindings[name] = b
			}
			if e := b.Entry; e != nil {
				copied := *e
				copied.Source = compact(e.Source)
				if e.Default != nil {
					d := compact(*e.Default)
					copied.Default = &d
				}
				b.Entry = &copied
				scope.Bindings[name] = b
			}
			if b.Evaluation != nil {
				for i := range b.Evaluation.BuiltWrites {
					w := &b.Evaluation.BuiltWrites[i]
					w.Value = compact(w.Value)
					if w.KeyExpr != nil {
						k := compact(*w.KeyExpr)
						w.KeyExpr = &k
					}
					for j := range w.Guards {
						w.Guards[j] = compact(w.Guards[j])
					}
				}
				b.Evaluation.Value = compact(b.Evaluation.Value)
				for _, h := range b.Evaluation.Helpers() {
					for i := range h.Parameters {
						h.Parameters[i].Default = compact(h.Parameters[i].Default)
					}
					compactURLStatements(h.Body, compact)
					if d := h.Destructuring; d != nil {
						for i := range d.Parameters {
							for j := range d.Parameters[i].Properties {
								d.Parameters[i].Properties[j].Default = compact(d.Parameters[i].Properties[j].Default)
							}
						}
						if len(h.Body) == 0 {
							compactURLStatements(d.Body, compact)
						}
					}
				}
			}
		}
	}
}

func compactURLCache(e *facts.RouteExpr) {
	if e.Kind != "meta_property" {
		e.Text = ""
	}
	if e.Object != nil {
		compactURLCache(e.Object)
	}
	for i := range e.Args {
		compactURLCache(&e.Args[i])
	}
	for i := range e.Parts() {
		compactURLCache(&e.Parts()[i])
	}
	for k, v := range e.Properties() {
		compactURLCache(&v)
		e.Properties()[k] = v
	}
}
func compactURLStatements(body []facts.URLStatement, compact func(facts.RouteExpr) facts.RouteExpr) {
	for i := range body {
		body[i].Expression = compact(body[i].Expression)
		compactURLStatements(body[i].Body, compact)
		compactURLStatements(body[i].Else, compact)
	}
}

// urlReference is an identifier reference and the URL scope it was read in.
type urlReference struct {
	node  *parse.Node
	scope int
}

// callKey identifies a call node by its start byte and end position (a
// cached ClientCall's Expression.Offset and Span end).
type callKey struct{ start, endLine, endColumn int }

func keyOfCall(n *parse.Node) callKey {
	return callKey{int(n.Start), int(n.EndRow) + 1, int(n.EndColumn)}
}

// fetchSafeReference reports whether the identifier at the end of stack
// (its ancestors before it) is a reference row CP-1 admits: the second
// argument of a direct fetch, a spread source in an object literal or a JSX
// element, or the object of a member read chain that is not written, deleted, updated or
// called. Declared names never reach it: the walk visits values only.
// An identifier inside a type query (`typeof O` in a type) is no value
// reference. Transparent wrappers (parentheses, assertions) are skipped.
//
// A fetch argument is admitted only if the callee's root name (fetch,
// window, globalThis or self) is unbound at the call; the second result
// names it for the caller to check once every binding is known.
func fetchSafeReference(stack []*parse.Node) (bool, string) {
	n := stack[len(stack)-1]
	if n.Kind != "identifier" {
		// A shorthand property stores the value in another object.
		return false, ""
	}
	for i := len(stack) - 2; i >= 0 && i >= len(stack)-8; i-- {
		if stack[i].Kind == "type_query" {
			return true, ""
		}
		if !strings.Contains(stack[i].Kind, "type") && stack[i].Kind != "member_expression" && stack[i].Kind != "nested_identifier" {
			break
		}
	}
	at := len(stack) - 1
	transparent := func(k string) bool {
		return k == "parenthesized_expression" || k == "non_null_expression" || k == "as_expression" || k == "satisfies_expression" || k == "type_assertion"
	}
	for at > 0 && transparent(stack[at-1].Kind) {
		at--
	}
	if at == 0 {
		return false, ""
	}
	value, parent := stack[at], stack[at-1]
	switch parent.Kind {
	case "spread_element":
		// Into an object literal, or as the attributes of a JSX element: both
		// copy the entries (row CP-1).
		return at >= 2 && (stack[at-2].Kind == "object" || stack[at-2].Kind == "jsx_expression"), ""
	case "variable_declarator":
		// `const { a, b: c } = O` reads entries (row CP-1).
		return parent.Fields["value"] == value && readsEntries(parent.Fields["name"]), ""
	case "arguments":
		if at < 2 {
			return false, ""
		}
		call := stack[at-2]
		receiver := directFetchCallee(call.Fields["function"])
		if call.Kind != "call_expression" || receiver == "" {
			return false, ""
		}
		var args []*parse.Node
		for _, c := range parent.Children {
			if c.Kind != "comment" {
				args = append(args, c)
			}
		}
		return len(args) >= 2 && args[1] == value, receiver
	case "member_expression", "subscript_expression":
		if parent.Fields["object"] != value {
			// A computed key X[O] converts O with its own toString:
			// another reference.
			return false, ""
		}
	default:
		return false, ""
	}
	// Climb the member chain O.k.j to its outermost member.
	top := at - 1
	for top > 0 && (stack[top-1].Kind == "member_expression" || stack[top-1].Kind == "subscript_expression") && stack[top-1].Fields["object"] == stack[top] {
		top--
	}
	for top > 0 && transparent(stack[top-1].Kind) {
		top--
	}
	if top == 0 {
		return true, ""
	}
	outer, holder := stack[top], stack[top-1]
	switch holder.Kind {
	case "assignment_expression", "augmented_assignment_expression", "for_in_statement":
		return holder.Fields["left"] != outer, ""
	case "update_expression", "array_pattern", "object_pattern", "pair_pattern", "rest_pattern", "object_assignment_pattern":
		return false, ""
	case "assignment_pattern":
		return holder.Fields["left"] != outer, ""
	case "unary_expression":
		return !strings.HasPrefix(holder.Text, "delete"), ""
	case "call_expression":
		return holder.Fields["function"] != outer, ""
	case "new_expression":
		return holder.Fields["constructor"] != outer, ""
	}
	return true, ""
}

// bodyMutatorStatement reports whether the identifier at the end of stack
// is the receiver of a statement `O.append(x, y)`, `O.set(x, y)` or
// `O.delete(x)` (row FI-17 of docs/extract/clients.md): the whole
// expression statement is the call, the callee a plain non-optional
// member `O.m` of the bare identifier, and the arguments exactly two
// (append, set) or one (delete), none a spread. These are the built-in
// mutators of FormData and URLSearchParams, which validate their
// arguments when called and cannot make the object a stream.
//
// T111 Part B Revision 3: `append` and `set` may also take three
// arguments when the second is a direct `new Blob(…)` or `new File(…)`
// (no type arguments, no spread argument); blob then names that
// constructor, which the reader requires to be the global, on a
// FormData. Any other three-argument form throws for a non-Blob value
// and stays refused.
func bodyMutatorStatement(stack []*parse.Node) (bool, string) {
	at := len(stack) - 1
	if at < 3 || stack[at].Kind != "identifier" {
		return false, ""
	}
	member, call, statement := stack[at-1], stack[at-2], stack[at-3]
	if member.Kind != "member_expression" || member.Fields["object"] != stack[at] || modelOptional(member) {
		return false, ""
	}
	want := 0
	switch text(member.Fields["property"]) {
	case "append", "set":
		want = 2
	case "delete":
		want = 1
	default:
		return false, ""
	}
	if member.Fields["property"].Kind != "property_identifier" {
		return false, ""
	}
	if call.Kind != "call_expression" || call.Fields["function"] != member || modelOptional(call) || call.Fields["type_arguments"] != nil {
		return false, ""
	}
	args := call.Fields["arguments"]
	if args == nil || args.Kind != "arguments" {
		return false, ""
	}
	var list []*parse.Node
	for _, c := range args.Children {
		switch c.Kind {
		case "comment":
			continue
		case "spread_element":
			return false, ""
		}
		list = append(list, c)
	}
	blob := ""
	if want == 2 && len(list) == 3 {
		blob = blobConstruction(list[1])
		if blob == "" {
			return false, ""
		}
	} else if len(list) != want {
		return false, ""
	}
	if statement.Kind != "expression_statement" {
		return false, ""
	}
	for _, c := range statement.Children {
		if c.Kind != "comment" && c != call {
			return false, ""
		}
	}
	return true, blob
}

// blobConstruction returns "Blob" or "File" when n is a direct `new
// Blob(…)` or `new File(…)` with a plain identifier constructor, no type
// arguments and no spread argument (row FI-17, T111 Part B Revision 3),
// and "" otherwise.
func blobConstruction(n *parse.Node) string {
	if n == nil || n.Kind != "new_expression" || n.Fields["type_arguments"] != nil {
		return ""
	}
	constructor := n.Fields["constructor"]
	if constructor == nil || constructor.Kind != "identifier" || constructor.Text != "Blob" && constructor.Text != "File" {
		return ""
	}
	if args := n.Fields["arguments"]; args != nil {
		for _, c := range args.Children {
			if c.Kind == "spread_element" {
				return ""
			}
		}
	}
	return constructor.Text
}

// initObjectBody reports whether the reference at the end of stack is the
// `body` property value (`{body: B}` or `{body}`, through parentheses and
// type assertions) of an object literal that is the whole initializer of
// a variable declarator with an identifier name (row FI-18 of
// docs/extract/clients.md, T111 Part B Revision 3), and names that
// declarator's binding, the init object. Whether the init object is a
// const read only as a direct fetch's init argument is checked once every
// reference is known.
func initObjectBody(stack []*parse.Node) (string, bool) {
	transparent := func(k string) bool {
		return k == "parenthesized_expression" || k == "non_null_expression" || k == "as_expression" || k == "satisfies_expression" || k == "type_assertion"
	}
	at := len(stack) - 1
	switch stack[at].Kind {
	case "shorthand_property_identifier":
		if stack[at].Text != "body" {
			return "", false
		}
	case "identifier":
		for at > 0 && transparent(stack[at-1].Kind) {
			at--
		}
		if at == 0 || stack[at-1].Kind != "pair" || stack[at-1].Fields["value"] != stack[at] {
			return "", false
		}
		key := stack[at-1].Fields["key"]
		if key == nil || key.Kind != "property_identifier" || key.Text != "body" {
			return "", false
		}
		at--
	default:
		return "", false
	}
	if at == 0 || stack[at-1].Kind != "object" {
		return "", false
	}
	at--
	for at > 0 && transparent(stack[at-1].Kind) {
		at--
	}
	if at == 0 || stack[at-1].Kind != "variable_declarator" || stack[at-1].Fields["value"] != stack[at] {
		return "", false
	}
	name := stack[at-1].Fields["name"]
	if name == nil || name.Kind != "identifier" {
		return "", false
	}
	return name.Text, true
}

// directFetchCallee returns the root name of a direct fetch callee (bare
// fetch, or window/globalThis/self.fetch), or "" for any other callee.
func directFetchCallee(f *parse.Node) string {
	if f == nil {
		return ""
	}
	if f.Kind == "identifier" && f.Text == "fetch" {
		return "fetch"
	}
	if f.Kind != "member_expression" || text(f.Fields["property"]) != "fetch" {
		return ""
	}
	o := f.Fields["object"]
	if o != nil && o.Kind == "identifier" && (o.Text == "window" || o.Text == "globalThis" || o.Text == "self") {
		return o.Text
	}
	return ""
}

// fetchInitValue reports whether the reference at the end of stack is a
// property value of an object literal that is the second argument of a
// direct fetch (`fetch(u, {headers: H})`, `fetch(u, {body})`, through
// parentheses and type assertions): the Request constructor reads it and
// writes nothing into it, so for rows FI-11 and FI-13 it is the read
// itself, not an escape of the value's content. The second result names
// the callee's root name, which must be unbound at the call (as for
// fetchSafeReference).
func fetchInitValue(stack []*parse.Node) (string, bool) {
	transparent := func(k string) bool {
		return k == "parenthesized_expression" || k == "non_null_expression" || k == "as_expression" || k == "satisfies_expression" || k == "type_assertion"
	}
	at := len(stack) - 1
	switch stack[at].Kind {
	case "shorthand_property_identifier":
	case "identifier":
		for at > 0 && transparent(stack[at-1].Kind) {
			at--
		}
		if at == 0 || stack[at-1].Kind != "pair" || stack[at-1].Fields["value"] != stack[at] {
			return "", false
		}
		at--
	default:
		return "", false
	}
	if at == 0 || stack[at-1].Kind != "object" {
		return "", false
	}
	at--
	for at > 0 && transparent(stack[at-1].Kind) {
		at--
	}
	if at < 2 || stack[at-1].Kind != "arguments" || stack[at-2].Kind != "call_expression" {
		return "", false
	}
	call := stack[at-2]
	receiver := directFetchCallee(call.Fields["function"])
	if receiver == "" {
		return "", false
	}
	var args []*parse.Node
	for _, c := range stack[at-1].Children {
		if c.Kind != "comment" {
			args = append(args, c)
		}
	}
	if len(args) < 2 || args[1] != stack[at] {
		return "", false
	}
	return receiver, true
}

// unwrapTransparent strips parentheses and type assertions from n.
func unwrapTransparent(n *parse.Node) *parse.Node {
	for n != nil {
		switch n.Kind {
		case "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression", "type_assertion":
			var next *parse.Node
			for _, c := range n.Children {
				if !strings.Contains(c.Kind, "type") && c.Kind != "comment" {
					next = c
					break
				}
			}
			n = next
		default:
			return n
		}
	}
	return nil
}

// bindPatternNames binds every name the binding pattern p declares as an
// opaque binding (row CP-7 of docs/extract/clients.md): an evaluator that
// reads one gets an unknown value, and it shadows outer bindings of the
// name. Names already bound in the scope keep their binding.
func bindPatternNames(bindings map[string]facts.RouteBinding, p *parse.Node) {
	for _, name := range declaredPatternNames(p) {
		if _, ok := bindings[name]; !ok {
			urlObjectTag("CP-7")
			bindings[name] = facts.RouteBinding{}
		}
	}
}

// declaredPatternNames returns the names a binding pattern declares: identifiers,
// shorthand properties, `key: target` values, the left side of a default
// and rest elements, at any nesting. Keys, computed keys, default values
// and type annotations declare nothing.
func declaredPatternNames(p *parse.Node) []string {
	if p == nil {
		return nil
	}
	switch p.Kind {
	case "identifier", "shorthand_property_identifier_pattern":
		return []string{p.Text}
	case "pair_pattern":
		return declaredPatternNames(p.Fields["value"])
	case "assignment_pattern", "object_assignment_pattern":
		return declaredPatternNames(p.Fields["left"])
	case "object_pattern", "array_pattern", "rest_pattern", "required_parameter", "optional_parameter":
		if pattern := p.Fields["pattern"]; pattern != nil {
			return declaredPatternNames(pattern)
		}
		var out []string
		for _, c := range p.Children {
			out = append(out, declaredPatternNames(c)...)
		}
		return out
	}
	return nil
}

// markReassignedHelpers marks Mutated every helper binding (a named
// function, or a function bound to a const) that a write site of rows
// PW-1 to PW-6 names: an assignment, compound assignment, update,
// destructuring target, for-in/of head without let/const, or delete whose
// target resolves to the helper's binding. A reassigned function
// declaration or live export may run another function than the one cached
// (T093, the executable helper reading of docs/extract/clients.md).
func markReassignedHelpers(r *facts.RouteFacts, sites []pwSite, nodeScope map[*parse.Node]int, forOuter map[*parse.Node]int) {
	for _, s := range sites {
		switch s.row {
		case "PW-1", "PW-2", "PW-3", "PW-5", "PW-6":
		default:
			continue
		}
		if s.name == "" || s.target == nil {
			continue
		}
		at, ok := nodeScope[s.target]
		if s.node != nil && s.node.Kind == "for_in_statement" {
			if hasToken(s.node, "const") || hasToken(s.node, "let") || hasToken(s.node, "using") {
				// A lexical head declares a new binding per iteration.
				continue
			}
			// No keyword or `var`: the head assigns the enclosing binding.
			at, ok = forOuter[s.node]
		}
		if !ok {
			continue
		}
		if b, _, found := urlBinding(r, at, s.name); found && b.Evaluation != nil {
			b.Evaluation.Reassigned = true
			if b.Evaluation.Helper != nil {
				b.Evaluation.Mutated = true
			}
		}
	}
}

// transparentKind reports the wrappers a value passes through unchanged:
// parentheses and type assertions.
func transparentKind(k string) bool {
	return k == "parenthesized_expression" || k == "non_null_expression" || k == "as_expression" || k == "satisfies_expression" || k == "type_assertion"
}

// exportReference reports whether the identifier at the end of stack is an
// export form (row CP-11): `export {O}`, `export {O as P}`, `export default
// O`, or the value of a `module.exports`/`exports.` assignment, directly
// or as a property value or shorthand of the object literal assigned. Such
// a reference escapes the binding (row CP-1) but does not leak it: an
// importer's writes are row CP-8's.
func exportReference(stack []*parse.Node) bool {
	at := len(stack) - 1
	for at > 0 && transparentKind(stack[at-1].Kind) {
		at--
	}
	if at == 0 {
		return false
	}
	value, parent := stack[at], stack[at-1]
	switch parent.Kind {
	case "export_specifier", "export_statement":
		return stack[len(stack)-1].Kind == "identifier"
	case "pair", "object":
		if parent.Kind == "pair" {
			if parent.Fields["value"] != value || at < 2 {
				return false
			}
			at--
		}
		if stack[at-1].Kind != "object" {
			return false
		}
		at--
		for at > 0 && transparentKind(stack[at-1].Kind) {
			at--
		}
		if at == 0 {
			return false
		}
		value, parent = stack[at], stack[at-1]
		// Only `module.exports = {...}`: a property of an `exports.k`
		// object is another object an importer reads.
		return parent.Kind == "assignment_expression" && parent.Fields["right"] == value && compactText(parent.Fields["left"]) == "module.exports"
	case "assignment_expression":
		if parent.Fields["right"] != value {
			return false
		}
		left := compactText(parent.Fields["left"])
		return left == "module.exports" || strings.HasPrefix(left, "module.exports.") || strings.HasPrefix(left, "exports.")
	}
	return false
}

// compactText is a node's text without spaces, "" for nil.
func compactText(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return strings.Join(strings.Fields(n.Text), "")
}

// scopedName is a name read in a URL scope (a reference, a write).
type scopedName struct {
	scope int
	name  string
}

// aliasUse is a reference row CP-9 reads as an alias: the member read
// chain or spread source at path below the binding at, kept beyond its
// expression. declared names the binding a `const|let|var a = ...`
// declarator binds it to (the alias then counts only when that binding
// escapes or has an alias that counts), and receiver the global name of a
// direct fetch whose argument it is (it counts when that name is bound).
type aliasUse struct {
	at                 scopedName
	path               facts.MemberPath
	declared, receiver string
	// importOnly marks the receiver of a member call, an alias only for
	// an import binding (row CP-8): in the file the call already escapes
	// the binding (row CP-1).
	importOnly bool
}

// memberAlias reads the identifier at the end of stack, a reference
// fetchSafeReference admits, as row CP-9 does: a member read chain O.k...
// or a spread source {...O}, {...O.k} whose value is kept beyond the
// expression. It reports false for every other reference and for a value
// only consumed (an operand, a template piece, a condition, a fetch
// argument with an unbound fetch).
func memberAlias(stack []*parse.Node) (aliasUse, bool) {
	at := len(stack) - 1
	if stack[at].Kind != "identifier" {
		return aliasUse{}, false
	}
	for at > 0 && transparentKind(stack[at-1].Kind) {
		at--
	}
	if at == 0 {
		return aliasUse{}, false
	}
	var path facts.MemberPath
	top := at
	if parent := stack[at-1]; (parent.Kind == "member_expression" || parent.Kind == "subscript_expression") && parent.Fields["object"] == stack[at] {
		top = at - 1
		path = append(path, aliasKey(parent))
		for top > 0 && (stack[top-1].Kind == "member_expression" || stack[top-1].Kind == "subscript_expression") && stack[top-1].Fields["object"] == stack[top] {
			top--
			path = append(path, aliasKey(stack[top]))
		}
	} else if parent.Kind == "variable_declarator" && parent.Fields["value"] == stack[at] && readsEntries(parent.Fields["name"]) {
		// The names are aliases of the objects the entries hold.
		return aliasUse{path: facts.MemberPath{{Any: true}}}, true
	} else if parent.Kind != "spread_element" {
		return aliasUse{}, false
	}
	context := top
	for context > 0 && transparentKind(stack[context-1].Kind) {
		context--
	}
	if context > 0 && stack[context-1].Kind == "spread_element" {
		// A spread copies every own property: their objects are shared.
		path = append(path, facts.MemberKey{Any: true})
		if context < 2 || stack[context-2].Kind != "object" {
			// A spread into an array or call arguments.
			return aliasUse{path: path}, true
		}
		context -= 2
	}
	declared, receiver, kept := keptValue(stack, context)
	if !kept && receiver == "" {
		return aliasUse{}, false
	}
	return aliasUse{path: path, declared: declared, receiver: receiver}, true
}

// readsEntries reports an object pattern that binds names to entries of its
// value and to nothing else: no rest, no pattern inside.
func readsEntries(pattern *parse.Node) bool {
	if pattern == nil || pattern.Kind != "object_pattern" {
		return false
	}
	for _, c := range pattern.Children {
		switch c.Kind {
		case "comment", "shorthand_property_identifier_pattern", "object_assignment_pattern":
		case "pair_pattern":
			if v := c.Fields["value"]; v == nil || v.Kind != "identifier" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// keptValue reports whether the value at stack[i] is kept beyond its
// expression (row CP-9), and for a `const|let|var a = value` declarator
// the name it is bound to. A value only consumed reports false: an operand
// of a non-logical binary or of a unary operator, a template piece, a
// condition, a switch or case value, an expression statement; so does an
// argument of a direct fetch, or an object literal property inside one,
// with receiver naming the fetch's global root for the caller to check.
func keptValue(stack []*parse.Node, i int) (declared, receiver string, kept bool) {
	for i > 0 && transparentKind(stack[i-1].Kind) {
		i--
	}
	if i == 0 {
		return "", "", false
	}
	node, holder := stack[i], stack[i-1]
	switch holder.Kind {
	case "binary_expression":
		return "", "", logicalOperator(holder)
	case "unary_expression", "template_substitution", "expression_statement":
		return "", "", false
	case "if_statement", "while_statement", "do_statement", "for_statement", "ternary_expression":
		return "", "", holder.Fields["condition"] != node
	case "switch_statement", "switch_case":
		return "", "", holder.Fields["value"] != node
	case "arguments":
		if i >= 2 && stack[i-2].Kind == "call_expression" {
			if r := directFetchCallee(stack[i-2].Fields["function"]); r != "" {
				return "", r, false
			}
		}
	case "pair":
		if holder.Fields["value"] == node && i >= 2 && stack[i-2].Kind == "object" {
			if r, ok := fetchInitObject(stack, i-2); ok {
				return "", r, false
			}
		}
	case "variable_declarator":
		if name := holder.Fields["name"]; holder.Fields["value"] == node && name != nil && name.Kind == "identifier" {
			return name.Text, "", true
		}
	}
	return "", "", true
}

// fetchInitObject reports whether the object literal at stack[j] is an
// argument of a direct fetch, or a property value of an object literal
// that is (at any depth), and the fetch's global root name.
func fetchInitObject(stack []*parse.Node, j int) (string, bool) {
	for {
		for j > 0 && transparentKind(stack[j-1].Kind) {
			j--
		}
		if j < 2 {
			return "", false
		}
		node, holder := stack[j], stack[j-1]
		switch {
		case holder.Kind == "arguments" && stack[j-2].Kind == "call_expression":
			r := directFetchCallee(stack[j-2].Fields["function"])
			return r, r != ""
		case holder.Kind == "pair" && holder.Fields["value"] == node && stack[j-2].Kind == "object":
			j -= 2
		default:
			return "", false
		}
	}
}

// logicalOperator reports a binary expression whose result is one of its
// operands (&&, ||, ??).
func logicalOperator(n *parse.Node) bool {
	switch text(n.Fields["operator"]) {
	case "&&", "||", "??":
		return true
	}
	for _, t := range n.Tokens {
		if t == "&&" || t == "||" || t == "??" {
			return true
		}
	}
	return false
}

// aliasKey is the key a member or subscript expression reads: a
// property name or a string literal index, or Any for any other index.
func aliasKey(n *parse.Node) facts.MemberKey {
	if n.Kind == "member_expression" {
		if p := n.Fields["property"]; p != nil {
			return facts.MemberKey{Name: p.Text}
		}
		return facts.MemberKey{Any: true}
	}
	if index := unwrapTransparent(n.Fields["index"]); index != nil && index.Kind == "string" {
		if name, ok := jsString(index.Text); ok {
			return facts.MemberKey{Name: name}
		}
	}
	return facts.MemberKey{Any: true}
}

// markAliases records row CP-9's alias paths. A use not bound to a
// declarator counts with its own path (one passed to a direct fetch only
// when the fetch's root name is bound); one bound to a declarator `a`
// counts with its path when `a` escapes (escapedAt), and with its path
// followed by each path of `a` that counts (the object at `a.q` is the
// object at `O.p.q`), to a fixed point. Paths are cut at maxAliasPath keys
// (a shorter path covers more). Each counting path is added to the
// binding the use reads (URLBinding.Aliased).
func markAliases(r *facts.RouteFacts, uses []aliasUse, escapedAt map[scopedName]bool, resolve func(scopedName) (int, bool)) {
	const maxAliasPath = 8
	paths := map[scopedName][]facts.MemberPath{}
	seen := map[scopedName]map[string]bool{}
	add := func(at scopedName, p facts.MemberPath) bool {
		if len(p) > maxAliasPath {
			p = p[:maxAliasPath]
		}
		key := fmt.Sprint(p)
		if seen[at] == nil {
			seen[at] = map[string]bool{}
		}
		if seen[at][key] {
			return false
		}
		seen[at][key] = true
		paths[at] = append(paths[at], p)
		return true
	}
	for changed := true; changed; {
		changed = false
		for _, u := range uses {
			at, found := resolve(u.at)
			if !found || u.importOnly && r.URLScopes[at].Bindings[u.at.name].Module == "" {
				continue
			}
			target := scopedName{at, u.at.name}
			var counting []facts.MemberPath
			switch {
			case u.receiver != "":
				if _, _, bound := urlBinding(r, u.at.scope, u.receiver); bound {
					counting = append(counting, u.path)
				}
			case u.declared == "":
				counting = append(counting, u.path)
			default:
				d, ok := resolve(scopedName{u.at.scope, u.declared})
				if !ok {
					counting = append(counting, u.path)
					break
				}
				declared := scopedName{d, u.declared}
				if escapedAt[declared] {
					counting = append(counting, u.path)
				}
				for _, q := range paths[declared] {
					counting = append(counting, append(append(facts.MemberPath(nil), u.path...), q...))
				}
			}
			for _, p := range counting {
				if add(target, p) {
					changed = true
				}
			}
		}
	}
	for _, u := range uses {
		at, found := resolve(u.at)
		target := scopedName{at, u.at.name}
		if !found || paths[target] == nil {
			continue
		}
		b := r.URLScopes[at].Bindings[u.at.name]
		if b.Evaluation != nil && b.Evaluation.Aliased == nil {
			urlObjectTag("CP-9")
			b.Evaluation.Aliased = paths[target]
		}
		if b.Module != "" && b.ImportAliased == nil {
			// Row CP-8: link time applies the paths to the exporting
			// binding.
			urlObjectTag("CP-8")
			b.ImportAliased = paths[target]
			r.URLScopes[at].Bindings[u.at.name] = b
		}
	}
}

// dynamicCodeReference reports whether a reference to eval or Function
// (the identifier at the end of stack) may run code strings (row CP-10):
// every reference except `typeof eval`, `x instanceof Function` and a
// member read chain `Function.prototype...`.
func dynamicCodeReference(stack []*parse.Node) bool {
	at := len(stack) - 1
	for at > 0 && transparentKind(stack[at-1].Kind) {
		at--
	}
	if at == 0 {
		return true
	}
	value, parent := stack[at], stack[at-1]
	switch parent.Kind {
	case "unary_expression":
		return !strings.HasPrefix(parent.Text, "typeof")
	case "binary_expression":
		return !(parent.Fields["right"] == value && hasToken(parent, "instanceof"))
	case "member_expression":
		return !(parent.Fields["object"] == value && text(parent.Fields["property"]) == "prototype")
	}
	return true
}

// globalDynamicCode returns the root name of a member eval or Function of
// the global object (`window.eval`, `globalThis.Function`, `self['eval']`),
// or "" for any other node (row CP-10).
func globalDynamicCode(n *parse.Node) string {
	var key string
	switch n.Kind {
	case "member_expression":
		key = text(n.Fields["property"])
	case "subscript_expression":
		if index := unwrapTransparent(n.Fields["index"]); index != nil && index.Kind == "string" {
			key, _ = jsString(index.Text)
		}
	default:
		return ""
	}
	if key != "eval" && key != "Function" {
		return ""
	}
	if o := unwrapTransparent(n.Fields["object"]); o != nil && o.Kind == "identifier" && (o.Text == "window" || o.Text == "globalThis" || o.Text == "self") {
		return o.Text
	}
	return ""
}

// unboundAny reports whether some name of refs is bound in no URL scope
// enclosing its reference: a global.
func unboundAny(r *facts.RouteFacts, refs []scopedName) bool {
	for _, m := range refs {
		if _, _, bound := urlBinding(r, m.scope, m.name); !bound {
			return true
		}
	}
	return false
}

// markDynamicCode applies row CP-10 to a file that holds a with statement
// or may run code strings (eval, the Function constructor): every binding
// of its URL scopes is escaped, leaked and mutated, so no evaluator reads
// it, and every import binding counts as member-written (row CP-8).
func markDynamicCode(r *facts.RouteFacts) {
	urlObjectTag("CP-10")
	for _, scope := range r.URLScopes {
		for name, b := range scope.Bindings {
			if b.Evaluation != nil {
				b.Evaluation.Escaped = true
				b.Evaluation.Leaked = true
				b.Evaluation.Mutated = true
			}
			if b.Module != "" {
				b.MemberWritten = true
				scope.Bindings[name] = b
			}
		}
	}
}

// receiverPath reports whether the identifier at the end of stack is the
// root of a member call O.k....m(...) with at least one member before the
// called one, and the path of the receiver (O.k...).
func receiverPath(stack []*parse.Node) (facts.MemberPath, bool) {
	at := len(stack) - 1
	if stack[at].Kind != "identifier" {
		return nil, false
	}
	for at > 0 && transparentKind(stack[at-1].Kind) {
		at--
	}
	var path facts.MemberPath
	top := at
	for top > 0 && (stack[top-1].Kind == "member_expression" || stack[top-1].Kind == "subscript_expression") && stack[top-1].Fields["object"] == stack[top] {
		top--
		path = append(path, aliasKey(stack[top]))
	}
	callee := top
	for callee > 0 && transparentKind(stack[callee-1].Kind) {
		callee--
	}
	if len(path) < 2 || callee == 0 || stack[callee-1].Kind != "call_expression" || stack[callee-1].Fields["function"] != stack[callee] {
		return nil, false
	}
	return path[:len(path)-1], true
}

// unsafeImport is a reference row CP-1 does not admit (export forms
// excepted); memberCall marks a call O.m(...), harmless for a namespace.
type unsafeImport struct {
	at         scopedName
	memberCall bool
	// member is the property name of a member call (empty for a computed
	// member or no member call).
	member string
}

// callKind reports how the identifier at the end of stack is called:
// "direct" (O(...), new O(...), a tagged template: the callee cannot write
// its own properties except by name), "member" (O.m(...)), or "".
func callKind(stack []*parse.Node) string {
	at := len(stack) - 1
	for at > 0 && transparentKind(stack[at-1].Kind) {
		at--
	}
	if at == 0 {
		return ""
	}
	value, parent := stack[at], stack[at-1]
	switch {
	case parent.Kind == "call_expression" && parent.Fields["function"] == value:
		return "direct"
	case parent.Kind == "new_expression" && parent.Fields["constructor"] == value:
		return "direct"
	case parent.Kind == "member_expression" && parent.Fields["object"] == value:
		top := at - 1
		for top > 0 && transparentKind(stack[top-1].Kind) {
			top--
		}
		if top > 0 && stack[top-1].Kind == "call_expression" && stack[top-1].Fields["function"] == stack[top] {
			return "member"
		}
	}
	return ""
}

// markUnsafeImports marks member-written (row CP-8, T094) every import
// binding a reference row CP-1 does not admit resolves to: passed to a
// call, stored, aliased, called as O.m(...). The exporting binding is then
// unknown to every evaluator.
func markUnsafeImports(r *facts.RouteFacts, refs []unsafeImport) {
	for _, ref := range refs {
		m := ref.at
		b, at, ok := urlBinding(r, m.scope, m.name)
		if ok && b.Module != "" && !ref.memberCall && !b.EscapedBeyondCall {
			// Row WO-R2: an escape a member call alone is not.
			b.EscapedBeyondCall = true
			r.URLScopes[at].Bindings[m.name] = b
		}
		if ok && b.Module != "" && ref.memberCall {
			// Row UB-2: the names this module calls as O.m(...).
			if i, found := slices.BinarySearch(b.MemberCalls, ref.member); !found {
				b.MemberCalls = slices.Insert(slices.Clone(b.MemberCalls), i, ref.member)
				r.URLScopes[at].Bindings[m.name] = b
			}
		}
		if !ok || b.Module == "" || b.MemberEscaped || ref.memberCall && b.Export == "*" {
			// A namespace member call ns.f() runs with the namespace
			// object as this, which no code can write.
			continue
		}
		urlObjectTag("CP-8")
		b.MemberEscaped = true
		r.URLScopes[at].Bindings[m.name] = b
	}
}

// timerCall is a call of setTimeout or setInterval (row CP-10, T094):
// root is the global name the callee needs unbound, and the first
// argument is a function (function), a name to resolve (name), or
// neither (both empty: it may be a code string).
type timerCall struct {
	scope          int
	root, name     string
	function, none bool
}

// timerCallOf reads a call of an unbound-looking setTimeout or
// setInterval (bare, or a member of window, globalThis, self).
func timerCallOf(n *parse.Node, scope int) (timerCall, bool) {
	callee := unwrapTransparent(n.Fields["function"])
	if callee == nil {
		return timerCall{}, false
	}
	t := timerCall{scope: scope}
	switch {
	case callee.Kind == "identifier" && (callee.Text == "setTimeout" || callee.Text == "setInterval"):
		t.root = callee.Text
	case callee.Kind == "member_expression" && (text(callee.Fields["property"]) == "setTimeout" || text(callee.Fields["property"]) == "setInterval"):
		o := unwrapTransparent(callee.Fields["object"])
		if o == nil || o.Kind != "identifier" || o.Text != "window" && o.Text != "globalThis" && o.Text != "self" {
			return timerCall{}, false
		}
		t.root = o.Text
	default:
		return timerCall{}, false
	}
	var first *parse.Node
	if args := n.Fields["arguments"]; args != nil {
		for _, c := range args.Children {
			if c.Kind != "comment" {
				first = c
				break
			}
		}
	}
	first = unwrapTransparent(first)
	switch {
	case first == nil:
		t.none = true
	case first.Kind == "arrow_function" || first.Kind == "function_expression" || first.Kind == "function":
		t.function = true
	case first.Kind == "identifier":
		t.name = first.Text
	}
	return t, true
}

// codeStringTimer reports whether some timer call with an unbound root
// may be given a code string: its first argument is no function or arrow
// expression and no name bound in the file to a function declaration or
// a const function (a helper binding that is constant and not mutated).
func codeStringTimer(r *facts.RouteFacts, timers []timerCall, resolvers []resolverParam) bool {
	for _, t := range timers {
		if _, _, bound := urlBinding(r, t.scope, t.root); bound || t.function || t.none {
			continue
		}
		if t.name != "" {
			b, at, ok := urlBinding(r, t.scope, t.name)
			if ok && b.Evaluation != nil && b.Evaluation.Helper != nil && b.Evaluation.Constant && !b.Evaluation.Mutated {
				continue
			}
			if ok && resolving(r, resolvers, scopedName{at, t.name}) {
				continue
			}
		}
		return true
	}
	return false
}

// resolverParam is a parameter of a `new Promise(...)` executor among its
// first two (resolve, reject): a function when Promise is the global one.
type resolverParam struct {
	at      scopedName
	promise int
}

// resolving reports whether the parameter at is a Promise executor's
// resolving function: Promise unbound where the executor is created.
func resolving(r *facts.RouteFacts, resolvers []resolverParam, at scopedName) bool {
	for _, p := range resolvers {
		if p.at == at {
			_, _, bound := urlBinding(r, p.promise, "Promise")
			return !bound
		}
	}
	return false
}

// writtenParameter reports whether the parameter write classification w
// (T082) writes the parameter name: a written resolve may hold a string.
func writtenParameter(w *paramWrites, name string) bool {
	return w != nil && (w.all || w.names[name])
}

// restParameter is the name of a parameter `...name`, "" for any other.
func restParameter(item *parse.Node) string {
	n := item
	if item.Kind == "required_parameter" {
		n = item.Fields["pattern"]
	}
	if n == nil || n.Kind != "rest_pattern" || len(n.Children) != 1 || n.Children[0].Kind != "identifier" {
		return ""
	}
	return n.Children[0].Text
}
