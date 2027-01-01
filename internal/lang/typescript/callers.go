package typescript

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// CallerRows are the rows of docs/lang/callers.md that this package claims,
// in document order: which record is the caller of a call (CW), and what
// `new X()` calls (NX). A contract test keeps them 1:1 with the document and
// with the branches that report them.
var CallerRows = []string{"CW-1", "CW-2", "CW-3", "CW-4", "CW-5", "CW-6", "CW-U", "NX-1", "NX-2", "NX-3", "NX-4", "NX-U"}

// callerTagHook receives the row of every caller decision; only tests set it.
var callerTagHook func(string)

func callerTag(row string) {
	if callerTagHook != nil {
		callerTagHook(row)
	}
}

// inPlaceKinds are the records whose span is a registration that may hold the
// function it registers (row CW-2).
var inPlaceKinds = map[string]bool{"route": true, "ipc_command": true, "rpc_procedure": true, "server_action": true, "cli_command": true, "mcp_tool": true}

// place is a position in a file, in the order of the text.
type place struct{ line, column int }

func (p place) before(q place) bool {
	return p.line < q.line || p.line == q.line && p.column < q.column
}

// registration is a part of the file whose functions without a record belong
// to one or more records: a path list registers several.
type registration struct {
	from, end place
	ids       []string
}

// inPlaceFile is what row CW-2 reads of one file.
type inPlaceFile struct {
	registrations []registration
	// functions holds the start of the innermost function without a record
	// around each call, starts the start of every declaration.
	functions map[contract.Span]place
	starts    map[string]place
	// calls are the file's calls by where they end: no two end together.
	// chains are those that a longer chain starts with, by their start.
	calls  map[place]facts.Call
	chains map[place][]facts.Call
}

func newInPlaceFile(f Facts) *inPlaceFile {
	in := &inPlaceFile{functions: map[contract.Span]place{}, starts: map[string]place{}, calls: map[place]facts.Call{}, chains: map[place][]facts.Call{}}
	for _, c := range f.Calls {
		start, end := place{c.Span.StartLine, c.Span.StartColumn}, place{c.Span.EndLine, c.Span.EndColumn}
		if c.FuncLine > 0 {
			in.functions[c.Span] = place{c.FuncLine, c.FuncColumn}
		}
		in.calls[end] = c
		if c.StaticName != "" {
			in.chains[start] = append(in.chains[start], c)
		}
	}
	for _, d := range f.Nodes {
		if d.Span != nil {
			in.starts[d.Identity] = place{d.Span.StartLine, d.Span.StartColumn}
		}
	}
	return in
}

// add gives the record n the functions written in its registration: in the
// argument list of the call that registers, which is the last one of the
// record's span. What stands in an earlier call of the same chain is not
// part of it, but for a remote procedure. A record that is a declaration has no such call; its span is
// the registration.
func (in *inPlaceFile) add(n contract.Node) {
	start, end := place{n.Span.StartLine, n.Span.StartColumn}, place{n.Span.EndLine, n.Span.EndColumn}
	if c, isCall := in.calls[end]; !isCall {
		in.put(start, end, n.Identity)
	} else if c.ArgsLine > 0 {
		in.put(place{c.ArgsLine, c.ArgsColumn}, end, n.Identity)
	}
	if n.Kind == "rpc_procedure" {
		// Every call of its chain builds this one procedure: a middleware
		// of `.use(...)` runs for it.
		in.put(start, end, n.Identity)
	}
	if n.Kind == "cli_command" && n.Attributes["handler"] == "inline" {
		if c, ok := in.action(start, end); ok {
			in.put(place{c.ArgsLine, c.ArgsColumn}, place{c.Span.EndLine, c.Span.EndColumn}, n.Identity)
		}
	}
}

// action is the last `.action(...)` of the command's own part of a chain,
// which ends at the next `.command(...)`: commander keeps one action.
func (in *inPlaceFile) action(start, end place) (found facts.Call, ok bool) {
	stop := place{}
	for _, c := range in.chains[start] {
		at := place{c.Span.EndLine, c.Span.EndColumn}
		if c.StaticName == "command" && end.before(at) && (stop == place{} || at.before(stop)) {
			stop = at
		}
	}
	last := end
	for _, c := range in.chains[start] {
		at := place{c.Span.EndLine, c.Span.EndColumn}
		if c.StaticName == "action" && last.before(at) && (stop == place{} || at.before(stop)) {
			last, found, ok = at, c, true
		}
	}
	return found, ok && found.ArgsLine > 0
}

func (in *inPlaceFile) put(from, end place, id string) {
	i := slices.IndexFunc(in.registrations, func(r registration) bool { return r.from == from && r.end == end })
	if i < 0 {
		i = len(in.registrations)
		in.registrations = append(in.registrations, registration{from: from, end: end})
	}
	if ids := in.registrations[i].ids; !slices.Contains(ids, id) {
		in.registrations[i].ids = append(ids, id)
	}
}

// around returns the innermost registration that holds the function around
// the call at s, unless source is a declaration written in the registration.
func (in *inPlaceFile) around(s contract.Span, source string) *registration {
	fn, ok := in.functions[s]
	if !ok {
		return nil
	}
	var found *registration
	for i := range in.registrations {
		r := &in.registrations[i]
		if fn.before(r.from) || r.end.before(place{s.EndLine, s.EndColumn}) {
			continue
		}
		if start, declared := in.starts[source]; declared && !start.before(r.from) && !(start == r.from && strings.HasPrefix(source, "variable:")) {
			continue
		}
		if found == nil || found.from.before(r.from) || found.from == r.from && r.end.before(found.end) {
			found = r
		}
	}
	return found
}

// InPlaceCallers makes a route, remote procedure, server action, command or
// tool the caller of what a function written in place of its registration
// calls (row CW-2 of docs/lang/callers.md). Such a function has no record of
// its own. A call that no named function holds has that one caller; a call in
// a named function that registers keeps the function as a second one.
// Unresolved calls name the same caller.
func InPlaceCallers(files map[string]Facts, nodes []contract.Node, edges []contract.Edge) []contract.Edge {
	read := map[string]*inPlaceFile{}
	for _, n := range nodes {
		f, ok := files[n.File]
		if !ok || !inPlaceKinds[n.Kind] || n.Span == nil {
			continue
		}
		in := read[n.File]
		if in == nil {
			in = newInPlaceFile(f)
			read[n.File] = in
		}
		in.add(n)
	}
	if len(read) == 0 {
		return edges
	}
	for _, in := range read {
		for _, r := range in.registrations {
			sort.Strings(r.ids)
		}
	}
	type key struct{ source, target string }
	at := map[key]int{}
	for i, e := range edges {
		if e.Kind == "calls" {
			at[key{e.Source, e.Target}] = i
		}
	}
	add := func(e contract.Edge) {
		k := key{e.Source, e.Target}
		i, ok := at[k]
		if !ok {
			at[k] = len(edges)
			edges = append(edges, e)
			return
		}
		old := &edges[i]
		old.Evidence = append(slices.Clone(old.Evidence), e.Evidence...)
		slices.SortStableFunc(old.Evidence, func(a, b contract.Evidence) int {
			return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Span.StartLine, b.Span.StartLine), cmp.Compare(a.Span.StartColumn, b.Span.StartColumn))
		})
		old.Evidence = slices.Compact(old.Evidence)
		if old.Provenance != "fact" && e.Provenance == "fact" {
			old.Provenance, old.Confidence = e.Provenance, e.Confidence
		}
	}
	for i, last := 0, len(edges); i < last; i++ {
		e := edges[i]
		if e.Kind != "calls" {
			continue
		}
		kind, _, _ := strings.Cut(e.Source, ":")
		if inPlaceKinds[kind] {
			continue
		}
		var kept []contract.Evidence
		moved := false
		for _, v := range e.Evidence {
			in := read[v.File]
			if in == nil {
				kept = append(kept, v)
				continue
			}
			r := in.around(v.Span, e.Source)
			if r == nil {
				kept = append(kept, v)
				continue
			}
			callerTag("CW-2")
			for _, id := range r.ids {
				copy := e
				copy.Source, copy.Evidence = id, []contract.Evidence{v}
				add(copy)
			}
			if kind == "function" || kind == "method" {
				kept = append(kept, v)
			} else {
				moved = true
			}
		}
		if moved {
			edges[i].Evidence = kept
		}
	}
	edges = slices.DeleteFunc(edges, func(e contract.Edge) bool { return e.Kind == "calls" && len(e.Evidence) == 0 })
	for file, in := range read {
		for i := range files[file].UnknownSites {
			site := &files[file].UnknownSites[i]
			source := ""
			if site.Caller != nil {
				source = *site.Caller
			}
			if kind, _, _ := strings.Cut(source, ":"); kind == "function" || kind == "method" {
				continue
			}
			if r := in.around(site.Span, source); r != nil {
				site.Caller = &r.ids[0]
			}
		}
	}
	return edges
}
