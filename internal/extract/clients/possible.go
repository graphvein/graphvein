package clients

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// An address without a route, of which only a part is read (row PR-1 of
// docs/extract/clients.md): the start of the address is not known, or that of a
// route's path, or both, and what is read of the two fits. Nothing is linked, but
// "no route matches" would be false.

// Attributes of such an address: the routes (id and name), at most ten, their
// number, and which start is not read (UnreadCall, UnreadRoute, UnreadBoth).
const (
	possibleList   = "possible_routes"
	possibleCount  = "possible_route_count"
	possibleUnread = "possible_route_unread"
	// possibleMissing are, for UnreadServer, the places that may answer in the
	// route's place, at most ten, and their number.
	possibleMissing      = "possible_route_missing"
	possibleMissingCount = "possible_route_missing_count"
)

// Which start is not read.
const (
	UnreadCall  = "call"
	UnreadRoute = "route"
	UnreadBoth  = "both"
	// UnreadServer: both paths are known, but the route takes any address, and
	// code that is not read may answer first (row LF-4).
	UnreadServer = "server"
)

// maxPossibleRoutes bounds the list an address keeps.
const maxPossibleRoutes = 10

// possibleFit is how well a route fits what is read of an address.
type possibleFit struct {
	rank, score, method int
	// whole: the route's path is known from its start.
	whole bool
	name  string
}

func (f possibleFit) compare(o possibleFit) int {
	return cmp.Or(cmp.Compare(f.rank, o.rank), cmp.Compare(f.score, o.score), cmp.Compare(f.method, o.method))
}

// possibleRoutes names, on an address that no row links, the routes that share
// the longest part with it.
func (m matcher) possibleRoutes(file, method string, call []string, attrs map[string]any) {
	open := attrs["base"] == "unresolved"
	if attrs["exact_only"] == true || attrs["project_link"] == true || outsideOrigin(attrs["origin"]) || attrs[outsideServer] == true || len(call) == 0 {
		// Another host, or the rows of the project link pass.
		return
	}
	project, _ := m.nextOrigin(file)
	fits := map[string]possibleFit{}
	best := possibleFit{}
	// take compares the ends of the two paths: their longest common one is all of
	// the address, or all that is read of the route.
	var take func(r route, p routePath, methodScore int, whole bool, above string)
	take = func(r route, p routePath, methodScore int, whole bool, above string) {
		template := segments(p.Template)
		if n := len(template); p.Optional && n > 1 && param(template[n-1]) {
			short := p
			short.Template, short.Optional = strings.Join(template[:n-1], "/"), false
			take(r, short, methodScore, whole, above)
		}
		if otherSlashForm(r, p, attrs["trailing_slash"] == true) {
			return
		}
		if at := len(call) - len(template); at >= 0 {
			if refused, _ := springValues(p.VariablePatterns, template, call[at:]); refused {
				return
			}
		}
		name := method
		if r.method != "ANY" {
			name = r.method
		}
		if whole {
			name += " /" + strings.Join(template, "/")
		} else {
			name += " …/" + strings.Join(template, "/")
		}
		if len(template) == 0 {
			return
		}
		catchAll := strings.HasPrefix(template[len(template)-1], "{*")
		score, rank := 0, 0
		try := func(tail, part []string) {
			n, ok := pathScore(tail, part)
			if !ok || n == 0 || sharesNoName(tail, part) {
				return
			}
			// The whole address before one with a rest that the unread start
			// would have to be, and a route of its own before a catch-all.
			at := 0
			if open || len(tail) == len(call)-len(segments(above)) {
				at = 2
			}
			if !catchAll {
				at++
			}
			if at > rank || at == rank && n > score {
				score, rank = n, at
			}
		}
		if open {
			for at := range template {
				if at == 0 || !param(template[at]) || param(call[0]) {
					try(call, template[at:])
				}
			}
		}
		if !whole {
			if at := len(call) - len(template); !open && at >= 0 && nextFramework(r.framework) {
				// The configuration sends the address elsewhere (row NX-L3).
				base := strings.Join(append([]string{""}, call[:at]...), "/")
				r.basePath = &base
				if m.nextPlan(r, call, attrs).mode != "" {
					return
				}
			}
			start := segments(above)
			if len(start) < len(call) {
				if _, ok := pathScore(call[:len(start)], start); ok || len(start) == 0 {
					for at := len(start); at < len(call) && (at == len(start) || !catchAll); at++ {
						try(call[at:], template)
					}
				}
			}
		}
		if score == 0 {
			return
		}
		f := possibleFit{rank, score, methodScore, whole, name}
		if old, ok := fits[r.identity]; !ok || f.compare(old) > 0 {
			fits[r.identity] = f
		}
		if f.compare(best) > 0 {
			best = f
		}
	}
	test := attrs["scope"] == "test"
	for _, r := range m {
		if r.framework == nextOriginFramework || r.host != "" || parserRejects(method, r.framework) {
			continue
		}
		methodScore := 1
		if r.method != method {
			if r.method != "ANY" && !(method == "HEAD" && r.method == "GET" && headServesGet[r.framework]) {
				continue
			}
			methodScore = 0
		}
		if nextFramework(r.framework) && (project != "" && r.project != project || attrs[otherServer] == true) {
			continue
		}
		for _, p := range r.paths {
			if p.Scope != "test" || test {
				take(r, p, methodScore, p.Resolution != "unresolved", "")
			}
		}
		for _, p := range r.prefixPaths {
			if p.Scope != "test" || test {
				take(r, routePath{Template: p.Template, Optional: p.Optional, TrailingSlash: p.TrailingSlash, VariablePatterns: p.VariablePatterns}, methodScore, false, p.Above)
			}
		}
		take(r, routePath{Template: strings.Join(r.unmounted, "/"), TrailingSlash: attrs["trailing_slash"] == true}, methodScore, false, "")
	}
	var ids []string
	whole := true
	for id, f := range fits {
		if f.compare(best) == 0 {
			ids = append(ids, id)
			whole = whole && f.whole
		}
	}
	if len(ids) == 0 {
		return
	}
	slices.Sort(ids)
	attrs[possibleCount] = len(ids)
	list := make([]map[string]any, 0, min(len(ids), maxPossibleRoutes))
	for _, id := range ids[:min(len(ids), maxPossibleRoutes)] {
		list = append(list, map[string]any{"id": id, "name": fits[id].name})
	}
	attrs[possibleList] = list
	switch {
	case !open:
		attrs[possibleUnread] = UnreadRoute
	case whole:
		attrs[possibleUnread] = UnreadCall
	default:
		attrs[possibleUnread] = UnreadBoth
	}
}

// outsideOrigin reports a written origin that is, or may be, another system: any
// but the developer's own machine.
func outsideOrigin(origin any) bool {
	if origin == nil {
		return false
	}
	text, _ := origin.(string)
	u, err := url.Parse(text)
	if err != nil {
		return true
	}
	return !outbound.LoopbackHost(u.Hostname())
}

// Possible is what an address without a route may reach: the routes that fit the
// part of it that is read, their number and which start is not read.
type Possible struct {
	Routes []PossibleRoute
	Count  int
	Unread string
	// Missing are the places that may answer in the route's place, of
	// MissingCount.
	Missing      []string
	MissingCount int
}

// PossibleRoute is one route that fits. Name is its method and path; empty in an
// index of an earlier version.
type PossibleRoute struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PossibleOf reads it from a stored path entry. An index of an earlier version
// names the routes that fit without the base alone (row AB-3).
func PossibleOf(entry map[string]any) Possible {
	var out Possible
	for _, r := range objectList(entry[possibleList]) {
		id, _ := r["id"].(string)
		name, _ := r["name"].(string)
		out.Routes = append(out.Routes, PossibleRoute{ID: id, Name: name})
	}
	out.Count = len(out.Routes)
	if out.Count == 0 {
		for _, id := range stringValues(entry[routesWithoutBase]) {
			out.Routes = append(out.Routes, PossibleRoute{ID: id})
		}
		out.Count, out.Unread = len(out.Routes), UnreadCall
		return out
	}
	out.Unread, _ = entry[possibleUnread].(string)
	out.Missing = stringValues(entry[possibleMissing])
	out.Count = max(out.Count, storedCount(entry[possibleCount]))
	out.MissingCount = max(len(out.Missing), storedCount(entry[possibleMissingCount]))
	return out
}

// storedCount reads a stored number, typed or decoded from JSON.
func storedCount(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return 0
}

// StatusPossible is the group of the calls that are not linked although a route
// fits the part of the address that is read. The index stores them as
// "unmatched"; every view groups them by GroupStatus.
const StatusPossible = "possible_route"

// GroupStatus is the status under which every view, answer and file counts a
// call: the stored one, but StatusPossible for one that is "unmatched" and has
// an address with a route that fits.
func GroupStatus(attrs map[string]any) string {
	status, _ := attrs["status"].(string)
	if status != "unmatched" {
		return status
	}
	for _, p := range objectList(attrs["paths"]) {
		if p["status"] == "unmatched" && len(PossibleOf(p).Routes) > 0 {
			return StatusPossible
		}
	}
	return status
}

// Text says why such an address is not linked. An address of which nothing fits
// has none.
func (p Possible) Text() string {
	if p.Count == 0 {
		return ""
	}
	one := p.Count == 1 && p.Routes[0].Name != ""
	what := fmt.Sprintf("%d routes", p.Count)
	if one {
		what = p.Routes[0].Name
	} else if p.Count == 1 {
		what = "1 route"
	}
	switch p.Unread {
	case UnreadServer:
		if p.MissingCount == 0 {
			return what + " takes any address, but code that Graphvein can't read may answer first"
		}
		first := p.Missing[0]
		if p.MissingCount > 1 {
			first += fmt.Sprintf(" and %d more", p.MissingCount-1)
		}
		return what + " takes any address, but Graphvein can't read " + first + ", which may answer first"
	case UnreadRoute:
		if p.Count == 1 {
			return what + " fits, but the start of its path isn't known"
		}
		return what + " fit, but the start of their paths isn't known"
	case UnreadBoth:
		return "Graphvein can't read the start of this address. The rest fits " + what + ", whose start isn't known either"
	}
	return "Graphvein can't read the start of this address. The rest fits " + what
}
