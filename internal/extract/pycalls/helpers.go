package pycalls

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Declared request helpers (clients.request_helpers, ADR 0108; section
// "Declarations" of docs/contract/claims/outbound-http.md): a function
// whose request's whole URL is one of its parameters (reason
// url_from_parameter) and that the user declared sends a request to the
// URL its callers pass. Its own request becomes status wrapper (its
// callers make the real requests), and the URL argument of each call site
// is read as a call there: one client_call per site, at the site's line,
// placed by the SI rows like any other call, with the declaration's
// assumption on every record it makes. Only the module-level functions a
// call site names through the resolver (a name or an imported module's
// attribute) are followed; methods and nested functions are not (their
// sites stay unread). A call site whose argument cannot be bound to the
// parameter (a splat, more positional arguments than parameters) or whose
// line cannot be read is not followed.

// helperUse is one declared helper the pass met.
type helperUse struct {
	function string
	// param is the URL parameter's name; method, library and head are
	// those of the helper's own request.
	param, method, library, head string
	// inner are the indexes in linker.nodes of the helper's own calls.
	inner []int
	// sites counts the call sites followed.
	sites int
}

// followHelpers reads the call sites of every declared helper met.
func (l *linker) followHelpers(states map[string]*fileState) {
	if len(l.helpers) == 0 {
		return
	}
	files := make([]string, 0, len(l.in.Python))
	for f, x := range l.in.Python {
		if x.Python != nil && len(x.Python.HelperCalls) > 0 {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	duplicates := map[string]int{}
	for _, file := range files {
		p := l.in.Python[file].Python
		var lines []int
		for _, hc := range p.HelperCalls {
			e := hc.Expression
			if e.Object == nil {
				continue
			}
			b := l.in.Modules.Callable(file, hc.Scope, facts.CompactPython(e.Object.Text))
			use := l.helpers[b.Identity]
			if b.External || b.Identity == "" || use == nil || b.Scope != 0 {
				continue
			}
			arg, ok := bindParameter(l.in.Python[b.File].Python, b.Syntax.ClassScope, use.param, e)
			if !ok {
				tag("declared/helper-site-unbound")
				continue
			}
			if lines == nil {
				if lines = l.lineStarts(file); lines == nil {
					tag("declared/helper-site-unread")
					break
				}
			}
			span, ok := spanAt(lines, e.Offset)
			if !ok {
				continue
			}
			st := states[file]
			if st == nil {
				st = newFileState(file, p, l.in.Modules)
				states[file] = st
			}
			owner, ownerName, ok := siteOwner(file, p, hc.Scope)
			if !ok {
				tag("declared/helper-site-unbound")
				continue
			}
			tag("declared/helper-site")
			use.sites++
			l.site(st, use, arg, facts.PythonOutboundCall{Scope: hc.Scope, Span: span, Owner: owner, OwnerName: ownerName}, duplicates)
		}
	}
	for _, use := range l.helpers {
		for _, i := range use.inner {
			l.nodes[i].Attributes["request_helper_call_sites"] = use.sites
		}
	}
}

// bindParameter is the argument a call passes for a helper's parameter:
// the keyword of its name, else the positional argument at its index.
// A splat, or more positional arguments than the helper has parameters
// (a *args the scope does not list), binds nothing.
func bindParameter(p *facts.PythonFacts, scope int, param string, call facts.RouteExpr) (facts.RouteExpr, bool) {
	if p == nil || scope <= 0 || scope >= len(p.Scopes) {
		return facts.RouteExpr{}, false
	}
	sc := p.Scopes[scope]
	params := sc.Parameters
	// positional is how many parameters a positional argument can bind:
	// those before a bare `*` or `*args` (keyword-only after it).
	positional := len(params)
	if sc.KeywordOnlyAt > 0 && sc.KeywordOnlyAt-1 < positional {
		positional = sc.KeywordOnlyAt - 1
	}
	for _, k := range call.Keywords() {
		if k.Name == "" {
			return facts.RouteExpr{}, false
		}
		if k.Name == param {
			for i := 0; i < sc.PositionalOnly && i < len(params); i++ {
				if params[i] == param {
					// A positional-only parameter: the keyword raises.
					return facts.RouteExpr{}, false
				}
			}
			return k.Value, true
		}
	}
	if len(call.Args) > positional {
		return facts.RouteExpr{}, false
	}
	for i, a := range call.Args {
		if a.Kind == "list_splat" || a.Kind == "dictionary_splat" {
			return facts.RouteExpr{}, false
		}
		if params[i] == param {
			return a, true
		}
	}
	return facts.RouteExpr{}, false
}

// siteOwner is the function (or the file, at module level) a call site
// is in.
func siteOwner(file string, p *facts.PythonFacts, scope int) (string, string, bool) {
	if scope == 0 {
		return facts.ID("file", file, file), "", true
	}
	id := scopeIdentity(p, scope)
	if id == "" {
		return "", "", false
	}
	return id, p.Scopes[scope].Name, true
}

// lineStarts reads a file's line start offsets from the text the index
// read; nil when the text is not available or holds a lone carriage
// return (the parser's rows would then differ from the lines counted).
func (l *linker) lineStarts(file string) []int {
	if l.in.Source == nil {
		return nil
	}
	data, ok := l.in.Source(file)
	if !ok || bytes.Contains(bytes.ReplaceAll(data, []byte("\r\n"), nil), []byte("\r")) {
		return nil
	}
	starts := []int{0}
	for i, b := range data {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// spanAt is the one-point span of a byte offset (1-based line, 0-based
// column, as the parser's spans).
func spanAt(starts []int, offset int) (contract.Span, bool) {
	if offset < 0 {
		return contract.Span{}, false
	}
	i := sort.Search(len(starts), func(i int) bool { return starts[i] > offset }) - 1
	if i < 0 {
		return contract.Span{}, false
	}
	return contract.Span{StartLine: i + 1, StartColumn: offset - starts[i], EndLine: i + 1, EndColumn: offset - starts[i]}, true
}

// site emits the call a declared helper's call site makes: the argument
// read as the request's URL, with the helper's method and library.
func (l *linker) site(st *fileState, use *helperUse, arg facts.RouteExpr, c facts.PythonOutboundCall, duplicates map[string]int) {
	file := st.file
	ev := evaluator{f: st}
	q := request{library: use.library, head: use.head, method: use.method, url: arg, hasURL: true}
	alts := ev.eval(arg, c.Scope, 0)
	text := outbound.MaskURLText(mask(urlText(arg), alts))
	name := q.method + " " + text
	qualified := facts.Join(c.OwnerName, name)
	duplicates[file+"#"+qualified]++
	if n := duplicates[file+"#"+qualified]; n > 1 {
		qualified += fmt.Sprintf("@%d", n)
	}
	id := facts.ID("client_call", file, qualified)
	for _, n := range l.nodes {
		if n.Identity == id {
			// The site's own request was read already (a recognised call
			// of the same text): never two records of one identity.
			return
		}
	}
	attrs := map[string]any{"library": q.library, "language": "python", "method": q.method, "url_expression": text, "wrapper": nil, "base": "none",
		"declared_request_helper": use.function}
	scope := testscope.Classify(file, l.in.Tests)
	if scope == testscope.Test {
		attrs["scope"] = "test"
	}
	several := len(alts) > 1
	if several {
		attrs["may_call_one_of"] = len(alts)
	}
	var entries []pathEntry
	for _, alt := range alts {
		e := l.alternative(st, ev, c, q, alt, attrs, id, several, string(scope))
		if e["status"] == "linked" {
			list, _ := e["assumes"].([]string)
			e["assumes"] = append(append([]string(nil), list...), outbound.AssumeDeclaredHelper)
		}
		entries = append(entries, e)
	}
	statuses := map[string]bool{}
	for _, e := range entries {
		statuses[e["status"].(string)] = true
	}
	status := "dynamic"
	for _, s := range []string{"linked", "ambiguous", "test_only", "external", "unplaced", "wrapper", "unmatched", "dynamic"} {
		if statuses[s] {
			status = s
			break
		}
	}
	attrs["status"] = status
	paths := make([]any, len(entries))
	for i, e := range entries {
		paths[i] = map[string]any(e)
	}
	attrs["paths"] = paths
	if len(entries) == 1 {
		for _, k := range []string{"service_identity", "unplaced_reason", "external_host", "suggested_target", "declared_base"} {
			if v, ok := entries[0][k]; ok {
				attrs[k] = v
			}
		}
	}
	span := c.Span
	data, _ := json.Marshal(attrs)
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: id, Name: name, QualifiedName: qualified,
		File: file, Span: &span, ContentHash: contract.ContentHash(data), Attributes: attrs})
	l.edges = append(l.edges, facts.Edge("contains", c.Owner, id, file, c.Span))
}
