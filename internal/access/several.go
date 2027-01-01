package access

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/store"
)

// This file says how the login checks of one route differ (row LC-46): how
// many there are, for which routes each stands and what it asks beyond a
// login. The page, the MCP answer and the exports show these words.

// asksRight is said of a check whose name speaks of a role or right that is
// not named as one value.
const asksRight = "a role or permission"

// oneValue is a call whose only argument besides options is one constant of a
// group (Permission.ADMIN), alone or as the only item of a list.
var oneValue = regexp.MustCompile(`^[\w$.]+\(\[?\s*([A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*\.[A-Z][\w$]*)\s*\]?\s*(?:,\s*\{[^{}]*\}\s*)?\)$`)

// alsoAsksFor is what a check asks beyond a login when its own call says it;
// "" when nothing more was seen, or only at another place.
func alsoAsksFor(c logincheck.Check) string {
	if !slices.ContainsFunc(c.Further, func(f logincheck.Condition) bool { return repeats(c, f) }) {
		return ""
	}
	if m := oneValue.FindStringSubmatch(c.Name); m != nil {
		if group := m[1][:strings.LastIndexByte(m[1], '.')+1]; logincheck.NamesRight(group) {
			return m[1]
		}
	}
	return asksRight
}

// repeats reports a further check that is the check's own call again.
func repeats(c logincheck.Check, f logincheck.Condition) bool {
	return f.Text == c.Name && f.File == c.File && f.Line == c.Line
}

// checksText says how several checks relate; "" for one.
func checksText(n int, severalWays bool) string {
	switch {
	case n < 2:
		return ""
	case severalWays:
		return fmt.Sprintf("%d checks. Each way to this route has at least one.", n)
	}
	return fmt.Sprintf("%d checks, one after the other", n)
}

// inOrder sorts the checks as they run. A check that another service's answer
// makes is added behind the others when a route is read.
func inOrder(checks []logincheck.Check, steps []logincheck.Step) {
	at := func(c logincheck.Check) int {
		if i := slices.Index(steps, c.Step); i >= 0 {
			return i
		}
		return len(steps)
	}
	slices.SortStableFunc(checks, func(a, b logincheck.Check) int { return cmp.Compare(at(a), at(b)) })
}

// site is the place that makes a step run.
type site struct {
	name, file string
	line       int
}

// passed is a route with the places that each of its requests passes. known is false when
// what stands in front of its path was not read.
type passed struct {
	id    string
	paths []string
	known bool
	sites map[site]bool
}

// standFor fills in for which routes each check stands, for rows with several
// checks. routes nil: they are read from the store, and only when needed.
func standFor(ctx context.Context, s Reader, repository string, rows []Row, routes []contract.Node) error {
	if !slices.ContainsFunc(rows, func(r Row) bool { return r.Kind == "route" && len(r.Checks) > 1 }) {
		return nil
	}
	if routes == nil {
		var err error
		if routes, err = s.Nodes(ctx, repository, store.Query{Kind: "route"}); err != nil {
			return fmt.Errorf("reading the routes: %w", err)
		}
	}
	var all []passed
	nodes := map[string]*contract.Node{}
	for i := range routes {
		n := &routes[i]
		if n.Kind != "route" || text(n.Attributes, "scope") == "test" {
			continue
		}
		nodes[n.Identity] = n
		all = append(all, passedBy(n))
	}
	for i := range rows {
		r := &rows[i]
		if r.Kind != "route" || len(r.Checks) < 2 {
			continue
		}
		for j := range r.Checks {
			c := &r.Checks[j]
			c.StandsFor = standsFor(c.Step, *r, all, mountOf(nodes[r.ID], c.Step))
		}
	}
	return nil
}

func passedBy(n *contract.Node) passed {
	out := passed{id: n.Identity, sites: map[site]bool{}}
	for _, p := range productionPaths(n) {
		out.paths = append(out.paths, p.stored)
	}
	out.known = len(out.paths) > 0
	var check logincheck.Result
	data, _ := json.Marshal(n.Attributes[logincheck.AttributeKey])
	if json.Unmarshal(data, &check) == nil {
		for _, s := range check.Steps {
			out.sites[site{s.Name, s.File, s.Line}] = true
		}
		// What may not run for every request of the route does not count.
		for _, r := range check.Reasons {
			delete(out.sites, site{r.Name, r.File, r.Line})
		}
		if check.SeveralWays {
			out.sites = map[site]bool{}
		}
	}
	return out
}

// mountOf is the path a step was registered with, "" when none is stored.
func mountOf(n *contract.Node, s logincheck.Step) string {
	if n == nil {
		return ""
	}
	var list []struct {
		File   string        `json:"file"`
		Prefix string        `json:"prefix"`
		Span   contract.Span `json:"span"`
	}
	data, _ := json.Marshal(n.Attributes["mounted_middleware"])
	if json.Unmarshal(data, &list) == nil {
		for _, m := range list {
			if m.File == s.File && m.Span.StartLine == s.Line {
				return strings.TrimSuffix(m.Prefix, "/")
			}
		}
	}
	return ""
}

// standsFor is for which routes a check stands: "only this route", "all
// routes" or "all routes under /api". Every stored route is looked at, so the
// words hold for each of them; "" when none of the three does, or when a route
// whose path is not known may be an exception.
func standsFor(s logincheck.Step, r Row, all []passed, mount string) string {
	if s.Place == logincheck.PlaceHandler {
		return ""
	}
	at := site{s.Name, s.File, s.Line}
	var with, without []passed
	for _, p := range all {
		if p.sites[at] {
			with = append(with, p)
		} else {
			without = append(without, p)
		}
	}
	own := s.Place == logincheck.PlaceRoute || s.Place == logincheck.PlaceDependency || s.Place == logincheck.PlaceAnnotation
	switch {
	case len(with) == 0:
		return ""
	case len(with) == 1:
		if own && with[0].id == r.ID {
			return "only this route"
		}
		return ""
	case len(without) == 0:
		return "all routes"
	case !r.PathKnown || slices.ContainsFunc(without, func(p passed) bool { return !p.known }):
		return ""
	}
	segments := strings.Split(strings.Trim(r.Path, "/"), "/")
	for i := range segments {
		prefix := "/" + strings.Join(segments[:i+1], "/")
		if prefix == "/" || !strings.HasSuffix(prefix, mount) || slices.ContainsFunc(without, func(p passed) bool { return p.under(prefix) }) {
			continue
		}
		covered := 0
		for _, p := range with {
			if p.under(prefix) {
				covered++
			}
		}
		// Without the path it was registered with, a path counts only when it
		// holds every route the check stands for.
		if covered > 1 && (mount != "" || covered == len(with)) {
			return "all routes under " + prefix
		}
	}
	return ""
}

func (p passed) under(prefix string) bool {
	return slices.ContainsFunc(p.paths, func(path string) bool { return path == prefix || strings.HasPrefix(path, prefix+"/") })
}
