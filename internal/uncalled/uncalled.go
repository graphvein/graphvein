// Package uncalled says what a route without a linked caller means: which
// calls may still reach it, which client code is not read, or that neither
// exists (ADR 0114, docs/contract/claims/uncalled-routes.md).
//
// "No caller" is a statement about what Graphvein followed. The HTTP API,
// MCP, the CLI and the browser UI all show this package's result, so they
// cannot disagree. Nothing here is a link: a possible caller has no edge
// and no confidence, only the reason it could not be ruled out.
package uncalled

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clientsnotread"
	"github.com/graphvein/graphvein/internal/extract/routes"
)

// Verdicts, strongest evidence of a missed caller first.
const (
	PossibleCallers = "possible_callers"
	ClientsNotRead  = "clients_not_read"
	AddressNotKnown = "address_not_known"
	NotChecked      = "not_checked"
	NoCaller        = "no_caller"
	OtherRoot       = "linked_in_another_root"
)

// Verdict is one row of the verdict table. Text is the sentence every
// surface shows; %s takes the counted noun phrase of the row.
type Verdict struct{ Row, Key, Text string }

// Verdicts is the closed verdict table (TestClaimContract).
var Verdicts = []Verdict{
	{"UC-V1", PossibleCallers, "No linked caller found. %s could not be followed and may reach it."},
	{"UC-V2", ClientsNotRead, "No linked caller found. This repository also has %s, which Graphvein does not read; they may call it."},
	{"UC-V3", AddressNotKnown, "No caller found among the calls whose path is known; the address of %s is not known."},
	{"UC-V4", NotChecked, "No linked caller found. This index does not record the client code that is not read; index again to see whether one was missed."},
	{"UC-V5", NoCaller, "No caller found among the client calls Graphvein reads."},
	{"UC-V6", OtherRoot, "No linked caller in this source root. %s in another source root of this repository."},
}

// Reasons a call is a possible caller.
const (
	ReasonAmbiguous      = "ambiguous"
	ReasonSamePath       = "same_path_not_linked"
	ReasonBaseNotKnown   = "base_not_known"
	ReasonPrefixNotKnown = "route_prefix_not_known"
	ReasonRewrite        = "start_may_be_removed"
	ReasonClientNotRead  = "client_not_read"
	ReasonHelper         = "helper_call_sites"
	ReasonOpenEnd        = "end_not_known"
	ReasonCallNotRead    = "call_not_read"
)

// Reason is one row of the reason table.
type Reason struct{ Row, Key, Text string }

// Reasons is the closed reason table (TestClaimContract).
var Reasons = []Reason{
	{"UC-R1", ReasonAmbiguous, "matches several routes, this one among them"},
	{"UC-R2", ReasonSamePath, "has this route's path, but was not linked to it"},
	{"UC-R3", ReasonBaseNotKnown, "ends in this route's path; what comes before it is not known"},
	{"UC-R4", ReasonPrefixNotKnown, "ends in the known part of this route's path; the route's prefix is not known"},
	{"UC-R5", ReasonRewrite, "ends in this route's path; a gateway or proxy may remove the part before it"},
	{"UC-R6", ReasonClientNotRead, "fits this route's path, but its client is not read"},
	{"UC-R7", ReasonHelper, "is a request helper that gets its address as an argument, and not all its call sites are followed"},
	{"UC-R8", ReasonOpenEnd, "shares the known part of its path with this route; the rest of its address is not known"},
	{"UC-R9", ReasonCallNotRead, "fits this route's path, but this call is not read"},
}

// ReasonText is the wording of a reason code, "" when it is not in the table.
func ReasonText(key string) string {
	for _, r := range Reasons {
		if r.Key == key {
			return r.Text
		}
	}
	return ""
}

// verdictText fills the verdict's sentence.
func verdictText(key, subject string) string {
	for _, v := range Verdicts {
		if v.Key == key {
			if strings.Contains(v.Text, "%s") {
				return fmt.Sprintf(v.Text, subject)
			}
			return v.Text
		}
	}
	return ""
}

// Limits of one route's lists. The counts beside them are always full.
const (
	MaxPossible = 20
	MaxUnknown  = 10
	MaxFiles    = 5
)

// Call is one call a list names. ID is empty for a request of a client
// that is not read: nothing is stored for it but its place.
type Call struct {
	Repository string  `json:"repository,omitempty"`
	ID         string  `json:"id,omitempty"`
	File       string  `json:"file"`
	Line       int     `json:"line"`
	Client     string  `json:"client"`
	Method     *string `json:"method"`
	Path       *string `json:"path"`
	Reason     string  `json:"reason,omitempty"`
	Text       string  `json:"text,omitempty"`
	score      int
}

// Client is client code that is not read and whose address is not known.
type Client struct {
	Repository string   `json:"repository,omitempty"`
	Client     string   `json:"client"`
	Label      string   `json:"label"`
	Sites      int      `json:"sites"`
	FileCount  int      `json:"file_count"`
	Files      []string `json:"files"`
}

// Result is the answer for one route without a linked caller. None of the
// verdicts says that the list is complete: client code no row recognises
// leaves nothing behind.
type Result struct {
	Verdict       string   `json:"verdict"`
	Text          string   `json:"text"`
	PossibleCount int      `json:"possible_caller_count"`
	Possible      []Call   `json:"possible_callers"`
	Unread        []Client `json:"unread_clients"`
	// UnknownAddressCount counts the calls and helpers whose address is
	// not known at all. HelperCount are the helpers among them: functions
	// that send requests to the address their callers pass.
	UnknownAddressCount int    `json:"unknown_address_count"`
	HelperCount         int    `json:"helper_count"`
	UnknownAddress      []Call `json:"unknown_address_calls"`
}

// Brief is Result for one row of a list.
type Brief struct {
	Verdict       string `json:"verdict"`
	PossibleCount int    `json:"possible_caller_count,omitempty"`
}

// Brief returns the row form.
func (r Result) Brief() Brief { return Brief{Verdict: r.Verdict, PossibleCount: r.PossibleCount} }

// VerdictCount is one verdict of a list with how many routes have it.
type VerdictCount struct {
	Verdict string `json:"verdict"`
	Text    string `json:"text"`
	Count   int    `json:"count"`
	// One is what the verdict says of one route, for a list that gives every
	// route its own text.
	One string `json:"-"`
}

// Summary is what a list of routes says once instead of per row.
type Summary struct {
	Verdicts []VerdictCount `json:"verdicts"`
	// Unread is the client code whose address is not known, for any method.
	Unread []Client `json:"unread_clients"`
	// UnknownAddressCount counts the calls whose address is not known at
	// all, for any method, and HelperCount the helpers among them.
	UnknownAddressCount int `json:"unknown_address_count"`
	HelperCount         int `json:"helper_count"`
}

// several are the sentences of a verdict that is said once for many routes. The
// text of a ClientsNotRead verdict stands in severalText.
var several = map[string]string{
	PossibleCallers: "No linked caller found. Some calls that Graphvein couldn't follow may reach them.",
	AddressNotKnown: "No caller found among the calls whose path is known. The address of some other calls is not known.",
	NotChecked:      "No linked caller found. This index does not record the client code that is not read. Index again to see whether a caller was missed.",
	NoCaller:        "No caller found among the client calls Graphvein reads.",
	OtherRoot:       "No linked caller in this source root. Callers are linked in another source root of this repository.",
}

// severalText is what a verdict says of more than one route, with what is said
// about helpers.
func severalText(key string, calls, helpers int) string {
	const more = " Some helper functions that Graphvein couldn't follow may reach them."
	switch {
	case key == ClientsNotRead && helpers > 0:
		return lead + " The repository also uses HTTP clients that Graphvein doesn't read, and helper functions it couldn't follow; they may reach them."
	case key == ClientsNotRead:
		return lead + " The repository also uses HTTP clients that Graphvein doesn't read; they may reach them."
	case key == AddressNotKnown && calls == 0:
		return lead + more
	case helpers > 0 && (key == AddressNotKnown || key == NotChecked):
		return several[key] + more
	}
	return several[key]
}

// general is what stands for the counted noun phrase of a verdict's
// sentence when a list says it of one route.
var general = map[string]string{PossibleCallers: "Some calls", ClientsNotRead: "HTTP clients", AddressNotKnown: "some other calls", OtherRoot: "Callers are linked"}

// Summary counts briefs by verdict and lists the evidence all routes share.
func (f Facts) Summary(briefs []Brief) Summary {
	// A route without a method or path takes every open address and no
	// known one.
	all := f.Route(Route{})
	out := Summary{Verdicts: []VerdictCount{}, Unread: all.Unread, UnknownAddressCount: all.UnknownAddressCount, HelperCount: all.HelperCount}
	counts := map[string]int{}
	for _, b := range briefs {
		counts[b.Verdict]++
	}
	for _, v := range Verdicts {
		n, calls := counts[v.Key], all.UnknownAddressCount-all.HelperCount
		if n == 0 {
			continue
		}
		one := f.scoped(sentence(v.Key, general[v.Key], calls, all.HelperCount, "Some"))
		text := one
		if n > 1 {
			text = f.scoped(severalText(v.Key, calls, all.HelperCount))
		}
		out.Verdicts = append(out.Verdicts, VerdictCount{Verdict: v.Key, Text: text, Count: n, One: one})
	}
	return out
}

// Route is what the evaluation reads of a route node.
type Route struct {
	id, method string
	paths      [][]string
	partial    [][]string
}

// RouteOf reads a route node.
func RouteOf(n contract.Node) Route {
	r := Route{id: n.Identity}
	r.method, _ = n.Attributes["method"].(string)
	r.method = strings.ToUpper(r.method)
	for _, p := range objects(n.Attributes["paths"]) {
		if t, _ := p["template"].(string); t != "" {
			r.paths = append(r.paths, split(t))
		}
	}
	for _, p := range objects(n.Attributes["unresolved_prefix_paths"]) {
		if t, _ := p["template"].(string); t != "" {
			r.partial = append(r.partial, split(t))
		}
	}
	// Nothing readable mounts the route: its own part is all that is known.
	if own := routes.UnmountedPath(n); len(own) > 0 {
		r.partial = append(r.partial, split(strings.Join(own, "/")))
	}
	return r
}

// Route evaluates one route. Method and path rule a call out as soon as
// they are known and do not fit (rows UC-X1 and UC-X2).
func (f Facts) Route(r Route) Result {
	out := Result{Possible: []Call{}, Unread: []Client{}, UnknownAddress: []Call{}}
	add := func(e Call, m match, helper bool) {
		e.Reason, e.Text, e.score = m.reason, ReasonText(m.reason), m.score
		switch {
		case m.score > 0:
			out.PossibleCount++
			out.Possible = append(out.Possible, e)
		case m.unknown:
			out.UnknownAddressCount++
			if helper {
				out.HelperCount++
				e.Reason, e.Text = ReasonHelper, ReasonText(ReasonHelper)
			}
			e.score = likely(e.File, helper)
			out.UnknownAddress = append(out.UnknownAddress, e)
		}
	}
	for _, m := range f.members {
		for i := range m.calls {
			c := &m.calls[i]
			if !methodFits(c.method, r.method) {
				tag("UC-X1")
				continue
			}
			add(c.entry(m.repository), c.fits(r, f.gateways), c.helper)
		}
		for _, u := range m.unread {
			var files []string
			sites := 0
			for _, s := range u.sites {
				if !methodFits(s.method, r.method) {
					tag("UC-X1")
					continue
				}
				if !s.address.known && (s.line == 0 || !u.listsCalls) {
					sites++
					if len(files) == 0 || files[len(files)-1] != s.file {
						files = append(files, s.file)
					}
					continue
				}
				// A single request whose address is not known is as a
				// stored call without one (UC-V3).
				fit := s.address.fits(r, f.gateways, s.method)
				if fit.score > 0 {
					fit.reason = ReasonClientNotRead
					row := "UC-R6"
					if u.client == clientsnotread.AngularJS {
						fit.reason, row = ReasonCallNotRead, "UC-R9"
					}
					tag(row)
				}
				e := Call{Repository: m.repository, File: s.file, Line: s.line, Client: u.label, Method: optional(s.method)}
				if s.address.known {
					e.Path = optional("/" + strings.Join(s.address.path, "/"))
				}
				add(e, fit, false)
			}
			if sites > 0 {
				c := Client{Repository: m.repository, Client: u.client, Label: u.label, Sites: sites, FileCount: len(files), Files: files}
				if len(c.Files) > MaxFiles {
					c.Files = c.Files[:MaxFiles]
				}
				out.Unread = append(out.Unread, c)
			}
		}
	}
	out.Possible = first(out.Possible, MaxPossible)
	out.UnknownAddress = first(out.UnknownAddress, MaxUnknown)
	calls, subject := out.UnknownAddressCount-out.HelperCount, ""
	switch {
	case out.PossibleCount > 0:
		out.Verdict, subject = PossibleCallers, plural(out.PossibleCount, "call")
	case len(out.Unread) > 0:
		out.Verdict = ClientsNotRead
	case !f.checked:
		out.Verdict = NotChecked
	case out.UnknownAddressCount > 0:
		out.Verdict, subject = AddressNotKnown, plural(calls, "other call")
	default:
		out.Verdict = NoCaller
	}
	out.Text = sentence(out.Verdict, subject, calls, out.HelperCount, strconv.Itoa(out.HelperCount))
	if out.Verdict == ClientsNotRead {
		out.Text = clientsText(out.Unread) + helperText(out.HelperCount, strconv.Itoa(out.HelperCount))
	}
	out.Text = f.scoped(out.Text)
	tagVerdict(out.Verdict)
	return out
}

// Reach counts, for each call of calls (client_call identities), the routes
// of routes it may call: the known parts of its address and method rule out
// the others (rows UC-X1 and UC-X2).
func (f Facts) Reach(calls []string, routes []Route) map[string]int {
	wanted := map[string]bool{}
	for _, id := range calls {
		wanted[id] = true
	}
	out := map[string]int{}
	for _, m := range f.members {
		for i := range m.calls {
			c := &m.calls[i]
			if !wanted[c.id] {
				continue
			}
			for _, r := range routes {
				if !methodFits(c.method, r.method) {
					continue
				}
				if fit := c.fits(r, f.gateways); fit.score > 0 || fit.unknown {
					out[c.id]++
				}
			}
		}
	}
	return out
}

// InOtherRoot is the answer for a route that has no linked caller in the
// source root a view is filtered by and n in the others.
func InOtherRoot(n int) Result {
	tagVerdict(OtherRoot)
	subject := "1 caller is linked"
	if n != 1 {
		subject = fmt.Sprintf("%d callers are linked", n)
	}
	return Result{Verdict: OtherRoot, Text: verdictText(OtherRoot, subject), Possible: []Call{}, Unread: []Client{}, UnknownAddress: []Call{}}
}

func tagVerdict(key string) {
	for _, v := range Verdicts {
		if v.Key == key {
			tag(v.Row)
		}
	}
}

// lead opens the sentence of a verdict that names something that may hold
// a caller.
const lead = "No linked caller found."

// HelperSentence is said beside a verdict when helpers are among the
// addresses that are not known (row UC-T1): a helper is a function and no
// call, so the calls of UC-V3 do not count it.
const HelperSentence = "%s helper functions that send requests could not be followed and may reach it."

func helperText(n int, count string) string {
	switch n {
	case 0:
		return ""
	case 1:
		if count == "1" {
			tag("UC-T1")
			return " 1 helper function that sends requests could not be followed and may reach it."
		}
	}
	tag("UC-T1")
	return " " + fmt.Sprintf(HelperSentence, count)
}

// sentence is a verdict's text with what is said about helpers. With no
// other call than helpers the address sentence would speak of nothing.
func sentence(key, subject string, calls, helpers int, count string) string {
	switch {
	case key != ClientsNotRead && key != NotChecked && key != AddressNotKnown:
		return verdictText(key, subject)
	case key == AddressNotKnown && calls == 0:
		return lead + helperText(helpers, count)
	}
	return verdictText(key, subject) + helperText(helpers, count)
}

// pageFile is a script, component or template: code a browser may run.
var pageFile = regexp.MustCompile(`(?i)\.([mc]?[jt]s|[jt]sx|vue|svelte|astro|html?|tmpl|gohtml|templ|erb|ejs|php|twig|hbs)$`)

// likely ranks an address that is not known: helpers and page code before
// server code, whose requests mostly go to other services.
func likely(file string, helper bool) int {
	switch {
	case helper:
		return 2
	case pageFile.MatchString(file):
		return 1
	}
	return 0
}

// first sorts by score and place and keeps the first limit.
func first(list []Call, limit int) []Call {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.Repository != b.Repository {
			return a.Repository < b.Repository
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// scoped says "project" where the facts cover more than one repository.
func (f Facts) scoped(text string) string {
	if len(f.members) < 2 {
		return text
	}
	return strings.NewReplacer("this repository", "this project", "This repository", "This project", "The repository", "The project").Replace(text)
}

// clientsText is the sentence of UC-V2: the kinds of clients in plain
// words, in the singular when there is one HTTP client kind only.
func clientsText(list []Client) string {
	var kinds, things []string
	for _, c := range list {
		kind, client := httpClientKind(c)
		switch {
		case client && !slices.Contains(kinds, kind):
			kinds = append(kinds, kind)
		case !client && !slices.Contains(things, c.Label):
			things = append(things, c.Label)
		}
	}
	if one := len(kinds) == 1 && len(things) == 0; one || len(kinds) == 0 && len(things) == 1 && things[0] == laterClient {
		subject := laterClient
		if one {
			subject = article(kinds[0]) + " HTTP client"
		}
		return strings.Replace(verdictText(ClientsNotRead, subject), "they may call it", "it may call this route", 1)
	}
	if len(kinds) > 3 {
		kinds = append(kinds[:2], fmt.Sprintf("%d other", len(kinds)-2))
	}
	if len(kinds) > 0 {
		things = append([]string{and(kinds) + " HTTP clients"}, things...)
	}
	return verdictText(ClientsNotRead, and(things))
}

// httpClientKind is what stands before "HTTP client": the language of a
// client table row, or the library. Rows that are no client library
// (requests in templates, forms) are named by their label.
func httpClientKind(c Client) (string, bool) {
	switch c.Client {
	case "javascript_library":
		if strings.HasPrefix(c.Label, "a ") {
			return "JavaScript", true
		}
		return c.Label, true
	case "java", "csharp", "php", "ruby", "dart", "go_library", "rust_library":
		kind := strings.TrimPrefix(c.Label, "a ")
		return strings.TrimSuffix(strings.TrimSuffix(kind, " HTTP client"), " HTTP library"), true
	}
	return "", false
}

func article(noun string) string {
	if strings.ContainsRune("aeio", rune(noun[0])) || strings.HasPrefix(noun, "sse") {
		return "an " + noun
	}
	return "a " + noun
}

func and(list []string) string {
	if len(list) == 1 {
		return list[0]
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// methodFits: an unknown method fits every route, HEAD reaches a GET route.
func methodFits(call, route string) bool {
	return call == "" || route == "" || route == "ANY" || route == "*" || route == "ALL" || call == route || call == "HEAD" && route == "GET"
}

// split cuts a template into segments; "{}" stands for a parameter and
// "{*}" for a final catch-all.
func split(t string) []string {
	t = strings.Trim(t, "/")
	if t == "" {
		return nil
	}
	parts := strings.Split(t, "/")
	for i, p := range parts {
		switch {
		case strings.HasPrefix(p, "{*") || strings.HasPrefix(p, "{") && strings.HasSuffix(p, "*}") || strings.HasPrefix(p, "{") && strings.HasSuffix(p, ":path}"):
			parts[i] = "{*}"
		case strings.Contains(p, "{"):
			parts[i] = "{}"
		}
	}
	return parts
}

// hole reports a segment that is not known, or known by its start only
// (`insights{}`, a call's segment `insights${query}`).
func hole(segment string) bool { return strings.HasSuffix(segment, "{}") || segment == "{*}" }

// startFits compares what a hole of a call starts with to the route's
// segment: a parameter of the route fits every start.
func startFits(call, route string) bool {
	start := strings.TrimSuffix(call, "{}")
	return call == "{*}" || hole(route) || strings.HasPrefix(route, start)
}

// open reports an address whose last segment is not known: it may hold
// slashes, `/files/${path}`.
func open(path []string) bool { return len(path) > 0 && hole(path[len(path)-1]) }

// overlay compares a call's segments with a route's from the start. ok is
// false when a literal differs or the lengths cannot agree; literals counts
// the equal ones. A hole at the end of the call stands for one or more
// segments (more: for more than one), a catch-all at the end of the route
// for any number.
func overlay(call, route []string) (literals int, more, ok bool) {
	for i := 0; ; i++ {
		switch {
		case i < len(route) && i == len(route)-1 && route[i] == "{*}":
			return literals, false, true
		case i < len(call) && i < len(route) && hole(call[i]) && !startFits(call[i], route[i]):
			return 0, false, false
		case i == len(call)-1 && hole(call[i]):
			left := len(route) - i
			if left > 0 && call[i] == route[i]+"{}" {
				literals++
			}
			return literals, left > 1, left > 0
		case i == len(call) || i == len(route):
			return literals, false, i == len(call) && i == len(route)
		case !hole(call[i]) && call[i] == route[i], call[i] == route[i]+"{}":
			literals++
		case !hole(call[i]) && !hole(route[i]):
			return 0, false, false
		}
	}
}

const (
	scoreLiteral = 10
	scoreWhole   = 5
	scoreMethod  = 2
)

func score(literals int, whole bool, method string) int {
	s := literals * scoreLiteral
	if whole {
		s += scoreWhole
	}
	if method != "" {
		s += scoreMethod
	}
	return s
}
