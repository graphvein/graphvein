// Package access answers which login check each route of a repository has:
// the stored verdicts of package logincheck, the user's declarations of
// graphvein.yaml (config.Access) and the tables a route can write (rows
// LC-23..LC-25 of docs/contract/claims/login-checks.md). The API, the
// command `graphvein access` and the MCP server give the same rows.
package access

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/traverse"
)

// Reader is what the package reads of a store.
type Reader interface {
	Nodes(ctx context.Context, repository string, q store.Query) ([]contract.Node, error)
	NodesByIdentity(ctx context.Context, repository string, identities []string) ([]contract.Node, error)
	Edges(ctx context.Context, repository string, sources, kinds []string, d store.Direction) ([]contract.Edge, error)
	Runs(ctx context.Context, repository string) ([]store.Run, error)
}

// MaxReasons bounds the reasons a row shows; ReasonCount counts them all.
const MaxReasons = 5

// callDepth bounds the calls followed from a handler to its table writes.
const callDepth = 3

// Declaration is the user's statement that decides a row's state.
type Declaration struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	// Changed: the function's code changed since it was marked.
	Changed bool `json:"changed"`
	// Needs is what the table named by Function says a caller needs (row
	// PT-2); empty for a function.
	Needs string `json:"needs,omitempty"`
}

// Places are the places of the repository that the row's evidence names, as
// "file:line": where a check runs and is declared, its further conditions, the
// function the user marked, and the routes of the repository that call it.
func (r *Row) Places() []string {
	var out []string
	add := func(file string, line int) {
		if file != "" && line > 0 {
			out = append(out, file+":"+strconv.Itoa(line))
		}
	}
	for _, c := range r.Checks {
		add(c.File, c.Line)
		add(c.DefinedFile, c.DefinedLine)
		for _, f := range c.Further {
			add(f.File, f.Line)
		}
	}
	for _, s := range r.Steps {
		add(s.File, s.Line)
		add(s.DefinedFile, s.DefinedLine)
	}
	if r.Declared != nil {
		add(r.Declared.File, r.Declared.Line)
	}
	if r.Front != nil {
		for _, c := range r.Front.Callers {
			if c.Repository == "" {
				add(c.File, c.Line)
			}
		}
	}
	return out
}

// Table is one table a route can write, with a place that writes it.
type Table struct {
	Name       string   `json:"name"`
	Operations []string `json:"operations"`
	File       string   `json:"file"`
	Line       int      `json:"line"`
}

// Row is one route, server action or remote procedure.
type Row struct {
	ID string `json:"id"`
	// Key tells the rows of one route apart that has several paths, "" for the
	// only row of a route.
	Key string `json:"key,omitempty"`
	// Kind is the node's kind. A server action has its name as the path and no
	// method, a procedure its type (query, mutation) as the method.
	Kind      string `json:"kind"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	PathKnown bool   `json:"path_known"`
	// listed is the path as a table shows it, when that is another text.
	listed    string
	Framework string `json:"framework"`
	Handler   string `json:"handler"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	// State is seen, declared, none_seen or not_known.
	State logincheck.State `json:"state"`
	// Why is the short reason of none_seen and not_known.
	Why string `json:"why,omitempty"`
	// Checks hold in the code; Declared is the user's mark that counts
	// when no check does.
	Checks []logincheck.Check `json:"checks"`
	// ChecksText says how several checks relate: "2 checks, one after the
	// other". Each check says what tells it apart (StandsFor, AlsoAsksFor).
	ChecksText string              `json:"checks_text,omitempty"`
	Declared   *Declaration        `json:"declared,omitempty"`
	Reasons    []logincheck.Reason `json:"reasons"`
	// ReasonCount counts the reasons, those beyond MaxReasons included.
	ReasonCount int `json:"reason_count"`
	// AssumptionIDs and ReasonIDs name what the checks rest on and why the
	// state is not known by the ids of Report.Assumptions and
	// Report.Causes, where each text stands once. ReasonIDs has the order
	// of Reasons.
	AssumptionIDs []string `json:"assumption_ids"`
	// PathAssumptionIDs name what the known part of a path that is not complete
	// rests on, by the ids of Report.PathAssumptions.
	PathAssumptionIDs []string `json:"path_assumption_ids,omitempty"`
	pathRests         []logincheck.Assumption
	// joined is the state of the route with all its paths, where it has
	// several.
	joined    logincheck.State
	ReasonIDs []string              `json:"reason_ids"`
	Reads     []logincheck.Step     `json:"reads"`
	Off       []logincheck.Switched `json:"off"`
	Opened    *logincheck.Opening   `json:"opened,omitempty"`
	// OpenByYou is set when the user declared the route open on purpose.
	OpenByYou *config.AccessOpen `json:"open_by_you,omitempty"`
	// Front is what stands in front of the route: the routes of other services
	// that call it. The state does not hang on it.
	Front *Front `json:"front,omitempty"`
	// Asks are the other services that the route's login checks ask.
	Asks []logincheck.Asked `json:"asks,omitempty"`
	// Steps are the functions that run before or in the handler and can be
	// marked as a login check.
	Steps []logincheck.Step `json:"steps"`
	// Tables are what the route can write; TablesByCheck what only its
	// login check writes; TablesComplete is false when some access was not
	// read or calls go deeper than were followed.
	Tables         []Table `json:"tables_written"`
	TablesByCheck  []Table `json:"tables_written_by_check"`
	TablesComplete bool    `json:"tables_read_complete"`
	// TablesUnread says why nothing is known of the tables this code writes,
	// beside those listed. TablesComplete is false then.
	TablesUnread string `json:"tables_unread,omitempty"`
}

// Cause counts the routes one reason keeps from being known.
type Cause struct {
	// ID is made from the reason alone: it is the same in every answer.
	ID     string            `json:"id"`
	Reason logincheck.Reason `json:"reason"`
	Routes int               `json:"routes"`
}

// Assumption is what the checks of one or more routes rest on, stated once.
type Assumption struct {
	// ID is made from the row and the text: it is the same in every answer.
	ID string `json:"id"`
	// Row is the contract row (LC-V6).
	Row    string `json:"row"`
	Text   string `json:"text"`
	Routes int    `json:"routes"`
}

// PathSentence is the same for what the paths of routes rest on.
func (a Assumption) PathSentence() string {
	if a.Routes == 1 {
		return fmt.Sprintf("The path of 1 route rests on an assumption: %s.", a.Text)
	}
	return fmt.Sprintf("The paths of %d routes rest on an assumption: %s.", a.Routes, a.Text)
}

// Stated holds each text that rows refer to by its id.
type Stated struct {
	Assumptions []Assumption `json:"assumptions"`
	Reasons     []Cause      `json:"reasons"`
}

// Named keeps the texts with the given ids; nil when there are none.
func (s Stated) Named(ids map[string]bool) *Stated {
	out := &Stated{Assumptions: []Assumption{}, Reasons: []Cause{}}
	for _, a := range s.Assumptions {
		if ids[a.ID] {
			out.Assumptions = append(out.Assumptions, a)
		}
	}
	for _, c := range s.Reasons {
		if ids[c.ID] {
			out.Reasons = append(out.Reasons, c)
		}
	}
	if len(out.Assumptions)+len(out.Reasons) == 0 {
		return nil
	}
	return out
}

// With adds the texts of another list of the same answer; a text of both
// covers the routes of both.
func (s *Stated) With(o *Stated) *Stated {
	if s == nil || o == nil {
		if s == nil {
			return o
		}
		return s
	}
	out := &Stated{Assumptions: slices.Clone(o.Assumptions), Reasons: slices.Clone(o.Reasons)}
	for _, a := range s.Assumptions {
		if i := slices.IndexFunc(out.Assumptions, func(x Assumption) bool { return x.ID == a.ID }); i >= 0 {
			out.Assumptions[i].Routes += a.Routes
		} else {
			out.Assumptions = append(out.Assumptions, a)
		}
	}
	for _, c := range s.Reasons {
		if i := slices.IndexFunc(out.Reasons, func(x Cause) bool { return x.ID == c.ID }); i >= 0 {
			out.Reasons[i].Routes += c.Routes
		} else {
			out.Reasons = append(out.Reasons, c)
		}
	}
	return out
}

func shortID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return prefix + hex.EncodeToString(sum[:4])
}

// Sentence is the assumption with the routes it covers, as every list of
// login checks says it.
func (a Assumption) Sentence() string {
	routes := "1 route"
	if a.Routes != 1 {
		routes = fmt.Sprintf("%d routes", a.Routes)
	}
	return fmt.Sprintf("The login check of %s works only if %s.", routes, a.Text)
}

func assumptionID(a logincheck.Assumption) string { return shortID("a-", a.ID, a.Text) }

// ReasonID is the id of a reason, made from the reason alone.
func ReasonID(r logincheck.Reason) string {
	parts := []string{string(r.Cause), r.Name, r.Function, r.File, strconv.Itoa(r.Line), string(r.Place), r.Detail}
	if r.Asks != "" {
		parts = append(parts, r.When, r.Asks)
	}
	return shortID("r-", parts...)
}

// Unused is a declaration that applies to nothing.
type Unused struct {
	Function string `json:"function,omitempty"`
	File     string `json:"file,omitempty"`
	Route    string `json:"route,omitempty"`
	Line     int    `json:"line"`
	Text     string `json:"text"`
}

// Report is the answer for a repository.
type Report struct {
	Rows []Row `json:"rows"`
	// Counts are the routes per state, one with several paths once;
	// OpenOnPurpose those of none_seen
	// that the code or the user opened.
	Counts        map[logincheck.State]int `json:"counts"`
	OpenOnPurpose int                      `json:"open_on_purpose"`
	// Causes are the reasons of not_known by the routes they cover.
	Causes []Cause `json:"causes"`
	// Assumptions are what checks rest on, by the routes they cover.
	Assumptions []Assumption `json:"assumptions"`
	// PathAssumptions are what the paths that are not complete rest on (NX-V4).
	PathAssumptions []Assumption `json:"path_assumptions,omitempty"`
	Unused          []Unused     `json:"unused"`
	Run             string       `json:"index_run"`
	// Extractor is the version that read the routes.
	Extractor string `json:"extractor"`
}

// Options choose what Read answers.
type Options struct {
	Access config.Access
	// Tables adds the tables written, which follows the stored calls.
	Tables bool
	// Front adds what stands in front of the routes, which follows the stored
	// calls back.
	Front bool
	// Across is the project the repository is read in.
	Across Across
}

// Read answers for every production route of the repository.
func Read(ctx context.Context, s Reader, repository string, opt Options) (Report, error) {
	out := Report{Rows: []Row{}, Counts: map[logincheck.State]int{}, Causes: []Cause{}, Assumptions: []Assumption{}, Unused: []Unused{}}
	var routes []contract.Node
	for _, kind := range Kinds {
		list, err := s.Nodes(ctx, repository, store.Query{Kind: kind})
		if err != nil {
			return out, fmt.Errorf("reading the routes: %w", err)
		}
		routes = append(routes, list...)
	}
	runs, err := s.Runs(ctx, repository)
	if err != nil {
		return out, fmt.Errorf("reading the index runs: %w", err)
	}
	if n := len(runs); n > 0 {
		out.Run, out.Extractor = runs[n-1].ID, runs[n-1].Header.Indexer.Version
	}
	settle := newSettler(ctx, s, opt.Across)
	for i := range routes {
		n := &routes[i]
		if scope, _ := n.Attributes["scope"].(string); scope == "test" {
			continue
		}
		rows, err := settle.rows(repository, n)
		if err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, rows...)
	}
	if err := standFor(ctx, s, repository, out.Rows, routes); err != nil {
		return out, err
	}
	if err := declare(ctx, s, repository, &out, opt.Access); err != nil {
		return out, err
	}
	if opt.Tables {
		if err := tables(ctx, s, repository, out.Rows); err != nil {
			return out, err
		}
	}
	if opt.Front {
		if err := settle.front(repository, out.Rows); err != nil {
			return out, err
		}
	}
	sort.SliceStable(out.Rows, func(i, j int) bool {
		a, b := &out.Rows[i], &out.Rows[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Method < b.Method
	})
	finish(&out)
	return out, nil
}

// One is the row of a single route node, declarations applied.
func One(ctx context.Context, s Reader, repository string, n contract.Node, opt Options) (Row, error) {
	settle := newSettler(ctx, s, opt.Across)
	row, err := settle.row(repository, &n)
	if err != nil {
		return row, err
	}
	rep := Report{Rows: []Row{row}, Counts: map[logincheck.State]int{}}
	if err := standFor(ctx, s, repository, rep.Rows, nil); err != nil {
		return row, err
	}
	if err := settle.declareWhole(ctx, repository, &rep, []contract.Node{n}, opt.Access); err != nil {
		return row, err
	}
	if opt.Tables {
		if err := tables(ctx, s, repository, rep.Rows); err != nil {
			return row, err
		}
	}
	if opt.Front {
		if err := settle.front(repository, rep.Rows); err != nil {
			return row, err
		}
	}
	finish(&rep)
	return rep.Rows[0], nil
}

func text(attrs map[string]any, key string) string {
	s, _ := attrs[key].(string)
	return s
}

// Kinds are the node kinds that have a login check.
var Kinds = []string{"route", "server_action", "rpc_procedure"}

// nouns are what the sentences call an entry point that is no HTTP route.
var nouns = map[string]string{"server_action": "action", "rpc_procedure": "procedure"}

// rows are the rows of a route or procedure: one for each path that leads to it
// outside tests, with the login check of that path (row LC-53).
func (t *settler) rows(repository string, n *contract.Node) ([]Row, error) {
	first, err := t.row(repository, n)
	if err != nil {
		return nil, err
	}
	var paths []servedPath
	switch n.Kind {
	case "route":
		paths = productionPaths(n)
	case "rpc_procedure":
		if first.PathKnown {
			for _, p := range texts(n.Attributes["paths"]) {
				paths = append(paths, servedPath{p, p})
			}
		}
	}
	slices.SortFunc(paths, func(a, b servedPath) int { return strings.Compare(a.stored, b.stored) })
	if paths = slices.Compact(paths); len(paths) < 2 {
		return []Row{first}, nil
	}
	own, err := logincheck.ByPath(n.Attributes)
	if err != nil {
		return nil, fmt.Errorf("route %s: %w", n.Identity, err)
	}
	var out []Row
	for _, p := range paths {
		row := first
		row.joined = first.State
		if attrs := own[p.stored]; attrs != nil {
			one := *n
			one.Attributes = maps.Clone(n.Attributes)
			one.Attributes[logincheck.AttributeKey] = attrs[logincheck.AttributeKey]
			a := t.settleAs(routeKey{repository, n.Identity + "\x00" + p.stored}, repository, &one)
			if t.err != nil {
				return nil, t.err
			}
			row = rowOf(a, n)
			row.joined = first.State
		}
		row.Path, row.PathKnown, row.Key = p.shown, true, n.Identity+" "+p.stored
		row.Checks = slices.Clone(row.Checks)
		out = append(out, row)
	}
	return out, nil
}

func texts(v any) []string {
	var out []string
	data, _ := json.Marshal(v)
	_ = json.Unmarshal(data, &out)
	return out
}

// row is the row of a route with its settled login check.
func (t *settler) row(repository string, n *contract.Node) (Row, error) {
	a, err := t.route(repository, n)
	if err != nil {
		return Row{}, err
	}
	return rowOf(a, n), nil
}

func rowOf(a *answered, n *contract.Node) Row {
	r, row := a.result, routeOf(n)
	if noun := nouns[n.Kind]; noun != "" {
		for i := range r.Reasons {
			r.Reasons[i].Text = strings.NewReplacer("this route", "this "+noun, "routes yet", noun+"s yet").Replace(r.Reasons[i].Text)
		}
	}
	row.State, row.Checks, row.Reasons, row.Reads, row.Off, row.Opened, row.Steps, row.Why, row.Asks = r.State, r.Checks, r.Reasons, r.Reads, r.Off, r.Opened, r.Steps, r.Why(), a.asked
	row.ChecksText = checksText(len(row.Checks), r.SeveralWays)
	if !r.SeveralWays {
		inOrder(row.Checks, row.Steps)
	}
	for i := range row.Checks {
		row.Checks[i].AlsoAsksFor = alsoAsksFor(row.Checks[i])
	}
	return row
}

// routeOf is what names a route.
func routeOf(n *contract.Node) Row {
	row := Row{ID: n.Identity, Kind: n.Kind, Method: text(n.Attributes, "method"), Framework: text(n.Attributes, "framework"), Handler: text(n.Attributes, "handler"), File: n.File}
	if row.Handler == "" {
		row.Handler = text(n.Attributes, "handler_expression")
	}
	if n.Span != nil {
		row.Line = n.Span.StartLine
	}
	switch n.Kind {
	case "server_action":
		row.Path, row.PathKnown = text(n.Attributes, "action"), true
		return row
	case "rpc_procedure":
		row.Method, row.Path = text(n.Attributes, "procedure_type"), text(n.Attributes, "path")
		row.PathKnown = text(n.Attributes, "status") == "rooted"
		return row
	}
	// net/http writes the method into the pattern: "GET /items".
	row.Path = strings.TrimPrefix(text(n.Attributes, "pattern"), row.Method+" ")
	// The first production path, as the API page shows it.
	if paths := productionPaths(n); len(paths) > 0 {
		row.Path, row.PathKnown = paths[0].shown, true
		return row
	}
	if shown := routes.ShownPrefixPath(routes.PrefixUnknownPaths(n.Attributes), "production"); shown != nil {
		row.listed = shown.Path
		for _, id := range shown.Assumptions {
			row.pathRests = append(row.pathRests, logincheck.Assumption{ID: id, Text: shown.AssumptionText(id)})
		}
	} else {
		row.listed = PartPath(row.Path)
	}
	return row
}

// Listed is the path as a table shows it: "…" stands for the part of it that the
// code doesn't show.
func (r Row) Listed() string { return cmp.Or(r.listed, r.Path) }

// PartPath is what the code writes of a path that isn't complete.
func PartPath(pattern string) string {
	if strings.HasPrefix(pattern, "/") {
		return "…" + pattern
	}
	return pattern
}

// servedPath is a full path of a route outside tests: as it is stored, and as the
// API page shows it, with the slash at the end when the route is served only so.
type servedPath struct{ stored, shown string }

// productionPaths are the full paths a route is served at outside tests: one
// whose prefix isn't known is none.
func productionPaths(n *contract.Node) []servedPath {
	data, _ := json.Marshal(n.Attributes["paths"])
	var paths []struct {
		Template      string `json:"template"`
		Scope         string `json:"scope"`
		Resolution    string `json:"resolution"`
		TrailingSlash bool   `json:"trailing_slash"`
	}
	var out []servedPath
	if json.Unmarshal(data, &paths) == nil {
		for _, p := range paths {
			if p.Scope == "test" || p.Resolution == "unresolved" {
				continue
			}
			served := servedPath{p.Template, p.Template}
			if p.TrailingSlash && p.Template != "/" {
				served.shown += "/"
			}
			// A path that is served in both forms is shown without the slash.
			if i := slices.IndexFunc(out, func(o servedPath) bool { return o.stored == p.Template }); i < 0 {
				out = append(out, served)
			} else if !p.TrailingSlash {
				out[i] = served
			}
		}
	}
	return out
}

// spelling finds a route by the name a declaration gives it: the method and the
// path as the API page shows them, or with the slash at the end left out or
// added when that leads to one route only.
type spelling struct{ routes map[string][]string }

// spellings reads the names of every route of the repository, each written by
// name: a page that shows one route must not take the entry of another.
func spellings(ctx context.Context, s Reader, repository string, name func(string) string) (spelling, error) {
	nodes, err := s.Nodes(ctx, repository, store.Query{Kind: "route"})
	if err != nil {
		return spelling{}, fmt.Errorf("reading the routes: %w", err)
	}
	out := spelling{map[string][]string{}}
	for i := range nodes {
		for _, p := range productionPaths(&nodes[i]) {
			key := name(text(nodes[i].Attributes, "method") + " " + p.shown)
			if !slices.Contains(out.routes[key], nodes[i].Identity) {
				out.routes[key] = append(out.routes[key], nodes[i].Identity)
			}
		}
	}
	return out, nil
}

// of is the name of the route that written means, written itself when there is
// none.
func (s spelling) of(written string) string {
	if len(s.routes[written]) > 0 {
		return written
	}
	other, slash := strings.CutSuffix(written, "/")
	if !slash {
		other += "/"
	}
	if len(s.routes[other]) == 1 {
		return other
	}
	return written
}

// Own is the row's key among all rows.
func (r Row) Own() string { return cmp.Or(r.Key, r.ID) }

// Name is the method and path a declaration names a route by.
func (r Row) Name() string { return r.Method + " " + r.Path }

// declare applies the user's declarations (LC-23, LC-24).
func declare(ctx context.Context, s Reader, repository string, out *Report, a config.Access) error {
	if err := declareTables(ctx, s, repository, out, a.Tables); err != nil {
		return err
	}
	if len(a.Checks) == 0 && len(a.Open) == 0 {
		return nil
	}
	type mark struct {
		config.AccessCheck
		node *contract.Node
		used bool
	}
	marks := map[string]*mark{}
	var ids []string
	var order []*mark
	for _, c := range a.Checks {
		m := &mark{AccessCheck: c}
		order = append(order, m)
		for _, kind := range []string{"function", "method"} {
			id, err := contract.Identity(kind, c.File, c.Function)
			if err != nil {
				continue
			}
			marks[id] = m
			ids = append(ids, id)
		}
	}
	nodes, err := s.NodesByIdentity(ctx, repository, ids)
	if err != nil {
		return fmt.Errorf("reading the marked functions: %w", err)
	}
	for i := range nodes {
		marks[nodes[i].Identity].node = &nodes[i]
	}
	open := map[string]*config.AccessOpen{}
	openUsed := map[string]bool{}
	var names spelling
	if len(a.Open) > 0 {
		if names, err = spellings(ctx, s, repository, func(name string) string { return name }); err != nil {
			return err
		}
	}
	for i := range a.Open {
		if name := names.of(a.Open[i].Route); open[name] == nil || name == a.Open[i].Route {
			open[name] = &a.Open[i]
		}
	}
	for i := range out.Rows {
		r := &out.Rows[i]
		for _, st := range r.Steps {
			m := marks[st.Function]
			if st.Function == "" || m == nil || m.node == nil {
				continue
			}
			m.used = true
			if r.State != logincheck.Seen && r.Declared == nil {
				r.State, r.Why = logincheck.Declared, ""
				r.Declared = &Declaration{Function: m.Function, File: st.File, Line: st.Line, Changed: m.Hash != "" && m.Hash != m.node.ContentHash}
			}
		}
		if o := open[r.Name()]; o != nil && r.Kind == "route" {
			openUsed[o.Route] = true
			r.OpenByYou = o
		}
	}
	for _, m := range order {
		switch {
		case m.node == nil:
			out.Unused = append(out.Unused, Unused{Function: m.Function, File: m.File, Line: m.Line, Text: fmt.Sprintf("%s no longer has a function %s.", m.File, m.Function)})
		case !m.used:
			out.Unused = append(out.Unused, Unused{Function: m.Function, File: m.File, Line: m.Line, Text: fmt.Sprintf("No route calls %s (%s).", m.Function, m.File)})
		}
	}
	for _, o := range a.Open {
		// Two entries may name one route, each in its own spelling.
		if by := open[names.of(o.Route)]; !openUsed[by.Route] {
			out.Unused = append(out.Unused, Unused{Route: o.Route, Line: o.Line, Text: fmt.Sprintf("The repository no longer has the route %s.", o.Route)})
		}
	}
	return nil
}

// declareWhole applies the declarations to rows that stand for a whole route, one
// per node. A route with several paths gets one only when it holds for each of
// them: a path that a person marked as open says nothing of the others.
func (t *settler) declareWhole(ctx context.Context, repository string, out *Report, nodes []contract.Node, a config.Access) error {
	if len(a.Checks) == 0 && len(a.Open) == 0 {
		return nil
	}
	each := Report{}
	from := make([]int, len(nodes))
	for i := range nodes {
		rows, err := t.rows(repository, &nodes[i])
		if err != nil {
			return err
		}
		from[i] = len(each.Rows)
		each.Rows = append(each.Rows, rows...)
	}
	if err := declare(ctx, t.s, repository, &each, a); err != nil {
		return err
	}
	for i := range nodes {
		end := len(each.Rows)
		if i+1 < len(nodes) {
			end = from[i+1]
		}
		paths, r := each.Rows[from[i]:end], &out.Rows[i]
		if !slices.ContainsFunc(paths, func(p Row) bool { return p.Declared == nil }) {
			r.State, r.Why, r.Declared = logincheck.Declared, "", paths[0].Declared
		}
		if !slices.ContainsFunc(paths, func(p Row) bool { return p.OpenByYou == nil }) {
			r.OpenByYou = paths[0].OpenByYou
		}
	}
	return nil
}

// EntryPoints are the rows by route, action or procedure: one with several
// paths has a row for each, and counts once.
func (r *Report) EntryPoints() [][]Row {
	at := map[string]int{}
	var out [][]Row
	for _, row := range r.Rows {
		i, ok := at[row.ID]
		if !ok {
			i = len(out)
			at[row.ID], out = i, append(out, nil)
		}
		out[i] = append(out[i], row)
	}
	return out
}

// StateOfAll is the state of a route with these rows, one for each path: that
// of every row, or what is known of the paths together.
func (r Row) StateOfAll(paths []Row) logincheck.State {
	if r.joined != "" && slices.ContainsFunc(paths, func(p Row) bool { return p.State != r.State }) {
		return r.joined
	}
	return r.State
}

func finish(out *Report) {
	causes := map[logincheck.Reason]int{}
	rests, paths := map[logincheck.Assumption]int{}, map[logincheck.Assumption]int{}
	for _, paths := range out.EntryPoints() {
		state := paths[0].StateOfAll(paths)
		out.Counts[state]++
		if state == logincheck.NoneSeen && !slices.ContainsFunc(paths, func(r Row) bool { return r.Opened == nil && r.OpenByYou == nil }) {
			out.OpenOnPurpose++
		}
	}
	for i := range out.Rows {
		r := &out.Rows[i]
		r.ReasonCount = len(r.Reasons)
		if r.State == logincheck.NotKnown {
			seen := map[logincheck.Reason]bool{}
			for _, c := range r.Reasons {
				if !seen[c] {
					seen[c] = true
					causes[c]++
				}
			}
		}
		r.AssumptionIDs, r.ReasonIDs = []string{}, []string{}
		for _, c := range r.Checks {
			for _, a := range c.Assumptions {
				if id := assumptionID(a); !slices.Contains(r.AssumptionIDs, id) {
					r.AssumptionIDs = append(r.AssumptionIDs, id)
					rests[a]++
				}
			}
		}
		r.PathAssumptionIDs = nil
		for _, a := range r.pathRests {
			r.PathAssumptionIDs = append(r.PathAssumptionIDs, assumptionID(a))
			paths[a]++
		}
		if r.Checks == nil {
			r.Checks = []logincheck.Check{}
		}
		if r.Reasons == nil {
			r.Reasons = []logincheck.Reason{}
		}
		if r.Reads == nil {
			r.Reads = []logincheck.Step{}
		}
		if r.Off == nil {
			r.Off = []logincheck.Switched{}
		}
		if r.Steps == nil {
			r.Steps = []logincheck.Step{}
		}
		if r.Tables == nil {
			r.Tables = []Table{}
		}
		if r.TablesByCheck == nil {
			r.TablesByCheck = []Table{}
		}
	}
	for c, n := range causes {
		out.Causes = append(out.Causes, Cause{ID: ReasonID(c), Reason: c, Routes: n})
	}
	counted := func(rests map[logincheck.Assumption]int, list []Assumption) []Assumption {
		for a, n := range rests {
			list = append(list, Assumption{ID: assumptionID(a), Row: a.ID, Text: a.Text, Routes: n})
		}
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.Routes != b.Routes {
				return a.Routes > b.Routes
			}
			return a.Text+a.Row < b.Text+b.Row
		})
		return list
	}
	out.Assumptions, out.PathAssumptions = counted(rests, out.Assumptions), counted(paths, nil)
	sort.Slice(out.Causes, func(i, j int) bool {
		a, b := out.Causes[i], out.Causes[j]
		if a.Routes != b.Routes {
			return a.Routes > b.Routes
		}
		if a.Reason.Text != b.Reason.Text {
			return a.Reason.Text < b.Reason.Text
		}
		return a.ID < b.ID
	})
	// What says that it checks who asks comes first and what does other work
	// last (Rank). Else a step that was seen to refuse comes first, then what may refuse the
	// request. Of two such steps the later one stands closer to the route's
	// work; of code that was not read, the one that keeps most routes from being
	// known: one mark or one more thing read changes most.
	for i := range out.Rows {
		r := &out.Rows[i]
		if r.State == logincheck.NotKnown {
			at := map[logincheck.Reason]int{}
			for j, c := range r.Reasons {
				at[c] = j
			}
			r.Reasons = slices.Clone(r.Reasons)
			sort.SliceStable(r.Reasons, func(a, b int) bool {
				x, y := r.Reasons[a], r.Reasons[b]
				if p, q := x.Rank(), y.Rank(); p != q {
					return p < q
				}
				m, n := x.Cause.Open(), y.Cause.Open()
				switch {
				case m != n:
					return m < n
				case m <= 1:
					return at[x] > at[y]
				}
				return causes[x] > causes[y]
			})
			if len(r.Reasons) > 0 {
				r.Why = r.Reasons[0].Text
			}
		}
		if len(r.Reasons) > MaxReasons {
			r.Reasons = r.Reasons[:MaxReasons]
		}
		if r.State == logincheck.NotKnown {
			for _, c := range r.Reasons {
				r.ReasonIDs = append(r.ReasonIDs, ReasonID(c))
			}
		}
	}
}

// scriptClass reports a class of a TypeScript or JavaScript file.
func scriptClass(identity string) bool {
	kind, file, _, err := contract.ParseIdentity(identity)
	return err == nil && kind == "class" && !strings.HasSuffix(file, ".py")
}

// tables follows the stored calls from each handler to the tables it can
// write (LC-25).
func tables(ctx context.Context, s Reader, repository string, rows []Row) error {
	calls := map[string][]string{}
	writes := map[string][]contract.Edge{}
	known := map[string]bool{}
	// unread are the classes with calls of their own.
	unread := map[string]bool{}
	frontier := []string{}
	add := func(id string) {
		if id != "" && !known[id] {
			known[id] = true
			frontier = append(frontier, id)
		}
	}
	for i := range rows {
		add(rows[i].Handler)
		if rows[i].Handler == "" && rows[i].Kind != "route" {
			// Its own function has no node: its calls stand on it.
			add(rows[i].ID)
		}
		for _, c := range rows[i].Checks {
			add(c.Function)
		}
	}
	for depth := 0; depth <= callDepth && len(frontier) > 0; depth++ {
		now := frontier
		frontier = nil
		edges, err := s.Edges(ctx, repository, now, []string{"calls", "contains", "writes_table"}, store.Outgoing)
		if err != nil {
			return fmt.Errorf("reading the calls of the handlers: %w", err)
		}
		for _, e := range edges {
			if e.Kind == "writes_table" {
				writes[e.Source] = append(writes[e.Source], e)
				continue
			}
			if !traverse.FromCreated(e.Source, e) && (e.Kind == "calls" || scriptClass(e.Source)) {
				// `new X()` runs the constructor; what other methods write
				// is not what the route can write, and what the fields and
				// static blocks call is not read (row WK-1 of
				// docs/lang/callers.md).
				if e.Kind == "calls" {
					unread[e.Source] = true
				}
				continue
			}
			calls[e.Source] = append(calls[e.Source], e.Target)
			add(e.Target)
		}
	}
	// What the last level calls was not followed.
	cut := map[string]bool{}
	for _, id := range frontier {
		cut[id] = true
	}
	ids := make([]string, 0, len(known))
	targets := map[string]bool{}
	for id := range known {
		ids = append(ids, id)
	}
	for _, list := range writes {
		for _, e := range list {
			targets[e.Target] = true
		}
	}
	for id := range targets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	nodes, err := s.NodesByIdentity(ctx, repository, ids)
	if err != nil {
		return fmt.Errorf("reading the called functions: %w", err)
	}
	byID := map[string]*contract.Node{}
	for i := range nodes {
		byID[nodes[i].Identity] = &nodes[i]
	}
	databases, err := readDatabases(ctx, s, repository)
	if err != nil {
		return err
	}
	reach := func(start string, skip map[string]bool) (map[string]bool, bool) {
		seen, whole := map[string]bool{}, true
		level := []string{start}
		for depth := 0; depth <= callDepth && len(level) > 0; depth++ {
			var next []string
			for _, id := range level {
				if seen[id] || skip[id] {
					continue
				}
				seen[id] = true
				if unread[id] {
					whole = false
				}
				if n := byID[id]; n != nil {
					if n.Kind == "class" && n.Attributes[facts.ParentConstructor] != nil {
						// The parent's constructor runs too, and no call
						// of it is stored.
						whole = false
					}
					if _, unknown := n.Attributes["table_access_unknown"]; unknown {
						whole = false
					}
				}
				next = append(next, calls[id]...)
			}
			level = next
		}
		for _, id := range level {
			if !seen[id] && !skip[id] {
				whole = false
			}
		}
		return seen, whole
	}
	list := func(from map[string]bool) []Table {
		found := map[string]*Table{}
		var sources []string
		for id := range from {
			sources = append(sources, id)
		}
		sort.Strings(sources)
		for _, id := range sources {
			for _, e := range writes[id] {
				name := e.Target
				if n := byID[e.Target]; n != nil {
					name = n.Name
				}
				t := found[name]
				if t == nil {
					t = &Table{Name: name, Operations: []string{}}
					if len(e.Evidence) > 0 {
						t.File, t.Line = e.Evidence[0].File, e.Evidence[0].Span.StartLine
					}
					found[name] = t
				}
				for _, op := range operations(byID[id], e.Target) {
					if !slices.Contains(t.Operations, op) {
						t.Operations = append(t.Operations, op)
						sort.Strings(t.Operations)
					}
				}
			}
		}
		out := []Table{}
		for _, t := range found {
			out = append(out, *t)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		return out
	}
	for i := range rows {
		r := &rows[i]
		start, inline := r.Handler, r.Handler == "" && r.Kind != "route"
		if inline {
			start = r.ID
		}
		at := r.File
		if byID[start] != nil {
			at = byID[start].File
		}
		r.TablesUnread = databases.unread(at)
		if byID[start] == nil {
			// The handler's code has no node: what it writes is not read.
			continue
		}
		checks := map[string]bool{}
		for _, c := range r.Checks {
			if c.Function != "" && c.Function != r.Handler {
				checks[c.Function] = true
			}
		}
		own, whole := reach(start, checks)
		// What the code of a function without a node writes itself is not read.
		r.Tables, r.TablesComplete = list(own), whole && !inline && r.TablesUnread == ""
		by := map[string]bool{}
		for id := range checks {
			seen, _ := reach(id, nil)
			for f := range seen {
				if !own[f] {
					by[f] = true
				}
			}
		}
		r.TablesByCheck = list(by)
	}
	return nil
}

// operations are the operations a function's table_access entry holds for a
// table it writes.
func operations(n *contract.Node, table string) []string {
	if n == nil {
		return nil
	}
	data, _ := json.Marshal(n.Attributes["table_access"])
	var list []struct {
		Kind       string   `json:"kind"`
		Target     string   `json:"target"`
		Operations []string `json:"operations"`
	}
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	var out []string
	for _, a := range list {
		if a.Kind == "writes_table" && a.Target == table {
			out = append(out, a.Operations...)
		}
	}
	return out
}

// Filter keeps the rows of the given states; open leaves out those opened
// on purpose when it is false, and behind keeps those that only routes with a
// login check call.
func (r *Report) Filter(states []logincheck.State, open, behind bool) {
	kept := []Row{}
	for _, row := range r.Rows {
		if len(states) > 0 && !slices.Contains(states, row.State) {
			continue
		}
		if !open && row.State == logincheck.NoneSeen && (row.Opened != nil || row.OpenByYou != nil) {
			continue
		}
		if behind && !row.OnlyBehindChecks() {
			continue
		}
		kept = append(kept, row)
	}
	r.Rows = kept
}

// StateWords are the states as the export writes them.
var StateWords = map[logincheck.State]string{logincheck.Seen: "seen", logincheck.Declared: "declared", logincheck.NoneSeen: "none seen", logincheck.NotKnown: "not known"}

// ParseState reads a state as the filter or the command line writes it.
func ParseState(s string) (logincheck.State, bool) {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), "-", "_"), " ", "_")
	for _, st := range logincheck.States {
		if string(st) == s {
			return st, true
		}
	}
	return "", false
}

// Columns are the export's columns.
var Columns = []string{"method", "path", "login_check", "check_name", "check_place", "check_line", "answers", "further_checks", "opened_at", "tables_written", "tables_written_by_check", "tables_read_complete", "reasons", "handler", "file", "line", "index_run", "extractor", "assumptions", "reason_ids", "asks", "in_front", "published_port", "kind", "tables_unread", "check_stands_for"}

func places(p logincheck.Place) string {
	switch p {
	case logincheck.PlaceHandler:
		return "in the handler"
	case logincheck.PlaceRules:
		return "security configuration"
	case logincheck.PlaceFile:
		return "middleware file"
	case logincheck.PlaceSpec:
		return "API description"
	}
	return string(p)
}

// record is one row of the export, in the order of Columns. An assumption is
// written out with its number of routes in the first row that names it; the
// rows after it give its id.
func (r Report) record(row Row, stated map[string]bool) []string {
	var rests []string
	for _, id := range row.AssumptionIDs {
		i := slices.IndexFunc(r.Assumptions, func(a Assumption) bool { return a.ID == id })
		if i >= 0 && !stated[id] {
			stated[id] = true
			rests = append(rests, id+": "+r.Assumptions[i].Sentence())
			continue
		}
		rests = append(rests, id)
	}
	for _, id := range row.PathAssumptionIDs {
		if i := slices.IndexFunc(r.PathAssumptions, func(a Assumption) bool { return a.ID == id }); i >= 0 && !stated[id] {
			stated[id] = true
			rests = append(rests, id+": "+r.PathAssumptions[i].PathSentence())
			continue
		}
		rests = append(rests, id)
	}
	var names, at, lines, answers, opened, reasons []string
	further, stands := FurtherTexts(row.Checks), StandTexts(row.Checks)
	for _, c := range row.Checks {
		names, at, lines = append(names, c.Name), append(at, places(c.Place)), append(lines, logincheck.Where(c.File, c.Line))
		answers = append(answers, c.Answers...)
	}
	if d := row.Declared; d != nil {
		names, at, lines = []string{d.Function}, []string{"declared by you"}, []string{logincheck.Where(d.File, d.Line)}
	}
	if o := row.Opened; o != nil {
		opened = append(opened, logincheck.Where(o.File, o.Line))
	}
	if row.OpenByYou != nil {
		opened = append(opened, "declared by you")
	}
	for _, c := range row.Reasons {
		reasons = append(reasons, c.Text)
	}
	if n := row.ReasonCount - len(row.Reasons); n > 0 {
		reasons = append(reasons, fmt.Sprintf("%d more", n))
	}
	var asks, front []string
	port := ""
	for _, a := range row.Asks {
		asks = append(asks, a.Text)
	}
	if f := row.Front; f != nil {
		front = f.Text
		if f.Port != nil {
			// The last sentence is the port's.
			front, port = f.Text[:len(f.Text)-1], f.Text[len(f.Text)-1]
		}
	}
	written := func(list []Table) string {
		var out []string
		for _, t := range list {
			if len(t.Operations) == 0 {
				out = append(out, t.Name)
				continue
			}
			out = append(out, t.Name+" ("+strings.Join(t.Operations, ", ")+")")
		}
		return strings.Join(out, "; ")
	}
	join := func(list []string) string { return strings.Join(slices.Compact(list), "; ") }
	// One value per check, in the order they run, so that the columns match.
	each := func(list []string) string { return strings.Join(list, "; ") }
	return []string{row.Method, row.Listed(), StateWords[row.State], each(names), each(at), each(lines), join(answers), join(further), join(opened), written(row.Tables), written(row.TablesByCheck),
		strconv.FormatBool(row.TablesComplete), join(reasons), row.Handler, row.File, strconv.Itoa(row.Line), r.Run, r.Extractor, join(rests), join(row.ReasonIDs), join(asks), join(front), port, row.Kind, row.TablesUnread, each(stands)}
}

// FurtherTexts are what the checks ask beyond a login, each with its place. A
// check whose own call asks for more is not written a second time.
func FurtherTexts(checks []logincheck.Check) []string {
	var out []string
	for _, c := range checks {
		for _, f := range c.Further {
			what := f.Text
			if repeats(c, f) && c.AlsoAsksFor != "" {
				what = "also asks for " + c.AlsoAsksFor
			}
			out = append(out, fmt.Sprintf("%s (%s)", what, logincheck.Where(f.File, f.Line)))
		}
	}
	return out
}

// StandTexts say for which routes each of several checks stands, one text per
// check; none for one check, and none when that is known of no check.
func StandTexts(checks []logincheck.Check) []string {
	var out []string
	known := false
	for _, c := range checks {
		text := c.StandsFor
		known = known || text != ""
		if text == "" {
			text = "not known"
			if c.Place == logincheck.PlaceHandler {
				text = "in the handler"
			}
		}
		out = append(out, text)
	}
	if len(checks) < 2 || !known {
		return nil
	}
	return out
}

// WriteCSV writes the rows as every CSV file of Graphvein is written: a value
// that a spreadsheet would run as a formula gets a leading apostrophe.
func (r Report) WriteCSV(w io.Writer) error {
	sheet := export.Sheet{Key: "routes"}
	for _, c := range Columns {
		sheet.Columns = append(sheet.Columns, export.Column{Key: c})
	}
	stated := map[string]bool{}
	for _, row := range r.Rows {
		cells := make([]any, len(Columns))
		for i, v := range r.record(row, stated) {
			cells[i] = v
		}
		sheet.Rows = append(sheet.Rows, cells)
	}
	data, err := sheet.WriteCSV()
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("writing the rows: %w", err)
	}
	return nil
}

// WriteJSON writes the export's columns as a list of objects.
func (r Report) WriteJSON(w io.Writer) error {
	out := make([]map[string]string, 0, len(r.Rows))
	stated := map[string]bool{}
	for _, row := range r.Rows {
		m := map[string]string{}
		for i, v := range r.record(row, stated) {
			m[Columns[i]] = v
		}
		out = append(out, m)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("writing the rows: %w", err)
	}
	return nil
}

// Brief is a route's login check for a list: its state and the check or the
// user's mark that decides it.
type Brief struct {
	State logincheck.State `json:"state"`
	// Name is the check, or the function the user marked; "" otherwise.
	Name string `json:"name,omitempty"`
	// OpenOnPurpose: the code or the user opened a route without a check.
	OpenOnPurpose bool `json:"open_on_purpose,omitempty"`
	// Why is the short reason of none_seen and not_known.
	Why string `json:"why,omitempty"`
	// AssumptionIDs and ReasonID, the reason Why gives, refer to the texts
	// the answer states once (Stated).
	AssumptionIDs []string `json:"assumption_ids,omitempty"`
	ReasonID      string   `json:"reason_id,omitempty"`
	// Front is Front.Line; OnlyBehindChecks Front.OnlyChecked of a route
	// without a login check.
	Front            string `json:"front,omitempty"`
	OnlyBehindChecks bool   `json:"only_behind_checks,omitempty"`
}

// OnlyBehindChecks reports a route without a login check whose every caller
// that was found has one (Front.OnlyChecked).
func (r Row) OnlyBehindChecks() bool {
	return r.State == logincheck.NoneSeen && r.Front != nil && r.Front.OnlyChecked
}

// Brief shortens a row.
func (r Row) Brief() Brief {
	b := Brief{State: r.State, Why: r.Why, OpenOnPurpose: r.State == logincheck.NoneSeen && (r.Opened != nil || r.OpenByYou != nil), AssumptionIDs: r.AssumptionIDs}
	if len(r.ReasonIDs) > 0 {
		b.ReasonID = r.ReasonIDs[0]
	}
	if r.Front != nil {
		b.Front, b.OnlyBehindChecks = r.Front.Line, r.OnlyBehindChecks()
	}
	switch {
	case len(r.Checks) > 0:
		b.Name = r.Checks[0].Name
	case r.Declared != nil:
		b.Name = r.Declared.Function
	}
	return b
}

// Of answers for the given route nodes, tests included, with the texts their
// rows refer to.
func Of(ctx context.Context, s Reader, repository string, nodes []contract.Node, opt Options) (map[string]Row, Stated, error) {
	rep := Report{Counts: map[logincheck.State]int{}}
	settle := newSettler(ctx, s, opt.Across)
	for i := range nodes {
		row, err := settle.row(repository, &nodes[i])
		if err != nil {
			return nil, Stated{}, err
		}
		rep.Rows = append(rep.Rows, row)
	}
	if err := settle.declareWhole(ctx, repository, &rep, nodes, opt.Access); err != nil {
		return nil, Stated{}, err
	}
	if opt.Front {
		if err := settle.front(repository, rep.Rows); err != nil {
			return nil, Stated{}, err
		}
	}
	finish(&rep)
	out := map[string]Row{}
	for _, r := range rep.Rows {
		out[r.ID] = r
	}
	return out, Stated{Assumptions: rep.Assumptions, Reasons: rep.Causes}, nil
}
