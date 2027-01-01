package access

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/traverse"
)

// This file says what stands in front of a route: the routes of other
// services that call it, with their own login checks, and whether a Compose
// file publishes the port of its service (rows LC-40 and LC-41). It never
// changes the state of the route.

// frontDepth bounds the calls followed from a call back to the handlers that
// lead to it.
const frontDepth = 8

// Caller is a route of another service that calls the route, or that asks it
// in its login check.
type Caller struct {
	Repository string           `json:"repository,omitempty"`
	Service    string           `json:"service,omitempty"`
	ID         string           `json:"id"`
	Method     string           `json:"method"`
	Path       string           `json:"path"`
	File       string           `json:"file"`
	Line       int              `json:"line"`
	State      logincheck.State `json:"state"`
}

func (c Caller) name() string { return c.Method + " " + c.Path }

// Port is what the Compose files say of the ports of the route's service.
type Port struct {
	// State is published, none, host_network or unread.
	State   string   `json:"state"`
	Service string   `json:"service"`
	File    string   `json:"file"`
	Ports   []string `json:"ports,omitempty"`
}

// The states of a Port.
const (
	PortPublished   = "published"
	PortNone        = "none"
	PortHostNetwork = "host_network"
	PortUnread      = "unread"
)

// PortStates lists them in table order.
var PortStates = []string{PortPublished, PortNone, PortHostNetwork, PortUnread}

// Front is what stands in front of a route.
type Front struct {
	// Callers are the routes of other services that call it, those without a
	// login check first; Asked the routes whose login check asks it.
	Callers []Caller `json:"callers"`
	Asked   []Caller `json:"asked_by"`
	// Others are the places of calls that no route was found to lead to.
	Others []string `json:"other_calls"`
	// Unplaced counts the calls that may lead here and are linked to nothing.
	Unplaced int `json:"unplaced"`
	// Confidence is the lowest of the links.
	Confidence float64 `json:"confidence"`
	Port       *Port   `json:"port,omitempty"`
	// Gateways are the places of an nginx that forward to the route.
	Gateways []Gateway `json:"gateways,omitempty"`
	// OnlyChecked: every call that was found comes from a route with a login
	// check, and no port of the service is known to be open beside them.
	OnlyChecked bool `json:"only_behind_checks"`
	// Line is the shortest form, for a closed line and a tooltip: "called by 4
	// routes of orchestrator, 1 without a login check".
	Line string `json:"line"`
	// Text is the sentences, in the order they are shown.
	Text []string `json:"text"`
}

// composeService is what this package reads of a Compose service.
type composeService struct {
	name, file, folder string
	port               Port
}

// services reads the Compose services of a repository that a folder builds.
func (t *settler) services(repository string) []composeService {
	if list, ok := t.compose[repository]; ok {
		return list
	}
	t.compose[repository] = nil
	nodes := t.kind(repository, "compose_identity")
	if len(nodes) == 0 {
		return nil
	}
	written := map[string][]contract.Node{}
	for _, n := range t.kind(repository, "deploy_service") {
		k := n.File + "\x00" + n.Name
		written[k] = append(written[k], n)
	}
	var out []composeService
	for i := range nodes {
		n := &nodes[i]
		s := composeService{name: text(n.Attributes, "service"), folder: text(n.Attributes, "folder")}
		if s.folder == "" || s.name == "" {
			continue
		}
		var files []string
		data, _ := json.Marshal(n.Attributes["files"])
		_ = json.Unmarshal(data, &files)
		s.file = strings.Join(files, " and ")
		s.port = Port{State: PortNone, Service: s.name, File: s.file}
		unread := false
		for _, f := range files {
			for _, w := range written[f+"\x00"+s.name] {
				var ports []struct {
					AsWritten    string `json:"as_written"`
					Published    string `json:"published"`
					Interpolated bool   `json:"interpolated"`
				}
				data, _ := json.Marshal(w.Attributes["ports"])
				if json.Unmarshal(data, &ports) != nil {
					unread = true
				}
				for _, p := range ports {
					switch {
					case p.Interpolated:
						unread = true
						if v := p.AsWritten + p.Published; v != "" {
							s.port.Ports = append(s.port.Ports, v)
						}
					case p.AsWritten != "":
						s.port.State = PortPublished
						s.port.Ports = append(s.port.Ports, hostSide(p.AsWritten))
					default:
						s.port.State = PortPublished
						if p.Published != "" {
							s.port.Ports = append(s.port.Ports, p.Published)
						}
					}
				}
			}
		}
		_, extends := n.Attributes["extends"]
		switch mode := text(n.Attributes, "network_mode"); {
		case mode == "host":
			s.port.State, s.port.Ports = PortHostNetwork, nil
		case s.port.State == PortPublished:
		case unread || extends || mode != "":
			// What a service inherits, or another one's network, is not read.
			s.port.State = PortUnread
		}
		out = append(out, s)
	}
	t.compose[repository] = out
	return out
}

// hostSide is the port that a short Compose entry opens on the host.
func hostSide(entry string) string {
	entry, _, _ = strings.Cut(entry, "/")
	parts := strings.Split(entry, ":")
	if len(parts) < 2 {
		return entry
	}
	return parts[len(parts)-2]
}

// serviceOf is the Compose service whose folder holds a file: the innermost
// one. Services of several Compose files count when they have one name.
func (t *settler) serviceOf(repository, file string) (string, []composeService) {
	best := -1
	var out []composeService
	for _, s := range t.services(repository) {
		if s.folder != "." && file != s.folder && !strings.HasPrefix(file, s.folder+"/") {
			continue
		}
		n := len(s.folder)
		if s.folder == "." {
			n = 0
		}
		if n > best {
			best, out = n, nil
		}
		if n == best {
			out = append(out, s)
		}
	}
	name := ""
	for i, s := range out {
		if i > 0 && s.name != name {
			return "", nil
		}
		name = s.name
	}
	return name, out
}

// aside reports a call or route of a test or of an example in the
// documentation: it calls nobody while the program runs.
func aside(n *contract.Node) bool {
	scope := text(n.Attributes, "scope")
	return scope == "test" || scope == "documentation"
}

func (t *settler) kind(repository, kind string) []contract.Node {
	k := routeKey{repository, kind}
	if list, ok := t.kinds[k]; ok {
		return list
	}
	list, err := t.s.Nodes(t.ctx, repository, store.Query{Kind: kind})
	if err != nil {
		t.fail(fmt.Errorf("reading the %s nodes: %w", kind, err))
	}
	t.kinds[k] = list
	return list
}

// callsTo are the calls that link to routes: per route the calls with the
// confidence of their links.
type callTo struct {
	routeKey
	confidence float64
	file       string
	line       int
}

// front adds what stands in front of the given routes.
func (t *settler) front(repository string, rows []Row) error {
	ids := make([]string, 0, len(rows))
	for i := range rows {
		if rows[i].Kind == "route" {
			ids = append(ids, rows[i].ID)
		}
	}
	edges, err := t.s.Edges(t.ctx, repository, ids, []string{"calls_route"}, store.Incoming)
	if err != nil {
		return fmt.Errorf("reading the calls of the routes: %w", err)
	}
	to := map[string][]callTo{}
	for _, e := range edges {
		to[e.Target] = append(to[e.Target], callTo{routeKey: routeKey{repository, e.Source}, confidence: e.Confidence})
	}
	// In a fixed order: a caller that two links lead to is listed as the first
	// of them says.
	keys := slices.SortedFunc(maps.Keys(t.links), func(a, b routeKey) int {
		return cmp.Or(strings.Compare(a.repository, b.repository), strings.Compare(a.id, b.id))
	})
	for _, k := range keys {
		for _, l := range t.links[k] {
			if l.Target.Repository != repository || !slices.Contains(ids, l.Target.Identity) {
				continue
			}
			call, n := t.node(k), t.node(routeKey{repository, l.Target.Identity})
			if call != nil && n != nil && call.ContentHash == l.Source.ContentHash && n.ContentHash == l.Target.ContentHash {
				to[l.Target.Identity] = append(to[l.Target.Identity], callTo{routeKey: k, confidence: l.Confidence})
			}
		}
	}
	views, other := t.gateways(repository)
	if len(to) == 0 && len(views) == 0 {
		return t.err
	}
	by := map[string][]string{}
	for _, list := range to {
		for _, c := range list {
			if !slices.Contains(by[c.repository], c.id) {
				by[c.repository] = append(by[c.repository], c.id)
			}
		}
	}
	unplaced := map[string]int{}
	for _, n := range t.clientCalls(repository) {
		if s := text(n.Attributes, "suggested_target"); s != "" && !aside(&n) {
			unplaced[s]++
		}
	}
	found := map[routeKey]*reached{}
	for repo, calls := range by {
		slices.Sort(calls)
		list, err := t.reach(repo, calls)
		if err != nil {
			return err
		}
		for id, r := range list {
			found[routeKey{repo, id}] = r
		}
	}
	for i := range rows {
		if rows[i].Kind != "route" {
			continue
		}
		service, _ := t.serviceOf(repository, rows[i].File)
		gates := t.forwarded(repository, service, &rows[i], views)
		list := to[rows[i].ID]
		if len(list)+len(gates) == 0 {
			continue
		}
		if f := t.frontOf(repository, &rows[i], list, gates, found); f != nil {
			f.Unplaced = unplaced[rows[i].ID]
			f.OnlyChecked = f.OnlyChecked && f.Unplaced == 0 && !other && !slices.ContainsFunc(views, func(v nginxView) bool { return v.unread })
			rows[i].Front = f
		}
	}
	return t.err
}

// reached is what leads to one call.
type reached struct {
	call *contract.Node
	// routes lead to it through their handler, early through a step before
	// it; asked ask it in their login check.
	routes, early, asked []Caller
}

// reach follows calls back to the routes that lead to them.
func (t *settler) reach(repository string, calls []string) (map[string]*reached, error) {
	out := map[string]*reached{}
	// The calls that were read before with their kind need no second look.
	wanted := map[string]bool{}
	for _, id := range calls {
		wanted[id] = true
	}
	kept := t.kinds[routeKey{repository, "client_call"}]
	for i := range kept {
		if id := kept[i].Identity; wanted[id] {
			out[id] = &reached{call: &kept[i]}
			delete(wanted, id)
		}
	}
	if len(wanted) > 0 {
		nodes, err := t.s.NodesByIdentity(t.ctx, repository, slices.Sorted(maps.Keys(wanted)))
		if err != nil {
			return nil, fmt.Errorf("reading the calls: %w", err)
		}
		for i := range nodes {
			out[nodes[i].Identity] = &reached{call: &nodes[i]}
		}
	}
	// leads holds the functions that lead to each call.
	leads := map[string]map[string]bool{}
	holds, err := t.s.Edges(t.ctx, repository, calls, []string{"contains"}, store.Incoming)
	if err != nil {
		return nil, fmt.Errorf("reading the functions of the calls: %w", err)
	}
	callersOf := map[string][]string{}
	var frontier []string
	known := map[string]bool{}
	for _, e := range holds {
		if leads[e.Target] == nil {
			leads[e.Target] = map[string]bool{}
		}
		leads[e.Target][e.Source] = true
		if !known[e.Source] {
			known[e.Source] = true
			frontier = append(frontier, e.Source)
		}
	}
	for depth := 0; depth < frontDepth && len(frontier) > 0; depth++ {
		// What creates a class calls its constructor, never the class that
		// owns a call (row WK-1 of docs/lang/callers.md).
		created := map[string]string{}
		var called []string
		for _, id := range frontier {
			if class := traverse.ConstructedClass(id); class != "" {
				created[class] = id
				called = append(called, class)
			}
			if traverse.Kind(id) != "class" {
				called = append(called, id)
			}
		}
		edges, err := t.s.Edges(t.ctx, repository, called, []string{"calls"}, store.Incoming)
		if err != nil {
			return nil, fmt.Errorf("reading what calls the functions: %w", err)
		}
		frontier = nil
		for _, e := range edges {
			if own, ok := created[e.Target]; ok {
				e.Target = own
			}
			callersOf[e.Target] = append(callersOf[e.Target], e.Source)
			if !known[e.Source] {
				known[e.Source] = true
				frontier = append(frontier, e.Source)
			}
		}
	}
	for _, set := range leads {
		level := make([]string, 0, len(set))
		for f := range set {
			level = append(level, f)
		}
		for depth := 0; depth < frontDepth && len(level) > 0; depth++ {
			var next []string
			for _, f := range level {
				for _, c := range callersOf[f] {
					if !set[c] {
						set[c] = true
						next = append(next, c)
					}
				}
			}
			level = next
		}
	}
	// ledTo are the calls that each function leads to, so that a route looks
	// only at those of its own functions.
	ledTo := map[string][]string{}
	for id, set := range leads {
		for f := range set {
			ledTo[f] = append(ledTo[f], id)
		}
	}
	routes := t.kind(repository, "route")
	for i := range routes {
		n := &routes[i]
		if aside(n) {
			continue
		}
		handler := text(n.Attributes, "handler")
		a := t.settle(repository, n)
		steps := map[string]bool{}
		for _, s := range a.result.Steps {
			steps[s.Function] = true
		}
		delete(steps, "")
		delete(steps, handler)
		near := map[string]bool{}
		for _, id := range ledTo[handler] {
			near[id] = true
		}
		for f := range steps {
			for _, id := range ledTo[f] {
				near[id] = true
			}
		}
		if len(a.asked) > 0 {
			// The call of a question stands anywhere.
			for id := range out {
				near[id] = true
			}
		}
		for id := range near {
			r := out[id]
			if r == nil {
				continue
			}
			asks := slices.ContainsFunc(a.asked, func(q logincheck.Asked) bool {
				return slices.ContainsFunc(q.Calls, func(c logincheck.AskedCall) bool {
					return r.call.File == c.File && r.call.Span != nil && c.Line >= r.call.Span.StartLine && c.Line <= r.call.Span.EndLine
				})
			})
			early := false
			for f := range steps {
				early = early || leads[id][f]
			}
			if !asks && !early && (handler == "" || !leads[id][handler]) {
				continue
			}
			row := routeOf(n)
			service, _ := t.serviceOf(repository, n.File)
			c := Caller{Repository: repository, Service: service, ID: n.Identity, Method: row.Method, Path: row.Path, File: row.File, Line: row.Line, State: a.result.State}
			switch {
			case asks:
				r.asked = append(r.asked, c)
			case handler != "" && leads[id][handler]:
				r.routes = append(r.routes, c)
			default:
				r.early = append(r.early, c)
			}
		}
	}
	return out, t.err
}

// frontOf puts together what leads to one route; nil when no route of
// another service does.
func (t *settler) frontOf(repository string, row *Row, calls []callTo, gates []Gateway, found map[routeKey]*reached) *Front {
	service, compose := t.serviceOf(repository, row.File)
	out := &Front{Callers: []Caller{}, Asked: []Caller{}, Others: []string{}, Confidence: 1}
	same := func(c Caller, file string) bool {
		if c.Repository != repository {
			return false
		}
		if service != "" || c.Service != "" {
			return c.Service == service
		}
		return folder(file) == folder(row.File)
	}
	add := func(list []Caller, c Caller) []Caller {
		if c.Repository == repository {
			c.Repository = ""
		} else if c.Service == "" {
			c.Service = c.Repository
		}
		if slices.ContainsFunc(list, func(o Caller) bool { return o.ID == c.ID && o.Repository == c.Repository }) {
			return list
		}
		return append(list, c)
	}
	for _, link := range calls {
		r := found[link.routeKey]
		if r == nil || aside(r.call) {
			continue
		}
		used := false
		for _, c := range r.routes {
			if !same(c, r.call.File) {
				out.Callers, used = add(out.Callers, c), true
			}
		}
		for _, c := range r.early {
			if !same(c, r.call.File) {
				// It calls before the login check has run.
				c.State = logincheck.NotKnown
				out.Callers, used = add(out.Callers, c), true
			}
		}
		for _, c := range r.asked {
			if !same(c, r.call.File) {
				out.Asked, used = add(out.Asked, c), true
			}
		}
		if len(r.routes)+len(r.early)+len(r.asked) == 0 {
			from, _ := t.serviceOf(link.repository, r.call.File)
			if same(Caller{Repository: link.repository, Service: from}, r.call.File) {
				continue
			}
			at := r.call.File
			if r.call.Span != nil {
				at = logincheck.Where(r.call.File, r.call.Span.StartLine)
			}
			if link.repository != repository {
				at = link.repository + ": " + at
			}
			if !slices.Contains(out.Others, at) {
				out.Others = append(out.Others, at)
			}
			used = true
		}
		if used && link.confidence < out.Confidence {
			out.Confidence = link.confidence
		}
	}
	if len(out.Callers)+len(out.Asked)+len(gates) == 0 {
		return nil
	}
	if out.Gateways = gates; len(gates) > 0 && out.Confidence > logincheck.UnjudgedConfidence {
		// It rests on the names of the containers' network.
		out.Confidence = logincheck.UnjudgedConfidence
	}
	sort.Strings(out.Others)
	for _, list := range [][]Caller{out.Callers, out.Asked} {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if x, y := order[a.State], order[b.State]; x != y {
				return x < y
			}
			if a.Path != b.Path {
				return a.Path < b.Path
			}
			return a.Method+a.ID < b.Method+b.ID
		})
	}
	out.Port = portOf(compose)
	out.OnlyChecked = len(out.Callers)+len(gates) > 0 && !slices.ContainsFunc(gates, func(g Gateway) bool { return !g.Refuses }) && len(out.Others) == 0 && (out.Port == nil || out.Port.State == PortNone) &&
		!slices.ContainsFunc(out.Callers, func(c Caller) bool { return c.State != logincheck.Seen })
	out.Text, out.Line = out.sentences(), out.line()
	return out
}

func folder(file string) string {
	first, _, ok := strings.Cut(path.Clean(file), "/")
	if !ok {
		return "."
	}
	return first
}

// order puts the callers without a login check first.
var order = map[logincheck.State]int{logincheck.NoneSeen: 0, logincheck.NotKnown: 1, logincheck.Seen: 2}

// portOf joins what several Compose files say of one service: an open port
// in one of them counts.
func portOf(list []composeService) *Port {
	var out *Port
	rank := map[string]int{PortHostNetwork: 3, PortPublished: 2, PortUnread: 1}
	for i := range list {
		if p := list[i].port; out == nil || rank[p.State] > rank[out.State] {
			out = &p
		}
	}
	return out
}

// sentences are what the page, the export and an agent read.
func (f *Front) sentences() []string {
	var out []string
	if n := len(f.Callers); n > 0 {
		counts := map[logincheck.State]int{}
		var open []string
		for _, c := range f.Callers {
			counts[c.State]++
			if c.State == logincheck.NoneSeen {
				open = append(open, c.name())
			}
		}
		s := "Called by " + routesOf(f.Callers)
		if len(counts) == 1 {
			it, all, have := "it", "", "has"
			if n > 1 {
				it, all, have = "they", "all ", "have"
			}
			switch f.Callers[0].State {
			case logincheck.Seen:
				s += ", " + all + "with a login check"
			case logincheck.NoneSeen:
				s += ", " + all + "without a login check"
			default:
				s += ". Whether " + it + " " + have + " a login check is not known"
			}
		} else {
			s += ": "
			var parts []string
			for _, p := range []struct {
				state logincheck.State
				word  string
			}{{logincheck.Seen, "%d with a login check"}, {logincheck.NotKnown, "%d not known"}, {logincheck.NoneSeen, "%d without"}} {
				if counts[p.state] > 0 {
					parts = append(parts, fmt.Sprintf(p.word, counts[p.state]))
				}
			}
			s += strings.Join(parts, ", ")
		}
		if len(open) > 0 {
			s += ": " + namesOf(open)
		}
		out = append(out, s+".")
	}
	if len(f.Others) > 0 {
		s := "Also called at " + namesOf(f.Others)
		out = append(out, s+". No route was found that leads there.")
	}
	if len(f.Asked) > 0 {
		out = append(out, "Asked by the login check of "+routesOf(f.Asked)+".")
	}
	for _, g := range f.Gateways {
		out = append(out, g.Text)
	}
	if f.Port != nil {
		out = append(out, f.Port.sentence(callersOf(append(slices.Clone(f.Callers), f.Asked...))))
	}
	return out
}

// line is the front in a few words.
func (f *Front) line() string {
	if n := len(f.Callers); n > 0 {
		open, unknown := 0, 0
		for _, c := range f.Callers {
			switch c.State {
			case logincheck.NoneSeen:
				open++
			case logincheck.NotKnown:
				unknown++
			}
		}
		s := "called by " + routesOf(f.Callers)
		switch {
		case open == n:
			return s + " without a login check"
		case open > 0:
			return s + fmt.Sprintf(", %d without a login check", open)
		case unknown > 0:
			return s + ", not all known to have a login check"
		case n == 1:
			return s + " with a login check"
		}
		return s + ", all with a login check"
	}
	for _, g := range f.Gateways {
		switch {
		case g.Kind == GatewayOpen:
			return fmt.Sprintf("%s forwards to it without a login check", logincheck.Where(g.File, g.Line))
		case g.Refuses:
			return fmt.Sprintf("%s asks for a login before it forwards", logincheck.Where(g.File, g.Line))
		}
	}
	if len(f.Gateways) > 0 {
		return fmt.Sprintf("%s forwards to it", logincheck.Where(f.Gateways[0].File, f.Gateways[0].Line))
	}
	return "asked by the login check of " + routesOf(f.Asked)
}

// callersOf are the services of the callers; "" when one has no name.
func callersOf(list []Caller) string {
	var names []string
	for _, c := range list {
		if c.Service == "" {
			return ""
		}
		if !slices.Contains(names, c.Service) {
			names = append(names, c.Service)
		}
	}
	slices.Sort(names)
	return listed(names, "or")
}

// listed writes "a, b or c".
func listed(names []string, word string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " " + word + " " + names[n-1]
	}
	return strings.Join(names, "")
}

// routesOf writes "4 routes of orchestrator" and "6 routes of gateway and web".
func routesOf(list []Caller) string {
	s := "1 route"
	if len(list) != 1 {
		s = fmt.Sprintf("%d routes", len(list))
	}
	if of := callersOf(list); of != "" {
		s += " of " + strings.Replace(of, " or ", " and ", 1)
	}
	return s
}

// namesOf names up to three.
func namesOf(list []string) string {
	if len(list) <= 3 {
		return strings.Join(list, ", ")
	}
	return strings.Join(list[:3], ", ") + fmt.Sprintf(" and %d more", len(list)-3)
}

func (p *Port) sentence(callers string) string {
	reach := ", so requests can also reach it directly."
	if callers != "" {
		reach = ", so requests can also reach it without " + callers + "."
	}
	word := "port "
	if len(p.Ports) > 1 {
		word = "ports "
	}
	switch p.State {
	case PortPublished:
		return p.File + " publishes " + word + strings.Join(p.Ports, ", ") + " of " + p.Service + reach
	case PortHostNetwork:
		return p.Service + " uses the host's network (" + p.File + ")" + reach
	case PortUnread:
		if len(p.Ports) > 0 {
			return p.File + " sets the " + word + "of " + p.Service + " with " + strings.Join(p.Ports, ", ") + ". Graphvein couldn't read whether that opens it."
		}
		return "Graphvein couldn't read whether " + p.File + " publishes a port of " + p.Service + "."
	}
	return p.File + " publishes no port of " + p.Service + "."
}
