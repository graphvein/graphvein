package server

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
)

// This file is the kind "login_checks" of the security overview (rows SV-5 and
// SV-10): the counts of GET /api/v0/access, which lists the routes themselves,
// and what of them to look at first.

const loginChecksKind = "login_checks"

// securityLogin counts the routes, server actions and procedures by what is
// known about their login check.
type securityLogin struct {
	NoneSeen int `json:"none_seen"`
	NotKnown int `json:"not_known"`
	Seen     int `json:"seen"`
	Declared int `json:"declared"`
	// The others are parts of NoneSeen. Writes is the number that write to a
	// table; WritesComplete is false when some of their code was not read, so
	// that more may.
	OpenOnPurpose    int  `json:"open_on_purpose"`
	OnlyBehindChecks int  `json:"only_behind_checks"`
	Writes           int  `json:"writes"`
	WritesComplete   bool `json:"writes_complete"`
}

func loginKind(rd *reader, in securityInput) (securityKind, error) {
	out := securityKind{Kind: loginChecksKind, Notes: []securityNote{}, Read: securityRead{Files: len(in.files), NotRead: []string{}, LeftOut: []securityLeftOut{}}}
	opt := in.access
	opt.Tables, opt.Front = true, true
	rep, err := access.Read(rd.ctx, rd.s, rd.repo, opt)
	if err != nil {
		return out, err
	}
	login := &securityLogin{NoneSeen: rep.Counts[logincheck.NoneSeen], NotKnown: rep.Counts[logincheck.NotKnown], Seen: rep.Counts[logincheck.Seen], Declared: rep.Counts[logincheck.Declared],
		OpenOnPurpose: rep.OpenOnPurpose, WritesComplete: true}
	files := map[string]bool{}
	points := rep.EntryPoints()
	for _, paths := range points {
		r := paths[0]
		files[r.File] = true
		if !slices.ContainsFunc(paths, func(p access.Row) bool { return !p.OnlyBehindChecks() }) {
			login.OnlyBehindChecks++
		}
		if r.StateOfAll(paths) != logincheck.NoneSeen {
			continue
		}
		if len(r.Tables) > 0 {
			login.Writes++
		} else if !r.TablesComplete {
			login.WritesComplete = false
		}
	}
	out.Login, out.Count, out.InFiles, out.NotKnown = login, len(points), len(files), login.NotKnown
	out.Text = "No routes seen outside tests in " + countOf(len(in.files), "file", "files") + "."
	if len(rep.Rows) == 0 {
		n, err := readNotRead(rd, indexOf(in.runs), in.tests, scopeProduction)
		if err != nil {
			return out, err
		}
		if left := n.of(notReadIn[httpTransport.Name]...); left != nil {
			out.Text = left.Text
			out.Read.LeftOut = append(out.Read.LeftOut, routesLeftOut(left))
		}
	} else {
		one, many := nounOfRows(rep.Rows)
		out.Text = countOf(len(points), one, many)
	}
	out.entries = firstRoutes(rep.Rows, in)
	return out, nil
}

// firstRoutes are steps 2 and 7 of the first list, without the routes of tests,
// examples and documentation.
func firstRoutes(rows []access.Row, in securityInput) []securityEntry {
	var own []access.Row
	for _, r := range rows {
		if counted(secretplaces.Group(r.File, in.tests, in.docs)) {
			own = append(own, r)
		}
	}
	return append(firstWrites(own), firstUndecided(own)...)
}

// loginNouns are what a list of one node kind holds.
var loginNouns = map[string][2]string{"route": {"route", "routes"}, "server_action": {"server action", "server actions"}, "rpc_procedure": {"procedure", "procedures"}}

// nounOfRows is the noun of a list: "entry point" for a mixed one.
func nounOfRows(rows []access.Row) (string, string) {
	for _, r := range rows {
		if r.Kind != rows[0].Kind {
			return "entry point", "entry points"
		}
	}
	n := loginNouns[rows[0].Kind]
	return n[0], n[1]
}

func loginEntry(step int, id, title string, rows []access.Row) securityEntry {
	e := securityEntry{ID: loginChecksKind + "." + id, Step: step, Kind: loginChecksKind, Title: title}
	for _, r := range rows {
		e.Keys = append(e.Keys, r.Own())
	}
	return e
}

// writesByMethod reports an entry point whose kind or method says that it may
// change data, which an unread one with a GET does not.
func writesByMethod(r access.Row) bool {
	switch strings.ToUpper(r.Method) {
	case "GET", "HEAD", "OPTIONS", "QUERY", "SUBSCRIPTION":
		return false
	}
	return true
}

// firstWrites is step 2: the routes without a login check seen that write to a
// table, then those whose writes were not read. Routes that are open on purpose
// are left out.
func firstWrites(rows []access.Row) []securityEntry {
	var writes, unread []access.Row
	for _, r := range rows {
		switch {
		case r.State != logincheck.NoneSeen || r.Opened != nil || r.OpenByYou != nil:
		case len(r.Tables) > 0:
			writes = append(writes, r)
		case !r.TablesComplete && writesByMethod(r):
			unread = append(unread, r)
		}
	}
	detail := func(list []access.Row) string {
		// Those that nothing but routes with a login check call come last.
		sort.SliceStable(list, func(i, j int) bool { return !list[i].OnlyBehindChecks() && list[j].OnlyBehindChecks() })
		var names []string
		behind := 0
		for _, r := range list {
			names = append(names, "`"+strings.TrimSpace(r.Name())+"`")
			if r.OnlyBehindChecks() {
				behind++
			}
		}
		out := firstOf(names)
		if behind > 0 {
			out = fmt.Sprintf("%s called only behind a check · %s", thousands(behind), out)
		}
		return out
	}
	var out []securityEntry
	if n := entryCount(writes); n > 0 {
		text := detail(writes)
		one, many := nounOfRows(writes)
		e := loginEntry(stepRoutes, "writes", countOf(n, one+" writes", many+" write")+" to a table, and no login check was seen", writes)
		e.Detail = text
		out = append(out, e)
	}
	if n := entryCount(unread); n > 0 {
		text := detail(unread)
		one, many := nounOfRows(unread)
		method := ""
		// A route for every method (ANY) names none.
		if unread[0].Kind == "route" && unread[0].Method != "ANY" {
			method = unread[0].Method + " "
		}
		for _, r := range unread {
			if r.Method != unread[0].Method || r.Method == "" {
				method = ""
			}
		}
		e := loginEntry(stepRoutes, "writes_not_read", fmt.Sprintf("No login check was seen on %s %s%s, and what %s isn't known", thousands(n), method, pluralWord(n, one, many), pluralWord(n, "it writes", "they write")), unread)
		e.Detail, e.last = text, true
		out = append(out, e)
	}
	return out
}

// entryCount counts routes, actions and procedures: one with several paths has
// a row for each and counts once.
func entryCount(rows []access.Row) int {
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.ID] = true
	}
	return len(seen)
}

// firstUndecided is step 7: one entry per thing that decides whether a route
// asks for a login. A route counts for its first reason only, the one its row
// shows. A route that hands on to procedures is none: they are listed
// themselves.
func firstUndecided(rows []access.Row) []securityEntry {
	type cause struct {
		id     string
		reason logincheck.Reason
		rows   []access.Row
		// oneLine: every route has the reason at the same place.
		oneLine bool
	}
	var order []*cause
	by := map[logincheck.Reason]*cause{}
	for _, r := range rows {
		if r.State != logincheck.NotKnown || len(r.Reasons) == 0 || r.Reasons[0].Cause == logincheck.CauseProcedures {
			continue
		}
		reason := r.Reasons[0]
		key := reason
		key.Text = ""
		if reason.Function != "" || !named(reason, r) {
			// Where each route calls the same function is no other cause.
			key.File, key.Line, key.Place = "", 0, ""
		}
		c := by[key]
		if c == nil {
			c = &cause{id: access.ReasonID(key), reason: reason, oneLine: true}
			by[key] = c
			order = append(order, c)
		}
		c.oneLine = c.oneLine && c.reason.File == reason.File && c.reason.Line == reason.Line
		c.rows = append(c.rows, r)
	}
	var out []securityEntry
	for _, c := range order {
		n := entryCount(c.rows)
		one, many := nounOfRows(c.rows)
		who := fmt.Sprintf("%s %s ask", thousands(n), many)
		if n == 1 {
			who = c.rows[0].Name() + " asks"
			if one != "route" {
				who = "the " + one + " " + c.rows[0].Path + " asks"
			}
		}
		title := "Whether " + who + " for a login isn't known"
		reason := c.reason
		if !c.oneLine {
			reason.File, reason.Line, reason.Place = "", 0, ""
		}
		if named(reason, c.rows[0]) {
			title = "Whether " + who + " for a login depends on " + reason.Name
		}
		e := loginEntry(stepNotDecided, c.id, title, c.rows)
		e.Detail = logincheck.ReasonText(reason)
		if one != "route" || n > 1 {
			e.Detail = aboutThese(e.Detail, n, one, many)
		}
		out = append(out, e)
	}
	return out
}

// named reports a reason that names what decides. The route's own handler
// decides nothing apart from the route.
func named(r logincheck.Reason, of access.Row) bool {
	return r.Name != "" && !strings.HasPrefix(r.Name, "<inline") && (r.Function == "" || r.Function != of.Handler)
}

// aboutThese turns a reason about "this route" into one about the rows of an
// entry.
func aboutThese(text string, n int, one, many string) string {
	if n == 1 {
		return strings.NewReplacer("this route", "this "+one, "routes yet", many+" yet").Replace(text)
	}
	return strings.NewReplacer("the handler to its end. It may hold", "their handlers to the end. They may hold", "this route's router", "these "+many+"' router", "this route is one of them", "these "+many+" are among them", "this route", "these "+many, "routes yet", many+" yet").Replace(text)
}
