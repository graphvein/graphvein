package electron

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

const (
	// Framework and Transport are attributes of every record.
	Framework = "electron"
	Transport = "electron_ipc"

	// AssumePreload: the page loads the preload script that was read (rows
	// EL-B2 to EL-B5).
	AssumePreload = "electron_preload"
	// AssumeWindow: the message goes to a window whose script listens (row
	// EL-L8).
	AssumeWindow = "electron_window"

	// AssumeDescribed: a function whose calls were not read registers an
	// object that names a channel and a handler (row EL-N8).
	AssumeDescribed = "electron_descriptor"

	// AssumeCondition: a condition around a registration holds (row EL-L10).
	AssumeCondition = "electron_condition"

	// AssumeRegistered: the code that registers the handler runs, though the
	// way to it was not read (row EL-L11).
	AssumeRegistered = "electron_registered"

	// AssumeApp: a folder proven for no app runs in the only app (row EL-A4).
	AssumeApp = "electron_app"

	// AssumeUncalled: a function that nothing calls runs (row EL-L12).
	AssumeUncalled = "electron_uncalled"

	// AssumeRemoved: a handler that the app removes is there when the message
	// is sent (row EL-L13).
	AssumeRemoved = "electron_removed"
)

// confidences are those of the assumptions: the lower bound of what was
// judged by hand, at most 0.9, and 0.3 for one that was not judged on enough
// links (docs/extract/electron-ipc.md).
var confidences = map[string]float64{AssumePreload: 0.6, AssumeWindow: 0.6, AssumeDescribed: 0.3, AssumeCondition: 0.3, AssumeRegistered: 0.9, AssumeApp: 0.3, AssumeUncalled: 0.3, AssumeRemoved: 0.3}

type assumption struct{ id, text string }

func assumePreload(x *exposure, others bool, member string) assumption {
	if others {
		return assumption{AssumePreload, fmt.Sprintf("The link assumes that the page loads the preload script %s, the only one that sets %s.", x.at.file, member)}
	}
	return assumption{AssumePreload, fmt.Sprintf("The link assumes that the page loads the preload script %s, the only one that sets window.%s.", x.at.file, x.name)}
}

func assumeWindow(file, channel string) assumption {
	return assumption{AssumeWindow, fmt.Sprintf("The link assumes that the message goes to a window that runs %s, the only file that listens to %q.", file, channel)}
}

func assumeDescribed(by string, line int, file string, at int) assumption {
	return assumption{AssumeDescribed, fmt.Sprintf("The link assumes that the ipcMain call at %s:%d registers the handler written at %s:%d.", by, line, file, at)}
}

// assumeCondition names a condition around a message or a listener. Whether it
// must hold or fail is not said: it may stand before a return.
func assumeCondition(l *linker, at loc, does string) assumption {
	_, n := l.node(at)
	text := ""
	if c := plain(n); c != nil && !strings.HasSuffix(c.Kind, "_statement") {
		text = " `" + short(c.Text) + "`"
	}
	return assumption{AssumeCondition, fmt.Sprintf("The link assumes that the condition%s at %s doesn't stop the app from %s.", text, placeOf(at, n), does)}
}

func assumeUncalled(l *linker, fn loc) assumption {
	u, n := l.node(fn)
	f, _ := l.nameFor(u, n)
	return assumption{AssumeUncalled, fmt.Sprintf("Graphvein found no call of %s() at %s, which registers this handler. The link assumes that it runs.", f.shown, placeOf(fn, n))}
}

func assumeRemoved(l *linker, r *removal) assumption {
	_, n := l.node(r.site.at)
	what, is := "handler", "registered"
	if r.site.side == listens || r.site.method != "removeHandler" {
		what, is = "listener", "added"
	}
	return assumption{AssumeRemoved, fmt.Sprintf("%s removes this %s. The link assumes that it is %s when the message is sent.", placeOf(r.site.at, n), what, is)}
}

// removesUnread is what a text says of a removal whose channel is not read.
func removesUnread(l *linker, r *removal) string {
	_, n := l.node(r.site.at)
	what := "handlers"
	if r.site.side == listens || r.site.method != "removeHandler" {
		what = "listeners"
	}
	return fmt.Sprintf(" %s removes %s under a name that Graphvein can't read.", placeOf(r.site.at, n), what)
}

func assumeRegistered(l *linker, at loc) assumption {
	_, n := l.node(at)
	return assumption{AssumeRegistered, fmt.Sprintf("The link assumes that the code at %s, which registers this handler, runs.", placeOf(at, n))}
}

func assumeApp(home, app string) assumption {
	in := "the app in " + app + "/"
	if app == "." {
		in = "the app at the top of the repository"
	}
	code := "the code in " + home + "/"
	if home == "." {
		code = "the code at the top of the repository"
	}
	return assumption{AssumeApp, fmt.Sprintf("The link assumes that %s runs in %s.", code, in)}
}

// assumeWay names a condition on the way to a registration with its text:
// "`registerMac()`, which runs only if `isMac` (src/main.ts:12), runs".
func assumeWay(l *linker, w proof) assumption {
	u, cond := l.node(w.condition)
	_, call := l.node(w.calls)
	what := "the registration"
	if call != nil {
		if c := calleeOf(call); call.Kind == "call_expression" && c != nil {
			what = "`" + short(c.Text) + "(" + map[bool]string{true: "", false: "…"}[len(argumentsOf(call)) == 0] + ")`"
		} else {
			what = "`" + short(call.Text) + "`"
		}
	}
	c, holds := plain(cond), w.holds
	for c != nil && c.Kind == "unary_expression" && hasToken(c, "!") {
		c, holds = plain(c.Fields["argument"]), !holds
	}
	if c == nil {
		return assumption{AssumeCondition, "The link assumes that " + what + ", which is under a condition, runs."}
	}
	when := "only if `" + short(c.Text) + "`"
	switch p := outer(u, cond); {
	case p != nil && p.Kind == "switch_statement":
		when = "only in one case of `switch (" + short(c.Text) + ")`"
	case p != nil && p.Kind == "for_in_statement":
		when = "once for each of `" + short(c.Text) + "`"
	case !holds:
		when = "only if not `" + short(c.Text) + "`"
	}
	return assumption{AssumeCondition, fmt.Sprintf("The link assumes that %s, which runs %s (%s), runs.", what, when, placeOf(w.condition, cond))}
}

func short(s string) string {
	s = strings.ToValidUTF8(strings.Join(strings.Fields(s), " "), "")
	if r := []rune(s); len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return s
}

func placeOf(at loc, n *parse.Node) string {
	if n == nil {
		return at.file
	}
	return fmt.Sprintf("%s:%d", at.file, n.Row+1)
}

func targetLine(l *linker, r *record) int {
	return l.nodes[r.node].Span.StartLine
}

var sideWords = map[side]string{handles: "to_main", calls: "to_main", listens: "to_window", posts: "to_window"}

// Statuses lists every status of a message.
var Statuses = []string{statusLinked, statusDynamic, statusAmbiguous, statusUnmatched, statusTestOnly, statusWrapper, statusHandlerUnread, statusOtherMethod, statusPageHandler, statusBridgeUnread, statusSeveral, statusAppUnknown, statusNotLetThrough}

// names of the records: what the code calls.
var methodWords = map[string]string{
	"handle": "HANDLE", "handleOnce": "HANDLE", "on": "ON", "once": "ON", "addListener": "ON", "prependListener": "ON", "prependOnceListener": "ON",
	"invoke": "INVOKE", "send": "SEND", "sendSync": "SEND", "postMessage": "SEND", "emit": "EMIT", "sendToFrame": "SEND", "reply": "SEND", "": "CALL",
}

func (l *linker) emit() {
	repeats := map[string]int{}
	for _, r := range l.records {
		u, n := l.node(r.at)
		if n == nil || r.hidden {
			continue
		}
		owner, ownerName := l.owner(r.at.file, spanOf(n))
		word := "(none)"
		switch {
		case len(r.names) == 1 && !r.open:
			word = r.names[0]
		case r.member != "":
			word = r.member
		default:
			if su, sn := l.node(r.site.at); sn != nil && su != nil {
				if args := argumentsOf(sn); r.site.channel < len(args) {
					word = clients.Compact(args[r.site.channel].Text)
				}
			}
		}
		if len(word) > 200 {
			word = word[:200]
		}
		name := methodWords[r.site.method] + " " + strings.ToValidUTF8(word, "")
		kind := "ipc_call"
		if r.side == handles || r.side == listens {
			kind = "ipc_command"
			if r.side == listens {
				name = "LISTEN " + strings.ToValidUTF8(word, "")
			}
		}
		qualified := facts.Join(ownerName, name)
		k := kind + "\x00" + r.at.file + "\x00" + qualified
		repeats[k]++
		if i := repeats[k]; i > 1 {
			qualified += fmt.Sprintf("@%d", i)
		}
		r.identity = facts.ID(kind, r.at.file, qualified)
		span := spanOf(n)
		attrs := map[string]any{"framework": Framework, "transport": Transport, "direction": sideWords[r.side], "command": nil}
		if r.site.method != "" && len(r.also) == 0 {
			attrs["method"] = r.site.method
		}
		if len(r.names) == 1 && !r.open {
			attrs["command"] = r.names[0]
		}
		if r.test {
			attrs["scope"] = "test"
		}
		if len(l.apps.folders) > 1 && r.appKnown {
			attrs["app"] = r.app
		}
		if r.open && !r.wrapper {
			l.unread[r.site.at.file] = true
			l.unread[r.at.file] = true
		}
		r.node = len(l.nodes)
		l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: kind, Level: 4, Identity: r.identity, Name: name, QualifiedName: qualified, File: r.at.file, Span: &span, ContentHash: contract.ContentHash([]byte(n.Text)), Attributes: attrs})
		l.edges = append(l.edges, facts.Edge("contains", owner, r.identity, r.at.file, span))
		if kind == "ipc_command" {
			if r.site.page {
				attrs["one_page"] = true
			}
			l.emitHandler(r, u, attrs, span)
			if r.open && !r.test {
				l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: r.at.file, Severity: "info", Code: "electron_channel_unread",
					Message: fmt.Sprintf("%s:%d: the channel of this %s call is built when the code runs.", r.at.file, span.StartLine, r.site.method)})
			}
		}
	}
	l.silentBridges()
	for _, r := range l.records {
		if r.identity != "" && (r.side == calls || r.side == posts) {
			l.emitCall(r)
		}
	}
}

// owner is the innermost function or constant around a span, else the file.
func (l *linker) owner(file string, s contract.Span) (string, string) {
	owner, name := facts.ID("file", file, file), ""
	var closest *contract.Span
	for _, n := range l.in.TypeScript[file].Nodes {
		o := n.Span
		if o == nil {
			continue
		}
		starts := o.StartLine < s.StartLine || o.StartLine == s.StartLine && o.StartColumn <= s.StartColumn
		ends := o.EndLine > s.EndLine || o.EndLine == s.EndLine && o.EndColumn >= s.EndColumn
		if starts && ends && (closest == nil || o.StartLine > closest.StartLine || o.StartLine == closest.StartLine && o.StartColumn >= closest.StartColumn) {
			owner, name, closest = n.Identity, n.QualifiedName, o
		}
	}
	return owner, name
}

// functionNode is the record of a function, "" for one without a name.
func (l *linker) functionNode(at loc) string {
	_, n := l.node(at)
	if n == nil {
		return ""
	}
	s := spanOf(n)
	found := ""
	for _, d := range l.in.TypeScript[at.file].Nodes {
		if d.Kind != "function" && d.Kind != "method" || d.Span == nil || d.Span.EndLine != s.EndLine || d.Span.EndColumn != s.EndColumn || d.Span.StartLine > s.StartLine {
			continue
		}
		if found != "" {
			return ""
		}
		found = d.Identity
	}
	return found
}

// emitHandler names the function that answers a channel (rows EL-H1 to EL-H3).
func (l *linker) emitHandler(r *record, u *unit, attrs map[string]any, span contract.Span) {
	attrs["handler"] = nil
	su, sn := l.node(r.site.at)
	if sn == nil {
		return
	}
	args := argumentsOf(sn)
	if r.site.listener >= len(args) {
		return
	}
	given := r.handler
	if r.described {
		attrs["handler_inline"] = true
		a := assumeDescribed(r.site.at.file, spanOf(sn).StartLine, r.at.file, span.StartLine)
		attrs["assumes"], attrs["assumption_texts"] = []string{a.id}, []string{a.text}
	} else {
		given = l.read(su, args[r.site.listener], r.env)
	}
	var found []value
	for _, v := range given {
		if v.kind != parameter && v.kind != function {
			// One of the values is not read.
			return
		}
	}
	for _, v := range l.known(given) {
		if v.kind != function {
			return
		}
		if !slices.ContainsFunc(found, func(f value) bool { return f.at == v.at }) {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		return
	}
	f := found[0]
	if inner, ok := l.handedOn(f, r.env, r.side == handles && listenMethods[r.site.method]); ok && !r.described {
		tag("EL-H3")
		f = inner
	}
	if id := l.functionNode(f.at); id != "" {
		tag("EL-H1")
		attrs["handler"] = id
		delete(attrs, "handler_inline")
		l.edges = append(l.edges, facts.Edge("exposes_command", id, r.identity, r.at.file, span))
		return
	}
	tag("EL-H2")
	attrs["handler_inline"] = true
	if _, n := l.node(f.at); n != nil && (f.at.file != r.at.file || f.at.start < r.at.start || f.at.end > r.at.end) {
		attrs["handler_file"], attrs["handler_line"] = f.at.file, int(n.Row)+1
	}
}

// handedOn finds the function that a wrapper's own handler calls, when it is
// what the wrapper's caller gives: `ipcMain.handle(channel, (e, ...a) => {
// check(e); return listener(e, ...a) })`.
func (l *linker) handedOn(f value, e *env, listener bool) (value, bool) {
	u, n := l.node(f.at)
	outer := (*parse.Node)(nil)
	if n != nil {
		outer = u.function(n)
	}
	if outer == nil {
		return value{}, false
	}
	var found []value
	back := 0
	for _, c := range u.calls {
		if !u.inside(c, n) || c == n {
			continue
		}
		result := givenBack(u, c, n)
		if p := u.parents[c]; result == 0 && listener && p != nil && p.Kind == "expression_statement" {
			// Nothing takes what a listener gives back.
			result = 1
		}
		if result == 0 || result < back {
			continue
		}
		root := calleeOf(c)
		for root != nil && root.Kind == "member_expression" {
			root = plain(root.Fields["object"])
		}
		if root == nil || root.Kind != "identifier" {
			continue
		}
		d := u.lookup(root, root.Text)
		if d == nil || d.kind != declParameter && d.kind != declLoop || u.inside(d.node, n) {
			continue
		}
		if result > back {
			// What it gives back counts before what it only waits for.
			found, back = nil, result
		}
		for _, v := range l.read(u, calleeOf(c), e) {
			if v.kind != function {
				// Its caller gives something that is not read.
				found = append(found, value{}, value{})
				continue
			}
			if !slices.ContainsFunc(found, func(o value) bool { return o.at == v.at }) {
				found = append(found, v)
			}
		}
	}
	if len(found) != 1 {
		return value{}, false
	}
	return found[0], true
}

func (l *linker) emitCall(r *record) {
	attrs, span := l.nodes[r.node].Attributes, *l.nodes[r.node].Span
	attrs["status"], attrs["conditional"] = r.status, false
	attrs["form"] = "direct"
	var assumes []assumption
	switch {
	case r.member != "":
		attrs["form"], attrs["bridge"] = "bridge", r.member
		if r.via != nil {
			attrs["preload"] = r.via.at.file
			others := false
			for _, x := range l.exposures {
				others = others || x != r.via && x.name == r.via.name && x.app == r.via.app && x.at.file != r.via.at.file
			}
			assumes = append(assumes, assumePreload(r.via, others, r.member))
		}
	case r.through != loc{}:
		attrs["form"] = "wrapper"
	}
	if r.through != (loc{}) {
		if id := l.functionNode(r.through); id != "" {
			attrs["wrapper_identity"] = id
		}
	}
	if r.wrapper {
		attrs["wrapper"] = true
		return
	}
	if len(r.several) > 1 {
		attrs["channels"] = r.several
		return
	}
	for _, p := range []struct {
		name string
		at   loc
	}{{"unread_at", r.unreadAt}, {"condition_at", r.refused}, {"condition_at", r.unsure}} {
		if p.at != (loc{}) && (p.name != "unread_at" || r.status == statusHandlerUnread) {
			_, n := l.node(p.at)
			attrs[p.name] = placeOf(p.at, n)
		}
	}
	if len(r.matches) > 1 {
		attrs["conditional"] = true
		var list []any
		for _, m := range r.matches {
			entry := map[string]any{"command": nil, "status": m.status, "conditional": true}
			if m.name != "" {
				entry["command"] = m.name
			}
			if len(m.targets) > 0 {
				entry["target"] = m.targets[0].identity
			}
			list = append(list, entry)
		}
		attrs["alternatives"] = list
	}
	var candidates []string
	linked := map[string]bool{}
	targets := map[string]bool{}
	for _, m := range r.matches {
		for _, t := range m.targets {
			targets[t.identity] = true
		}
	}
	common, said := assumes, []assumption(nil)
	for _, m := range r.matches {
		if m.status == r.status {
			for _, c := range m.candidates {
				candidates = append(candidates, c.identity)
			}
		}
		for _, t := range m.targets {
			if linked[t.identity] {
				continue
			}
			linked[t.identity] = true
			e := facts.Edge("invokes_command", r.identity, t.identity, r.at.file, span)
			// What the link to another handler assumes says nothing of this one.
			rests := slices.Clone(common)
			// own is an assumption about this handler: with several handlers the
			// text names the one it is about.
			own := func(a assumption) {
				if len(targets) > 1 {
					_, n := l.node(t.at)
					a.text = strings.Replace(a.text, "The link assumes", "The link to the handler at "+placeOf(t.at, n)+" assumes", 1)
				}
				rests = append(rests, a)
			}
			if t.described {
				by := t.site
				for _, o := range t.also {
					if handleMethods[o.method] == (r.site.method == "invoke") {
						by = *o
					}
				}
				if handleMethods[t.site.method] == (r.site.method == "invoke") {
					by = t.site
				}
				_, sn := l.node(by.at)
				rests = append(rests, assumeDescribed(by.at.file, int(sn.Row)+1, t.at.file, targetLine(l, t)))
			}
			if r.side == posts {
				rests = append(rests, assumeWindow(t.at.file, m.name))
			}
			if w := t.way; r.side != posts && !t.described && t.condition == (loc{}) && !w.ok && !t.test {
				if w.condition != (loc{}) {
					tag("EL-L10")
					own(assumeWay(l, w))
				} else if w.uncalled != (loc{}) {
					tag("EL-L12")
					own(assumeUncalled(l, w.uncalled))
				} else {
					tag("EL-L11")
					own(assumeRegistered(l, t.site.at))
				}
			}
			if t.condition != (loc{}) {
				own(assumeCondition(l, t.condition, map[bool]string{true: "adding this listener", false: "registering this handler"}[t.side == listens || listenMethods[t.site.method]]))
			}
			removed, read := l.removedBy(t, r.app, m.name)
			if read {
				tag("EL-L13")
				own(assumeRemoved(l, removed))
			}
			if r.condition != (loc{}) {
				rests = append(rests, assumeCondition(l, r.condition, "sending this message"))
			}
			for _, home := range slices.Compact([]string{r.assumed, t.assumed}) {
				if home != "" {
					tag("EL-A4")
					rests = append(rests, assumeApp(home, r.app))
				}
			}
			if removed != nil && !read {
				// It may be this one: that alone makes no link doubtful, but it
				// takes the fact.
				tag("EL-L13")
				if len(rests) == 0 {
					own(assumeRegistered(l, t.site.at))
				}
				i := max(0, slices.IndexFunc(rests, func(a assumption) bool { return a.id == AssumeRegistered }))
				rests[i].text += removesUnread(l, removed)
			}
			for i, a := range rests {
				if c := confidences[a.id]; i == 0 || c < e.Confidence {
					e.Provenance, e.Confidence = "inferred", c
				}
			}
			for _, a := range rests {
				// One text may be the other with a removal added: it stands once.
				i := slices.IndexFunc(said, func(o assumption) bool {
					return o.id == a.id && (strings.HasPrefix(o.text, a.text) || strings.HasPrefix(a.text, o.text))
				})
				if i < 0 {
					said = append(said, a)
				} else if len(a.text) > len(said[i].text) {
					said[i] = a
				}
			}
			l.edges = append(l.edges, e)
		}
	}
	if len(candidates) > 0 {
		sort.Strings(candidates)
		candidates = slices.Compact(candidates)
		attrs["candidates"] = candidates[:min(len(candidates), 10)]
	}
	if assumes = said; len(linked) > 0 && len(assumes) > 0 {
		var ids, texts []string
		for _, a := range assumes {
			ids, texts = append(ids, a.id), append(texts, a.text)
		}
		attrs["assumes"], attrs["assumption_texts"] = ids, texts
	}
}

// givenBack is 2 for a call whose result the function fn gives back, itself or
// through a constant, 1 for one it waits for, else 0.
func givenBack(u *unit, call, fn *parse.Node) int {
	waits := 0
	for x, p := call, u.parents[call]; p != nil && u.inside(p, fn); x, p = p, u.parents[p] {
		switch p.Kind {
		case "return_statement":
			if u.function(p) == fn {
				return 2
			}
			return waits
		case "await_expression":
			waits = 1
		case "variable_declarator":
			name := p.Fields["name"]
			for _, r := range returnsOf(u, fn) {
				if name != nil && name.Kind == "identifier" && plain(r) != nil && plain(r).Text == name.Text {
					return 2
				}
			}
			return waits
		case "arrow_function":
			if p == fn && x == p.Fields["body"] && x.Kind != "statement_block" {
				return 2
			}
			if p == fn {
				return waits
			}
		case "arguments", "if_statement":
			// Such as Promise.resolve(run()), or a test.
			if p.Kind == "if_statement" {
				return 0
			}
		case "statement_block", "expression_statement":
			return waits
		}
	}
	return waits
}

// silentBridges notes each name of window whose functions send messages and of
// which no page call was read (row EL-B8).
func (l *linker) silentBridges() {
	l.exposedFunction(loc{})
	sends := map[*exposure]bool{}
	for _, r := range l.records {
		if r.side != calls || r.via != nil {
			continue
		}
		u, n := l.node(r.site.at)
		if n == nil {
			continue
		}
		for fn := u.function(n); fn != nil; fn = u.function(fn) {
			if x := l.exposedBy[u.at(fn)]; x != nil {
				sends[x] = true
			}
		}
	}
	type name struct{ app, name string }
	called, noted := map[name]bool{}, map[name]bool{}
	for _, x := range l.exposures {
		called[name{x.app, x.name}] = called[name{x.app, x.name}] || x.called
	}
	for _, x := range l.exposures {
		k := name{x.app, x.name}
		if !sends[x] || called[k] || noted[k] {
			continue
		}
		noted[k] = true
		tag("EL-B8")
		_, n := l.node(x.at)
		l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: x.at.file, Severity: "info", Code: "electron_bridge_unread",
			Message: fmt.Sprintf("%s: No page call of window.%s was read.", placeOf(x.at, n), x.name)})
	}
}
