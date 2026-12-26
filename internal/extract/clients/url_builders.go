package clients

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// URL builders (rows UB-1 and UB-R1 of docs/extract/clients.md, "Wrapper
// objects, URL builders and document bases (T125)"). An endpoint module
// often composes each URL from a chain of one-line functions,
//
//	export const files = () => `${BASE_URL}/api/files`;
//	export const fileTrash = () => `${files()}/trash`;
//	export const trashedFile = (id) => `${fileTrash()}/${encodeURIComponent(id)}`;
//	export const restoreFile = (id) => `${trashedFile(id)}/restore`;
//
// deeper than the three-helper limit of the bounded evaluator. Beyond that
// limit a helper still runs when it is a URL builder, up to builderDepth
// nested helpers; any other helper stays dynamic there, as before.

// builderDepth bounds the nesting of helper calls a URL builder chain may
// reach (row UB-R1 beyond it).
const builderDepth = 8

// URLBuilderRows lists the rows of the URL builder claim table, in table
// order (TestURLBuilderContract keeps it 1:1 with the table).
var URLBuilderRows = []string{"UB-1", "UB-R1", "UB-2", "UB-R2", "UB-3", "UB-R3", "UB-4"}

var builderTagHook func(row string)

// SetURLBuilderTagHook installs (or, with nil, removes) the hook every
// branch of the URL builder rows reports its row to. Tests only.
func SetURLBuilderTagHook(hook func(row string)) { builderTagHook = hook }

func builderTag(row string) {
	if builderTagHook != nil {
		builderTagHook(row)
	}
}

// urlBuilder reports whether h is a URL builder (row UB-1): plain
// parameters without a default, a body that is exactly one return of a
// string literal, a call, a template or a `+` concatenation whose pieces are literals, numbers,
// names, member reads and calls whose callee is a name or a member read
// and whose arguments are such pieces themselves; no conditional, logical
// operator, object, array or function in it.
func urlBuilder(h *facts.URLHelper) bool {
	for _, p := range h.Parameters {
		if p.Name == "" || p.Default.Kind != "" || p.Written {
			return false
		}
	}
	if len(h.Body) != 1 || h.Body[0].Kind != "return_statement" {
		return false
	}
	e := h.Body[0].Expression
	switch {
	case e.Kind == "template_string" && !e.Invalid():
	case e.Kind == "binary_expression" && e.Operator() == "+":
	case e.Kind == "call_expression", e.Kind == "literal":
	default:
		return false
	}
	return builderPiece(e, 0)
}

// builderPiece reports whether e is a piece row UB-1 admits.
func builderPiece(e expr, depth int) bool {
	if depth > 8 {
		return false
	}
	switch e.Kind {
	case "literal", "number", "identifier":
		return true
	case "member_expression":
		return e.Object != nil && builderPiece(*e.Object, depth+1)
	case "template_string":
		if e.Invalid() {
			return false
		}
		for _, p := range e.Parts() {
			if !builderPiece(p, depth+1) {
				return false
			}
		}
		return true
	case "binary_expression":
		if e.Operator() != "+" || len(e.Parts()) != 2 {
			return false
		}
		return builderPiece(e.Parts()[0], depth+1) && builderPiece(e.Parts()[1], depth+1)
	case "call_expression":
		if e.Object == nil || e.Object.Kind != "identifier" && e.Object.Kind != "member_expression" || !builderPiece(*e.Object, depth+1) {
			return false
		}
		for _, a := range e.Args {
			if !builderPiece(a, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// memberBuilder resolves the callee `O.k` of a call to the builder member
// k of a plain object literal (row UB-2): O is a module-level `const` of
// the evaluated file or an import binding resolving to one (no
// namespace), bound to a plain object literal whose member k is an arrow
// function (URLBinding.Builders) that is a URL builder (row UB-1's shape),
// and the object is never written nor escapes: no member write in its
// file or an importer (Mutated, row CP-8), no in-file reference row CP-11
// refuses (Leaked), no importer escape but member calls of its own arrow
// members. It returns the context of the object's file and a copy of the
// helper keyed by that file, name and key. A callee whose object has such
// a member but fails a condition reports row UB-R2; any other callee
// returns ok false silently (the existing rules).
func (ev *evaluation) memberBuilder(c evaluationContext, callee expr) (evaluationContext, *facts.URLHelper, bool) {
	if callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind != "identifier" || callee.Name == "" {
		return c, nil, false
	}
	name := callee.Object.Name
	if _, _, local := c.env.get(name); local {
		return c, nil, false
	}
	b, at, ok, _ := ev.binding(c, name)
	if !ok {
		return c, nil, false
	}
	target, local := evaluationContext{file: c.file}, name
	if b.Module != "" {
		export := ev.r.modules.ImportBinding(c.file, b.Module, b.Export, "")
		var valid bool
		if target, b, valid = ev.imported(export); !valid {
			return c, nil, false
		}
		local = export.Name
	} else if at != 0 {
		return c, nil, false
	}
	v := b.Evaluation
	if v == nil || v.Builders[callee.Name] == nil {
		return c, nil, false
	}
	h := v.Builders[callee.Name]
	if !v.Constant || v.Mutated || v.Leaked || ev.r.writtenByImporter(target.file, local) || ev.r.escapedByImporterFor(target.file, local, v) || !h.Eligible || !urlBuilder(h) {
		builderTag("UB-R2")
		return c, nil, false
	}
	builderTag("UB-2")
	keyed := *h
	keyed.Identity = strings.Join([]string{"builder", target.file, local, callee.Name}, "\x00")
	return target, &keyed, true
}

// helperNode returns the node identity a helper's use is reported under
// (the calls' `helpers` attribute): a builder member's variable node, or
// the helper's own identity; "" for none.
func helperNode(h *facts.URLHelper) string {
	if strings.HasPrefix(h.Identity, "builder\x00") {
		return h.Owner
	}
	return h.Identity
}
