package electron

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// record is one handler, listener or message with its channel.
type record struct {
	site site
	// at is where the channel is given: the call of Electron's function, the
	// call of the project's own function that ends there, or the entry of a
	// table.
	at   loc
	side side
	env  *env
	// names are the channels, open says that there may be others.
	names []string
	open  bool
	// wrapper marks a message whose channel its callers give; they have
	// records of their own.
	wrapper bool
	// hidden marks a listener that a page may add for any channel: it has no
	// record, but a message without a listener may be for it.
	hidden bool
	// described marks a handler found as an object that names its channel, and
	// handler is what the object gives for it.
	described bool
	handler   []value
	// also are the other calls that may register a described handler.
	also []*site
	// through is the function of the project that is called with the channel.
	through loc
	// via and member say how a page reaches it.
	via    *exposure
	member string
	// several are the channels a page's call may lead to, unread says that
	// what the name of window holds was not read.
	several []string
	unread  bool
	// refused is the condition that does not let the channel through, unsure
	// one that asks for it and was not read.
	refused, unsure loc
	// condition is what a registration stands under.
	condition loc
	// way says how the registration is reached from the top of a module that
	// the app loads.
	way proof
	// places are the site and the calls that led to it.
	places []loc

	app      string
	appKnown bool
	// assumed is the folder that is taken to run in the app, "" for none.
	assumed  string
	test     bool
	identity string
	// node is the record's place in the list of nodes.
	node    int
	status  string
	matches []match
	// unreadAt is the first use or handler of the app that was not read.
	unreadAt loc
}

type match struct {
	name       string
	status     string
	targets    []*record
	candidates []*record
}

const (
	statusLinked    = "linked"
	statusDynamic   = "dynamic"
	statusAmbiguous = "ambiguous"
	statusUnmatched = "unmatched"
	statusTestOnly  = "test_only"
	statusWrapper   = "wrapper"
	// statusHandlerUnread: a handler's channel in this app was not read, and
	// it may be this one.
	statusHandlerUnread = "handler_unread"
	// statusOtherMethod: the channel has a handler for the other way to send.
	statusOtherMethod = "other_method"
	// statusPageHandler: the handler answers one page only.
	statusPageHandler = "page_handler"
	// statusBridgeUnread: what the name of window leads to was not read.
	statusBridgeUnread = "bridge_unread"
	// statusSeveral: the function of the preload script sends to several
	// channels.
	statusSeveral = "several_channels"
	// statusAppUnknown: which Electron app runs the file is not proven.
	statusAppUnknown = "app_unknown"
	// statusNotLetThrough: a condition of the preload script, or of another
	// function that takes the channel, does not let this one through.
	statusNotLetThrough = "not_let_through"
)

// frameLimit is how many functions of the project may hand a channel on.
const frameLimit = 5

// maxSiteWork bounds the callers and turns followed for one call of Electron,
// maxWork those of a repository.
var maxSiteWork, maxWork = 20000, 200000

// expand reads the channel of a site, once for each caller that gives it and
// for each turn of a loop.
func (l *linker) expand(s *site, e *env, frames []pageCall, depth int) {
	s.work = l.work
	l.expandAt(s, e, frames, s.at, s.at, nil, depth)
}

// apart reports that one of the functions called on the way stands in the
// function or loop at key and was called from outside of it, without its
// value saying which turn or call of key made it: the callers of the two are
// never put together (row EL-N4).
func (l *linker) apart(key loc, frames []pageCall) bool {
	u, n := l.node(key)
	if n == nil {
		return false
	}
	scope := key
	if n.Kind == "method_definition" && keyOf(n.Fields["name"]) == "constructor" {
		scope = u.at(u.parents[u.parents[n]])
	}
	in := func(x loc) bool { return x.file == scope.file && x.start >= scope.start && x.end <= scope.end }
	for i, f := range frames {
		if f.sole {
			return true
		}
		if f.target == key || !in(f.target) || in(f.at) {
			continue
		}
		if i+1 < len(frames) && in(frames[i+1].at) && l.handedTo(f.at, frames[i+1].target) {
			// Code inside gave the function away in the same turn or call.
			continue
		}
		return true
	}
	return false
}

// handedTo reports a call of what the function fn takes as a parameter.
func (l *linker) handedTo(call, fn loc) bool {
	u, n := l.node(call)
	if n == nil || call.file != fn.file {
		return false
	}
	d := u.lookup(n, rootOf(calleeOf(n)))
	return d != nil && d.kind == declParameter && u.at(d.node) == fn
}

func (l *linker) expandAt(s *site, e *env, frames []pageCall, from, at loc, checks []check, depth int) {
	if s.method == "exposeInMainWorld" {
		return
	}
	if l.work++; l.work > maxWork || l.work-s.work > maxSiteWork {
		// Too many callers and turns to put together: the channel counts as
		// not read, which leaves the app open.
		if !s.stopped {
			s.stopped = true
			l.unread[s.at.file] = true
			l.records = append(l.records, &record{site: *s, at: s.at, side: s.side, open: true, via: s.via})
		}
		return
	}
	u, n := l.node(s.at)
	if n == nil || !l.receives(s, u, n, e) {
		return
	}
	if s.untold {
		l.unread[s.at.file] = true
		l.records = append(l.records, &record{site: *s, at: at, side: s.side, open: true, hidden: true})
		return
	}
	names, open, need := texts(l.read(u, argumentsOf(n)[s.channel], e))
	r := &record{site: *s, at: at, side: s.side, env: e, names: names, open: open, via: s.via}
	if s.via != nil {
		r.member = memberText(calleeOf(n))
	}
	r.places = []loc{s.at}
	for _, f := range frames {
		r.places = append(r.places, f.at)
		r.through = f.target
		if f.via != nil {
			tag("EL-B3")
			r.via, r.member = f.via, f.member
		}
	}
	registers := s.side == handles || s.side == listens
	if need == nil {
		for _, c := range checks {
			v, place := l.allowed(c, e)
			switch {
			case v == refuses && registers:
				// It is never registered.
				tag("EL-N3")
				return
			case v == refuses && slices.ContainsFunc(frames, func(f pageCall) bool { return f.mixed }):
				// The call may run something else, which has no such condition.
				tag("EL-B7")
				r.unsure = place
			case v == refuses:
				tag("EL-B7")
				r.refused = place
			case v == unsure && registers && c.need.kind == turn:
				tag("EL-N3")
				r.names, r.open = nil, true
			case v == unsure && registers:
				r.condition = place
			case v == unsure && r.via != nil && place.file == r.via.at.file:
				tag("EL-B7")
				r.unsure = place
			case v == unsure:
				r.condition = place
			}
		}
		if registers && !r.open {
			by := byOf(l.read(u, argumentsOf(n)[s.channel], e))
			for _, f := range frames {
				if by == (loc{}) {
					by = f.by
				}
			}
			if s.given && by == (loc{}) {
				by = byOf(l.known(l.read(u, calleeOf(n), e)))
			}
			if r.condition == (loc{}) {
				r.condition = by
			}
		}
		if s.side == handles && !r.open && r.condition == (loc{}) && !l.test(s.at.file) {
			r.way = l.prove(s, frames, checks, e)
		} else if registers && !r.open && r.condition == (loc{}) {
			froms := []loc{s.at}
			for _, f := range frames {
				froms = append(froms, f.at)
			}
			if place, ok := l.condition(froms, checks, e); ok {
				r.condition = place
			}
		}
		if r.condition != (loc{}) {
			tag("EL-L10")
		}
		l.noteChannel(u, argumentsOf(n)[s.channel], r)
		l.records = append(l.records, r)
		return
	}
	r.names, r.open = nil, true
	checks = append(slices.Clone(checks), check{from, need.at, *need})
	switch {
	case need.kind == turn:
		tag("EL-N3")
		if need.turns == 0 || l.apart(need.at, frames) && need.turns != 1 {
			break
		}
		for i := range need.turns {
			next := &env{parent: e, key: need.at, turn: i}
			where := at
			if p, ok := l.pairAt(need.at, next); ok {
				where = p
			}
			l.expandAt(s, next, frames, from, where, checks, depth)
		}
		return
	case depth < frameLimit && e.find(need.at) == nil:
		callers := l.callers(need.at)
		if registers {
			if l.takes == nil {
				l.takes = map[loc]int{}
			}
			l.takes[need.at] |= wayBits(s.side, s.method)
		}
		if len(callers) == 0 {
			if l.dead(need.at) {
				tag("EL-N7")
				r.hidden = true
			}
			break
		}
		sole := l.apart(need.at, frames)
		if sole && len(callers) != 1 {
			break
		}
		tag("EL-N4")
		for _, c := range callers {
			c.target, c.from, c.need, c.sole = need.at, from, *need, sole
			l.expandAt(s, &env{parent: within(c.env, e), key: need.at, call: c.at}, append(slices.Clone(frames), c), c.at, c.at, checks, depth+1)
		}
		if s.side == calls || s.side == posts {
			r.wrapper = true
			r.at = at
			if len(frames) == 0 {
				l.records = append(l.records, r)
			}
		}
		return
	}
	if need.kind == parameter && l.exposedFunction(need.at) {
		// A page may call it; none that was read does.
		r.wrapper = s.side == calls || s.side == posts
		r.hidden = r.hidden || s.side == listens
	}
	if need.kind == parameter && l.described(s, e, need) {
		tag("EL-N8")
		r.hidden = true
	} else if !r.hidden {
		l.unread[s.at.file] = true
	}
	if !r.hidden {
		tag("EL-N6")
	}
	l.records = append(l.records, r)
}

// described finds the objects that name a channel and its handler under the
// keys a registering function takes them from, when no call of the function was
// read: `register({ channel, handler })` with `{ channel: "a", handler: f }`
// written elsewhere in the app (row EL-N8).
func (l *linker) described(s *site, e *env, need *value) bool {
	if s.side != handles || len(need.path) == 0 || s.page {
		return false
	}
	u, n := l.node(s.at)
	args := argumentsOf(n)
	if s.listener >= len(args) {
		return false
	}
	channel := need.path[len(need.path)-1]
	handler := l.siblingCalled(u, args[s.listener], e, need)
	if handler == "" || strings.HasPrefix(channel, "#") {
		return false
	}
	app, known := l.apps.of(s.at.file)
	if !known {
		return false
	}
	found := false
	var objects []loc
	var files []string
	l.lookFor(regexp.MustCompile(`\b` + regexp.QuoteMeta(handler) + `\b`))
	for file, source := range l.in.Sources {
		if !scriptFile(file) || !hasWord(source, handler) {
			continue
		}
		l.rests(file)
		if in, _ := l.apps.of(file); in == app && scriptFile(file) && (app == "." || strings.HasPrefix(file, app+"/")) && !l.test(file) && hasWord(source, channel) {
			files = append(files, file)
		}
	}
	sort.Strings(files)
	l.each(files, func(du *unit) {
		var visit func(*parse.Node)
		visit = func(x *parse.Node) {
			if x.Kind == "object" {
				o := value{kind: object, at: du.at(x)}
				pairs, _ := l.pairsRead(o)
				has := func(name string) bool {
					return slices.ContainsFunc(pairs, func(p value) bool { return p.text == name && p.index >= 0 })
				}
				if has(channel) && has(handler) {
					objects = append(objects, du.at(x))
				}
			}
			for _, c := range x.Children {
				visit(c)
			}
		}
		visit(du.root)
	})
	var read func(o value, at loc, depth int)
	read = func(o value, at loc, depth int) {
		l.steps = 0
		names, open, need := texts(l.members(one(o), channel, 0))
		if need != nil && need.kind == parameter && depth < frameLimit && o.env.find(need.at) == nil {
			// A function of the project that makes such an object.
			for _, c := range l.callers(need.at) {
				read(value{kind: object, at: o.at, env: &env{parent: within(c.env, o.env), key: need.at, call: c.at}}, c.at, depth+1)
			}
			return
		}
		if open || need != nil || len(names) != 1 {
			return
		}
		for _, r := range l.records {
			if !r.described || r.names[0] != names[0] || r.at.file != at.file || r.at.start < at.start || r.at.end > at.end {
				continue
			}
			// The call was given such an object itself, or the app has two
			// functions that register such objects.
			if r.site.at != s.at && !slices.ContainsFunc(r.also, func(o *site) bool { return o.at == s.at }) {
				r.also = append(r.also, s)
				found = true
			}
			return
		}
		found = true
		l.steps = 0
		l.records = append(l.records, &record{site: *s, at: at, side: s.side, names: names, described: true, handler: l.members(one(o), handler, 0)})
	}
	// Those that name the channel themselves come first.
	for _, own := range []bool{true, false} {
		for _, at := range objects {
			o := value{kind: object, at: at}
			l.steps = 0
			if _, _, need := texts(l.members(one(o), channel, 0)); (need == nil) == own {
				read(o, at, 0)
			}
		}
	}
	return found
}

// siblingCalled is the key under which a registering function takes the
// function its own handler calls, from the parameter that holds the channel.
func (l *linker) siblingCalled(u *unit, listener *parse.Node, e *env, need *value) string {
	above := need.path[:len(need.path)-1]
	key := ""
	take := func(v value) {
		if v.kind == parameter && v.at == need.at && v.index == need.index && len(v.path) == len(need.path) && slices.Equal(v.path[:len(above)], above) && v.path[len(above)] != need.path[len(above)] {
			key = v.path[len(above)]
		}
	}
	for _, v := range l.read(u, listener, e) {
		take(v)
		if v.kind != function {
			continue
		}
		fu, fn := l.node(v.at)
		for _, c := range fu.calls {
			if key == "" && fu.inside(c, fn) {
				for _, x := range l.read(fu, calleeOf(c), e) {
					take(x)
				}
			}
		}
	}
	return key
}

// noteChannel reports the row a channel was read by.
func (l *linker) noteChannel(u *unit, n *parse.Node, r *record) {
	switch _, plainText := literal(n); {
	case r.open:
		tag("EL-N6")
	case len(r.names) > 1:
		tag("EL-N5")
	case plainText:
		tag("EL-N1")
	default:
		tag("EL-N2")
	}
}

// pairAt is the property that the turn of a loop over an object stands for.
func (l *linker) pairAt(key loc, e *env) (loc, bool) {
	u, n := l.node(key)
	if n == nil {
		return loc{}, false
	}
	list := n.Fields["right"]
	if n.Kind == "call_expression" {
		list = calleeOf(n).Fields["object"]
	}
	l.steps = 0
	got := l.turnOf(u, key, list, e, 0)
	if len(got) == 1 && got[0].kind == pair {
		if _, p := l.node(got[0].at); p != nil && (p.Kind == "pair" || p.Kind == "method_definition") {
			return got[0].at, true
		}
	}
	return loc{}, false
}

// exposedFunction reports a function that a preload script gives the page.
func (l *linker) exposedFunction(fn loc) bool {
	if l.exposed == nil {
		l.exposed, l.exposedBy = map[loc]bool{}, map[loc]*exposure{}
		for _, x := range l.exposures {
			if u, n := l.node(x.value); n != nil {
				l.collect(l.read(u, n, x.env), x, 0)
			}
		}
	}
	return l.exposed[fn]
}

func (l *linker) collect(list []value, x *exposure, depth int) {
	for _, v := range list {
		switch {
		case v.kind == function:
			l.exposed[v.at] = true
			if l.exposedBy[v.at] == nil {
				l.exposedBy[v.at] = x
			}
		case v.kind == object && depth < 5:
			pairs, _ := l.pairsRead(v)
			for _, p := range pairs {
				l.steps = 0
				l.collect(l.members(one(p), "#1", 0), x, depth+1)
			}
			for _, c := range l.spreads(v) {
				l.collect(c, x, depth+1)
			}
		}
	}
}

func (l *linker) spreads(v value) [][]value {
	u, n := l.node(v.at)
	var out [][]value
	for _, c := range children(n) {
		if c.Kind == "spread_element" {
			out = append(out, l.read(u, children(c)[0], v.env))
		}
	}
	return out
}

func (l *linker) findExposures() {
	for i := range l.sites {
		s := &l.sites[i]
		if s.method != "exposeInMainWorld" || l.test(s.at.file) {
			continue
		}
		l.expose(s, nil, 0)
	}
	// The value of a name that is set again, such as in two branches, is
	// each of them.
	sort.SliceStable(l.exposures, func(i, j int) bool { return l.exposures[i].at.file < l.exposures[j].at.file })
}

func (l *linker) expose(s *site, e *env, depth int) {
	u, n := l.node(s.at)
	args := argumentsOf(n)
	if len(args) < 2 {
		return
	}
	names, open, need := texts(l.read(u, args[0], e))
	if need == nil {
		if got := l.read(u, args[1], e); len(got) == 1 && got[0].kind == parameter {
			need = &got[0]
		}
	}
	if need != nil {
		if need.kind == turn {
			for i := range need.turns {
				l.expose(s, &env{parent: e, key: need.at, turn: i}, depth)
			}
			return
		}
		if depth < frameLimit && e.find(need.at) == nil {
			for _, c := range l.callers(need.at) {
				l.expose(s, &env{parent: within(c.env, e), key: need.at, call: c.at}, depth+1)
			}
		}
		return
	}
	if open || len(names) != 1 {
		return
	}
	tag("EL-B1")
	if got := l.read(u, args[1], e); len(got) == 1 && got[0].kind == instance {
		// Such as a Proxy: what the page can call is made when the code runs.
		tag("EL-B4")
		l.unread[u.file] = true
	}
	app, known := l.apps.of(s.at.file)
	l.exposures = append(l.exposures, &exposure{name: names[0], at: s.at, value: u.at(args[1]), env: e, app: app, appKnown: known})
}

// findPages finds the calls that go through a name of window which a preload
// script sets (rows EL-B2 to EL-B5).
func (l *linker) findPages() {
	names := map[string]bool{}
	for _, x := range l.exposures {
		names[x.name] = true
	}
	l.pageNames, l.pageFiles = names, map[string]bool{}
	if len(names) == 0 {
		return
	}
	words := slices.Sorted(maps.Keys(names))
	word := newWindowNames(words)
	var files []string
	l.lookFor(windowPattern(words))
	for file, source := range l.in.Sources {
		if !scriptFile(file) && !componentFile(file) || !word.in(source) {
			continue
		}
		l.rests(file)
		if l.test(file) {
			continue
		}
		files = append(files, file)
	}
	sort.Strings(files)
	scanned := setOf(files...)
	for round := 0; round < 4 && len(files) > 0; round++ {
		more := map[string]bool{}
		for _, file := range files {
			// These may hand a name of window on; any other file does not.
			l.names[file], l.pageFiles[file] = true, true
		}
		l.each(files, func(u *unit) {
			l.near = true
			defer func() { l.near = false }()
			for _, n := range u.calls {
				l.pageCall(u, n, names)
			}
			for _, name := range l.carriers(u, names) {
				for _, file := range l.importersOf(u.file, name) {
					if !scanned[file] {
						scanned[file], more[file] = true, true
					}
				}
			}
		})
		files = files[:0:0]
		for file := range more {
			files = append(files, file)
		}
		sort.Strings(files)
	}
}

// carriers are the names of a module that hold or give what a preload script
// set: `const api = window.api`, `function bridge() { return window.api }`.
func (l *linker) carriers(u *unit, names map[string]bool) []string {
	var out []string
	for name, d := range u.scope(u.root) {
		if d.kind != declVariable && d.kind != declFunction {
			continue
		}
		l.steps = 0
		var list []value
		for _, v := range l.declared(u, d, nil, 0) {
			if v.kind != function {
				list = append(list, v)
				continue
			}
			fu, fn := l.node(v.at)
			if fn == nil {
				continue
			}
			for _, r := range returnsOf(fu, fn) {
				list = append(list, l.read(fu, r, v.env)...)
			}
		}
		for _, v := range list {
			if v.kind == global && len(v.path) > 0 && names[v.path[0]] {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// inUsedApp reports another app whose code an app loads and for which has is
// true.
func (l *linker) inUsedApp(app string, has func(string) bool) bool {
	var others []string
	for _, other := range l.apps.folders {
		if other != app && has(other) {
			others = append(others, other)
		}
	}
	if len(others) == 0 {
		return false
	}
	loaded := l.foldersOf(app)
	return slices.ContainsFunc(others, func(o string) bool { return loaded[o] })
}

func memberText(n *parse.Node) string {
	n = plain(n)
	if n == nil {
		return ""
	}
	if n.Kind == "member_expression" {
		return memberText(n.Fields["object"]) + "." + nameOf(n)
	}
	if len(n.Text) > 60 || strings.Contains(n.Text, "\n") {
		return "…"
	}
	return n.Text
}

// offered is what a preload script gives under a name and its members.
func (l *linker) offered(x *exposure, way []string) []value {
	key := strings.Join(way, ".")
	if v, ok := x.members[key]; ok {
		return v
	}
	u, n := l.node(x.value)
	if n == nil {
		return nil
	}
	near := l.near
	l.near, l.steps = false, 0
	out := l.follow(l.eval(u, n, x.env, 0), way, 0)
	l.near, l.steps = near, 0
	if x.members == nil {
		x.members = map[string][]value{}
	}
	x.members[key] = out
	return out
}

func (l *linker) pageCall(u *unit, n *parse.Node, names map[string]bool) {
	c := calleeOf(n)
	if c == nil || c.Kind != "member_expression" && c.Kind != "identifier" && c.Kind != "subscript_expression" {
		return
	}
	var ways [][]string
	for _, v := range l.read(u, c, nil) {
		if v.kind == global && len(v.path) > 0 && names[v.path[0]] {
			ways = append(ways, v.path)
		}
	}
	if len(ways) == 0 {
		return
	}
	way := ways[0]
	if slices.ContainsFunc(ways, func(w []string) bool { return !slices.Equal(w, way) }) {
		return
	}
	member := "window." + strings.Join(way, ".")
	if componentFile(u.file) {
		tag("EL-B6")
	}
	app, known := l.apps.of(u.file)
	var found []pageCall
	var methods []site
	own := slices.ContainsFunc(l.exposures, func(x *exposure) bool { return x.name == way[0] && x.app == app })
	// The pages of a folder without a preload script get that of another one:
	// the only app that sets the name.
	setters := map[string]bool{}
	for _, x := range l.exposures {
		if x.name == way[0] {
			setters[x.app] = true
		}
		if x.app == app {
			setters[app] = true
		}
	}
	borrowed := len(setters) == 1 && !setters[app]
	for _, x := range l.exposures {
		// A script in none of the apps may be that of any.
		if x.name != way[0] || known && x.app != app && !borrowed && (own || x.appKnown) {
			continue
		}
		for _, v := range l.offered(x, way[1:]) {
			switch v.kind {
			case function:
				found = append(found, pageCall{at: u.at(n), via: x, member: member, target: v.at})
			case method:
				on, m, _ := strings.Cut(v.text, ".")
				if on != "ipcRenderer" {
					continue
				}
				s := site{at: u.at(n), method: m, listener: 1, via: x}
				switch {
				case callMethods[m]:
					s.side = calls
				case listenMethods[m]:
					s.side = listens
				default:
					continue
				}
				if len(argumentsOf(n)) > 0 {
					methods = append(methods, s)
				}
			}
		}
	}
	for _, x := range l.exposures {
		if x.name == way[0] && len(found)+len(methods) > 0 {
			x.called = true
		}
	}
	switch {
	case len(found) > 0 && len(methods) == 0:
		p := found[0]
		for _, f := range found[1:] {
			if f.target != p.target {
				p.others = append(p.others, f.target)
			}
		}
		l.pages = append(l.pages, p)
	case len(found) == 0 && len(methods) > 0 && !slices.ContainsFunc(methods, func(s site) bool { return s.method != methods[0].method }):
		// Several preload scripts may give the page the same method.
		tag("EL-B5")
		l.sites = append(l.sites, methods[0])
	}
}

// pageRecords gives a page's call of a function that sends one message a
// record of its own (rows EL-B2 and EL-B4).
func (l *linker) pageRecords() {
	sends, hears := map[loc][]*record{}, map[loc]bool{}
	nested := map[loc][]*record{}
	used := map[loc]bool{}
	for _, r := range l.records {
		if r.via != nil {
			used[r.at] = true
		}
		u, n := l.node(r.at)
		if n == nil {
			continue
		}
		fn := u.function(n)
		for fn != nil && promiseBody(u, fn) {
			fn = u.function(fn)
		}
		if fn == nil {
			continue
		}
		if r.side == listens {
			hears[u.at(fn)] = true
			continue
		}
		if r.side != calls || r.wrapper {
			continue
		}
		sends[u.at(fn)] = append(sends[u.at(fn)], r)
		for p := u.function(fn); p != nil; p = u.function(p) {
			nested[u.at(p)] = append(nested[u.at(p)], r)
		}
	}
	// chosen says that a condition which was not read picks one of the ways.
	chosen := false
	var leads func(fn loc, e *env, depth int, seen map[loc]bool) []*record
	leads = func(fn loc, e *env, depth int, seen map[loc]bool) []*record {
		if seen[fn] || depth > 3 {
			return nil
		}
		seen[fn] = true
		var out []*record
		for _, r := range sends[fn] {
			runs, picked := l.sending(r.at, fn, e)
			if runs {
				out = append(out, r)
				chosen = chosen || picked
			}
		}
		u, n := l.node(fn)
		if n == nil {
			return out
		}
		for _, c := range u.calls {
			if !u.inside(c, n) || u.function(c) != n {
				continue
			}
			for _, f := range l.runs(u, c) {
				more := leads(f.at, &env{parent: within(f.env, e), key: f.at, call: u.at(c)}, depth+1, seen)
				if len(more) == 0 {
					continue
				}
				runs, picked := l.sending(u.at(c), fn, e)
				if runs {
					out = append(out, more...)
					chosen = chosen || picked
				}
			}
		}
		return out
	}
	for _, p := range l.pages {
		if used[p.at] {
			continue
		}
		chosen = false
		list := leads(p.target, &env{key: p.target, call: p.at}, 0, map[loc]bool{})
		inner := len(nested[p.target]) > 0 && !hears[p.target]
		var later []*record
		if len(list) > 0 {
			// It sends another message when the first is answered.
			later = append(later, nested[p.target]...)
		}
		silent := len(list) == 0
		for _, other := range p.others {
			more := leads(other, &env{key: other, call: p.at}, 0, map[loc]bool{})
			inner = inner || len(nested[other]) > 0 && !hears[other]
			if len(more) > 0 {
				later = append(later, nested[other]...)
			}
			silent = silent || len(more) == 0
			list = append(list, more...)
		}
		if len(list) == 0 {
			if inner {
				tag("EL-B4")
				l.records = append(l.records, &record{site: site{at: p.at, side: calls}, at: p.at, side: calls, via: p.via, member: p.member, unread: true, open: true})
			}
			continue
		}
		r := &record{site: site{at: p.at, method: list[0].site.method, side: calls}, at: p.at, side: calls, via: p.via, member: p.member, through: p.target}
		var names []string
		methods := map[bool]bool{}
		for _, x := range append(list, later...) {
			r.open = r.open || x.open || len(x.names) != 1
			methods[x.site.method == "invoke"] = true
			for _, n := range x.names {
				if !slices.Contains(names, n) {
					names = append(names, n)
				}
			}
		}
		if len(names) == 1 && !r.open && len(methods) == 1 && !silent && !chosen {
			tag("EL-B2")
			r.names = names
		} else {
			tag("EL-B4")
			sort.Strings(names)
			r.several, r.open, r.unread = names, true, len(names) < 2
		}
		l.records = append(l.records, r)
	}
}

// promiseBody reports the function given to `new Promise`, which runs at once.
func promiseBody(u *unit, fn *parse.Node) bool {
	args := u.parents[fn]
	if args == nil || args.Kind != "arguments" {
		return false
	}
	n := u.parents[args]
	return n != nil && n.Kind == "new_expression" && n.Fields["constructor"].Text == "Promise"
}

// match joins every message to the handlers of its channel in the same app.
func (l *linker) match() {
	l.records = distinct(otherWays(l.records))
	type key struct{ app, way, name string }
	handlers := map[key][]*record{}
	open := map[key]loc{}
	// opens notes the first place of an app that may register any channel; one
	// in no app may do so for each.
	opens := func(at loc, way string) {
		list := l.apps.folders
		if app, ok := l.apps.of(at.file); ok {
			list = []string{app}
		}
		for _, app := range list {
			k := key{app, way, ""}
			if old, ok := open[k]; !ok || at.file < old.file || at.file == old.file && at.start < old.start {
				open[k] = at
			}
		}
	}
	for _, o := range l.openings {
		for bit, way := range wayNames {
			if o.bits&bit != 0 {
				opens(o.at, way)
			}
		}
	}
	wayOf := func(side side, method string) string {
		switch {
		case side == listens || side == posts:
			return "window"
		case handleMethods[method] || method == "invoke":
			return "invoke"
		}
		return "message"
	}
	way := func(r *record) string { return wayOf(r.side, r.site.method) }
	for _, r := range l.records {
		r.app, r.appKnown = l.apps.of(r.at.file)
		if r.via != nil {
			r.app, r.appKnown = r.via.app, r.via.appKnown
		} else if !r.appKnown {
			// A shared function that the app calls with the channel belongs to
			// its caller; r.at is that call already.
			r.appKnown = false
		}
		at := r.at.file
		if r.via != nil {
			at = r.via.at.file
		}
		if app, home, ok := l.apps.onlyApp(at); ok && !r.appKnown {
			r.app, r.appKnown, r.assumed = app, true, home
		}
		r.test = l.test(r.at.file)
		if r.side != handles && r.side != listens {
			continue
		}
		if len(r.names) != 1 || r.open {
			r.names, r.open = nil, true
			opens(r.at, way(r))
			continue
		}
		ways := []string{way(r)}
		for _, o := range r.also {
			if w := wayOf(r.side, o.method); !slices.Contains(ways, w) {
				ways = append(ways, w)
			}
		}
		for _, w := range ways {
			handlers[key{r.app, w, r.names[0]}] = append(handlers[key{r.app, w, r.names[0]}], r)
		}
	}
	for _, r := range l.records {
		if r.side == handles || r.side == listens {
			continue
		}
		switch {
		case r.wrapper:
			r.status = statusWrapper
			continue
		case len(r.several) > 1:
			r.status = statusSeveral
			continue
		case r.unread:
			r.status = statusBridgeUnread
			continue
		case r.refused != loc{}:
			r.status = statusNotLetThrough
			continue
		case r.unsure != loc{}:
			r.status = statusBridgeUnread
			continue
		}
		for _, name := range r.names {
			r.matches = append(r.matches, func() match {
				m := match{name: name}
				if len(l.apps.folders) > 1 {
					tag("EL-A1")
				}
				if !r.appKnown {
					tag("EL-A2")
					m.status = statusAppUnknown
					return m
				}
				var found, tests, page []*record
				for _, h := range handlers[key{r.app, way(r), name}] {
					switch {
					case h.site.page:
						page = append(page, h)
					case h.test && !r.test:
						tests = append(tests, h)
					default:
						found = append(found, h)
					}
				}
				if r.assumed == "" && slices.ContainsFunc(found, func(h *record) bool { return h.assumed == "" }) {
					// The app's own come first.
					found = slices.DeleteFunc(found, func(h *record) bool { return h.assumed != "" })
				}
				if r.assumed != "" && len(found)+len(page) == 0 {
					tag("EL-A2")
					m.status = statusAppUnknown
					return m
				}
				other := map[string]string{"invoke": "message", "message": "invoke"}[way(r)]
				switch {
				case len(page) > 0:
					tag("EL-L7")
					m.status, m.candidates = statusPageHandler, append(page, found...)
				case len(found) == 0 && len(tests) > 0:
					tag("EL-L9")
					m.status, m.candidates = statusTestOnly, tests
				case len(found) == 0 && open[key{r.app, way(r), ""}] != loc{}:
					tag("EL-L6")
					m.status, r.unreadAt = statusHandlerUnread, open[key{r.app, way(r), ""}]
				case len(found) == 0 && other != "" && len(handlers[key{r.app, other, name}]) > 0:
					tag("EL-L4")
					m.status, m.candidates = statusOtherMethod, handlers[key{r.app, other, name}]
				case len(found) == 0 && len(l.apps.folders) > 1 && len(handlers[key{"", way(r), name}]) > 0:
					// Its handler stands in code that several apps may run.
					tag("EL-A2")
					m.status = statusAppUnknown
				case len(found) == 0 && l.inUsedApp(r.app, func(app string) bool { return len(handlers[key{app, way(r), name}]) > 0 }):
					// Or in another app of which this one loads code.
					tag("EL-A2")
					m.status = statusAppUnknown
				case len(found) == 0:
					bits := map[string]int{"invoke": answersInvoke, "message": answersMessage, "window": hearsWindow}[way(r)]
					if at, ok := l.maybe(r.app, r.appKnown, bits, name); ok {
						m.status, r.unreadAt = statusHandlerUnread, at
						break
					}
					if at, ok := l.unseen(r.app, bits); ok {
						m.status, r.unreadAt = statusHandlerUnread, at
						break
					}
					tag("EL-L5")
					m.status = statusUnmatched
				case way(r) == "invoke" && len(found) > 1:
					tag("EL-L3")
					m.status, m.candidates = statusAmbiguous, found
				case way(r) == "window" && slices.ContainsFunc(found, func(h *record) bool { return h.at.file != found[0].at.file }):
					tag("EL-L3")
					m.status, m.candidates = statusAmbiguous, found
				case way(r) != "invoke" && l.oneOf(found):
					tag("EL-L3")
					m.status, m.candidates = statusAmbiguous, found
				default:
					tag(map[string]string{"invoke": "EL-L1", "message": "EL-L2", "window": "EL-L8"}[way(r)])
					m.status, m.targets = statusLinked, found
				}
				return m
			}())
		}
		if r.open {
			r.matches = append(r.matches, match{status: statusDynamic})
		}
		for _, status := range precedence {
			if slices.ContainsFunc(r.matches, func(m match) bool { return m.status == status }) {
				r.status = status
				break
			}
		}
	}
}

// oneOf reports listeners of which only one is added.
func (l *linker) oneOf(list []*record) bool {
	for i, a := range list {
		for _, b := range list[i+1:] {
			if l.exclusive(a.at, b.at) {
				return true
			}
		}
	}
	return false
}

// precedence orders the statuses of a message with several channels: it is
// linked only when all of them are.
var precedence = []string{statusDynamic, statusAppUnknown, statusHandlerUnread, statusAmbiguous, statusPageHandler, statusOtherMethod, statusTestOnly, statusUnmatched, statusLinked}

// otherWays drops a message that a condition stops when the same call may also
// send it another way; that way then rests on the condition.
func otherWays(list []*record) []*record {
	open := map[loc]*record{}
	for _, r := range list {
		if r.side == calls && !r.wrapper && r.refused == (loc{}) && r.unsure == (loc{}) && len(r.names) > 0 && open[r.at] == nil {
			open[r.at] = r
		}
	}
	return slices.DeleteFunc(slices.Clone(list), func(r *record) bool {
		o := open[r.at]
		if o == nil || r.side != calls || r.wrapper || r.refused == (loc{}) && r.unsure == (loc{}) {
			return false
		}
		if o.condition == (loc{}) {
			o.condition = r.refused
			if o.condition == (loc{}) {
				o.condition = r.unsure
			}
		}
		return true
	})
}

// distinct drops a record that says the same as an earlier one, in the order
// of the text.
func distinct(list []*record) []*record {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.at.file != b.at.file {
			return a.at.file < b.at.file
		}
		if a.at.start != b.at.start {
			return a.at.start < b.at.start
		}
		return a.at.end < b.at.end
	})
	type key struct {
		at      loc
		side    side
		method  string
		names   string
		wrapper bool
	}
	seen := map[key]bool{}
	var out []*record
	for _, r := range list {
		k := key{r.at, r.side, r.site.method, strings.Join(r.names, "\x00"), r.wrapper}
		if !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}
