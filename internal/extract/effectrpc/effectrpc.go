// Package effectrpc links Effect RPC procedures, their handlers and the calls
// that run them (ADR 0137, docs/extract/effect-rpc.md): one rpc_procedure
// node per Rpc.make call, one rpc_call node per call of a client, and a
// calls_procedure edge when the call's tag names a procedure of the client's
// group. A form no row covers goes to the single default branch ER-D: nothing
// is claimed.
//
// It reads cached syntax (facts.RouteFacts with facts.EffectSyntax) and the
// TypeScript module resolver at link time, so nothing it decides is cached.
package effectrpc

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Framework is the framework and transport attribute of Effect RPC records.
const Framework = "effect-rpc"

// Diagnostic codes.
const (
	diagnosticTag   = "effect_rpc_tag_unread"
	diagnosticGroup = "effect_rpc_group_unread"
)

// Input carries the link-time inventories the linker reads.
type Input struct {
	TypeScript map[string]facts.Facts
	Modules    *typescript.ModuleResolver
	Sources    map[string][]byte
	Tests      testscope.Rules
	// Routes are the routes of the framework that serves the files: a Next.js
	// route file may hold an API of its own (row EH-S7).
	Routes []contract.Node
}

type linker struct {
	in          Input
	nodes       []contract.Node
	edges       []contract.Edge
	diagnostics []contract.Diagnostic
	diagnosed   map[string]bool
	// lineStarts are the offsets the lines of a file start at.
	// routed are the parameters that some call gives a router (servers.go).
	routed     map[string]bool
	lineStarts map[string][]int
	// http reads the values of the HTTP client, too (http_values.go).
	http bool
	// configured says which packages take their settings from somewhere else
	// than the environment.
	configured map[string]bool
	// collecting holds while the procedures and layers are collected.
	collecting bool

	indexes   map[string]*fileIndex
	names     map[string]value
	calls     map[string]value
	constants map[string]constantText
	services  map[string]*serviceValue
	running   map[string]bool

	// procedures are the Rpc.make calls in file order; definitions finds
	// one by file and end offset, tags by tag.
	procedures  []*procedure
	definitions map[string]*procedure
	tags        map[string][]*procedure
	// sends are the calls a function makes of the procedure a parameter
	// names (row ER-F1), by function.
	sends map[string][]send
	// importers says which exports production code imports.
	importers *importers
	// copies are the folders whose files are no code of the project.
	copies map[string]bool
	// members are the names a client can have a procedure under,
	// constantNames the last names of the constants the tags are written as.
	// aliases are the names of object entries that hold one.
	members, constantNames, aliases map[string]bool
	// emitted are the procedures that get a node, pending the calls of each
	// file.
	emitted []*procedure
	pending map[string][]sent
}

// Link emits the records of every Effect RPC procedure, handler and call of
// the repository. It does nothing in a repository that imports no RPC module
// of Effect.
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	l := linked(in)
	if l == nil {
		return nil, nil, nil
	}
	return l.nodes, l.edges, l.diagnostics
}

// linked runs the linker; nil in a repository without an RPC module.
func linked(in Input) *linker {
	paths := facts.Paths(in.TypeScript)
	if !imports(in.TypeScript, paths) {
		return nil
	}
	l := newLinker(in)
	// A group is read once every procedure is known, and a service once
	// every layer is: what the first two passes evaluated is read again.
	l.collecting = true
	for _, file := range paths {
		if l.takesPart(file) {
			l.define(file)
		}
	}
	for _, p := range l.procedures {
		l.tags[p.tag] = append(l.tags[p.tag], p)
		l.know(p.tag)
	}
	l.names, l.calls = map[string]value{}, map[string]value{}
	for _, file := range paths {
		if l.takesPart(file) {
			l.layers(file)
		}
	}
	l.names, l.calls = map[string]value{}, map[string]value{}
	l.collecting = false
	for _, file := range paths {
		if l.takesPart(file) {
			l.groupsOf(file)
		}
	}
	l.aliasesOf(paths)
	for _, p := range l.procedures {
		if p.entity && p.grouped {
			p.entity = false
		} else if p.entity {
			tag("ER-U1")
		}
	}
	for _, file := range paths {
		if l.takesPart(file) {
			l.handlersOf(file)
		}
	}
	l.helpers(paths)
	for _, file := range paths {
		if !l.copied(file) {
			l.callsOf(file)
		}
	}
	l.identities()
	for _, file := range paths {
		repeats := map[string]int{}
		for _, s := range l.pending[file] {
			l.emitCall(file, s, l.test(file), repeats)
		}
	}
	for _, p := range l.emitted {
		l.emit(p)
	}
	sort.SliceStable(l.nodes, func(i, j int) bool { return l.nodes[i].Identity < l.nodes[j].Identity })
	return l
}

func newLinker(in Input) *linker {
	return &linker{in: in, diagnosed: map[string]bool{}, indexes: map[string]*fileIndex{}, names: map[string]value{}, calls: map[string]value{}, constants: map[string]constantText{},
		services: map[string]*serviceValue{}, running: map[string]bool{}, definitions: map[string]*procedure{}, tags: map[string][]*procedure{}, sends: map[string][]send{}, members: map[string]bool{}, aliases: map[string]bool{}, pending: map[string][]sent{}, copies: map[string]bool{}}
}

func imports(files map[string]facts.Facts, paths []string) bool {
	for _, p := range paths {
		for _, imp := range files[p].Imports {
			if path, _, ok := libraryName(imp.Module, "*"); ok && (path == "rpc" || strings.HasPrefix(path, "rpc.")) {
				return true
			}
		}
	}
	return false
}

// takesPart reports a file whose Effect syntax was kept: one that imports an
// Effect package and names an RPC.
func (l *linker) takesPart(file string) bool {
	r := l.in.TypeScript[file].Routes
	return r != nil && r.Effect != nil && !l.copied(file)
}

// copied reports a file that is no code of the project (row ER-U3): one
// below a hidden folder, where a repository keeps copies of others to read
// (.repos/effect), or one of a package of the library itself.
func (l *linker) copied(file string) bool {
	dir := path.Dir(file)
	if v, ok := l.copies[dir]; ok {
		return v
	}
	v := false
	for d := dir; d != "." && d != "/"; d = path.Dir(d) {
		if strings.HasPrefix(path.Base(d), ".") {
			v = true
		}
	}
	for d := dir; !v; d = path.Dir(d) {
		if data, ok := l.in.Sources[path.Join(d, "package.json")]; ok {
			var m struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(data, &m)
			v = m.Name == "effect" || strings.HasPrefix(m.Name, "@effect/")
			break
		}
		if d == "." || d == "/" {
			break
		}
	}
	if v {
		tag("ER-U3")
	}
	l.copies[dir] = v
	return v
}

func (l *linker) diagnose(file, code string, s contract.Span, message string) {
	text := fmt.Sprintf("%s:%d:%d: %s", file, s.StartLine, s.StartColumn, message)
	if l.collecting && code != diagnosticTag || l.diagnosed[code+text] {
		return
	}
	l.diagnosed[code+text] = true
	l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: code, Message: text})
}

func (l *linker) test(file string) bool {
	return testscope.Classify(file, l.in.Tests) == testscope.Test
}

// providers are the functions of Layer that provide a service: effect ones
// get the effect that makes it, the others its value or a function for it.
var providers = map[string]bool{"effect.Layer.effect": true, "effect.Layer.scoped": true, "effect.Layer.succeed": false, "effect.Layer.sync": false, "effect.Layer.mock": false}

// layers records what a service is provided with outside tests (rows ER-C4
// and ER-A3).
func (l *linker) layers(file string) {
	if l.test(file) {
		return
	}
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || len(e.Args) == 0 {
			continue
		}
		callee, args := *e.Object, e.Args
		if callee.Kind == "call_expression" && callee.Object != nil && len(callee.Args) == 1 && len(args) == 1 {
			// Layer.effect(S)(E)
			callee, args = *callee.Object, append(append([]facts.RouteExpr(nil), callee.Args...), args...)
		}
		if len(args) != 2 || !named(callee, "effect", "scoped", "succeed", "sync", "mock") {
			continue
		}
		v := l.eval(file, c.Scope, callee)
		effectful, provides := providers[v.name]
		if v.kind != external || !provides {
			continue
		}
		if s := l.eval(file, c.Scope, args[0]); s.kind == service {
			l.services[s.service].implementations = append(l.services[s.service].implementations, site{file, c.Scope, args[1], c.Span.StartLine, effectful})
		}
	}
}

// servers are the functions that serve a group; the value says where they
// take it: 0 the first argument, 1 the property group of the first one.
var servers = map[string]int{"make": 0, "layer": 0, "toWebHandler": 0, "toHttpApp": 0, "toHttpAppWebsocket": 0, "toHttpEffect": 0, "toHttpEffectWebsocket": 0,
	"layerHttp": 1, "layerHttpRouter": 1}

// groupsOf reads every group of a file, the servers (rows ER-S1 and ER-S2),
// the clients and the cluster entities.
func (l *linker) groupsOf(file string) {
	test := l.test(file)
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil {
			continue
		}
		callee := *e.Object
		if named(callee, "make", "add", "merge", "omit", "prefix", "makeClient") {
			if v := l.eval(file, c.Scope, e); v.kind == effect && v.inner.kind == client && !test {
				l.root(v.inner.client.group, "")
			}
		}
		if len(e.Args) == 0 || callee.Kind != "member_expression" && callee.Kind != "identifier" {
			continue
		}
		v := l.eval(file, c.Scope, callee)
		if v.kind != external {
			continue
		}
		if v.name == "cluster.Entity.make" && len(e.Args) > 1 {
			for _, a := range append(e.Args[1].Parts(), e.Args[1].Args...) {
				if d := l.eval(file, c.Scope, a); d.kind == definition {
					d.def.entity = true
				}
			}
			continue
		}
		name, ok := strings.CutPrefix(v.name, "rpc.RpcServer.")
		at, known := servers[name]
		if !ok || !known || test {
			continue
		}
		g, address := e.Args[0], ""
		if at == 1 {
			o := g
			if o.Kind != "object" {
				continue
			}
			g = o.Properties()["group"]
			if p, ok := o.Properties()["path"]; ok && !o.Spread() {
				if text, _, ok := l.constant(file, c.Scope, p); ok && strings.HasPrefix(text, "/") {
					tag("ER-S2")
					address = text
				}
			}
		}
		if s := l.eval(file, c.Scope, g); s.kind == groupValue {
			tag("ER-S1")
			l.root(s.group, address)
		}
	}
}

// root marks the procedures of a served or called group.
func (l *linker) root(g *group, address string) {
	for _, e := range g.entries {
		e.def.rooted = true
		e.def.paths[e.path] = true
		if address != "" {
			e.def.serverPaths[address] = true
		}
	}
}

// identities names the procedure nodes before the calls link to them. A
// definition that groups hold only behind a prefix is no procedure under its
// bare tag.
func (l *linker) identities() {
	repeats := map[string]int{}
	add := func(p *procedure) {
		qualified := facts.Join(p.call.OwnerName, "PROCEDURE "+p.path)
		repeats[p.file+" "+qualified]++
		if n := repeats[p.file+" "+qualified]; n > 1 {
			qualified += fmt.Sprintf("@%d", n)
		}
		p.identity = facts.ID(rpc.KindProcedure, p.file, qualified)
		l.emitted = append(l.emitted, p)
	}
	for _, p := range l.procedures {
		if p.entity {
			continue
		}
		var used []string
		for path, v := range p.variants {
			if v.rooted || v.called || len(v.handlers) > 0 {
				used = append(used, path)
			}
		}
		if p.rooted || p.called || len(p.handlers) > 0 || len(used) == 0 {
			add(p)
		}
		sort.Strings(used)
		for _, path := range used {
			add(p.variants[path])
		}
	}
}

// aliasesOf records the names under which an object literal hands on a
// method of a client: { save: client.Save }.
func (l *linker) aliasesOf(paths []string) {
	for _, file := range paths {
		if !l.takesPart(file) {
			continue
		}
		for _, entries := range l.index(file).effect.Objects {
			for _, e := range entries {
				if e.Key != "" && e.Value.Kind == "member_expression" && l.members[e.Value.Name] {
					l.aliases[e.Key] = true
				}
			}
		}
	}
}

// emit writes a procedure with its handlers.
func (l *linker) emit(p *procedure) {
	span := p.call.Span
	_, _, qualified, _ := contract.ParseIdentity(p.identity)
	attrs := map[string]any{"framework": Framework, "transport": Framework, "path": p.path, "paths": []string{}, "status": rpc.Unrooted, "handler": nil, "procedure_type": nil}
	if p.stream != "" {
		attrs["procedure_type"] = p.stream
	}
	if p.test {
		attrs["scope"] = "test"
	}
	if p.rooted {
		paths := sorted(p.paths)
		attrs["path"], attrs["paths"], attrs["status"] = paths[0], paths, rpc.Rooted
	}
	if len(p.serverPaths) > 0 {
		attrs["server_paths"] = sorted(p.serverPaths)
	}
	l.handled(p, attrs)
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: rpc.KindProcedure, Level: 4, Identity: p.identity, Name: qualified[strings.LastIndex(qualified, "PROCEDURE "):], QualifiedName: qualified, File: p.file, Span: &span, ContentHash: p.call.Hash, Attributes: attrs})
	l.edges = append(l.edges, facts.Edge("contains", facts.ID("file", p.file, p.file), p.identity, p.file, span))
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
