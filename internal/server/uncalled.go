package server

import (
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// uncalledFacts reads what the verdicts of routes without a linked caller
// rest on (ADR 0114), at project scope when the server serves a project.
// calls are the repository's client calls the view has read already. ok is
// false for a scope that asks for test or documentation callers only: a
// route none of them calls is no statement about its callers.
//
// A source root filter is not applied: it chooses the routes and callers a
// view lists, and a call of another root may reach the route all the same.
func (h *apiHandler) uncalledFacts(rd *reader, runs []store.Run, calls []contract.Node, scope string) (facts uncalled.Facts, ok bool, err error) {
	if scope == scopeTest || scope == scopeDocumentation {
		return uncalled.Facts{}, false, nil
	}
	call := func(n contract.Node) bool { return inScope(n, scope) }
	file := func(_, label string) bool {
		n := contract.Node{}
		if label != "" {
			n.Attributes = map[string]any{"scope": label}
		}
		return inScope(n, scope)
	}
	opt := uncalled.Options{Repository: h.opt.Repository, Calls: calls, Runs: runs, Include: call, IncludeFile: file, MemberInclude: call, MemberIncludeFile: file}
	if h.opt.project == nil {
		facts, err = uncalled.Read(rd.ctx, rd.s, opt)
		return facts, err == nil, err
	}
	view, err := h.opt.project.view(rd.ctx)
	if err != nil {
		return uncalled.Facts{}, false, err
	}
	facts, err = uncalled.ReadProject(rd.ctx, rd.s, h.opt.project.names, view.Set.Links, opt)
	return facts, err == nil, err
}

// linkedCallers counts, per route, the calls of the scope that are linked
// to it from any source root. ids have none in the root a view filters by.
func linkedCallers(rd *reader, ids []string, calls []contract.Node, scope string, root *string) (map[string]int, error) {
	out := map[string]int{}
	if root == nil || scope == scopeTest || scope == scopeDocumentation {
		return out, nil
	}
	edges, err := rd.edges(ids, httpTransport.CallEdge, store.Incoming)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, c := range calls {
		in[c.Identity] = inScope(c, scope)
	}
	seen := map[[2]string]bool{}
	for _, e := range edges {
		if k := [2]string{e.Source, e.Target}; in[e.Source] && !seen[k] {
			seen[k] = true
			out[e.Target]++
		}
	}
	return out, nil
}

// addUncalled gives every route row without a caller here, in the project
// or among its possible callers a verdict, and the summary their counts.
func (h *apiHandler) addUncalled(rd *reader, runs []store.Run, summary *transportSummary, rows []routeRow, endpoints []contract.Node, scope string, root *string) error {
	open := map[string]int{}
	var ids []string
	for i, r := range rows {
		if r.CallerCount == 0 && valueOf(r.ProjectCallerCount) == 0 && valueOf(r.ProjectPossibleCallerCount) == 0 {
			open[r.ID] = i
			ids = append(ids, r.ID)
		}
	}
	if len(open) == 0 {
		return nil
	}
	calls, err := rd.nodes(httpTransport.CallKind)
	if err != nil {
		return err
	}
	facts, ok, err := h.uncalledFacts(rd, runs, calls, scope)
	if err != nil || !ok {
		return err
	}
	linked, err := linkedCallers(rd, ids, calls, scope, root)
	if err != nil {
		return err
	}
	briefs := make([]uncalled.Brief, 0, len(open))
	for _, n := range endpoints {
		i, ok := open[n.Identity]
		if !ok {
			continue
		}
		var b uncalled.Brief
		if c := linked[n.Identity]; c > 0 {
			b = uncalled.InOtherRoot(c).Brief()
		} else {
			b = facts.Route(uncalled.RouteOf(n)).Brief()
		}
		rows[i].Uncalled = &b
		briefs = append(briefs, b)
	}
	s := facts.Summary(briefs)
	summary.Uncalled = &s
	return nil
}

func valueOf(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
