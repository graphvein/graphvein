package server

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/traverse"
)

// This file holds "Shares code with" of GET /api/v0/api/endpoint (T104,
// rows EF-34 and EF-35 of docs/contract/claims/entry-points.md): the
// other entry points (routes, Tauri commands, server actions, CLI
// commands, MCP tools) whose handlers reach a repository function the
// endpoint's handler reaches, through stored calls edges, within the
// chain depth. Each is listed once, with the first shared function (the
// one on the shortest pair of paths) and the steps from both entry
// points. A pair of paths with an inferred step, or an inferred CLI or
// MCP record at either end, is inferred; the endpoint's assumptions and
// the entry's are kept apart (self_assumptions, entry_assumptions), so an
// inferred endpoint's assumptions are never shown as the entry's. A fact
// is found on fact edges only.

// sharesNote says what the list is: stored calls only, so a lower bound.
const sharesNote = "entry points whose handlers reach the same repository functions through stored calls within the depth; calls Graphvein could not link are not followed, so this list is a lower bound, never \"shares no code\""

// sharesCode is the section of /endpoint.
type sharesCode struct {
	// Depth is the chain depth used: the steps from either entry point to
	// the shared function, the handler edge included.
	Depth int `json:"depth"`
	// Capped is true when a walk reached the chain's member cap: entry
	// points beyond it are not listed.
	Capped  bool         `json:"capped"`
	Note    string       `json:"note"`
	Entries []shareEntry `json:"entries"`
}

// shareEntry is one entry point sharing code with the endpoint.
type shareEntry struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Transport string `json:"transport"`
	// Name is what a user types or sees (entrypoint.DisplayName): a
	// command's program and path, a tool's name, a route's method and
	// path.
	Name string `json:"name"`
	File string `json:"file"`
	Line *int   `json:"line"`
	// Tier is the pair's: inferred ("may share") when any step of either
	// path or either end's record is inferred.
	Tier string `json:"tier"`
	// EntryTier is the listed entry point's own record tier (a route,
	// Tauri command or server action is always a fact), so a reader marks
	// only an inferred record as one.
	EntryTier string `json:"entry_tier"`
	// Confidence is the weakest inferred step's confidence, null for a
	// fact and for a pair inferred only by an inferred record.
	Confidence *float64 `json:"confidence"`
	// SelfAssumptions are the endpoint's own record assumptions (the
	// inferred steps on its side are its handler edge, which rests on
	// them); EntryAssumptions the listed entry point's. Kept apart so a
	// reader states the endpoint's once and gives each entry only its
	// own (row EF-35).
	SelfAssumptions  []assumptionDoc `json:"self_assumptions,omitempty"`
	EntryAssumptions []assumptionDoc `json:"entry_assumptions,omitempty"`
	Shared           sharedFunction  `json:"shared"`
	// StepsFromThis and StepsFromOther count the edges from each entry
	// point to the shared function: its handler edge and the calls.
	StepsFromThis  int `json:"steps_from_this"`
	StepsFromOther int `json:"steps_from_other"`
}

type sharedFunction struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	File string `json:"file"`
	Line *int   `json:"line"`
}

// sharePath is the walk state of one function: its distance and the
// weakest inferred step on the way (confidence 1 and inferred false on
// fact edges).
type sharePath struct {
	steps    int
	conf     float64
	inferred bool
}

func (p sharePath) then(e contract.Edge) sharePath {
	if e.Provenance != "fact" {
		p.inferred = true
		if e.Confidence < p.conf {
			p.conf = e.Confidence
		}
	}
	p.steps++
	return p
}

// exposeKinds are the handler edge kinds of every transport, and the
// transport each one ends at.
func exposeKinds() ([]string, map[string]transport) {
	var kinds []string
	by := map[string]transport{}
	for _, t := range transports {
		kinds = append(kinds, t.ExposeEdge)
		by[t.ExposeEdge] = t
	}
	return kinds, by
}

// computeShares builds the section for one endpoint: a fact pass on fact
// edges between fact records, then a pass on every edge for the entry
// points the fact pass did not find. tier fact keeps the fact entries
// only.
func computeShares(rd *reader, t transport, endpoint contract.Node, depth int, scope, tier string) (*sharesCode, error) {
	tagRow("EF-34")
	out := &sharesCode{Depth: depth, Note: sharesNote, Entries: []shareEntry{}}
	found := map[string]bool{}
	for _, allowInferred := range []bool{false, true} {
		if allowInferred && tier == tierFact {
			break
		}
		entries, capped, err := sharesPass(rd, t, endpoint, depth, scope, allowInferred)
		if err != nil {
			return nil, err
		}
		out.Capped = out.Capped || capped
		for _, e := range entries {
			if found[e.ID] || (tier == tierInferred && e.Tier == tierFact) {
				found[e.ID] = true
				continue
			}
			found[e.ID] = true
			out.Entries = append(out.Entries, e)
		}
	}
	order := map[string]int{}
	for i, tr := range transports {
		order[tr.Name] = i
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if order[a.Transport] != order[b.Transport] {
			return order[a.Transport] < order[b.Transport]
		}
		if ta, tb := a.StepsFromThis+a.StepsFromOther, b.StepsFromThis+b.StepsFromOther; ta != tb {
			return ta < tb
		}
		return a.ID < b.ID
	})
	return out, nil
}

// sharesPass is one pass: down from the endpoint's handlers through calls
// (the functions it reaches, with their steps), then up from those
// functions through calls to every handler edge of another entry point.
func sharesPass(rd *reader, t transport, endpoint contract.Node, depth int, scope string, allowInferred bool) ([]shareEntry, bool, error) {
	selfInferred := entryInferredNode(endpoint)
	if selfInferred && !allowInferred {
		return nil, false, nil
	}
	usable := func(e contract.Edge) bool { return allowInferred || e.Provenance == "fact" }
	capped := false
	// Down: the endpoint's handlers at step 1, then calls.
	handlers, err := rd.edges([]string{endpoint.Identity}, t.ExposeEdge, store.Incoming)
	if err != nil {
		return nil, false, err
	}
	// An endpoint written in place reaches functions by its own calls.
	own, err := rd.edges([]string{endpoint.Identity}, "calls", store.Outgoing)
	if err != nil {
		return nil, false, err
	}
	for _, e := range own {
		if e.Source == endpoint.Identity {
			e.Source, e.Target = e.Target, e.Source
			handlers = append(handlers, e)
		}
	}
	down := map[string]sharePath{}
	var frontier []string
	for _, e := range handlers {
		if !usable(e) || e.Target != endpoint.Identity {
			continue
		}
		p := sharePath{conf: 1}.then(e)
		if old, ok := down[e.Source]; !ok || better(p, old) {
			if !ok {
				frontier = append(frontier, e.Source)
			}
			down[e.Source] = p
		}
	}
	for step := 1; step < depth && len(frontier) > 0; step++ {
		sort.Strings(frontier)
		calls, err := rd.edges(frontier, "calls", store.Outgoing)
		if err != nil {
			return nil, false, err
		}
		var next []string
		for _, e := range calls {
			from, ok := down[e.Source]
			if !ok || !usable(e) || from.steps != step || !traverse.FromCreated(e.Source, e) {
				continue
			}
			p := from.then(e)
			if old, seen := down[e.Target]; seen {
				if old.steps == p.steps && better(p, old) {
					down[e.Target] = p
				}
				continue
			}
			if len(down) >= traverse.MaxReached {
				capped = true
				continue
			}
			down[e.Target] = p
			next = append(next, e.Target)
		}
		frontier = next
	}
	// Up: from every reached function, ordered by the total steps, so the
	// first time an entry point is met is its shortest pair.
	type upState struct {
		shared string
		this   sharePath
		other  sharePath
	}
	up := map[string]upState{}
	buckets := map[int][]string{}
	for id, p := range down {
		up[id] = upState{shared: id, this: p, other: sharePath{conf: 1}}
		buckets[p.steps] = append(buckets[p.steps], id)
	}
	kinds, byKind := exposeKinds()
	best := map[string]shareEntry{}
	var others []string
	settled := map[string]bool{}
	for total := 1; total <= 2*depth; total++ {
		list := buckets[total]
		sort.Strings(list)
		var current []string
		for _, id := range list {
			if !settled[id] {
				settled[id] = true
				current = append(current, id)
			}
		}
		if len(current) == 0 {
			continue
		}
		exposes, err := rd.s.Edges(rd.ctx, rd.repo, current, kinds, store.Outgoing)
		if err != nil {
			return nil, false, err
		}
		calls, err := rd.edges(current, "calls", store.Incoming)
		if err != nil {
			return nil, false, err
		}
		for _, e := range calls {
			kind, _, _ := strings.Cut(e.Source, ":")
			for _, t := range transports {
				if t.EndpointKind == kind {
					e.Kind, e.Source, e.Target = t.ExposeEdge, e.Target, e.Source
					exposes = append(exposes, e)
					break
				}
			}
		}
		for _, e := range exposes {
			st, ok := up[e.Source]
			if !ok || !usable(e) || e.Target == endpoint.Identity {
				continue
			}
			other := st.other.then(e)
			if other.steps > depth {
				continue
			}
			if _, done := best[e.Target]; done {
				continue
			}
			tr := byKind[e.Kind]
			best[e.Target] = shareEntry{ID: e.Target, Kind: tr.EndpointKind, Transport: tr.Name, Shared: sharedFunction{ID: st.shared},
				StepsFromThis: st.this.steps, StepsFromOther: other.steps, Tier: tierFact, Confidence: mergeConf(st.this, other)}
			if st.this.inferred || other.inferred {
				e := best[e.Target]
				e.Tier = tierInferred
				best[e.ID] = e
			}
			others = append(others, e.Target)
		}
		for _, e := range calls {
			st, ok := up[e.Target]
			if _, below := down[e.Target]; !below && !traverse.FromCreated(e.Target, e) {
				// The class leads here by a call of its own (row WK-1 of
				// docs/lang/callers.md).
				continue
			}
			if !ok || !usable(e) || settled[e.Source] {
				continue
			}
			other := st.other.then(e)
			if other.steps+1 > depth {
				continue
			}
			cand := upState{shared: st.shared, this: st.this, other: other}
			if old, seen := up[e.Source]; seen {
				ot, ct := old.this.steps+old.other.steps, cand.this.steps+cand.other.steps
				if ct > ot || (ct == ot && !better(mergePath(cand), mergePath(old))) {
					continue
				}
			} else if len(up) >= traverse.MaxReached {
				capped = true
				continue
			}
			up[e.Source] = cand
			tot := cand.this.steps + cand.other.steps
			buckets[tot] = append(buckets[tot], e.Source)
		}
	}
	// Read the entry points and shared functions for their names.
	var ids []string
	for _, id := range others {
		ids = append(ids, id, best[id].Shared.ID)
	}
	nodes, err := rd.byIdentity(ids)
	if err != nil {
		return nil, false, err
	}
	var out []shareEntry
	seen := map[string]bool{}
	for _, id := range others {
		if seen[id] {
			continue
		}
		seen[id] = true
		e := best[id]
		n, ok := nodes[id]
		if !ok || !inScope(n, scope) {
			continue
		}
		otherInferred := entryInferredNode(n)
		if otherInferred && !allowInferred {
			continue
		}
		e.Name, e.File, e.Line = entrypoint.DisplayName(n), n.File, lineOf(n)
		if f, ok := nodes[e.Shared.ID]; ok {
			e.Shared.Name, e.Shared.File, e.Shared.Line = f.Name, f.File, lineOf(f)
		}
		e.EntryTier = tierFact
		if otherInferred {
			e.EntryTier = tierInferred
		}
		if selfInferred || otherInferred {
			e.Tier = tierInferred
		}
		if e.Tier == tierFact {
			e.Confidence = nil
		} else {
			tagRow("EF-35")
			// An inferred record's assumptions, or a refined fact record's
			// refinement's (row EF-18): its inferred handler edge holds
			// under them.
			self, selfRead := edgeAssumes(endpoint)
			other, otherRead := edgeAssumes(n)
			e.SelfAssumptions = assumptionDocs(self, selfRead)
			e.EntryAssumptions = assumptionDocs(other, otherRead)
		}
		out = append(out, e)
	}
	return out, capped, nil
}

// entryInferredNode reports a CLI command or MCP tool of the inferred
// tier; every other kind has no tier.
func entryInferredNode(n contract.Node) bool {
	return (n.Kind == "cli_command" || n.Kind == "mcp_tool") && nodeTier(n) == tierInferred
}

// better prefers a fact path, then the stronger inferred one.
func better(a, b sharePath) bool {
	if a.inferred != b.inferred {
		return !a.inferred
	}
	return a.conf > b.conf
}

func mergePath(s struct {
	shared string
	this   sharePath
	other  sharePath
}) sharePath {
	p := s.this
	p.steps += s.other.steps
	if s.other.inferred {
		p.inferred = true
		if s.other.conf < p.conf {
			p.conf = s.other.conf
		}
	}
	return p
}

// mergeConf is the weakest inferred step's confidence of both paths, nil
// when every step is a fact.
func mergeConf(a, b sharePath) *float64 {
	if !a.inferred && !b.inferred {
		return nil
	}
	c := 1.0
	if a.inferred && a.conf < c {
		c = a.conf
	}
	if b.inferred && b.conf < c {
		c = b.conf
	}
	return &c
}
