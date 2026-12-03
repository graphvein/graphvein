package typescript

import (
	"sort"
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// incrementalHook receives the row of each parse-time branch of the
// `client-url-incremental` contract (rows QM-1, QM-2, QM-4 and QM-D of
// docs/extract/clients.md, "Query-only changes keep the path (T087 QM)");
// the clients package installs it (clients.SetIncrementalTagHook). Files
// parse on several workers, so calls are serialised. Nil in production.
var (
	incrementalHook   func(row string)
	incrementalHookMu sync.Mutex
)

// SetIncrementalTagHook installs (or, with nil, removes) the hook the
// parse-time QM branches report to. Tests only.
func SetIncrementalTagHook(hook func(row string)) {
	incrementalHookMu.Lock()
	defer incrementalHookMu.Unlock()
	incrementalHook = hook
}

func incrementalTag(row string) {
	incrementalHookMu.Lock()
	defer incrementalHookMu.Unlock()
	if incrementalHook != nil {
		incrementalHook(row)
	}
}

// letDeclaration is the declarator of a single-declarator `let` statement
// that is a direct statement of block, and the URL scope it binds in.
type letDeclaration struct {
	declarator, block *parse.Node
	scope             int
}

// cacheIncrementalLets applies row QM-1 at parse time: a `let u = I` with
// at least one write, whose every write in the declaring block appends to u (u += S, u = u + S,
// u = `${u}S...`) with S starting with a literal, outside loops and
// functions nested in the block, is marked Incremental with its writes.
// The write positions are T082's parameter-write classification (sites),
// read for the name: a write the classification reports in any other form,
// and a write of every binding (eval, with, a recovered node, an unknown
// target) in the block, refuse the binding (row QM-D). Link time checks
// that the writes end before the call and reads the binding's value.
func cacheIncrementalLets(r *facts.RouteFacts, lets []letDeclaration, sites []pwSite) {
	for _, l := range lets {
		name := l.declarator.Fields["name"]
		if name == nil || name.Kind != "identifier" || l.declarator.Fields["value"] == nil {
			continue
		}
		b, ok := r.URLScopes[l.scope].Bindings[name.Text]
		if !ok || b.Evaluation == nil || b.Evaluation.Offset != int(l.declarator.Start) || b.Evaluation.Helper != nil || b.Evaluation.Constant {
			continue
		}
		writes, ok := incrementalWrites(l, name, sites)
		if !ok || len(writes) == 0 {
			// A `let` that is never written is no query change: it
			// stays unread by the URL evaluator, as before. Row FI-15
			// reads its initializer as a const's for the fetch init
			// member proofs (rows FI-11 and FI-13).
			incrementalTag("QM-D")
			if ok {
				b.Evaluation.Unwritten = true
				r.URLScopes[l.scope].Bindings[name.Text] = b
			}
			continue
		}
		incrementalTag("QM-1")
		b.Evaluation.Incremental = true
		b.Evaluation.Writes = writes
		r.URLScopes[l.scope].Bindings[name.Text] = b
	}
}

// incrementalWrites returns the appending writes of the let binding l
// declares (named name), or false when some write in its block is not
// one row QM-1 admits.
func incrementalWrites(l letDeclaration, name *parse.Node, sites []pwSite) ([]facts.URLWrite, bool) {
	in := func(n *parse.Node) bool { return n != nil && n.Start >= l.block.Start && n.End <= l.block.End }
	var writes []facts.URLWrite
	for _, s := range sites {
		if !in(s.node) {
			continue
		}
		if s.name == "" {
			// `arguments` writes parameters only (PW-8); eval, with, a
			// recovered node or an unknown target may write u.
			if s.row == "PW-8" {
				continue
			}
			return nil, false
		}
		if s.name != name.Text || s.target == name {
			continue
		}
		if s.node.Start < l.declarator.End {
			// A write before the declaration (or in its initializer).
			return nil, false
		}
		var suffix []facts.RouteExpr
		switch {
		case s.row == "PW-1" && s.node.Kind == "assignment_expression" && s.node.Fields["left"] == s.target:
			pieces := urlPieces(urlExpr(s.node.Fields["right"]))
			if len(pieces) == 0 || pieces[0].Kind != "identifier" || pieces[0].Name != name.Text {
				return nil, false
			}
			suffix = pieces[1:]
		case s.row == "PW-2" && s.node.Kind == "augmented_assignment_expression" && s.node.Fields["left"] == s.target && hasToken(s.node, "+="):
			suffix = urlPieces(urlExpr(s.node.Fields["right"]))
		default:
			return nil, false
		}
		if len(suffix) == 0 || suffix[0].Kind != "literal" {
			return nil, false
		}
		if repeated(l.block, s.node) {
			return nil, false
		}
		writes = append(writes, facts.URLWrite{End: int(s.node.End), Query: strings.HasPrefix(suffix[0].Name, "?") || strings.HasPrefix(suffix[0].Name, "#")})
	}
	sort.Slice(writes, func(i, j int) bool { return writes[i].End < writes[j].End })
	return writes, true
}

// urlPieces flattens a URL expression into its concatenated pieces: the
// parts of a template string and of `+` chains, in order. A piece that is
// neither is returned whole; an invalid template has no pieces.
func urlPieces(e facts.RouteExpr) []facts.RouteExpr {
	switch {
	case e.Kind == "template_string":
		if e.Invalid() {
			return nil
		}
		return e.Parts()
	case e.Kind == "binary_expression" && e.Operator() == "+" && len(e.Parts()) == 2:
		left := urlPieces(e.Parts()[0])
		right := urlPieces(e.Parts()[1])
		if left == nil || right == nil {
			return nil
		}
		return append(append([]facts.RouteExpr(nil), left...), right...)
	}
	return []facts.RouteExpr{e}
}

// repeated reports whether node lies in a loop or a function nested in
// block: a write there may run again, or at a time the block does not
// order.
func repeated(block, node *parse.Node) bool {
	at := block
	for at != node {
		var next *parse.Node
		for _, c := range at.Children {
			if c.Start <= node.Start && node.End <= c.End && (c.Start < c.End || c == node) {
				next = c
				break
			}
		}
		if next == nil {
			return true
		}
		if next == node {
			return false
		}
		switch next.Kind {
		case "for_statement", "for_in_statement", "while_statement", "do_statement", "class_static_block":
			return true
		}
		if functionLike(next.Kind) || ownsParameters(next.Kind) {
			return true
		}
		at = next
	}
	return false
}

// queryHelperProof is row QM-2's parse-time proof for the function n: its
// plain parameter p is returned unchanged, with a query suffix, or passed
// as the path argument of another helper (recorded with the call's URL
// scope), by every return of n's own body, and no declaration in the body
// binds p. nil when no parameter qualifies. The parameter's write flag
// (T082) and the called helpers are checked at link time.
func queryHelperProof(n *parse.Node, callScopes map[callKey]int) *facts.URLQueryHelper {
	if n.Kind == "generator_function_declaration" || n.Kind == "generator_function" || n.Kind == "method_definition" || hasToken(n, "async") || hasToken(n, "*") {
		return nil
	}
	formal := n.Fields["parameters"]
	if formal == nil {
		formal = n.Fields["parameter"]
	}
	body := n.Fields["body"]
	if formal == nil || body == nil {
		return nil
	}
	var items []*parse.Node
	if formal.Kind == "identifier" {
		items = []*parse.Node{formal}
	} else {
		for _, item := range formal.Children {
			if item.Kind != "comment" {
				items = append(items, item)
			}
		}
	}
	var returns []*parse.Node
	if body.Kind == "statement_block" {
		var last *parse.Node
		for _, c := range body.Children {
			if c.Kind != "comment" {
				last = c
			}
		}
		if last == nil || last.Kind != "return_statement" {
			return nil
		}
		complete := true
		var collect func(*parse.Node)
		collect = func(at *parse.Node) {
			if at != body && (functionLike(at.Kind) || ownsParameters(at.Kind)) {
				return
			}
			if at.Kind == "return_statement" {
				var value *parse.Node
				for _, c := range at.Children {
					if c.Kind != "comment" {
						value = c
					}
				}
				if value == nil {
					complete = false
				}
				returns = append(returns, value)
				return
			}
			for _, c := range at.Children {
				collect(c)
			}
		}
		collect(body)
		if !complete {
			return nil
		}
	} else {
		returns = []*parse.Node{body}
	}
	for position, item := range items {
		name := plainParameter(item)
		if name == "" {
			if item.Kind == "rest_pattern" || strings.HasPrefix(item.Text, "this") {
				return nil
			}
			continue
		}
		if bindsName(body, name, true) {
			continue
		}
		proof := &facts.URLQueryHelper{Parameter: name, Position: position}
		ok := true
		for _, value := range returns {
			ok = ok && queryReturn(value, name, callScopes, proof)
		}
		if ok {
			return proof
		}
	}
	return nil
}

// plainParameter returns the name of a formal parameter that is a plain
// identifier without a default, or "".
func plainParameter(item *parse.Node) string {
	switch item.Kind {
	case "identifier":
		return item.Text
	case "required_parameter", "optional_parameter":
		pattern := item.Fields["pattern"]
		if pattern != nil && pattern.Kind == "identifier" && item.Fields["value"] == nil && pattern.Text != "this" {
			return pattern.Text
		}
	}
	return ""
}

// queryReturn reports whether a returned expression is one of row QM-2's
// forms for parameter p, adding the helper calls it makes to proof.
func queryReturn(value *parse.Node, p string, callScopes map[callKey]int, proof *facts.URLQueryHelper) bool {
	value = unwrapTransparent(value)
	if value == nil {
		return false
	}
	switch value.Kind {
	case "identifier":
		return value.Text == p
	case "ternary_expression":
		return queryReturn(value.Fields["consequence"], p, callScopes, proof) && queryReturn(value.Fields["alternative"], p, callScopes, proof)
	case "template_string", "binary_expression":
		pieces := urlPieces(urlExpr(value))
		if len(pieces) == 0 || pieces[0].Kind != "identifier" || pieces[0].Name != p {
			return false
		}
		if value.Kind == "template_string" && len(pieces) == 1 {
			return true
		}
		return len(pieces) > 1 && pieces[1].Kind == "literal" && strings.HasPrefix(pieces[1].Name, "?")
	case "call_expression":
		callee := unwrapTransparent(value.Fields["function"])
		args := value.Fields["arguments"]
		if callee == nil || args == nil || callee.Kind != "identifier" && callee.Kind != "member_expression" || args.Kind != "arguments" {
			return false
		}
		position := 0
		for _, a := range args.Children {
			if a.Kind == "comment" || a.Kind == "(" || a.Kind == ")" || a.Kind == "," {
				continue
			}
			if a.Kind == "spread_element" {
				return false
			}
			if v := unwrapTransparent(a); v != nil && v.Kind == "identifier" && v.Text == p {
				proof.Calls = append(proof.Calls, facts.URLQueryCall{Callee: urlExpr(callee), Scope: callScopes[keyOfCall(value)], Argument: position})
				return true
			}
			position++
		}
	}
	return false
}

// bindsName reports whether a declaration in n, outside nested functions
// (whose own names count), binds name: a variable declarator, a catch
// clause parameter, a loop head, or a function, class or enum declaration.
func bindsName(n *parse.Node, name string, top bool) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "variable_declarator":
		if patternBinds(n.Fields["name"], name) {
			return true
		}
	case "catch_clause":
		if patternBinds(n.Fields["parameter"], name) {
			return true
		}
	case "for_in_statement":
		if patternBinds(n.Fields["left"], name) {
			return true
		}
	case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration", "enum_declaration":
		if text(n.Fields["name"]) == name {
			return true
		}
	}
	if !top && (functionLike(n.Kind) || ownsParameters(n.Kind)) {
		return false
	}
	for _, c := range n.Children {
		if bindsName(c, name, false) {
			return true
		}
	}
	return false
}

// patternBinds reports whether a binding pattern holds the identifier
// name (default values and computed keys excluded only by being reads of
// other names, which never equal a declared one here: any identifier of
// the name counts, so this can only refuse more).
func patternBinds(n *parse.Node, name string) bool {
	if n == nil {
		return false
	}
	if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier_pattern") && n.Text == name {
		return true
	}
	for _, c := range n.Children {
		if patternBinds(c, name) {
			return true
		}
	}
	return false
}
