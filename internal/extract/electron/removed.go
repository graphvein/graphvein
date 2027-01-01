package electron

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// A removal is a call of ipcMain or ipcRenderer that takes handlers or
// listeners away again (row EL-L13).
type removal struct {
	site site
	env  *env
	// names are the channels; open says that there is none, or one that was
	// not read.
	names []string
	open  bool
	// all says that the call names no channel: it takes every one.
	all bool
	// places are the call and the calls that led to it.
	places []loc
	app    string
	known  bool
}

var removeMethods = setOf("removeHandler", "removeListener", "off", "removeAllListeners")

// findRemovals reads the removals of the files that were followed.
func (l *linker) findRemovals() {
	files := map[string]bool{}
	for _, file := range l.reached {
		files[file] = true
	}
	for fn := range l.takes {
		files[fn.file] = true
	}
	var list []string
	for file := range files {
		if !l.test(file) {
			list = append(list, file)
		}
	}
	slices.Sort(list)
	l.each(list, func(u *unit) {
		for _, n := range u.calls {
			c := calleeOf(n)
			if c == nil || c.Kind != "member_expression" && c.Kind != "identifier" || c.Kind == "member_expression" && !removeMethods[nameOf(c)] {
				continue
			}
			if c.Kind == "identifier" {
				if d := u.lookup(c, c.Text); d == nil || d.kind != declVariable && d.kind != declParameter {
					continue
				}
			}
			for _, v := range l.known(l.read(u, c, nil)) {
				on, m, _ := strings.Cut(v.text, ".")
				if v.kind != method || on != "ipcMain" && on != "ipcRenderer" || !removeMethods[m] || v.byDefault != nil && !l.omitted(*v.byDefault) {
					continue
				}
				s := site{at: u.at(n), method: m, side: handles, given: true, work: l.work}
				if on == "ipcRenderer" {
					s.side = listens
				}
				if !l.addsAgain(u, n, &s) {
					l.expandRemoval(&s, nil, nil, 0)
				}
				break
			}
		}
	})
	l.lookFor(endWord)
	if l.endNames = l.namesAtEnd(); l.endNames == nil {
		return
	}
	l.removals = slices.DeleteFunc(l.removals, func(r *removal) bool {
		return slices.ContainsFunc(r.places, func(p loc) bool { return l.atEnd(p, 0) })
	})
}

// namesAtEnd are the names in what the app runs at its end, nil when it runs
// nothing then.
func (l *linker) namesAtEnd() map[string]bool {
	var out map[string]bool
	for _, file := range l.scripts() {
		source := l.in.Sources[file]
		if !bytes.Contains(source, []byte("quit")) && !bytes.Contains(source, []byte("window-all-closed")) || !endWord.Match(source) || l.test(file) {
			continue
		}
		u := l.unit(file)
		if u == nil {
			continue
		}
		for _, c := range u.calls {
			list := argumentsOf(c)
			if len(list) < 2 || !endCall(u, plain(list[1])) {
				continue
			}
			if out == nil {
				out = map[string]bool{}
			}
			var visit func(*parse.Node)
			visit = func(n *parse.Node) {
				if len(n.Children) == 0 {
					out[n.Text] = true
				}
				for _, x := range n.Children {
					visit(x)
				}
			}
			visit(list[1])
		}
	}
	return out
}

// takesAway reports that a removal's method is for what was registered by the
// other method.
func takesAway(remove, register string) bool {
	return (remove == "removeHandler") == handleMethods[register]
}

// addsAgain reports that the same function registers the same channel later,
// whatever the channel is: removeHandler(channel); handle(channel, f).
func (l *linker) addsAgain(u *unit, n *parse.Node, s *site) bool {
	args := argumentsOf(n)
	if len(args) == 0 {
		return false
	}
	for i := range l.sites {
		o := &l.sites[i]
		if o.at.file != s.at.file || o.side != s.side || o.page || o.at.start < s.at.start || !takesAway(s.method, o.method) {
			continue
		}
		_, on := l.node(o.at)
		if on == nil || u.function(on) != u.function(n) {
			continue
		}
		if list := argumentsOf(on); len(list) > o.channel && list[o.channel].Text == args[0].Text {
			return true
		}
	}
	return false
}

func (l *linker) expandRemoval(s *site, e *env, places []loc, depth int) {
	u, n := l.node(s.at)
	if n == nil {
		return
	}
	r := &removal{site: *s, env: e, places: append([]loc{s.at}, places...)}
	r.app, r.known = l.apps.of(s.at.file)
	if app, _, ok := l.apps.onlyApp(s.at.file); ok && !r.known {
		r.app, r.known = app, true
	}
	args := argumentsOf(n)
	if l.work++; l.work > maxWork || l.work-s.work > maxSiteWork {
		r.open = true
		l.removals = append(l.removals, r)
		return
	}
	if len(places) > 0 && !l.receives(s, u, n, e) {
		return
	}
	if len(args) == 0 {
		if s.method == "removeAllListeners" {
			r.all = true
			l.removals = append(l.removals, r)
		}
		return
	}
	names, open, need := texts(l.read(u, args[0], e))
	switch {
	case need == nil:
		r.names, r.open = names, open
		l.removals = append(l.removals, r)
		return
	case need.kind == turn && need.turns > 0:
		for i := range need.turns {
			l.expandRemoval(s, &env{parent: e, key: need.at, turn: i}, places, depth)
		}
		return
	case need.kind == parameter && depth < frameLimit && e.find(need.at) == nil:
		callers := l.callers(need.at)
		for _, c := range callers {
			l.expandRemoval(s, &env{parent: within(c.env, e), key: need.at, call: c.at}, append([]loc{c.at}, places...), depth+1)
		}
		if len(callers) > 0 {
			return
		}
		if fu, fn := l.node(need.at); fn != nil && l.uncalled(fu, fn) {
			return
		}
	}
	r.names, r.open = nil, true
	l.removals = append(l.removals, r)
}

var endWord = regexp.MustCompile(`["'\x60](?:will-|before-)?quit["'\x60]|window-all-closed`)

var endEvents = setOf("will-quit", "before-quit", "window-all-closed", "quit")

// atEnd reports code that runs only when the app ends, in a callback of it or in
// functions that such a callback names.
func (l *linker) atEnd(at loc, depth int) bool {
	u, n := l.node(at)
	if n == nil || depth > maxCalls {
		return false
	}
	for fn := u.function(n); fn != nil; fn = u.function(fn) {
		if endCall(u, fn) {
			return true
		}
		if f, ok := l.nameFor(u, fn); ok && !l.endNames[f.name] {
			// At most another function calls it then: that is not followed.
			return false
		}
		key := u.at(fn)
		if yes, ok := l.ending[key]; ok {
			return yes
		}
		if l.ending == nil {
			l.ending = map[loc]bool{}
		}
		l.ending[key] = false
		count, only := 0, true
		if !l.usesOf(u, fn, func(x use) bool {
			count++
			n := x.n
			if p := outer(x.u, n); p != nil && p.Kind == "member_expression" && p.Fields["property"] == n {
				n = p
			}
			p := outer(x.u, n)
			if p != nil && p.Kind == "call_expression" && calleeOf(p) == n {
				only = l.atEnd(x.u.at(p), depth+1)
			} else {
				only = endCall(x.u, n)
			}
			return only
		}) {
			delete(l.ending, key)
			continue
		}
		l.ending[key] = count > 0 && only
		return l.ending[key]
	}
	return false
}

// endCall reports app.on("will-quit", f) around f.
func endCall(u *unit, f *parse.Node) bool {
	args := outer(u, f)
	if args == nil || args.Kind != "arguments" {
		return false
	}
	call := u.parents[args]
	c, list := calleeOf(call), argumentsOf(call)
	if c == nil || c.Kind != "member_expression" || !listenMethods[nameOf(c)] || len(list) < 2 || plain(list[1]) != f {
		return false
	}
	event, ok := literal(list[0])
	return ok && endEvents[event] && appObject.MatchString(c.Fields["object"].Text)
}

// removedBy is the first removal that takes a handler or listener of the app
// away from the channel, or else the first one whose channel is not read.
func (l *linker) removedBy(t *record, app, channel string) (r *removal, read bool) {
	var unread *removal
	for _, r := range l.removals {
		if r.site.side != t.site.side || t.site.page || !takesAway(r.site.method, t.site.method) || r.known && r.app != app {
			continue
		}
		read := r.all || slices.Contains(r.names, channel)
		if !read && (!r.open || unread != nil) {
			continue
		}
		if l.comesBefore(r, t) || l.ofAnother(r, t) || l.cleansUp(r, t) {
			continue
		}
		if read {
			return r, true
		}
		unread = r
	}
	return unread, false
}

// comesBefore reports that a function removes first and registers then, both
// itself or through what it calls.
func (l *linker) comesBefore(r *removal, t *record) bool {
	for _, a := range r.places {
		for _, b := range t.places {
			if a.file != b.file || a.start >= b.start {
				continue
			}
			if fn := l.functionOf(a); fn != (loc{}) && fn == l.functionOf(b) {
				return true
			}
		}
	}
	return false
}

// cleansUp reports a removal by the function that registers: in a function it
// makes for later, such as the one it returns, it ends what the same run began;
// and where its channel is not read, it takes only what this function registers.
func (l *linker) cleansUp(r *removal, t *record) bool {
	// within reports that a place of the handler stands in fn itself.
	within := func(t *record, u *unit, fn *parse.Node) bool {
		return slices.ContainsFunc(t.places, func(b loc) bool {
			_, n := l.node(b)
			return b.file == u.file && n != nil && u.function(n) == fn
		})
	}
	for _, a := range r.places {
		u, n := l.node(a)
		if n == nil {
			continue
		}
		own := u.function(n)
		for fn := own; fn != nil; fn = u.function(fn) {
			registers := slices.ContainsFunc(l.records, func(o *record) bool {
				return o.side == r.site.side && takesAway(r.site.method, o.site.method) && within(o, u, fn)
			})
			if registers {
				return within(t, u, fn) && fn != own || r.open && !within(t, u, fn)
			}
		}
	}
	return false
}

// functionOf is the function around a place, the whole module for none.
func (l *linker) functionOf(at loc) loc {
	fn, ok := l.around[at]
	if !ok {
		if u, n := l.node(at); n != nil {
			fn = u.at(u.root)
			if f := u.function(n); f != nil {
				fn = u.at(f)
			}
		}
		if l.around == nil {
			l.around = map[loc]loc{}
		}
		l.around[at] = fn
	}
	return fn
}

// ofAnother reports removeListener of another function than the one that
// listens.
func (l *linker) ofAnother(r *removal, t *record) bool {
	if r.site.method != "removeListener" && r.site.method != "off" {
		return false
	}
	one := func(s *site, e *env, i int) (loc, bool) {
		u, n := l.node(s.at)
		if n == nil || len(argumentsOf(n)) <= i {
			return loc{}, false
		}
		got := l.known(l.read(u, argumentsOf(n)[i], e))
		return func() loc {
			if len(got) == 1 {
				return got[0].at
			}
			return loc{}
		}(), len(got) == 1 && got[0].kind == function
	}
	a, ok := one(&r.site, r.env, 1)
	b, known := one(&t.site, t.env, t.site.listener)
	return ok && known && a != b
}
