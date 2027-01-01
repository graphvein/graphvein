// Package query implements deterministic graph reads through the store boundary.
package query

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strconv"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/traverse"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// Options keeps CLI and backend fixture behavior on the same query path.
type Options struct {
	Command, Term, Root, Repository, Kind, File string
	Limit, Depth                                int
	// Fresh, when set, is a freshness check the caller already made for
	// this repository (the MCP server checks once per call batch, T030):
	// Execute reports it as given and does not scan the checkout again.
	// Stored file hashes for presentation are still read from the store.
	Fresh *Freshness
}

// Freshness uses the same changed-file calculation as status.
type Freshness struct {
	Indexed bool     `json:"indexed"`
	Changed []string `json:"changed_files"`
}

// Result retains the shortest traversal path and its supporting evidence.
type Result struct {
	Node       Node            `json:"node"`
	Distance   int             `json:"distance"`
	Path       []contract.Edge `json:"path"`
	Provenance string          `json:"provenance,omitempty"`
	Confidence *float64        `json:"confidence,omitempty"`
	// EntryAssumptions are the assumptions of the inferred CLI commands
	// and MCP tools the path's inferred steps rest on (EntryAssumption),
	// and those of its inferred imports and calls steps (edgeAssumptions).
	EntryAssumptions []EntryAssumption `json:"entry_assumptions,omitempty"`
}

// Response is the stable CLI JSON envelope, including unsuccessful target lookup.
type Response struct {
	Freshness                 Freshness     `json:"freshness"`
	Command                   string        `json:"command"`
	Target                    *Node         `json:"target,omitempty"`
	Nodes                     []Node        `json:"nodes"`
	Results                   []Result      `json:"results"`
	PossiblyMissingCallers    int           `json:"possibly_missing_callers"`
	PossiblyMissingCallSites  []MissingSite `json:"possibly_missing_call_sites"`
	UnknownCallsInResultFiles int           `json:"unknown_calls_in_result_files"`
	BlindSpotData             bool          `json:"blind_spot_data"`
	Candidates                []string      `json:"candidates"`
	// Total is the number of stored nodes matching a query term (query
	// only, T030 G1); Nodes holds at most Limit of them, so Total minus
	// len(Nodes) were not shown.
	Total *int `json:"total,omitempty"`
	// Caps names the traversal caps that bound (callers and impact; empty
	// when none did), in traverse.CapOrder; Bounds says where each bound
	// and how many nodes it kept out (T030 D2). A bound cap means the
	// results stop at the cap, not that nothing lies beyond.
	Caps   []string         `json:"caps"`
	Bounds []traverse.Bound `json:"bounds"`
	// Ends are the reached functions and methods (the target included)
	// with no stored edge to follow: the walk ends there because nothing
	// is modelled, not because nothing calls them (T030 G10).
	Ends []End `json:"ends"`
	// Uncalled are the routes among the target and the results without a
	// production caller (ADR 0114); absent when there is none.
	Uncalled *UncalledRoutes `json:"uncalled_routes,omitempty"`
	// HandedOver are the places that hand the target over as a value
	// (passes_function): what takes it may call it, so they are no callers.
	HandedOver []HandedOver `json:"handed_over,omitempty"`
	// CallsNotRead counts the calls in code that Graphvein does not read
	// (row CW-U of docs/lang/callers.md): callers may be missing. Absent
	// when there is none.
	CallsNotRead *CallsNotRead `json:"calls_not_read,omitempty"`
	Error        string        `json:"error,omitempty"`
}

// End is one "? not modelled" end of a callers or impact walk: Node has
// no stored edge of the kinds the command follows, so the walk cannot
// say what lies beyond it.
type End struct {
	Node string `json:"node"`
	Text string `json:"text"`
}

// End lines of callers and impact (T030 G10). They state what the walk
// does not model, in the words of the chain's row CH11, narrowed to what
// callers and impact follow (they follow no JSX render, injection or
// passed-callback bridge at all).
const (
	CallersEndText = "? not modelled: no stored caller; dependency injection, framework callbacks, JSX renders, passed callbacks and dynamic calls are not followed by callers"
	ImpactEndText  = "? not modelled: no stored caller, import, reference or route; dependency injection, framework callbacks, JSX renders, passed callbacks and dynamic calls are not followed by impact"
)

// MaxDepth is the deepest callers or impact walk of one repository: the
// shared traversal cap. ProjectMaxDepth is the project walk's maximum,
// kept at the HTTP project endpoints' value (T030 D2: not lowered).
const (
	MaxDepth        = traverse.MaxDepth
	ProjectMaxDepth = 10
)

// constructors maps a class to the constructor in the frontier that its
// callers call.
type constructors map[string]string

// ends is walkEnds with a class's constructor in place of the class.
func (c constructors) ends(e contract.Edge) (next, previous string) {
	next, previous = walkEnds(e)
	if own, ok := c[previous]; ok && e.Kind == "calls" {
		previous = own
	}
	return next, previous
}

// walkEnds names the node an edge leads to and the frontier node it is
// followed from: callers and impact walk edges backwards, except a
// handler's exposes edges, which lead forward to its route, CLI command or
// MCP tool (handlerEdges).
func walkEnds(e contract.Edge) (next, previous string) {
	if handlerEdges[e.Kind] {
		return e.Target, e.Source
	}
	return e.Source, e.Target
}

// endKinds are the records whose callers a walk asks for: a walk that ends at
// one says so.
var endKinds = map[string]bool{"function": true, "method": true, "class": true, "constant": true, "variable": true}

// endTexts holds the end lines of a walk by the node, a member's node at project
// scope.
type endTexts[K comparable] map[K]string

// mark records each node of frontier that no edge of the step leads on from
// (led), whether or not the edge's other end was already visited: a function
// whose only caller is already in the result has a stored caller and is no
// end. created are the classes whose creation the walk does not follow.
func (m endTexts[K]) mark(command string, frontier []K, led map[K]bool, node func(K) (id, kind string), created func(K) bool) {
	for _, k := range frontier {
		id, kind := node(k)
		switch {
		case traverse.Kind(id) == "class" && created(k):
			m[k] = traverse.FieldsEndText
		case led[k] || !endKinds[kind]:
		case command == "impact":
			m[k] = ImpactEndText
		default:
			m[k] = CallersEndText
		}
	}
}

// endsOf lists the ends among ids: the target, then the results in their
// order.
func endsOf(ids []string, ended endTexts[string]) []End {
	out := []End{}
	for _, id := range ids {
		if text, ok := ended[id]; ok {
			out = append(out, End{Node: id, Text: text})
		}
	}
	return out
}

// InheritedEndText is the end line of a constructor that other classes inherit
// or call with `super()` (row NX-4 of docs/lang/callers.md).
func InheritedEndText(classes int, name string) string {
	if classes == 1 {
		return "? not modelled: 1 class extends " + name + "; the code that creates it is not followed"
	}
	return fmt.Sprintf("? not modelled: %d classes extend %s; the code that creates them is not followed", classes, name)
}

// inheritedEnds are the end lines of the constructors among ids whose class is
// named in the `extends` clause of another class.
func inheritedEnds(ctx context.Context, s store.Store, repository string, ids []string) ([]End, error) {
	var out []End
	var classes []contract.Node
	for _, id := range ids {
		class := traverse.ConstructedClass(id)
		if class == "" {
			continue
		}
		if classes == nil {
			var err error
			if classes, err = s.Nodes(ctx, repository, store.Query{Kind: "class"}); err != nil {
				return nil, fmt.Errorf("reading the classes: %w", err)
			}
		}
		_, _, q, _ := contract.ParseIdentity(class)
		name, n := simpleName(q), 0
		for _, c := range classes {
			if parent, ok := c.Attributes[facts.ParentConstructor].(string); ok && simpleName(parent) == name {
				n++
			}
		}
		if n > 0 {
			out = append(out, End{Node: id, Text: InheritedEndText(n, name)})
		}
	}
	return out, nil
}

// Execute warns about stale facts while still returning the stored graph.
func Execute(ctx context.Context, s store.Store, opt Options) (Response, error) {
	out := Response{Command: opt.Command, Nodes: []Node{}, Results: []Result{}, Candidates: []string{}, PossiblyMissingCallSites: []MissingSite{},
		Caps: []string{}, Bounds: []traverse.Bound{}, Ends: []End{}}
	cfg, err := config.Load(opt.Root)
	if err != nil {
		return out, err
	}
	absRoot, err := filepath.Abs(opt.Root)
	if err != nil {
		return out, fmt.Errorf("resolving IDE root: %w", err)
	}
	// Source lines are read lazily, only for files of presented nodes.
	presenter := NewPresenter(absRoot, cfg.IDE)
	var changed []string
	var hashes map[string]string
	if opt.Fresh != nil {
		changed = append([]string{}, opt.Fresh.Changed...)
		if hashes, err = s.FileHashes(ctx, opt.Repository); err != nil {
			return out, err
		}
	} else if changed, hashes, err = index.FreshnessWithHashes(ctx, opt.Root, opt.Repository, s); err != nil {
		return out, err
	}
	runs, err := s.Runs(ctx, opt.Repository)
	if err != nil {
		return out, err
	}
	out.Freshness = Freshness{Indexed: len(runs) > 0, Changed: changed}
	filter := TargetFilter(opt.Term)
	filter.Kind, filter.File = opt.Kind, opt.File
	// Every match is read, so the total is exact (T030 G1); query shows
	// the first Limit of them in store order.
	filter.Limit = 0
	nodes, err := s.Nodes(ctx, opt.Repository, filter)
	if err != nil {
		return out, err
	}
	if opt.Kind == "" && opt.File == "" {
		if nodes, err = WithProcedures(ctx, s, opt.Repository, opt.Term, nodes); err != nil {
			return out, err
		}
	}
	if opt.Command == "query" {
		total := len(nodes)
		out.Total = &total
		if opt.Limit > 0 && len(nodes) > opt.Limit {
			nodes = nodes[:opt.Limit]
		}
		for _, n := range nodes {
			out.Nodes = append(out.Nodes, presenter.Node(n, hashes[n.File]))
		}
		return out, nil
	}
	if opt.Command != "callers" && opt.Command != "impact" {
		return out, fmt.Errorf("unknown graph command %q", opt.Command)
	}
	if opt.Depth > MaxDepth {
		return out, fmt.Errorf("depth %d is above the traversal cap %d", opt.Depth, MaxDepth)
	}
	// A partial suffix match ("Items" in "listItems") is never the
	// target, only a candidate (T030 review, Resolve).
	resolving, partial := Resolve(opt.Term, nodes)
	if len(resolving) != 1 {
		out.Error = "no matching target"
		candidates := partial
		if len(resolving) > 1 {
			out.Error = "ambiguous target"
			candidates = resolving
		}
		for _, n := range candidates {
			out.Candidates = append(out.Candidates, n.Identity)
		}
		return out, nil
	}
	target := resolving[0]
	presented := presenter.Node(target, hashes[target.File])
	out.Target = &presented
	// byID holds only nodes read so far: the target, each level's new
	// endpoints and, for impact, result files' file nodes. A node that is not
	// stored stays absent and is skipped, as with a whole-graph map.
	byID := map[string]contract.Node{target.Identity: target}
	fetch := func(identities []string) error {
		var missing []string
		for _, id := range identities {
			if _, ok := byID[id]; !ok {
				missing = append(missing, id)
			}
		}
		nodes, err := s.NodesByIdentity(ctx, opt.Repository, missing)
		if err != nil {
			return err
		}
		for _, n := range nodes {
			byID[n.Identity] = n
		}
		return nil
	}
	visited := map[string]bool{target.Identity: true}
	seeds := []string{target.Identity}
	paths := map[string][]contract.Edge{target.Identity: {}}
	if opt.Command == "impact" && target.Kind == "file" {
		queue := []string{target.Identity}
		for len(queue) > 0 {
			edges, err := s.Edges(ctx, opt.Repository, queue, []string{"contains"}, store.Outgoing)
			if err != nil {
				return out, err
			}
			queue = nil
			for _, e := range edges {
				if !visited[e.Target] {
					visited[e.Target] = true
					seeds = append(seeds, e.Target)
					queue = append(queue, e.Target)
					paths[e.Target] = []contract.Edge{}
				}
			}
		}
		if err := fetch(seeds); err != nil {
			return out, err
		}
	}
	kinds := walkKinds(opt.Command)
	files := map[string]bool{target.File: true}
	depth := opt.Depth
	if opt.Command == "callers" && CalledThroughCalls(target.Kind) && depth < 2 {
		depth = 2
	}
	ended := endTexts[string]{}
	byCall := traverse.Created{}
	kindOf := func(id string) string { return byID[id].Kind }
	// The walk is the shared breadth-first walk (internal/traverse, T030
	// D2): the same depth, reached-node and fan-out caps as change impact
	// and the chain, each reported when it binds.
	walk := &traverse.Walk{
		Depth:   depth,
		Visited: func(id string) bool { return visited[id] },
		Candidates: func(frontier []string, _ int, _ bool) ([]traverse.Candidate, error) {
			edges, created, err := levelEdges(ctx, s, opt.Repository, opt.Command, frontier, kinds, kindOf, byCall, func(id string) bool { return visited[id] })
			if err != nil {
				return nil, err
			}
			var reached []string
			led := map[string]bool{}
			for _, e := range edges {
				next, previous := created.ends(e)
				led[previous] = true
				if !visited[next] {
					reached = append(reached, next)
				}
			}
			ended.mark(opt.Command, frontier, led, func(id string) (string, string) { return id, kindOf(id) }, func(id string) bool { return byCall[id] })
			if err := fetch(reached); err != nil {
				return nil, err
			}
			var cands []traverse.Candidate
			for _, e := range edges {
				next, previous := created.ends(e)
				// A node that is not stored is skipped, as with a
				// whole-graph map.
				if _, ok := byID[next]; ok {
					cands = append(cands, traverse.Candidate{From: previous, To: next, Edge: e})
				}
			}
			return cands, nil
		},
		Reach: func(c traverse.Candidate, distance int) {
			visited[c.To] = true
			n := byID[c.To]
			p := append(append([]contract.Edge{}, paths[c.From]...), c.Edge)
			paths[c.To] = p
			result := Result{Node: presenter.Node(n, hashes[n.File]), Distance: distance, Path: p}
			confidence := 1.0
			for _, edge := range p {
				if edge.Confidence < confidence {
					confidence = edge.Confidence
				}
				if edge.Provenance == "inferred" {
					result.Provenance = "inferred"
				}
			}
			if result.Provenance != "" {
				result.Confidence = &confidence
				result.EntryAssumptions = entryAssumptions(p, func(id string) (contract.Node, bool) {
					n, ok := byID[id]
					return n, ok
				})
			}
			out.Results = append(out.Results, result)
			files[n.File] = true
		},
	}
	if err := walk.Run(seeds); err != nil {
		return out, err
	}
	out.Caps, out.Bounds = walk.Caps(), walk.Bounds()
	for i := range out.Results {
		r := &out.Results[i]
		if err := fetch(assumedFiles(r.Path)); err != nil {
			return out, err
		}
		r.EntryAssumptions = append(r.EntryAssumptions, edgeAssumptions(r.Path, func(id string) (contract.Node, bool) {
			n, ok := byID[id]
			return n, ok
		})...)
	}
	sort.Slice(out.Results, func(i, j int) bool {
		a, b := out.Results[i], out.Results[j]
		if a.Distance != b.Distance {
			return a.Distance < b.Distance
		}
		return a.Node.Identity < b.Node.Identity
	})
	ids := []string{target.Identity}
	for _, r := range out.Results {
		ids = append(ids, r.Node.Identity)
	}
	out.Ends = endsOf(ids, ended)
	inherited, err := inheritedEnds(ctx, s, opt.Repository, ids)
	if err != nil {
		return out, err
	}
	out.Ends = append(out.Ends, inherited...)
	var routes []routeRef
	for _, id := range ids {
		if n := byID[id]; n.Kind == "route" {
			routes = append(routes, routeRef{opt.Repository, n})
		}
	}
	if out.Uncalled, err = uncalledRoutes(ctx, s, routes, nil, false, func() (uncalled.Facts, error) {
		return uncalled.Read(ctx, s, uncalled.Options{Repository: opt.Repository, Runs: runs, Include: uncalled.Production, IncludeFile: uncalled.ProductionFile})
	}); err != nil {
		return out, err
	}
	if out.HandedOver, err = handedOver(ctx, s, opt.Repository, target); err != nil {
		return out, err
	}
	if opt.Command == "callers" {
		fileNodes, err := s.Nodes(ctx, opt.Repository, store.Query{Kind: "file"})
		if err != nil {
			return out, err
		}
		// What may be missing is said of the target itself.
		own := Response{Target: out.Target, PossiblyMissingCallSites: []MissingSite{}}
		if err := blindSpots(ctx, s, opt.Repository, fileNodes, &own); err != nil {
			return out, err
		}
		out.PossiblyMissingCallers, out.PossiblyMissingCallSites, out.BlindSpotData = own.PossiblyMissingCallers, own.PossiblyMissingCallSites, own.BlindSpotData
		out.CallsNotRead = callsNotRead(fileNodes, target.File, cfg.Tests)
	}
	if opt.Command == "impact" {
		var fileIDs []string
		for file := range files {
			fileIDs = append(fileIDs, fileIdentity(file))
		}
		if err := fetch(fileIDs); err != nil {
			return out, err
		}
		for file := range files {
			n := byID[fileIdentity(file)]
			if v, ok := n.Attributes["unresolved_calls_unknown"]; ok {
				count, err := strconv.Atoi(fmt.Sprint(v))
				if err == nil && count > 0 {
					out.UnknownCallsInResultFiles += count
				}
			}
		}
		// Blind spots span the whole repository, so impact alone reads every
		// file node, and only once its target is known.
		fileNodes, err := s.Nodes(ctx, opt.Repository, store.Query{Kind: "file"})
		if err != nil {
			return out, err
		}
		if err := blindSpots(ctx, s, opt.Repository, fileNodes, &out); err != nil {
			return out, err
		}
		out.CallsNotRead = callsNotRead(fileNodes, target.File, cfg.Tests)
	}
	return out, nil
}

// TargetFilter is the lookup of a query term or a callers or impact
// target: a canonical identity matches that node only; anything else is
// an exact name or a case-sensitive qualified-name suffix. A callers or
// impact target is then chosen by Resolve (a partial suffix is a
// candidate only); the MCP server resolves names with the same filter
// and rule (T030 D13).
func TargetFilter(term string) store.Query {
	if IsIdentity(term) {
		return store.Query{Identity: term}
	}
	return store.Query{Term: term}
}

// IsIdentity reports whether term parses as a canonical node identity.
func IsIdentity(term string) bool {
	_, _, _, err := contract.ParseIdentity(term)
	return err == nil
}

// handlerEdges are the edge kinds impact follows forward from a handler:
// to its route, remote procedure, Tauri command or server action and (T104
// EF, change-impact I17 and I18) to the CLI command or MCP tool it handles.
var handlerEdges = map[string]bool{"exposes_route": true, "exposes_command": true, "exposes_action": true, rpc.EdgeExposes: true, "exposes_cli_command": true, "exposes_tool": true}

// callRecords are the kinds of the records that stand for one call of an
// endpoint: the code that makes the call contains them.
var callRecords = map[string]bool{"client_call": true, "ipc_call": true, "action_call": true, rpc.KindCall: true}

// CalledThroughCalls reports an endpoint kind whose callers are call records
// (step 1) and the code that makes the calls (step 2).
func CalledThroughCalls(kind string) bool {
	return kind == "route" || kind == "ipc_command" || kind == "server_action" || kind == rpc.KindProcedure
}

// uses are the incoming edges that name the callers or users of a record
// that is no function, by record kind: the calls of each transport, and the
// records of a Supabase project besides tables (ADR 0130).
var uses = map[string][]string{
	"route": {"calls_route"}, "ipc_command": {"invokes_command"}, "server_action": {"calls_action"}, rpc.KindProcedure: {rpc.EdgeCalls},
	"db_function": {"calls_db_function"}, "edge_function": {"invokes_edge_function"}, "storage_bucket": {"reads_bucket", "writes_bucket"},
}

// walkKinds are the incoming edge kinds a command follows from every node:
// calls and the edge function that runs a function, and for impact also
// imports, references and the edge function a file is the entry of.
func walkKinds(command string) []string {
	kinds := []string{"calls", "runs_function"}
	if command == "impact" {
		kinds = append(kinds, "imports", "references", "runs_module")
	}
	return kinds
}

// levelEdges reads the edges one level of a callers or impact traversal
// follows from frontier in repository: incoming edges of kinds, the uses of
// an endpoint or a Supabase record, the code around a call record (incoming
// contains) and, for impact, what a handler handles (outgoing handlerEdges).
// `new X()` and Python's `X()` are calls of the class, so a constructor's
// callers are read from its class; the second result says which.
// kindOf gives a frontier node's kind. Edges are in (kind, source, target)
// order, so traversals are deterministic. byCall holds the classes and files
// that the walk reached through a call, from which it follows less (row WK-1
// of docs/lang/callers.md); a file it reaches again as one that imports is
// followed in this level.
func levelEdges(ctx context.Context, s store.Store, repository, command string, frontier, kinds []string, kindOf func(string) string, byCall traverse.Created, visited func(string) bool) ([]contract.Edge, constructors, error) {
	created := constructors{}
	var edges []contract.Edge
	for next := frontier; len(next) > 0; {
		level, err := nodeEdges(ctx, s, repository, command, next, kinds, kindOf, byCall, created)
		if err != nil {
			return nil, nil, err
		}
		edges = append(edges, level...)
		var steps []traverse.Step
		for _, e := range edges {
			to, _ := created.ends(e)
			steps = append(steps, traverse.Step{To: to, Edge: e})
		}
		next = byCall.Reach(steps, visited)
	}
	sort.Slice(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Target < b.Target
	})
	return edges, created, nil
}

// nodeEdges reads the edges of levelEdges for the nodes of frontier.
func nodeEdges(ctx context.Context, s store.Store, repository, command string, frontier, kinds []string, kindOf func(string) string, byCall traverse.Created, created constructors) ([]contract.Edge, error) {
	edges, err := s.Edges(ctx, repository, frontier, kinds, store.Incoming)
	if err != nil {
		return nil, err
	}
	var records, classes []string
	used := map[string][]string{}
	for _, identity := range frontier {
		for _, kind := range uses[kindOf(identity)] {
			used[kind] = append(used[kind], identity)
		}
		if callRecords[kindOf(identity)] {
			records = append(records, identity)
		}
		if class := traverse.ConstructedClass(identity); class != "" && (byCall[class] || !slices.Contains(frontier, class)) {
			created[class] = identity
			classes = append(classes, class)
		}
	}
	if len(records) > 0 {
		extra, err := s.Edges(ctx, repository, records, []string{"contains"}, store.Incoming)
		if err != nil {
			return nil, err
		}
		edges = append(edges, extra...)
	}
	if len(classes) > 0 {
		extra, err := s.Edges(ctx, repository, classes, []string{"calls"}, store.Incoming)
		if err != nil {
			return nil, err
		}
		edges = append(edges, extra...)
	}
	for kind, ids := range used {
		extra, err := s.Edges(ctx, repository, ids, []string{kind}, store.Incoming)
		if err != nil {
			return nil, err
		}
		edges = append(edges, extra...)
	}
	if command == "impact" {
		extra, err := s.Edges(ctx, repository, frontier, slices.Sorted(maps.Keys(handlerEdges)), store.Outgoing)
		if err != nil {
			return nil, err
		}
		edges = append(edges, extra...)
	}
	return slices.DeleteFunc(edges, func(e contract.Edge) bool {
		_, previous := created.ends(e)
		return !byCall.Follows(previous, e)
	}), nil
}

func fileIdentity(file string) string { id, _ := contract.Identity("file", file, file); return id }
