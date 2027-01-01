package server

import (
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/frameworkname"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// This file makes the sheets of the routes: their login checks (rows XL-10 and
// XL-11 of docs/contract/claims/export.md) and their callers (XL-12).

// Words of the login checks in a file. Its reader made no declaration, so the
// state "declared by you" of the views is another word here.
var loginWords = map[logincheck.State]string{logincheck.Seen: "seen", logincheck.NoneSeen: "none seen", logincheck.NotKnown: "not known", logincheck.Declared: "stated by a person"}

// loginApplies is what stands there for an entry that no login check is read
// for.
const (
	noLoginTests   = "not read for tests"
	noLoginCommand = "not read for desktop commands"
)

var routeKinds = map[string]string{"route": "HTTP route", "server_action": "server action", rpc.KindProcedure: "procedure", "ipc_command": "desktop command"}

var loginPlaces = map[logincheck.Place]string{
	logincheck.PlaceHandler: "in the handler", logincheck.PlaceRules: "in the security configuration", logincheck.PlaceFile: "in a middleware file", logincheck.PlaceSpec: "in the API description",
}

// loginValues explains the states that the sheet's rows have.
func (b *bookBuilder) loginValues(sheet string) {
	for _, v := range []struct{ state, text string }{
		{loginWords[logincheck.Seen], "The code asks for a login before it answers. The columns “Check” and “Check at” name the function and its place."},
		{loginWords[logincheck.NoneSeen], "Graphvein read the code that runs for this entry and saw no login check in it."},
		{loginWords[logincheck.NotKnown], "Graphvein could not read a part that may ask for a login. The column “Why” names it."},
		{loginWords[logincheck.Declared], "The code does not show a check that Graphvein recognises. A person stated in the project's settings (graphvein.yaml) that the function in the column “Check” is one."},
	} {
		b.value(b.uses(sheet, "login_check", v.state), "Login check: "+v.state, v.text)
	}
	b.value(b.uses(sheet, "all_writes_read", "no"), "All writes read: no", "The code behind the entry may write to more tables than the row names.")
	b.value(b.uses(sheet, "all_writes_read", writesNotKnown), "All writes read: not known", "Graphvein can't tell which tables this code writes to. An entry without a table can still write to one.")
}

const writesNotKnown = "not known"

const noOpenProof = "“None seen” is no proof that a route is open. A check can stand where Graphvein does not look, for example in a gateway in front of the program."

func (b *bookBuilder) readAccess() (access.Report, error) {
	cfg, err := b.h.opt.loadConfig()
	if err != nil {
		cfg = config.Config{}
		b.notRead = append(b.notRead, aboutRow{"What was not read", "graphvein.yaml", "The project's settings could not be read, so what a person stated there about login checks is not in this file.", nil})
	}
	opt, err := b.h.opt.accessOptions(b.ctx, cfg.Access)
	if err != nil {
		return access.Report{}, err
	}
	opt.Tables, opt.Front = true, true
	return access.Read(b.ctx, b.rd.s, b.h.opt.Repository, opt)
}

// loginColumns are the columns of an entry point and its login check.
var loginColumns = []export.Column{
	{Key: "kind", Title: "Kind"},
	{Key: "method", Title: "Method"},
	{Key: "path", Title: "Path", Exact: true},
	{Key: "login_check", Title: "Login check"},
	{Key: "check_name", Title: "Check", Exact: true},
	{Key: "check_at", Title: "Check at", Exact: true},
	{Key: "check_runs", Title: "Check runs"},
	{Key: "check_stands_for", Title: "Check stands for", Exact: true, Wrap: true, Optional: true},
	{Key: "answers", Title: "Answer without a login"},
	{Key: "why", Title: "Why", Wrap: true},
	{Key: "further_checks", Title: "Further checks", Exact: true, Wrap: true},
	{Key: "open_on_purpose", Title: "Open on purpose", Optional: true},
	{Key: "in_front", Title: "What stands in front", Exact: true, Wrap: true, Optional: true},
	{Key: "asks", Title: "Asks another service", Exact: true, Wrap: true, Optional: true},
	{Key: "tables_written", Title: "Writes to tables", Exact: true, Wrap: true},
	{Key: "tables_written_by_check", Title: "Tables the check writes to", Exact: true, Wrap: true, Optional: true},
	{Key: "all_writes_read", Title: "All writes read"},
	{Key: "handler", Title: "Handler", Exact: true},
	{Key: "handler_at", Title: "Handler at", Exact: true},
	{Key: "framework", Title: "Framework"},
	{Key: "service", Title: "Service", Optional: true},
	{Key: "file", Title: "Registered in file", Exact: true},
	{Key: "line", Title: "Line", Number: true},
	{Key: "assumptions", Title: "Rests on assumption"},
}

func lines(list []string) string { return strings.Join(slices.Compact(list), "; ") }

// lineCell is a line, or an empty cell where none is known.
func lineCell(n int) any {
	if n < 1 {
		return nil
	}
	return n
}

// nameAt is the name of a node in the code and the place where it is declared.
func nameAt(id string, nodes map[string]contract.Node) (string, string) {
	if n, ok := nodes[id]; ok {
		name := n.QualifiedName
		if name == "" {
			name = n.Name
		}
		at := n.File
		if n.Span != nil {
			at = logincheck.Where(n.File, n.Span.StartLine)
		}
		return name, at
	}
	if _, file, name, err := contract.ParseIdentity(id); err == nil {
		return name, file
	}
	return id, ""
}

// loginCells are the cells of loginColumns. pathRests are the texts that the path
// rests on for an entry that the login checks leave out.
func (b *bookBuilder) loginCells(rep *access.Report, r access.Row, state, service string, nodes map[string]contract.Node, pathRests ...string) []any {
	var names, at, runs, answers, open, why []string
	for _, c := range r.Checks {
		names, at = append(names, c.Name), append(at, logincheck.Where(c.File, c.Line))
		place := loginPlaces[c.Place]
		if place == "" {
			place = "before the handler"
		}
		if !slices.Contains(runs, place) {
			runs = append(runs, place)
		}
		for _, a := range c.Answers {
			if !slices.Contains(answers, a) {
				answers = append(answers, a)
			}
		}
	}
	if d := r.Declared; d != nil {
		names, at, runs = []string{d.Function}, []string{logincheck.Where(d.File, d.Line)}, nil
		if d.Changed {
			why = append(why, "The function's code changed since a person stated this.")
		}
	}
	if o := r.Opened; o != nil {
		open = append(open, "the code says so at "+logincheck.Where(o.File, o.Line))
	}
	if r.OpenByYou != nil {
		open = append(open, "stated by a person in graphvein.yaml")
	}
	// Beside a check that was seen, the parts that were not read change nothing.
	if r.State == logincheck.NotKnown {
		for _, c := range r.Reasons {
			why = append(why, c.Text)
		}
		if n := r.ReasonCount - len(r.Reasons); n > 0 {
			why = append(why, countOf(n, "more reason", "more reasons")+" not listed here.")
		}
	}
	var front, asks, rests []string
	if r.Front != nil {
		front = r.Front.Text
	}
	for _, a := range r.Asks {
		asks = append(asks, a.Text)
	}
	for _, id := range r.AssumptionIDs {
		if i := slices.IndexFunc(rep.Assumptions, func(a access.Assumption) bool { return a.ID == id }); i >= 0 {
			rests = append(rests, "The login check works only if "+rep.Assumptions[i].Text)
		}
	}
	for _, id := range r.PathAssumptionIDs {
		if i := slices.IndexFunc(rep.PathAssumptions, func(a access.Assumption) bool { return a.ID == id }); i >= 0 {
			rests = append(rests, "The path rests on an assumption: "+rep.PathAssumptions[i].Text)
		}
	}
	for _, text := range pathRests {
		rests = append(rests, "The path rests on an assumption: "+text)
	}
	written := func(list []access.Table) string {
		var out []string
		for _, t := range list {
			name := t.Name
			if len(t.Operations) > 0 {
				name += " (" + strings.Join(t.Operations, ", ") + ")"
			}
			out = append(out, name)
		}
		return strings.Join(out, "; ")
	}
	handler, handlerAt := nameAt(r.Handler, nodes)
	writes := export.Text(r.TablesComplete)
	if r.TablesUnread != "" {
		writes = writesNotKnown
	}
	return []any{routeKinds[r.Kind], r.Method, r.Listed(), state, strings.Join(names, "; "), strings.Join(at, "; "), lines(runs), strings.Join(access.StandTexts(r.Checks), "; "), lines(answers), strings.Join(why, "\n"), lines(access.FurtherTexts(r.Checks)), lines(open), strings.Join(front, "\n"), strings.Join(asks, "\n"),
		written(r.Tables), written(r.TablesByCheck), writes, handler, handlerAt, frameworkname.Of(r.Framework), service, r.File, lineCell(r.Line), b.assumed.of(rests)}
}

func (b *bookBuilder) handlers(rep access.Report) (map[string]contract.Node, error) {
	var ids []string
	for _, r := range rep.Rows {
		if r.Handler != "" {
			ids = append(ids, r.Handler)
		}
	}
	return b.rd.byIdentity(distinct(ids))
}

// loginSheet is the sheet of the login checks in the security workbook.
func (b *bookBuilder) loginSheet() error {
	keep := b.keep("login_checks")
	if keep == nil {
		return nil
	}
	rep, err := b.readAccess()
	if err != nil {
		return err
	}
	nodes, err := b.handlers(rep)
	if err != nil {
		return err
	}
	s := export.Sheet{Key: "login_checks", Title: "Login checks", Columns: loginColumns}
	for _, r := range rep.Rows {
		if !keep(r.Own()) && !keep(r.ID) {
			continue
		}
		s.Rows = append(s.Rows, b.loginCells(&rep, r, loginWords[r.State], "", nodes))
	}
	b.add(s, "The routes of the project outside tests, each with the login check that Graphvein saw for it and the tables it writes to.")
	b.loginValues(s.Key)
	return nil
}

// listedPath is a route's path as the views show it: the path as served, or the
// known part of it after "…".
func listedPath(path *string, prefix *routePrefixView, pattern *string, method string) string {
	switch {
	case path != nil && *path != "":
		return *path
	case prefix != nil:
		return prefix.Path
	case pattern != nil:
		// net/http writes the method into the pattern.
		return access.PartPath(strings.TrimPrefix(*pattern, method+" "))
	}
	return ""
}

// callable is an endpoint as the routes workbook lists it.
type callable struct {
	access.Row
	state, service string
	callers        int
	uncalled       *uncalled.Brief
	transport      transport
	// paths are all paths of the route, for the sheet of its callers.
	paths string
	// pathRests are what the path of a test's route rests on.
	pathRests []string
}

// verdictWords say in a cell why no caller stands there; the texts of the
// views name counts of the whole list.
var verdictWords = map[string]string{
	uncalled.PossibleCallers: "none found; calls that could not be followed may reach it",
	uncalled.ClientsNotRead:  "none found; the project has client code that Graphvein does not read",
	uncalled.AddressNotKnown: "none found; the address of some calls is not known",
	uncalled.NotChecked:      "none found; whether one was missed is not known",
	uncalled.NoCaller:        "none found in the calls that Graphvein reads",
	uncalled.OtherRoot:       "called from another part of the project only",
}

func (b *bookBuilder) routes() error {
	keep := b.keep("routes")
	if keep == nil {
		return badRequest("rows must name the sheet routes")
	}
	rep, err := b.readAccess()
	if err != nil {
		return err
	}
	list, err := view[endpointsResponse](b, computeEndpoints, url.Values{"scope": {b.scope()}})
	if err != nil {
		return err
	}
	// A route with several paths has a row for each of them, which may differ in
	// its login check.
	read := map[string][]access.Row{}
	for _, r := range rep.Rows {
		read[r.ID] = append(read[r.ID], r)
	}
	services := map[string]string{}
	for _, s := range list.Services {
		services[s.Key] = s.Name
	}
	var all []callable
	others := 0
	for _, t := range list.Transports {
		if t.EndpointCount == nil {
			continue
		}
		if !t.CallsModelled {
			others += *t.EndpointCount
			continue
		}
		kind := transports[slices.IndexFunc(transports, func(x transport) bool { return x.Name == t.Transport })]
		put := func(id, method, path string, handler, framework *string, file string, line *int, callers int, service string, scope any, note *uncalled.Brief, pathRests ...string) {
			c := callable{Row: access.Row{ID: id, Kind: kind.EndpointKind, Method: method, Path: path, File: file}, callers: callers, service: services[service], uncalled: note, transport: kind}
			if handler != nil {
				c.Handler = *handler
			}
			if framework != nil {
				c.Framework = *framework
			}
			if line != nil {
				c.Line = *line
			}
			for _, r := range read[id] {
				c.Row, c.state = r, loginWords[r.State]
				if r.Path == "" {
					c.Path = path
				}
				all = append(all, c)
			}
			if len(read[id]) > 0 {
				return
			}
			c.pathRests = pathRests
			if c.state = noLoginTests; kind.Name == tauriTransport.Name && scope != "test" {
				c.state = noLoginCommand
			}
			all = append(all, c)
		}
		text := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		switch rows := t.Endpoints.(type) {
		case []routeRow:
			for _, r := range rows {
				path := listedPath(r.Path, r.PrefixUnknown, r.Pattern, text(r.Method))
				var rests []string
				if r.PrefixUnknown != nil {
					for _, id := range r.PrefixUnknown.Assumptions {
						if i := slices.IndexFunc(t.PathAssumptions, func(a assumptionDoc) bool { return a.ID == id }); i >= 0 {
							rests = append(rests, t.PathAssumptions[i].Text)
						}
					}
				}
				n := r.CallerCount
				if r.ProjectCallerCount != nil {
					n += *r.ProjectCallerCount
				}
				put(r.ID, text(r.Method), path, nil, r.Framework, r.File, r.Line, n, r.Service, r.Scope, r.Uncalled, rests...)
			}
		case []actionRow:
			for _, r := range rows {
				put(r.ID, "", r.Name, r.Handler, r.Framework, r.File, r.Line, r.CallerCount, r.Service, r.Scope, nil)
			}
		case []procedureRow:
			for _, r := range rows {
				path := r.Name
				if r.Path != nil {
					path = *r.Path
				}
				put(r.ID, text(r.ProcedureType), path, r.Handler, r.Framework, r.File, r.Line, r.CallerCount, r.Service, r.Scope, nil)
			}
		case []commandRow:
			for _, r := range rows {
				path := r.Name
				if r.Command != nil {
					path = *r.Command
				}
				put(r.ID, "", path, r.Handler, r.Framework, r.File, r.Line, r.CallerCount, r.Service, r.Scope, nil)
			}
		}
	}
	shown := all[:0:0]
	for _, c := range all {
		if keep(c.ID) || keep(c.Own()) {
			shown = append(shown, c)
		}
	}
	var handlers []string
	for _, c := range shown {
		if c.Handler != "" {
			handlers = append(handlers, c.Handler)
		}
	}
	nodes, err := b.rd.byIdentity(distinct(handlers))
	if err != nil {
		return err
	}
	// The callers stand after the login check, before what is behind the route.
	at := slices.IndexFunc(loginColumns, func(c export.Column) bool { return c.Key == "tables_written" })
	s := export.Sheet{Key: "routes", Title: "Routes", Columns: slices.Insert(slices.Clone(loginColumns), at,
		export.Column{Key: "callers", Title: "Callers", Number: true}, export.Column{Key: "caller_note", Title: "Why no caller is listed", Optional: true})}
	for _, c := range shown {
		note := ""
		if c.uncalled != nil {
			note = verdictWords[c.uncalled.Verdict]
		} else if c.callers == 0 {
			note = verdictWords[uncalled.NoCaller]
		}
		s.Rows = append(s.Rows, slices.Insert(b.loginCells(&rep, c.Row, c.state, c.service, nodes, c.pathRests...), at, any(c.callers), any(note)))
	}
	about := "The routes that the project's code registers, with their login check and the number of calls in the project that reach them."
	if others > 0 {
		about += " " + countOf(others, "command or tool for agents that a user or an agent starts is", "commands and tools for agents that a user or an agent starts are") + " not listed here."
	}
	b.add(s, about)
	if err := b.callers(shown); err != nil {
		return err
	}
	b.loginValues(s.Key)
	b.foundValues("callers")
	b.noProof = noOpenProof + " A route without a caller is not proven to be unused: other programs can call it."
	return b.unread(list.Scope, unreadRoutes, unreadCalls, unreadFileCauses)
}

// foundValues explains how the links of a sheet were found.
func (b *bookBuilder) foundValues(sheet string) {
	b.value(b.uses(sheet, "found", "in the code"), "Found: in the code", "The code itself names what is linked.")
	b.value(b.uses(sheet, "found", "inferred"), "Found: inferred", "Graphvein concluded the link, for example because an address and a route agree. “Confidence” goes from 0 to 1. The column “Rests on assumption” names what has to be true.")
	b.value(b.uses(sheet, "found", "proposed"), "Found: proposed", "An AI agent proposed the link. The code does not prove it.")
}

// foundWords are the ways a link was found. A link that an agent proposed has a
// column of its own.
func foundWords(provenance string) (found, by string) {
	switch provenance {
	case "fact":
		return "in the code", ""
	case "inferred":
		return "inferred", ""
	}
	return "proposed", "an AI agent"
}

var foundColumns = []export.Column{
	{Key: "found", Title: "Found"},
	{Key: "confidence", Title: "Confidence", Number: true},
	{Key: "assumptions", Title: "Rests on assumption"},
	{Key: "proposed_by", Title: "Proposed by", Optional: true},
}

func foundCells(provenance string, confidence float64, assumptions string) []any {
	found, by := foundWords(provenance)
	if provenance == "fact" {
		return []any{found, nil, assumptions, by}
	}
	return []any{found, confidence, assumptions, by}
}

// callers is the sheet of the calls that reach the shown entries.
func (b *bookBuilder) callers(shown []callable) error {
	s := export.Sheet{Key: "callers", Title: "Callers", Columns: append([]export.Column{
		{Key: "method", Title: "Method"},
		{Key: "path", Title: "Path of the route", Exact: true},
		{Key: "caller_project", Title: "Caller in", Optional: true},
		{Key: "caller_file", Title: "Caller in file", Exact: true},
		{Key: "caller_line", Title: "Line", Number: true},
		{Key: "caller", Title: "Function", Exact: true},
		{Key: "call", Title: "Call as written", Exact: true},
		{Key: "library", Title: "Sent with", Optional: true},
	}, foundColumns...)}
	by := map[string][]*callable{}
	first := map[string]*callable{}
	shown = slices.Clone(shown)
	for i := range shown {
		// A call is linked to the route, whichever of its paths it names.
		if c := first[shown[i].ID]; c != nil {
			c.paths += "; " + shown[i].Listed()
			continue
		}
		shown[i].paths = shown[i].Listed()
		first[shown[i].ID] = &shown[i]
		by[shown[i].transport.Name] = append(by[shown[i].transport.Name], &shown[i])
	}
	for _, t := range transports {
		list := by[t.Name]
		if len(list) == 0 {
			continue
		}
		ids := make([]string, len(list))
		for i, c := range list {
			ids[i] = c.ID
		}
		edges, err := b.rd.edges(ids, t.CallEdge, store.Incoming)
		if err != nil {
			return err
		}
		to := map[string][]contract.Edge{}
		var sources []string
		for _, e := range edges {
			to[e.Target] = append(to[e.Target], e)
			sources = append(sources, e.Source)
		}
		calls, err := b.rd.byIdentity(distinct(sources))
		if err != nil {
			return err
		}
		owners, err := b.rd.owners(distinct(sources))
		if err != nil {
			return err
		}
		for _, c := range list {
			links := to[c.ID]
			sort.SliceStable(links, func(i, j int) bool { return lessBySite(calls[links[i].Source], calls[links[j].Source]) })
			for _, e := range links {
				call, ok := calls[e.Source]
				if !ok || !inScope(call, b.scope()) {
					continue
				}
				var assumed callerAssumptions
				switch t.Name {
				case httpTransport.Name:
					assumed.of(call, c.ID)
				case rpcTransport.Name, tauriTransport.Name:
					assumed.add(rpc.Assumptions(call.Attributes))
				}
				var rests []string
				for _, a := range assumed.list {
					rests = append(rests, a.Text)
				}
				s.Rows = append(s.Rows, b.callerCells(c, "", call, owners[call.Identity], e.Provenance, e.Confidence, rests))
			}
			if err := b.projectCallers(&s, c); err != nil {
				return err
			}
		}
	}
	b.add(s, "The calls in the project that reach a route, one row per call.")
	return nil
}

func (b *bookBuilder) callerCells(c *callable, project string, call contract.Node, owner *ownerRef, provenance string, confidence float64, rests []string) []any {
	line, function, library := 0, "", ""
	if call.Span != nil {
		line = call.Span.StartLine
	}
	if owner != nil && owner.Kind != "file" {
		function = owner.QualifiedName
	}
	if l := stringAttr(call, "library"); l != nil {
		library = *l
	}
	return append([]any{c.Method, c.paths, project, call.File, lineCell(line), function, call.Name, library}, foundCells(provenance, confidence, b.assumed.of(rests))...)
}

// projectCallers adds the calls of the project's other members.
func (b *bookBuilder) projectCallers(s *export.Sheet, c *callable) error {
	ps := b.h.opt.project
	if ps == nil || c.transport.Name != httpTransport.Name {
		return nil
	}
	view, err := ps.view(b.ctx)
	if err != nil {
		return err
	}
	if !view.Stored {
		return nil
	}
	for _, l := range view.LinksTo(b.h.opt.Repository, c.ID) {
		if l.Kind != "calls_route" {
			continue
		}
		rd := &reader{ctx: b.ctx, s: b.rd.s, repo: l.Source.Repository}
		nodes, err := rd.byIdentity([]string{l.Source.Identity})
		if err != nil {
			return err
		}
		call, ok := nodes[l.Source.Identity]
		if !ok {
			continue
		}
		owners, err := rd.owners([]string{l.Source.Identity})
		if err != nil {
			return err
		}
		s.Rows = append(s.Rows, b.callerCells(c, l.Source.Repository, call, owners[call.Identity], l.Provenance, l.Confidence, []string{l.Assumption}))
	}
	return nil
}
