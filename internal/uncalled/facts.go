package uncalled

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clientsnotread"
	"github.com/graphvein/graphvein/internal/store"
)

// claimTag is a test-only hook reporting the row a branch applies.
var claimTag func(row string)

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// Facts are the calls and client code of one repository, or of every
// member of a project, that a route's evaluation reads.
type Facts struct {
	members []member
	// gateways are the paths the gateways of the repositories name: one of
	// them may be removed before a service sees the request.
	gateways [][]string
	checked  bool
}

type member struct {
	repository string
	calls      []call
	unread     []unread
}

type unread struct {
	// listsCalls: each record is one request (rows UC-C1 to UC-C6).
	listsCalls    bool
	client, label string
	sites         []site
}

type site struct {
	file, method string
	line         int
	address      alternative
}

type call struct {
	id, file, library, method string
	line                      int
	helper                    bool
	alternatives              []alternative
}

type alternative struct {
	path       []string
	known      bool // the template is known
	base       bool // nothing unknown stands before it
	ambiguous  bool
	candidates map[string]bool
	complete   bool // candidates lists every candidate
}

// Options select what Read keeps.
type Options struct {
	Repository string
	// Include keeps a client call of the answer's scope. A source root
	// filter is no part of it: the calls of the other roots may reach the
	// route all the same.
	Include func(contract.Node) bool
	// IncludeFile keeps unread client code by its file and scope label.
	IncludeFile func(file, scope string) bool
	// Calls are the repository's client_call nodes when the caller has
	// read them already.
	Calls []contract.Node
	// Linked are calls a project link connects to a route elsewhere.
	Linked map[string]bool
	Runs   []store.Run
	// Label names the repository in the lists (project scope).
	Label string
	// MemberInclude and MemberIncludeFile are Include and IncludeFile for
	// the other members of a project (ReadProject).
	MemberInclude     func(contract.Node) bool
	MemberIncludeFile func(file, scope string) bool
}

// firstVersion is the first aggregate extractor version whose run records
// client code that is not read.
const firstVersion = 71

var extractorsVersion = regexp.MustCompile(`^extractors-([0-9]+)$`)

// Checked reports whether the latest run recorded the client code that is
// not read (row UC-V4).
func Checked(runs []store.Run) bool {
	if len(runs) == 0 {
		return false
	}
	latest := runs[0]
	for _, r := range runs {
		if at(r).After(at(latest)) {
			latest = r
		}
	}
	last := latest.Header.Indexer
	m := extractorsVersion.FindStringSubmatch(last.Version)
	if m == nil || last.Name != "graphvein" {
		return false
	}
	n, err := strconv.Atoi(m[1])
	return err == nil && n >= firstVersion
}

func at(r store.Run) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, r.FinishedAt)
	return t
}

// Read loads one repository's facts: the client calls (or opt.Calls), the
// file nodes a client_not_read diagnostic names, and whether a gateway is
// described. It never decodes the other file nodes.
func Read(ctx context.Context, s store.Store, opt Options) (Facts, error) {
	calls := opt.Calls
	var err error
	if calls == nil {
		if calls, err = s.Nodes(ctx, opt.Repository, store.Query{Kind: "client_call"}); err != nil {
			return Facts{}, fmt.Errorf("reading client calls: %w", err)
		}
	}
	m := member{repository: opt.Label}
	sources := requestsInSource(calls)
	for _, n := range calls {
		if opt.Linked[n.Identity] || opt.Include != nil && !opt.Include(n) {
			continue
		}
		if c, ok := callOf(n, sources); ok {
			m.calls = append(m.calls, c)
		}
	}
	sort.SliceStable(m.calls, func(i, j int) bool {
		a, b := m.calls[i], m.calls[j]
		return a.file < b.file || a.file == b.file && a.line < b.line
	})
	diags, err := s.DiagnosticsWithCodes(ctx, opt.Repository, []string{clientsnotread.Code}, nil)
	if err != nil {
		return Facts{}, fmt.Errorf("reading client_not_read diagnostics: %w", err)
	}
	var ids []string
	for _, d := range diags {
		if id, err := contract.Identity("file", d.File, d.File); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		files, err := s.NodesByIdentity(ctx, opt.Repository, ids)
		if err != nil {
			return Facts{}, fmt.Errorf("reading files with client code that is not read: %w", err)
		}
		m.unread = unreadOf(files, opt.IncludeFile)
	}
	gateways, err := s.Nodes(ctx, opt.Repository, store.Query{Kind: "gateway_routes"})
	if err != nil {
		return Facts{}, fmt.Errorf("reading gateways: %w", err)
	}
	return Facts{members: []member{m}, gateways: gatewayPaths(gateways), checked: Checked(opt.Runs)}, nil
}

// Join makes one set of facts of a project's members. A gateway of any
// member may stand before a route of another; one member that was not
// checked leaves the whole project unchecked.
func Join(list ...Facts) Facts {
	out := Facts{checked: len(list) > 0}
	for _, f := range list {
		out.members = append(out.members, f.members...)
		out.gateways = append(out.gateways, f.gateways...)
		out.checked = out.checked && f.checked
	}
	return out
}

// gatewayPath finds a path in a text of a gateway's table: a location, or
// one inside a rule (`PathPrefix(`/shop`)`).
var gatewayPath = regexp.MustCompile(`(?:^|[^\w.:/])(/[\w.~%/-]+)`)

// gatewayPaths are the paths the tables name, of any family and with files
// among them: one too many only leaves an address open.
func gatewayPaths(nodes []contract.Node) [][]string {
	seen := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, item := range x {
				walk(item)
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		case string:
			for _, m := range gatewayPath.FindAllStringSubmatch(x, -1) {
				seen[m[1]] = true
			}
		}
	}
	for _, n := range nodes {
		walk(n.Attributes["table"])
	}
	var out [][]string
	for p := range seen {
		out = append(out, split(p))
	}
	return out
}

// behind reports an address with an open end that a gateway may turn into
// any route's: all of its known start may belong to a path the gateway
// removes.
func behind(path []string, gateways [][]string) bool {
	start := path
	for i, p := range path {
		if hole(p) {
			start = path[:i]
			break
		}
	}
	if len(start) == len(path) || len(start) == 0 {
		return false
	}
	for _, g := range gateways {
		if len(g) >= len(start) && slices.Equal(g[:len(start)], start) {
			return true
		}
	}
	return false
}

// requestsInSource reports a script that is no built bundle and makes a
// client call. Without one a bundle's sources are not in the repository, so
// what the bundle does is all there is to say.
func requestsInSource(calls []contract.Node) bool {
	for _, n := range calls {
		if clientsnotread.SourceCall(n) {
			return true
		}
	}
	return false
}

// callOf reads the alternatives of a call that has no link. A call all of
// whose alternatives are ruled out for every route is dropped here.
func callOf(n contract.Node, sources bool) (call, bool) {
	c := call{id: n.Identity, file: n.File}
	if n.Span != nil {
		c.line = n.Span.StartLine
	}
	c.library, _ = n.Attributes["library"].(string)
	c.method, _ = n.Attributes["method"].(string)
	c.method = strings.ToUpper(c.method)
	status, _ := n.Attributes["status"].(string)
	base, _ := n.Attributes["base"].(string)
	paths := objects(n.Attributes["paths"])
	if status == "wrapper" {
		if h, _ := n.Attributes[clientsnotread.HelperAttribute].(string); h == "" {
			// Row UC-H3: its call sites are client calls of their own.
			tag("UC-X4")
			return c, false
		}
		// A helper may write a part of its address itself:
		// `/api/servers/${id}`. The rest is its caller's.
		c.helper = true
		if len(paths) == 0 {
			paths = []map[string]any{{}}
		}
	}
	for _, p := range paths {
		s, _ := p["status"].(string)
		if s == "" {
			s = status
		}
		host, _ := p["external_host"].(string)
		origin, _ := p["origin"].(string)
		if origin == "" && p["template"] == nil {
			// A client that reads no absolute address keeps its text.
			origin = writtenOrigin(n)
		}
		if s == "linked" || s == "external" || s == "test_only" || host != "" || publicOrigin(origin) {
			tag("UC-X3")
			continue
		}
		a := alternative{ambiguous: s == "ambiguous"}
		t, _ := p["template"].(string)
		if t != "" {
			a.path, a.known = split(t), true
			for _, o := range objects(p["segment_starts"]) {
				start, _ := o["start"].(string)
				if i := len(a.path) - 1 - number(o["from_end"]); start != "" && i >= 0 && i < len(a.path) && a.path[i] == "{}" {
					a.path[i] = start + "{}"
				}
			}
		}
		reason, _ := p["unplaced_reason"].(string)
		if status == "generated" && !a.known && sources {
			// A built bundle's request without a path is the source's
			// request again, and the source is read.
			tag("UC-X4")
			continue
		}
		a.base = a.known && (s == "unmatched" && base != "unresolved" || reason != "" && reason != "base_not_read" || base == "none" && strings.HasPrefix(t, "/"))
		list, _ := p["candidates"].([]any)
		a.candidates = map[string]bool{}
		for _, v := range list {
			if id, ok := v.(string); ok {
				a.candidates[id] = true
			}
		}
		a.complete = number(p["candidate_count"]) <= len(a.candidates)
		c.alternatives = append(c.alternatives, a)
	}
	return c, len(c.alternatives) > 0
}

func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

var writtenURL = regexp.MustCompile("^['\"`]([a-zA-Z][a-zA-Z0-9+.-]*://[^/'\"`$?#]+)(?:/|['\"`]$)")

// writtenOrigin is the scheme and host a call's address literal begins with.
func writtenOrigin(n contract.Node) string {
	text, _ := n.Attributes["url_expression"].(string)
	if m := writtenURL.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// publicOrigin reports an absolute address of a host that is not this
// machine: the call names its server, and no route here was linked to it.
func publicOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	h := u.Hostname()
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.Is4() && !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsUnspecified()
	}
	return h != "localhost" && strings.Contains(h, ".")
}

// match is how an address compares with a route: why it may be the
// route's, how much of it is equal, or that it is not known enough to say.
type match struct {
	reason  string
	score   int
	unknown bool
}

// fits compares every alternative of the call with r.
func (c *call) fits(r Route, gateways [][]string) match {
	var best match
	for _, a := range c.alternatives {
		m := a.fits(r, gateways, c.method)
		best.unknown = best.unknown || m.unknown
		if m.score > best.score {
			best.reason, best.score = m.reason, m.score
		}
	}
	switch {
	case best.score > 0:
		best.unknown = false
		if c.helper {
			tag("UC-R7")
			best.reason = ReasonHelper
		}
	case best.unknown:
		tag("UC-U")
	}
	return best
}

// fits compares one address with r. Only a known part that differs rules
// the route out (row UC-X2): a hole at the end stands for one or more
// segments, and a gateway or proxy may remove the start, which adds routes
// and never takes one away.
func (a alternative) fits(r Route, gateways [][]string, method string) match {
	var best match
	take := func(row, why string, literals int, whole bool) {
		tag(row)
		if n := score(literals, whole, method); n > best.score {
			best.reason, best.score = why, n
		}
	}
	if a.ambiguous {
		if a.candidates[r.id] {
			take("UC-R1", ReasonAmbiguous, len(a.path), true)
			return best
		}
		if a.complete {
			tag("UC-X2")
			return best
		}
	}
	if !a.known || len(a.path) == 0 && !a.base || len(a.path) > 0 && !literal(a.path) {
		return match{unknown: true}
	}
	for _, p := range r.paths {
		if n, more, ok := overlay(a.path, p); ok && (a.base || n > 0) {
			switch {
			case more:
				take("UC-R8", ReasonOpenEnd, n, false)
			case a.base:
				take("UC-R2", ReasonSamePath, n, true)
			default:
				take("UC-R3", ReasonBaseNotKnown, n, true)
			}
		} else if ok {
			best.unknown = true
		}
		for i := 1; !a.base && i < len(p); i++ {
			switch n, more, ok := overlay(a.path, p[i:]); {
			case ok && n > 0 && more:
				take("UC-R8", ReasonOpenEnd, n, false)
			case ok && n > 0:
				take("UC-R3", ReasonBaseNotKnown, n, false)
			case ok:
				// The known part agrees with parameters only.
				best.unknown = true
			}
		}
		for i := 1; i < len(a.path); i++ {
			switch n, more, ok := overlay(a.path[i:], p); {
			case ok && n > 0 && more:
				// Neither its start nor its end is the route's: too
				// little to name the call for this route.
				best.unknown = true
			case ok && n > 0:
				take("UC-R5", ReasonRewrite, n, false)
			}
		}
	}
	for _, p := range r.partial {
		for i := range a.path {
			if n, _, ok := overlay(a.path[i:], p); ok && n > 0 {
				take("UC-R4", ReasonPrefixNotKnown, n, false)
			}
		}
	}
	if open(a.path) && (len(r.partial) > 0 || len(r.paths) > 0 && behind(a.path, gateways)) {
		// The route may lie behind the open end once its own unknown
		// prefix, or the start a gateway removes, is taken into account.
		best.unknown = true
	}
	if best.score == 0 && !best.unknown {
		tag("UC-X2")
	}
	return best
}

func literal(path []string) bool {
	for _, p := range path {
		if !hole(p) {
			return true
		}
	}
	return false
}

func (c *call) entry(repository string) Call {
	out := Call{Repository: repository, ID: c.id, File: c.file, Line: c.line, Client: c.library, Method: optional(c.method)}
	for _, a := range c.alternatives {
		if a.known {
			p := "/" + strings.Join(a.path, "/")
			out.Path = &p
			break
		}
	}
	return out
}

// unreadOf groups the stored records by client, in table order.
func unreadOf(files []contract.Node, include func(file, scope string) bool) []unread {
	groups := map[string]*unread{}
	for _, n := range files {
		for _, r := range objects(n.Attributes[clientsnotread.Attribute]) {
			client, _ := r["client"].(string)
			label := clientsnotread.Label(client)
			scope, _ := r["scope"].(string)
			if label == "" {
				// A client a later version writes is still a client.
				label = laterClient
			}
			if include != nil && !include(n.File, scope) {
				continue
			}
			if l, _ := r["library"].(string); l != "" {
				label = l
			}
			g := groups[client+"\x00"+label]
			if g == nil {
				g = &unread{client: client, label: label, listsCalls: clientsnotread.ListsCalls(client)}
				groups[client+"\x00"+label] = g
			}
			for _, o := range objects(r["sites"]) {
				s := site{file: n.File, line: number(o["line"])}
				s.method, _ = o["method"].(string)
				if origin, _ := o["origin"].(string); publicOrigin(origin) {
					// The request names another server, as a stored
					// call to a public host does.
					tag("UC-X3")
					continue
				}
				if p, _ := o["path"].(string); p != "" {
					prefix, _ := o["prefix_unknown"].(bool)
					s.address = alternative{path: split(p), known: true, base: !prefix}
				}
				g.sites = append(g.sites, s)
			}
			for i := number(r["sites_not_listed"]); i > 0; i-- {
				g.sites = append(g.sites, site{file: n.File})
			}
		}
	}
	order := map[string]int{}
	for i, c := range clientsnotread.Clients {
		order[c.Key] = i
	}
	out := make([]unread, 0, len(groups))
	for _, g := range groups {
		sort.SliceStable(g.sites, func(i, j int) bool { return g.sites[i].file < g.sites[j].file })
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].client != out[j].client {
			return order[out[i].client] < order[out[j].client]
		}
		return out[i].label < out[j].label
	})
	return out
}

// laterClient names a client whose key this version does not know.
const laterClient = "another HTTP client"

func objects(v any) []map[string]any {
	var out []map[string]any
	switch list := v.(type) {
	case []any:
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
	case []map[string]any:
		return list
	}
	return out
}

// ReadProject loads the facts of every member of a project: a route of
// one member may be called from any of them. own is the member whose
// options carry a filter or its calls; the others are read with its
// MemberInclude and MemberIncludeFile.
func ReadProject(ctx context.Context, s store.Store, members []string, links []store.ProjectLink, own Options) (Facts, error) {
	linked := map[string]map[string]bool{}
	for _, l := range links {
		if l.Kind != "calls_route" {
			continue
		}
		if linked[l.Source.Repository] == nil {
			linked[l.Source.Repository] = map[string]bool{}
		}
		linked[l.Source.Repository][l.Source.Identity] = true
	}
	var list []Facts
	for _, name := range members {
		opt := own
		if name != own.Repository {
			opt = Options{Repository: name, Include: own.MemberInclude, IncludeFile: own.MemberIncludeFile}
		}
		opt.Linked, opt.Label = linked[name], name
		runs, err := s.Runs(ctx, name)
		if err != nil {
			return Facts{}, fmt.Errorf("reading runs of %s: %w", name, err)
		}
		opt.Runs = runs
		f, err := Read(ctx, s, opt)
		if err != nil {
			return Facts{}, fmt.Errorf("member %s: %w", name, err)
		}
		list = append(list, f)
	}
	return Join(list...), nil
}

// Production keeps the nodes and files of production scope (ADR 0109):
// neither tests nor documentation examples.
func Production(n contract.Node) bool {
	_, scoped := n.Attributes["scope"]
	return !scoped
}

// ProductionFile is Production for a file record's scope label.
func ProductionFile(_, scope string) bool { return scope == "" }
