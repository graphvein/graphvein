package typescript

import (
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// ParameterWriteRows are the rows of the parameter-write claim contract
// (task T082, docs/extract/clients.md "Parameter-write claim contract") in
// table order, the unknown default PW-U last. Every branch of
// parameterWrites (and of the two link-time consumers, which report through
// ParameterWriteTag) reports one of them; TestPWContract keeps this list and
// the docs table 1:1, and the parameter-writes fixture reaches every row.
var ParameterWriteRows = []string{"PW-1", "PW-2", "PW-3", "PW-4", "PW-5", "PW-6", "PW-7", "PW-8", "PW-9", "PW-10", "PW-N", "PW-C1", "PW-C2", "PW-U"}

var (
	pwHookMu sync.Mutex
	pwHook   func(row string)
)

// SetParameterWriteTagHook installs (or, with nil, removes) the hook every
// parameter-write branch reports its row to. Tests only; extraction runs in
// several goroutines, so the hook is called under a lock.
func SetParameterWriteTagHook(hook func(row string)) {
	pwHookMu.Lock()
	defer pwHookMu.Unlock()
	pwHook = hook
}

// ParameterWriteTag reports a parameter-write row; the link-time consumers
// (rows PW-C1 and PW-C2) call it too.
func ParameterWriteTag(row string) {
	pwHookMu.Lock()
	defer pwHookMu.Unlock()
	if pwHook != nil {
		pwHook(row)
	}
}

// paramWrites is what parameterWrites found for one function-like node:
// the names written (by name, whatever binding they resolve to) or all
// parameters written.
type paramWrites struct {
	names map[string]bool
	all   bool
}

// ownsParameters reports the node kinds that own parameters.
func ownsParameters(kind string) bool {
	switch kind {
	case "function_declaration", "generator_function_declaration", "function_expression", "function", "generator_function", "arrow_function", "method_definition":
		return true
	}
	return false
}

// parameterWrites walks a file once and returns, per function-like node
// (keyed by its start byte and kind), the parameter names written anywhere
// in its source, nested functions included (rows PW-1..PW-10, PW-N and
// PW-U of the claim contract). Only the functions on the current path are
// marked, so the walk is linear in the file times the function nesting
// depth at write sites.
func parameterWrites(root *parse.Node) map[pwKey]*paramWrites {
	return parameterWriteSites(root, nil)
}

// pwSite is one write position the parameter-write walk classified, as
// row QM-1 of the `client-url-incremental` contract reads it for `let`
// bindings: the row, the name written (empty for the rows that write every
// binding in reach: PW-8, PW-9, PW-10 and PW-U), the target node and the
// node that writes (an assignment, update, declarator, loop head, `delete`,
// declaration, or the node that writes everything).
type pwSite struct {
	row, name    string
	target, node *parse.Node
}

// parameterWriteSites is parameterWrites that also reports every write
// position it classifies to sites (nil: none).
func parameterWriteSites(root *parse.Node, sites func(pwSite)) map[pwKey]*paramWrites {
	out := map[pwKey]*paramWrites{}
	var stack []*parse.Node
	// current is the node being walked: the writing node of a target.
	var current *parse.Node
	report := func(row, name string, target *parse.Node) {
		if sites != nil {
			sites(pwSite{row: row, name: name, target: target, node: current})
		}
	}
	entry := func(n *parse.Node) *paramWrites {
		k := pwKey{n.Start, n.Kind}
		w := out[k]
		if w == nil {
			w = &paramWrites{names: map[string]bool{}}
			out[k] = w
		}
		return w
	}
	// write marks name written in every function on the path.
	write := func(name string) {
		for _, f := range stack {
			entry(f).names[name] = true
		}
	}
	// everything marks every parameter of every function on the path.
	everything := func(row string) {
		report(row, "", current)
		for _, f := range stack {
			entry(f).all = true
		}
	}
	// target records the names a write position binds. Member and
	// subscript targets write an object, not a binding (PW-N); their
	// subexpressions are walked as ordinary code.
	var target func(t *parse.Node, row string)
	target = func(t *parse.Node, row string) {
		if t == nil {
			return
		}
		switch t.Kind {
		case "identifier", "shorthand_property_identifier_pattern", "shorthand_property_identifier":
			ParameterWriteTag(row)
			report(row, t.Text, t)
			write(t.Text)
		case "parenthesized_expression", "non_null_expression", "rest_pattern", "spread_element":
			for _, c := range t.Children {
				if c.Kind != "comment" {
					target(c, row)
				}
			}
		case "as_expression", "satisfies_expression":
			if len(t.Children) > 0 {
				target(t.Children[0], row)
			}
		case "type_assertion":
			if len(t.Children) > 0 {
				target(t.Children[len(t.Children)-1], row)
			}
		case "array_pattern", "array", "object_pattern", "object":
			ParameterWriteTag("PW-4")
			for _, c := range t.Children {
				if c.Kind != "comment" {
					target(c, row)
				}
			}
		case "pair_pattern", "pair":
			target(t.Fields["value"], row)
		case "assignment_pattern", "object_assignment_pattern":
			target(t.Fields["left"], row)
		case "member_expression", "subscript_expression":
			ParameterWriteTag("PW-N")
		case "comment":
		default:
			ParameterWriteTag("PW-U")
			everything("PW-U")
		}
	}
	var walk func(n *parse.Node, regular *parse.Node)
	walk = func(n *parse.Node, regular *parse.Node) {
		if n == nil {
			return
		}
		current = n
		pushed := false
		if ownsParameters(n.Kind) {
			stack = append(stack, n)
			entry(n)
			pushed = true
			if n.Kind != "arrow_function" {
				regular = n
			}
		}
		switch n.Kind {
		case "ERROR":
			ParameterWriteTag("PW-10")
			everything("PW-10")
		case "identifier", "shorthand_property_identifier", "shorthand_property_identifier_pattern":
			if strings.Contains(n.Text, `\`) {
				ParameterWriteTag("PW-10")
				everything("PW-10")
			}
			switch n.Text {
			case "eval":
				ParameterWriteTag("PW-9")
				everything("PW-9")
			case "arguments":
				if regular != nil {
					ParameterWriteTag("PW-8")
					report("PW-8", "", n)
					entry(regular).all = true
				}
			}
		case "string":
			// tree-sitter accepts a raw line break inside a quoted string,
			// which JavaScript does not: the text is not read as written.
			if rawLineBreak(n.Text) {
				ParameterWriteTag("PW-10")
				everything("PW-10")
			}
		case "with_statement":
			ParameterWriteTag("PW-9")
			everything("PW-9")
		case "assignment_expression":
			target(n.Fields["left"], "PW-1")
		case "augmented_assignment_expression":
			target(n.Fields["left"], "PW-2")
		case "update_expression":
			target(n.Fields["argument"], "PW-3")
		case "for_in_statement":
			target(n.Fields["left"], "PW-5")
		case "unary_expression":
			if len(n.Tokens) > 0 && n.Tokens[0] == "delete" {
				target(n.Fields["argument"], "PW-6")
			}
		case "variable_declarator":
			if n.Fields["value"] != nil {
				target(n.Fields["name"], "PW-7")
			} else {
				ParameterWriteTag("PW-N")
			}
		case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration", "enum_declaration", "internal_module", "module":
			// The declaration binds its name in the enclosing scope, so
			// the functions above it are marked, not the declared one.
			if name := n.Fields["name"]; name != nil && (name.Kind == "identifier" || name.Kind == "type_identifier") {
				ParameterWriteTag("PW-7")
				report("PW-7", name.Text, name)
				for _, f := range stack[:len(stack)-boolInt(pushed)] {
					entry(f).names[name.Text] = true
				}
			}
		}
		for _, c := range n.Children {
			walk(c, regular)
		}
		if pushed {
			stack = stack[:len(stack)-1]
		}
	}
	walk(root, nil)
	return out
}

// rawLineBreak reports a line feed or carriage return in a quoted string's
// text that no backslash escapes (a line continuation is valid).
func rawLineBreak(text string) bool {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
			if i+1 < len(text) && text[i] == '\r' && text[i+1] == '\n' {
				i++
			}
		case '\n', '\r':
			return true
		}
	}
	return false
}

// pwKey names a function-like node of one tree.
type pwKey struct {
	start uint32
	kind  string
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// markWritten sets Written on the named parameters w covers.
func markWritten(parameters []facts.ClientParameter, w *paramWrites) {
	if w == nil {
		return
	}
	for i := range parameters {
		if parameters[i].Name != "" && (w.all || w.names[parameters[i].Name]) {
			parameters[i].Written = true
		}
	}
}

// RefuseRecoveredParameters applies row PW-10 to a file tree-sitter
// recovered from invalid syntax: a missing token the detached tree does
// not show may hide a write, so every named parameter counts as written.
// The same holds for the reads of the client-url-incremental contract
// (T087): URL helper parameters count as written (row QM-2) and no `let`
// binding keeps its appending-writes proof (row QM-1) or its no-write
// proof (row FI-15, T111).
func RefuseRecoveredParameters(r *facts.RouteFacts) {
	if r == nil {
		return
	}
	// Row SB-K3 needs every write of the name.
	r.LazyLets = nil
	for _, scope := range r.URLScopes {
		for _, b := range scope.Bindings {
			v := b.Evaluation
			if v == nil {
				continue
			}
			if v.Incremental {
				v.Incremental, v.Writes = false, nil
				incrementalTag("QM-D")
			}
			// Row FI-15: a missing token may hide a write of the `let`.
			v.Unwritten = false
			for _, h := range v.Helpers() {
				// Row UB-3 needs every write seen.
				h.Destructuring = nil
				for i := range h.Parameters {
					if h.Parameters[i].Name != "" {
						h.Parameters[i].Written = true
					}
				}
			}
		}
	}
	refuse := func(parameters []facts.ClientParameter) {
		marked := false
		for i := range parameters {
			if parameters[i].Name != "" {
				parameters[i].Written = true
				marked = true
			}
			if p := parameters[i].Pattern; p != nil {
				p.Written = true
			}
		}
		if marked {
			ParameterWriteTag("PW-10")
		}
	}
	for _, parameters := range r.Parameters {
		refuse(parameters)
	}
	for _, f := range r.Returned {
		refuse(f.Parameters)
	}
}
