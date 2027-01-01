// Package trpc links tRPC procedures and the calls that run them (ADR 0104,
// docs/extract/trpc.md): one rpc_procedure node per procedure written in a
// router, one rpc_call node per call of a tRPC client or server-side caller,
// and a calls_procedure edge when the call's path names a procedure of the
// client's router. A form no row covers goes to the single default branch
// TR-D: nothing is claimed.
//
// It reads cached syntax (facts.RouteFacts, facts.TRPCSyntax) and the
// TypeScript module resolver at link time, so nothing it decides is cached.
package trpc

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Transport is the transport attribute of tRPC records.
const Transport = "trpc"

// Input carries the link-time inventories the linker reads.
type Input struct {
	TypeScript map[string]facts.Facts
	Modules    *typescript.ModuleResolver
	Sources    map[string][]byte
	Tests      testscope.Rules
}

type linker struct {
	in          Input
	nodes       []contract.Node
	edges       []contract.Edge
	diagnostics []contract.Diagnostic
	diagnosed   map[string]bool

	indexes map[string]*fileIndex
	names   map[string]value
	calls   map[string]value
	running map[string]bool
	// frame is the call being read, nil outside every function; spreading
	// counts records inside records.
	frame     *frame
	spreading []int
	versions  map[string]version
	routers   map[string]*router
	// flattening guards against routers that contain each other.
	flattening map[*router]bool
	// procedures are the procedures found in a router, in the order found.
	procedures []*procedure
	// roots are the routers a client, a caller or an adapter serves outside
	// tests (rows TR-K8 and TR-K9).
	roots map[*router]bool
	// places are the procedures by where they are written (see place).
	places map[string]*procedure
	// adapterCalls are the adapters with the routers they serve.
	adapterCalls []serve
	// served are the functions that hand a parameter to an adapter as its
	// router, by file and scope, with the parameter's index (row TR-K9).
	served map[string]int
}

// Link emits the records of every tRPC router and client of the repository.
// It does nothing in a repository that imports no tRPC package.
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	r := Read(in)
	return r.Nodes, r.Edges, r.Diagnostics
}

// Read is Link with what a request to each procedure runs through.
func Read(in Input) Result {
	paths := facts.Paths(in.TypeScript)
	if !imports(in.TypeScript, paths) {
		return Result{}
	}
	l := &linker{in: in, diagnosed: map[string]bool{}, indexes: map[string]*fileIndex{}, names: map[string]value{}, calls: map[string]value{}, running: map[string]bool{},
		versions: map[string]version{}, routers: map[string]*router{}, flattening: map[*router]bool{}, roots: map[*router]bool{}, places: map[string]*procedure{}, served: map[string]int{}}
	for _, file := range paths {
		l.routerNodes(file)
	}
	l.madeProcedures()
	for _, file := range paths {
		l.adapters(file)
	}
	for _, file := range paths {
		l.fileCalls(file)
	}
	l.finish()
	sort.Slice(l.nodes, func(i, j int) bool { return l.nodes[i].Identity < l.nodes[j].Identity })
	return Result{Nodes: l.nodes, Edges: l.edges, Diagnostics: l.diagnostics, Procedures: l.servedProcedures()}
}

func imports(files map[string]facts.Facts, paths []string) bool {
	for _, p := range paths {
		for _, imp := range files[p].Imports {
			if strings.HasPrefix(imp.Module, "@trpc/") {
				return true
			}
		}
	}
	return false
}

func (l *linker) diagnose(file, code, severity string, s contract.Span, message string) {
	text := fmt.Sprintf("%s:%d:%d: %s", file, s.StartLine, s.StartColumn, message)
	if l.diagnosed[code+text] {
		return
	}
	l.diagnosed[code+text] = true
	l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: severity, Code: code, Message: text})
}

func (l *linker) test(file string) bool {
	return testscope.Classify(file, l.in.Tests) == testscope.Test
}

// routerNodes emits the procedures of the router literals of a file.
func (l *linker) routerNodes(file string) {
	f := l.in.TypeScript[file]
	if f.Routes == nil {
		return
	}
	inner := map[int]bool{}
	repeats := map[string]int{}
	for _, c := range f.Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || len(e.Args) == 0 || inner[end(e)] {
			continue
		}
		v := l.eval(file, c.Scope, e)
		if v.kind != routerValue || v.router.end != end(e) || v.router.file != file || len(v.router.inputs) > 0 {
			continue
		}
		owner := l.owner(file, c)
		l.entryNodes(v.router, owner, "", v.router.entries, inner, repeats)
	}
}

// madeProcedures emits the procedures that only the routers made by function
// calls hold, as an argument of the call does (row TR-K6).
func (l *linker) madeProcedures() {
	done := map[string]bool{}
	for {
		var keys []string
		for key := range l.routers {
			if !done[key] && strings.Contains(key, " in ") {
				keys = append(keys, key)
			}
		}
		if len(keys) == 0 {
			return
		}
		sort.Strings(keys)
		var emit func(entries []entry)
		emit = func(entries []entry) {
			for _, e := range entries {
				if e.nested {
					emit(e.record)
				} else if v := l.entryValue(e); v.kind == procedureValue && v.procedure.identity == "" {
					l.declaredProcedure(v.procedure, e.key)
				}
			}
		}
		for _, key := range keys {
			done[key] = true
			if r := l.routers[key]; len(r.inputs) == 0 {
				emit(r.entries)
			}
		}
	}
}

// owner is the name of the const a router literal is bound to, else the
// name of the declaration around it.
func (l *linker) owner(file string, c facts.ClientCall) string {
	owner := ""
	for name, b := range l.in.TypeScript[file].Routes.Scopes[c.Scope].Bindings {
		if b.Value.Kind == "call_expression" && end(b.Value) == end(c.Expression) && !strings.HasPrefix(name, "@") && (owner == "" || name < owner) {
			owner = name
		}
	}
	if owner != "" {
		return owner
	}
	return c.OwnerName
}

func (l *linker) entryNodes(r *router, owner, prefix string, entries []entry, inner map[int]bool, repeats map[string]int) {
	for _, e := range entries {
		if e.nested {
			l.entryNodes(r, owner, prefix+e.key+".", e.record, inner, repeats)
			continue
		}
		v := l.entryValue(e)
		switch v.kind {
		case procedureValue:
			tag("TR-K2")
			p := v.procedure
			switch {
			case p.identity != "":
			case p.file == r.file && p.end == end(e.expr):
				l.emitProcedure(p, facts.Join(owner, "PROCEDURE "+prefix+e.key), prefix+e.key, e.span, l.hash(e.file, e.span), repeats)
			default:
				l.declaredProcedure(p, e.key)
			}
		case routerValue:
			if e.expr.Kind == "call_expression" && v.router.file == r.file && v.router.end == end(e.expr) && len(v.router.inputs) == 0 {
				inner[end(e.expr)] = true
				l.entryNodes(v.router, owner, prefix+e.key+".", v.router.entries, inner, repeats)
			}
		default:
			tag("TR-D")
			if l.parameter(e.file, e.scope, e.expr) {
				// Each call of the function gives it a value.
				continue
			}
			if looksLikeProcedure(e.expr) {
				l.diagnose(e.file, "trpc_procedure_unproven", "info", e.span, fmt.Sprintf("%s is not read as a procedure: its builder does not come from initTRPC in a form Graphvein reads.", prefix+e.key))
			} else {
				l.diagnose(e.file, "trpc_subrouter_unresolved", "info", e.span, fmt.Sprintf("%s is not read: its value is neither a procedure nor a router in a form Graphvein reads.", prefix+e.key))
			}
		}
	}
}

func looksLikeProcedure(e facts.RouteExpr) bool {
	return e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "member_expression" && procedureKinds[e.Object.Name]
}

// declaredProcedure emits a procedure that is written outside a router
// literal, usually as a const of its own (row TR-K2).
func (l *linker) declaredProcedure(p *procedure, key string) {
	name, s := key, contract.Span{}
	if t := l.in.TypeScript[p.file].TRPC; t != nil {
		if d, ok := t.Procedures[p.end]; ok {
			name, s = d.Name, d.Span
		}
	}
	if s == (contract.Span{}) {
		if c := l.index(p.file).ending[p.end]; c != nil {
			s = c.Span
		}
	}
	owner := ""
	if c := l.index(p.file).ending[p.end]; c != nil && c.OwnerName != name {
		owner = c.OwnerName
	}
	l.emitProcedure(p, facts.Join(owner, "PROCEDURE "+name), name, s, l.hash(p.file, s), l.repeats(p.file))
}

// hash is the content hash of a span's text.
func (l *linker) hash(file string, s contract.Span) string {
	source := l.in.Sources[file]
	from, to := -1, -1
	line, start := 1, 0
	for i := 0; i <= len(source); i++ {
		if line == s.StartLine && i-start == s.StartColumn {
			from = i
		}
		if line == s.EndLine && i-start == s.EndColumn {
			to = i
			break
		}
		if i < len(source) && source[i] == '\n' {
			line, start = line+1, i+1
		}
	}
	if from < 0 || to < from {
		return contract.ContentHash(nil)
	}
	return contract.ContentHash(source[from:to])
}

// repeats counts the identities of procedures declared outside routers.
func (l *linker) repeats(file string) map[string]int {
	out := map[string]int{}
	for _, p := range l.procedures {
		if p.file == file {
			_, _, q, _ := contract.ParseIdentity(p.identity)
			out[strings.SplitN(q, "@", 2)[0]]++
		}
	}
	return out
}

func (l *linker) emitProcedure(p *procedure, qualified, relative string, s contract.Span, hash string, repeats map[string]int) {
	repeats[qualified]++
	name := qualified[strings.LastIndex(qualified, "PROCEDURE "):]
	if n := repeats[qualified]; n > 1 {
		qualified += fmt.Sprintf("@%d", n)
	}
	p.identity = facts.ID(rpc.KindProcedure, p.file, qualified)
	p.key = relative
	p.paths = map[string]bool{}
	p.at = s
	l.procedures = append(l.procedures, p)
	attrs := map[string]any{"framework": "trpc", "transport": Transport, "procedure_type": p.kind, "path": relative, "paths": []string{}, "status": rpc.Unrooted, "handler": nil}
	if l.test(p.file) {
		attrs["scope"] = "test"
	}
	if v := p.root.version; v.text != "" {
		attrs["assumes"], attrs["assumption_texts"] = []string{AssumeVersion}, []string{v.text}
	}
	if v := p.root.version.locked; v != "" {
		attrs["version_read"] = v
	}
	if p.resolver != nil && isFunction(*p.resolver) {
		attrs["handler_inline"] = true
	}
	if handler := l.resolver(p); handler != "" {
		attrs["handler"] = handler
		l.edges = append(l.edges, facts.Edge(rpc.EdgeExposes, handler, p.identity, p.file, s))
	}
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: rpc.KindProcedure, Level: 4, Identity: p.identity, Name: name, QualifiedName: qualified, File: p.file, Span: &s, ContentHash: hash, Attributes: attrs})
	l.edges = append(l.edges, facts.Edge("contains", facts.ID("file", p.file, p.file), p.identity, p.file, s))
}

// resolver is the function a procedure's resolver argument names; "" for a
// function written in place, which the procedure's own span covers.
func (l *linker) resolver(p *procedure) string {
	if p.resolver == nil || p.resolver.Kind != "identifier" {
		return ""
	}
	b, at, ok := clients.Binding(l.in.TypeScript, p.file, p.scope, p.resolver.Name)
	if !ok || b.Value.Invalid() || b.Mutable {
		return ""
	}
	return l.functionOf(p.file, at, p.resolver.Name, b, "")
}

// functionOf is the function a binding names, or the member of a namespace
// import; "" when it is not one stored function.
func (l *linker) functionOf(file string, at int, name string, b facts.RouteBinding, member string) string {
	identity := ""
	switch {
	case b.Module != "":
		if member != "" && b.Export != "*" {
			return ""
		}
		if e := l.in.Modules.ImportBinding(file, b.Module, b.Export, member); !e.External && !e.Ambiguous && !e.Aliased {
			identity = e.Identity
		}
	case member == "" && at == 0 && b.Value.Kind == "function":
		for _, n := range l.in.TypeScript[file].Nodes {
			if n.QualifiedName == name && n.Kind == "function" {
				if identity != "" {
					return ""
				}
				identity = n.Identity
			}
		}
	}
	kind, target, _, err := contract.ParseIdentity(identity)
	if err != nil || kind != "function" || typescript.Rejected(l.in.TypeScript[target]) {
		return ""
	}
	return identity
}

// resolverCalls adds a calls edge from a procedure to every function its
// resolver calls, when the resolver is written in place (row TR-K10): the
// procedure is then the only record of that code. A call inside a function
// with a node of its own is that function's call already.
func (l *linker) resolverCalls(p *procedure) {
	if p.resolver == nil || !isFunction(*p.resolver) {
		return
	}
	self := l.index(p.file).ending[p.end]
	if self == nil {
		return
	}
	evidence := map[string][]contract.Evidence{}
	for _, c := range l.in.TypeScript[p.file].Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || e.Offset < p.resolver.Offset || end(e) > end(*p.resolver) || c.Owner != self.Owner {
			continue
		}
		name, member := e.Object.Name, ""
		if e.Object.Kind == "member_expression" && e.Object.Object != nil && e.Object.Object.Kind == "identifier" {
			name, member = e.Object.Object.Name, e.Object.Name
		} else if e.Object.Kind != "identifier" {
			continue
		}
		b, at, ok := clients.Binding(l.in.TypeScript, p.file, c.Scope, name)
		if !ok || b.Value.Invalid() || b.Mutable {
			continue
		}
		if target := l.functionOf(p.file, at, name, b, member); target != "" {
			tag("TR-K10")
			evidence[target] = append(evidence[target], contract.Evidence{File: p.file, Span: c.Span})
		}
	}
	targets := make([]string, 0, len(evidence))
	for t := range evidence {
		targets = append(targets, t)
	}
	sort.Strings(targets)
	for _, t := range targets {
		l.edges = append(l.edges, contract.Edge{Type: "edge", Kind: "calls", Source: p.identity, Target: t, Provenance: "fact", Confidence: 1, Evidence: evidence[t]})
	}
}

// finish writes the composed paths of every procedure below a root (rows
// TR-K8 and TR-K9). A root that another root mounts is not one of its own.
func (l *linker) finish() {
	var roots []*router
	mounted := map[*router]bool{}
	for r := range l.roots {
		roots = append(roots, r)
	}
	sort.Slice(roots, func(i, j int) bool {
		if roots[i].file != roots[j].file {
			return roots[i].file < roots[j].file
		}
		if roots[i].end != roots[j].end {
			return roots[i].end < roots[j].end
		}
		return roots[i].key < roots[j].key
	})
	// In a fixed order: flatten reports what it finds as it goes.
	for _, r := range roots {
		for m := range l.flatten(r).mounted {
			mounted[m] = true
		}
	}
	for _, r := range roots {
		if mounted[r] {
			continue
		}
		for path, p := range l.flatten(r).procedures {
			if p.paths != nil {
				p.paths[path] = true
				if p.builders == nil {
					p.builders = map[string]logincheck.Builders{}
				}
				p.builders[path] = l.flatten(r).builders[path]
			}
		}
	}
	at := map[string]int{}
	for i, n := range l.nodes {
		at[n.Identity] = i
	}
	for _, p := range l.procedures {
		l.resolverCalls(p)
		if len(p.paths) == 0 {
			continue
		}
		paths := make([]string, 0, len(p.paths))
		for path := range p.paths {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		attrs := l.nodes[at[p.identity]].Attributes
		attrs["path"], attrs["paths"], attrs["status"] = paths[0], paths, rpc.Rooted
	}
}
