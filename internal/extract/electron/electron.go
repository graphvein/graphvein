// Package electron links the messages between the windows and the main
// process of Electron apps (ADR 0155, docs/extract/electron-ipc.md): one
// ipc_command node per handler or listener of a channel, one ipc_call node per
// message sent, and an invokes_command edge when the channel's name leads to
// the handler in the same app. A form no row covers goes to the single default
// branch EL-D: nothing is claimed.
//
// The records are those of Tauri commands (ADR 0038); the attributes framework
// and transport tell them apart. The package parses the files that take part
// again at link time, so nothing it decides is cached.
package electron

import (
	"bytes"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Input carries the link-time inventories the linker reads.
type Input struct {
	TypeScript map[string]facts.Facts
	Modules    *typescript.ModuleResolver
	Sources    map[string][]byte
	Tests      testscope.Rules
	// Cache and Hashes, the content hash of every source, let a run take what
	// the last one found; both may be absent.
	Cache  Cache
	Hashes map[string]string
	// Trees are those of the scripts this run parsed; may be absent.
	Trees *Trees
}

// Result is what one run gives.
type Result struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
	// Read are the files that import ipcMain or ipcRenderer and of whose
	// messages every channel was read.
	Read map[string]bool
}

type linker struct {
	in          Input
	nodes       []contract.Node
	edges       []contract.Edge
	diagnostics []contract.Diagnostic

	// tests and loadsOf keep what was asked of a file.
	tests   map[string]bool
	loadsOf map[string][]string
	// subpaths are the `imports` of the manifests, by folder.
	subpaths map[string]map[string]string
	// objectBits are what the objects hold in one round of findUses.
	objectBits map[objectKey]int

	parser *parse.Session
	// packed are the trees that were used, storedTrees those of the last run.
	packed      map[string][]byte
	storedTrees map[string][]byte
	units       map[string]*unit
	unitBytes   int
	steps       int
	// cut says that a reading reached its limit, work counts what was expanded.
	cut  bool
	work int
	// restsOn are the files the result rests on, words the patterns looked
	// for in all files.
	restsOn, words map[string]bool
	// crossing says that the imports between the folders of manifests were
	// looked at, blind that imports that lead nowhere were.
	crossing, blind bool
	manifests       []string
	// What the manifests declare and are called, and the imports of each app
	// that lead nowhere.
	depends  map[string]map[string]bool
	packages map[string]bool
	mains    map[string]string
	// components are the names of the component files.
	components map[string]bool
	blindIn    map[string]blindSpots
	// beside says which scripts Node runs beside the app (beside.go),
	// toolLoaders what loads such a script.
	beside      map[string]bool
	besideOrder []string
	toolLoaders map[string][]string
	// full are the calls that gave a parameter more values than are kept.
	full []opening
	// near keeps the reading out of files that never name Electron: only an
	// object of Electron is looked for.
	near  bool
	names map[string]bool

	// flow holds what the calls that were read give to parameters: objects
	// of Electron and functions, by parameterKey.
	flow map[string][]value
	// callersOf are the callers of the functions that were asked for.
	callersOf map[loc][]pageCall
	omits     map[defaultUse]bool
	hands     map[loc]bool
	// importers are the files that import a name, by the exported name.
	importers map[string][]importer
	// importersTo are their places in that list, by name and imported file.
	importersTo map[string]map[string][]int
	// passing are the files that export again what another file exports.
	passing map[string][]string
	// received are the files with a parameter a function is given to.
	received map[loc]map[string]bool

	sites     []site
	exposures []*exposure
	// pages are the calls of functions and methods that a page reaches
	// through a name of window.
	pages   []pageCall
	records []*record
	// removals take handlers away again (removed.go).
	removals []*removal
	// ending are the functions that only run when the app ends, around the
	// function around a place.
	ending map[loc]bool
	// endNames are the names in what runs at the end.
	endNames map[string]bool
	around   map[loc]loc
	// sorted are the scripts in order.
	sorted []string
	// exposed are the functions that preload scripts give the page.
	exposed   map[loc]bool
	exposedBy map[loc]*exposure
	apps      apps
	unread    map[string]bool

	// What was read of classes and constants.
	fields     map[fieldKey]field
	extends    map[string][]string
	subclasses map[loc][]loc
	types      map[string]value
	changes    map[loc]change
	lists      map[listKey][]value
	closedFor  map[fieldKey]bool
	loadedBy   map[string]map[string]bool
	proofs     map[loc]proof

	uses
}

// site is a call of a method of ipcMain, ipcRenderer or a page's contents.
type site struct {
	at loc
	// method is "handle", "on", "invoke", "send" or another of the names in
	// forms.
	method string
	side   side
	// channel and listener are the positions of the arguments.
	channel, listener int
	// page marks a handler of one page (webContents.ipc).
	page bool
	// given marks a site whose object of Electron is known by its value, not by
	// its form: every caller that gives the channel must also give it.
	given bool
	// untold marks a handler without a channel that is read: on a parameter that
	// only its type calls Electron's, or for every message of a page.
	untold bool
	// via is set when a page calls the method itself through a bridge that
	// hands messages on (row EL-B5).
	via *exposure
	// work is the linker's count when the site's expansion began, stopped
	// that it reached the limit.
	work    int
	stopped bool
}

type side int

const (
	// handles registers a handler in the main process, listens a listener
	// in a window; calls sends to the main process, posts to a window.
	handles side = iota
	listens
	calls
	posts
)

// exposure is one name that a preload script gives the page.
type exposure struct {
	name string
	at   loc
	// value is what the name holds, read under env.
	value loc
	env   *env
	app   string
	// appKnown is false for a script in none of several apps.
	appKnown bool
	// called says that a page's call was read.
	called bool
	// members keeps what was read of it, by the way from the name.
	members map[string][]value
}

type pageCall struct {
	at  loc
	via *exposure
	// member is the way from window, "window.desktop.open".
	member string
	// target is the function the call runs, others are those it may run
	// instead.
	target loc
	others []loc
	// env holds the choices the function that is called was made under.
	env *env
	// from is where the target takes what is asked for: the site, or the call
	// before this one; need is the parameter.
	from loc
	need value
	// sole marks a caller that counts only because it is the only one.
	sole bool
	// mixed marks a call that may run something that was not read instead.
	mixed bool
	// by is the condition that chose the function that is called.
	by loc
}

func setOf(names ...string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

var (
	listenMethods = setOf("on", "once", "addListener", "prependListener", "prependOnceListener")
	handleMethods = setOf("handle", "handleOnce")
	callMethods   = setOf("invoke", "send", "sendSync", "postMessage")
)

// Link emits the records of every Electron app of the repository. It does
// nothing in a repository that never names the package.
func Link(in Input) Result {
	l := &linker{in: in, tests: map[string]bool{}, loadsOf: map[string][]string{}, packed: map[string][]byte{}, units: map[string]*unit{}, names: map[string]bool{}, flow: map[string][]value{}, callersOf: map[loc][]pageCall{}, omits: map[defaultUse]bool{}, hands: map[loc]bool{}, received: map[loc]map[string]bool{}, unread: map[string]bool{},
		fields: map[fieldKey]field{}, subclasses: map[loc][]loc{}, types: map[string]value{}, changes: map[loc]change{}, restsOn: map[string]bool{}, words: map[string]bool{}, lists: map[listKey][]value{}}
	defer func() {
		if l.parser != nil {
			l.parser.Close()
		}
	}()
	var start, tests []string
	for _, file := range l.scripts() {
		if !namesElectron(in.Sources[file]) {
			continue
		}
		if l.test(file) {
			tests = append(tests, file)
		} else {
			start = append(start, file)
		}
	}
	if len(start) == 0 {
		return Result{}
	}
	if r, ok := l.again(); ok {
		return r
	}
	for _, file := range append(slices.Clone(start), tests...) {
		l.rests(file)
	}
	l.indexImports()
	l.flows(start)
	l.findSites(slices.DeleteFunc(slices.Clone(tests), func(file string) bool { return !ipcUse.Match(in.Sources[file]) }))
	l.apps = l.findApps()
	l.findExposures()
	l.findPages()
	for i := range l.sites {
		l.expand(&l.sites[i], nil, nil, 0)
	}
	l.pageRecords()
	l.findUses()
	l.findRemovals()
	l.match()
	l.emit()
	sort.Slice(l.nodes, func(i, j int) bool { return l.nodes[i].Identity < l.nodes[j].Identity })
	read := map[string]bool{}
	for _, file := range append(start, tests...) {
		read[file] = !l.unread[file]
	}
	r := Result{Nodes: l.nodes, Edges: l.edges, Diagnostics: l.diagnostics, Read: read}
	l.remember(r)
	l.rememberTrees()
	return r
}

var electronName = regexp.MustCompile(`["'](?:electron(?:/(?:main|renderer|common))?|@electron-toolkit/preload)["']`)

var ipcUse = regexp.MustCompile(`\bipc(?:Main|Renderer)\s*\.`)

func namesElectron(source []byte) bool {
	return bytes.Contains(source, []byte("electron")) && electronName.Match(source)
}

func (l *linker) test(file string) bool {
	yes, ok := l.tests[file]
	if !ok {
		yes = testscope.Classify(file, l.in.Tests) == testscope.Test
		l.tests[file] = yes
	}
	return yes
}

func (l *linker) indexImports() {
	l.importers = map[string][]importer{}
	for _, file := range facts.Paths(l.in.TypeScript) {
		if l.test(file) {
			continue
		}
		seen := map[string]bool{}
		if scriptFile(file) {
			for _, module := range dynamicLoads(l.in.Sources[file]) {
				if !seen["*\x00"+module] {
					seen["*\x00"+module] = true
					l.importers["*"] = append(l.importers["*"], importer{file, module})
				}
			}
		}
		for _, imp := range l.in.TypeScript[file].Imports {
			for _, export := range imp.Bindings {
				if key := export + "\x00" + imp.Module; !seen[key] {
					seen[key] = true
					l.importers[export] = append(l.importers[export], importer{file, imp.Module})
				}
			}
		}
	}
}

func parameterKey(fn loc, index int, steps []string) string {
	return fn.file + ":" + strconv.Itoa(int(fn.start)) + "#" + strconv.Itoa(index) + "." + strings.Join(steps, ".")
}

// given are the values the calls that were read give to a parameter.
func (l *linker) given(v value) []value {
	var out []value
	for n := len(v.path); n >= 0; n-- {
		from := l.flow[parameterKey(v.at, v.index, v.path[:n])]
		if len(from) == 0 {
			continue
		}
		l.steps = 0
		for _, got := range l.follow(from, v.path[n:], 0) {
			if got.kind != unknown {
				out = append(out, got)
			}
		}
	}
	return out
}

// known replaces parameters by what is given to them.
func (l *linker) known(list []value) []value {
	var out []value
	for _, v := range list {
		if v.kind == parameter {
			given := l.given(v)
			if len(given) == 0 {
				if t, ok := l.typed(v); ok {
					l.steps = 0
					given = l.follow(one(t), v.path, 0)
				}
			}
			out = append(out, given...)
			if u, n := l.node(v.fallback); n != nil {
				l.steps = 0
				for _, x := range l.eval(u, n, v.env, 0) {
					x.byDefault = &defaultUse{fn: v.at, index: v.index}
					out = append(out, x)
				}
			}
			continue
		}
		out = append(out, v)
	}
	return out
}

// maxGiven bounds the values kept for one parameter.
const maxGiven = 40

// handing is a call that gives an object of Electron, a function that sends or
// handles messages, or one of its own function's parameters to another.
type handing struct {
	call  loc
	gifts []gift
	// callee is read when one of the gifts is known to matter.
	callee []value
	asked  bool
}

type gift struct {
	index int
	path  []string
	value value
}

// flows follows the objects of Electron, and the functions that take a
// channel, through the arguments of calls, from the files that import the
// package (row EL-M3).
func (l *linker) flows(start []string) {
	reached := map[string]bool{}
	var list []*handing
	next := start
	for changed := true; changed || len(next) > 0; {
		files := next
		next = nil
		for _, file := range files {
			reached[file] = true
		}
		l.each(files, func(u *unit) {
			for _, name := range l.carrying(u) {
				for _, file := range l.importersOf(u.file, name) {
					if !reached[file] && !l.test(file) {
						reached[file] = true
						next = append(next, file)
					}
				}
			}
			for _, n := range l.constructions(u) {
				if h := l.handing(u, n); h != nil {
					list = append(list, h)
				}
			}
		})
		changed = false
		for _, h := range list {
			if l.pass(h, func(file string) {
				if !reached[file] && !l.test(file) {
					reached[file] = true
					next = append(next, file)
				}
			}) {
				changed = true
			}
		}
	}
	files := make([]string, 0, len(reached))
	for file := range reached {
		files = append(files, file)
	}
	// Files that send to a page they got from another file.
	l.lookFor(toPage)
	for _, file := range l.scripts() {
		if source := l.in.Sources[file]; !reached[file] && scriptFile(file) && !l.test(file) && bytes.Contains(source, []byte("webContents")) && toPage.Match(source) {
			l.rests(file)
			files = append(files, file)
		}
	}
	sort.Strings(files)
	l.reached = files
	l.findSites(files)
}

var toPage = regexp.MustCompile(`\bwebContents\s*[?!]?\s*\.\s*(?:send|postMessage|sendToFrame)\s*\(`)

// carrying are the names of a module that hold an object of Electron: a file
// that imports one may use it without naming the package.
func (l *linker) carrying(u *unit) []string {
	var out []string
	scope := u.scope(u.root)
	for _, name := range slices.Sorted(maps.Keys(scope)) {
		d := scope[name]
		if d.kind == declClass {
			// An instance may reach a file by its type alone.
			l.near = true
			if l.classHolds(u.at(d.node), 0) != 0 {
				out = append(out, name)
			}
			l.near = false
			continue
		}
		if d.kind != declVariable && d.kind != declFunction && d.kind != declImport {
			continue
		}
		l.near, l.steps = true, 0
		values := l.declared(u, d, nil, 0)
		if d.kind == declFunction {
			for _, r := range returnsOf(u, d.node) {
				values = append(values, l.read(u, r, nil)...)
			}
		}
		if slices.ContainsFunc(values, func(v value) bool { return l.holds(v, 0) != 0 }) {
			out = append(out, name)
		}
		l.near = false
	}
	for _, c := range l.in.TypeScript[u.file].ExportClauses {
		if isElectron(c.Module) && !c.TypeOnly {
			// export { ipcMain as bus } from "electron", export * from "electron"
			switch {
			case c.Star || c.Namespace:
				out = append(out, "ipcMain", "ipcRenderer", c.Alias)
			case c.Alias != "":
				out = append(out, c.Alias)
			default:
				out = append(out, c.Name)
			}
		}
	}
	return append(out, l.wholeModule(u)...)
}

// wholeModule is "*" for a file whose module.exports is or holds such an object.
func (l *linker) wholeModule(u *unit) []string {
	for _, n := range u.root.Children {
		if n.Kind == "export_statement" && hasToken(n, "default") || n.Kind == "expression_statement" && bytes.Contains([]byte(n.Text[:min(len(n.Text), 40)]), []byte("exports")) {
			l.near = true
			got := l.read(u, exportedValue(n), nil)
			l.near = false
			if slices.ContainsFunc(got, func(v value) bool { return l.holds(v, 0) != 0 }) {
				return []string{"*"}
			}
		}
	}
	return nil
}

func exportedValue(n *parse.Node) *parse.Node {
	if v := n.Fields["value"]; v != nil {
		return v
	}
	if len(n.Children) == 1 && n.Children[0].Kind == "assignment_expression" {
		return n.Children[0].Fields["right"]
	}
	return nil
}

// constructions are the calls and the `new X()` of a file.
func (l *linker) constructions(u *unit) []*parse.Node {
	out := slices.Clone(u.calls)
	out = append(out, u.news...)
	slices.SortFunc(out, func(a, b *parse.Node) int { return int(a.Start) - int(b.Start) })
	return out
}

// handing reads the arguments of one call that may matter.
func (l *linker) handing(u *unit, n *parse.Node) *handing {
	h := &handing{call: u.at(n)}
	for i, a := range argumentsOf(n) {
		switch p := plain(a); {
		case p == nil:
		case p.Kind == "spread_element":
			return nil
		case p.Kind == "identifier" || p.Kind == "member_expression" || p.Kind == "object" || p.Kind == "call_expression" || p.Kind == "new_expression" || p.Kind == "await_expression" || p.Kind == "ternary_expression" || p.Kind == "this" || isFunction(p):
			l.near = true
			got := l.read(u, p, nil)
			l.carried(got, nil, 0, func(path []string, v value) { h.gifts = append(h.gifts, gift{i, path, v}) })
			l.near = false
		}
	}
	if len(h.gifts) == 0 {
		return nil
	}
	return h
}

// pass notes what a call gives to the parameters of what it calls, and
// reports whether that is new.
func (l *linker) pass(h *handing, again func(file string)) bool {
	var gifts []gift
	for _, g := range h.gifts {
		if g.value.kind == parameter {
			l.resolved(g.value, func(more []string, v value) {
				gifts = append(gifts, gift{g.index, append(slices.Clone(g.path), more...), v})
			})
			continue
		}
		gifts = append(gifts, g)
	}
	if len(gifts) == 0 {
		return false
	}
	if !h.asked {
		h.asked = true
		if u, n := l.node(h.call); n != nil {
			h.callee = l.calleeValues(u, n)
		}
	}
	changed := false
	for _, f := range l.known(h.callee) {
		if f.kind != function {
			continue
		}
		for _, g := range gifts {
			key := parameterKey(f.at, g.index, g.path)
			if g.value.kind == function && g.value.at == f.at {
				continue
			}
			if !slices.ContainsFunc(l.flow[key], func(v value) bool {
				return v.kind == g.value.kind && v.text == g.value.text && v.at == g.value.at && (v.byDefault == nil || g.value.byDefault != nil)
			}) {
				if len(l.flow[key]) >= maxGiven {
					if bits := l.holds(g.value, 0); bits != 0 && !slices.ContainsFunc(l.full, func(o opening) bool { return o.at == h.call }) {
						l.full = append(l.full, opening{h.call, bits})
					}
					continue
				}
				changed = true
				g.value.env = nil
				l.flow[key] = append(l.flow[key], g.value)
				if g.value.kind == function {
					if l.received[g.value.at] == nil {
						l.received[g.value.at] = map[string]bool{}
					}
					l.received[g.value.at][f.at.file] = true
				}
				again(f.at.file)
			}
		}
	}
	return changed
}

// resolved reports what is known to be given to a parameter and its members.
func (l *linker) resolved(v value, report func([]string, value)) {
	for _, g := range l.given(v) {
		if g.kind != parameter {
			report(nil, g)
		}
	}
	prefix := parameterKey(v.at, v.index, v.path)
	for _, key := range l.below(prefix) {
		for _, g := range l.flow[key] {
			report(strings.Split(strings.TrimPrefix(strings.TrimPrefix(key, prefix), "."), "."), g)
		}
	}
}

// handsMessages reports a function that may take a channel: only such a
// function is followed as an argument.
func (l *linker) handsMessages(at loc) bool {
	yes, ok := l.hands[at]
	if !ok {
		_, n := l.node(at)
		yes = n != nil && messageWord.MatchString(n.Text)
		l.hands[at] = yes
	}
	return yes
}

var messageWord = regexp.MustCompile(`(?i:ipc|channel)|\.\s*(?:handle|handleOnce|invoke|send|sendSync)\s*\(`)

// runs are the functions a call or a construction runs.
func (l *linker) runs(u *unit, n *parse.Node) []value {
	var out []value
	for _, v := range l.known(l.calleeValues(u, n)) {
		if v.kind == function {
			out = append(out, v)
		}
	}
	return out
}

func (l *linker) calleeValues(u *unit, n *parse.Node) []value {
	if n.Kind != "new_expression" {
		if f := n.Fields["function"]; f != nil && f.Kind == "super" {
			var out []value
			for p := u.parents[n]; p != nil; p = u.parents[p] {
				if p.Fields["body"] == nil || !slices.Contains(u.classes, p) {
					continue
				}
				for _, c := range l.read(u, superOf(p), nil) {
					if c.kind == class {
						out = append(out, l.constructorsOf(c, 0)...)
					}
				}
				break
			}
			return out
		}
		if c := calleeOf(n); c != nil {
			return l.read(u, c, nil)
		}
		return nil
	}
	var out []value
	for _, c := range l.read(u, n.Fields["constructor"], nil) {
		if c.kind == class {
			out = append(out, l.constructorsOf(c, 0)...)
		}
	}
	return out
}

// carried reports the objects of Electron and the functions a value holds,
// with the way to each.
func (l *linker) carried(list []value, steps []string, depth int, report func([]string, value)) {
	for _, v := range list {
		switch v.kind {
		case token, method:
			report(steps, v)
		case instance, self:
			if depth <= 2 && l.holds(v, depth) != 0 {
				report(steps, v)
			}
		case function:
			if l.handsMessages(v.at) {
				report(steps, v)
			}
		case parameter:
			report(steps, v)
			if u, n := l.node(v.fallback); n != nil {
				l.carried(l.read(u, n, v.env), steps, depth+1, func(path []string, x value) {
					x.byDefault = &defaultUse{fn: v.at, index: v.index}
					report(path, x)
				})
			}
		case object:
			if depth > 2 {
				continue
			}
			pairs, _ := l.pairsRead(v)
			for _, p := range pairs {
				l.carried(l.members(one(p), "#1", 0), append(slices.Clone(steps), p.text), depth+1, report)
			}
		}
	}
}

func (l *linker) below(prefix string) []string {
	if !strings.HasSuffix(prefix, ".") {
		prefix += "."
	}
	var out []string
	for key := range l.flow {
		if strings.HasPrefix(key, prefix) && key != prefix {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

// pairsRead are the written properties of an object, also beside parts that
// are not read.
func (l *linker) pairsRead(v value) ([]value, bool) {
	l.steps = 0
	return l.pairs(v, 0)
}

// findSites collects the calls of Electron's message functions in files.
func (l *linker) findSites(files []string) {
	l.each(files, func(u *unit) {
		for _, n := range u.calls {
			if s, ok := l.siteOf(u, n); ok {
				l.sites = append(l.sites, s)
			}
		}
	})
}

func (l *linker) siteOf(u *unit, n *parse.Node) (site, bool) {
	c := calleeOf(n)
	if c == nil || len(argumentsOf(n)) == 0 {
		return site{}, false
	}
	name := nameOf(c)
	s := site{at: u.at(n), listener: 1}
	relevant := listenMethods[name] || handleMethods[name] || callMethods[name] || name == "emit" || name == "sendToFrame" || name == "reply" || name == "exposeInMainWorld"
	if c.Kind == "member_expression" && listenMethods[name] {
		event, ok := literal(argumentsOf(n)[0])
		if !ok && l.contents(u, c.Fields["object"], 0) {
			ok = !slices.ContainsFunc(l.known(l.read(u, argumentsOf(n)[0], nil)), func(v value) bool { return v.kind == text })
			event = "ipc-message"
		}
		if ok && (event == "ipc-message" || event == "ipc-message-sync") {
			tag("EL-M6")
			s.method, s.side, s.untold = name, handles, true
			return s, true
		}
	}
	if c.Kind == "member_expression" && relevant {
		o := plain(c.Fields["object"])
		switch {
		case (listenMethods[name] || handleMethods[name]) && o.Kind == "member_expression" && nameOf(o) == "ipc" && l.contents(u, o.Fields["object"], 0):
			tag("EL-M4")
			s.method, s.side, s.page = name, handles, true
			return s, true
		case (name == "send" || name == "postMessage") && l.contents(u, o, 0):
			tag("EL-P1")
			s.method, s.side = name, posts
			return s, true
		case name == "sendToFrame" && l.contents(u, o, 0):
			s.method, s.side, s.channel = name, posts, 1
			return s, len(argumentsOf(n)) > 1
		case name == "reply" && l.event(u, o):
			tag("EL-P1")
			s.method, s.side = name, posts
			return s, true
		}
	}
	if !relevant {
		if c.Kind != "identifier" {
			return site{}, false
		}
		d := u.lookup(c, c.Text)
		if d == nil || d.kind != declVariable && d.kind != declParameter {
			return site{}, false
		}
	}
	for _, v := range l.known(l.read(u, c, nil)) {
		if v.kind != method || v.byDefault != nil && !l.omitted(*v.byDefault) {
			continue
		}
		on, m, _ := strings.Cut(v.text, ".")
		switch {
		case on == "ipcMain" && (listenMethods[m] || handleMethods[m]):
			if handleMethods[m] {
				tag("EL-M1")
			} else {
				tag("EL-M2")
			}
			s.method, s.side = m, handles
		case v.text == "ipcMain.emit":
			tag("EL-M5")
			s.method, s.side = m, calls
		case on == "ipcRenderer" && listenMethods[m]:
			tag("EL-P2")
			s.method, s.side = m, listens
		case on == "ipcRenderer" && callMethods[m]:
			if m == "invoke" {
				tag("EL-S1")
			} else {
				tag("EL-S2")
			}
			s.method, s.side = m, calls
		case v.text == "contextBridge.exposeInMainWorld":
			s.method = "exposeInMainWorld"
		default:
			continue
		}
		s.given = true
		if d := u.lookup(c, rootOf(c)); d != nil && d.kind != declImport && !slices.Contains(d.path, on) {
			tag("EL-M3")
		}
		return s, true
	}
	if d := u.lookup(c, rootOf(c)); (handleMethods[name] || listenMethods[name]) && d != nil && d.kind == declParameter && d.typ != nil && mainType.MatchString(d.typ.Text) {
		tag("EL-N7")
		s.method, s.side, s.untold = name, handles, true
		return s, true
	}
	if relevant {
		tag("EL-D")
	}
	return site{}, false
}

var mainType = regexp.MustCompile(`\bIpcMain\b|typeof ipcMain\b`)

// rootOf is the name an expression starts with: a of a.b.c.
func rootOf(n *parse.Node) string {
	for n = plain(n); n != nil && n.Kind == "member_expression"; {
		n = plain(n.Fields["object"])
	}
	if n == nil {
		return ""
	}
	return n.Text
}

// receives reports that, for the callers and turns chosen in e, a site's
// object is still Electron's: a function that registers handlers may also be
// given an object of the project that only keeps them.
func (l *linker) receives(s *site, u *unit, n *parse.Node, e *env) bool {
	if !s.given {
		return true
	}
	return slices.ContainsFunc(l.known(l.read(u, calleeOf(n), e)), func(v value) bool {
		return v.kind == method && strings.HasSuffix(v.text, "."+s.method) && (v.byDefault == nil || l.omitted(*v.byDefault))
	})
}

var (
	contentsType = regexp.MustCompile(`^:\s*(?:Electron\.)?(?:WebContents|WebFrameMain)\b(?:\s*\|\s*(?:null|undefined))*$`)
	eventType    = regexp.MustCompile(`\bIpcMain(?:Invoke)?Event\b`)
)

// contents reports the page of a window: `win.webContents`, the sender of a
// message, a frame of one, a name with that type.
func (l *linker) contents(u *unit, n *parse.Node, depth int) bool {
	n = plain(n)
	if n == nil || depth > 4 {
		return false
	}
	switch n.Kind {
	case "member_expression":
		switch nameOf(n) {
		case "webContents":
			// electron.webContents is the module, not a page.
			o := plain(n.Fields["object"])
			got := l.read(u, o, nil)
			return !slices.ContainsFunc(got, func(v value) bool { return v.kind == token })
		case "sender", "senderFrame":
			return l.event(u, n.Fields["object"])
		case "mainFrame":
			return l.contents(u, n.Fields["object"], depth+1)
		}
	case "call_expression":
		c := calleeOf(n)
		if c == nil || c.Kind != "member_expression" {
			return false
		}
		switch nameOf(c) {
		case "fromId", "getFocusedWebContents", "fromFrame", "fromDevToolsTargetId":
			got := l.read(u, c.Fields["object"], nil)
			return len(got) == 1 && got[0].kind == external && got[0].text == "electron webContents"
		}
	case "identifier":
		d := u.lookup(n, n.Text)
		if d == nil {
			return false
		}
		if d.typ != nil && len(d.path) == 0 && contentsType.MatchString(d.typ.Text) {
			return true
		}
		if d.kind == declVariable && len(d.path) == 0 && d.constant {
			return l.contents(u, d.value, depth+1)
		}
		if d.kind == declVariable && len(d.path) == 1 && d.path[0] == "webContents" {
			return true
		}
	}
	return false
}

// event reports the first parameter of a handler of the main process.
func (l *linker) event(u *unit, n *parse.Node) bool {
	n = plain(n)
	if n == nil || n.Kind != "identifier" {
		return false
	}
	d := u.lookup(n, n.Text)
	if d == nil || d.kind != declParameter || d.index != 0 || len(d.path) > 0 {
		return false
	}
	if d.typ != nil && eventType.MatchString(d.typ.Text) {
		return true
	}
	outer := u.parents[d.node]
	if outer == nil || outer.Kind != "arguments" {
		return false
	}
	call := u.parents[outer]
	args := argumentsOf(call)
	if len(args) < 2 || args[1] != d.node || !listenMethods[nameOf(calleeOf(call))] && !handleMethods[nameOf(calleeOf(call))] {
		return false
	}
	return slices.ContainsFunc(l.known(l.read(u, calleeOf(call), nil)), func(v value) bool {
		return v.kind == method && strings.HasPrefix(v.text, "ipcMain.")
	})
}

// texts splits what a channel may be: its names, whether some of it is not
// known, and a caller or a turn that must be chosen first.
func texts(list []value) (names []string, open bool, need *value) {
	for i, v := range list {
		switch v.kind {
		case text:
			if v.text != "" && !slices.Contains(names, v.text) {
				names = append(names, v.text)
			}
		case parameter, turn:
			if need == nil {
				need = &list[i]
			}
		default:
			open = true
		}
	}
	return names, open || len(names) == 0, need
}

// callers are the calls of a function outside tests, with what a page
// reaches it through.
func (l *linker) callers(fn loc) []pageCall {
	if out, ok := l.callersOf[fn]; ok {
		return out
	}
	var out []pageCall
	defer func() { l.callersOf[fn] = out }()
	names := map[string]bool{}
	add := func(c pageCall) {
		if !slices.ContainsFunc(out, func(o pageCall) bool { return o.at == c.at }) {
			out = append(out, c)
		}
	}
	files := []string{fn.file}
	for file := range l.received[fn] {
		files = append(files, file)
	}
	if u, n := l.node(fn); n != nil {
		if name := n.Fields["name"]; name != nil {
			names[keyOf(name)] = true
		}
		for p := u.parents[n]; p != nil; p = u.parents[p] {
			switch p.Kind {
			case "pair":
				names[keyOf(p.Fields["key"])] = true
			case "public_field_definition":
				names[keyOf(p.Fields["name"])] = true
			case "field_definition":
				names[keyOf(p.Fields["property"])] = true
			case "variable_declarator":
				names[p.Fields["name"].Text] = true
			case "assignment_expression":
				names[nameOf(plain(p.Fields["left"]))] = true
			case "parenthesized_expression", "as_expression", "satisfies_expression", "call_expression", "arguments":
				continue
			}
			break
		}
		delete(names, "")
		if names["constructor"] {
			// The classes that extend this one run its constructor.
			for queue := []loc{u.at(u.parents[u.parents[n]])}; len(queue) > 0; queue = queue[1:] {
				for _, sub := range l.extendedBy(queue[0]) {
					if su, sn := l.node(sub); sn != nil {
						files = append(files, sub.file)
						files = append(files, l.importersOf(sub.file, l.rootName(su, sn))...)
						queue = append(queue, sub)
					}
				}
			}
		} else if p := u.parents[n]; p != nil && p.Kind == "class_body" {
			for _, sub := range l.extendedBy(u.at(u.parents[p])) {
				files = append(files, sub.file)
				if su, sn := l.node(sub); sn != nil {
					files = append(files, l.importersOf(sub.file, l.rootName(su, sn))...)
				}
			}
		}
		files = append(files, l.typing(u, n)...)
		root := l.rootName(u, n)
		if root != "" {
			files = append(files, l.importersOf(fn.file, root)...)
			files = append(files, l.holders(u, n, files)...)
		}
	}
	sort.Strings(files)
	for _, file := range slices.Compact(files) {
		if l.test(file) {
			continue
		}
		for _, at := range l.callsOf(file, fn, names) {
			add(at)
		}
	}
	for _, p := range l.pages {
		if p.target == fn {
			out = append(out, p)
		}
	}
	return out
}

// holders are the files that reach the object or class around a function
// through another name: `export const transport = new ElectronTransport()`.
func (l *linker) holders(u *unit, n *parse.Node, files []string) []string {
	var around *loc
	for p := u.parents[n]; p != nil && around == nil; p = u.parents[p] {
		switch p.Kind {
		case "object", "class_declaration", "class", "abstract_class_declaration":
			at := u.at(p)
			around = &at
		case "statement_block", "arguments":
			return nil
		}
	}
	if around == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for round := 0; round < 3 && len(files) > 0; round++ {
		var next []string
		for _, file := range slices.Compact(slices.Sorted(slices.Values(files))) {
			if seen[file] || l.test(file) {
				continue
			}
			seen[file] = true
			fu := l.unit(file)
			if fu == nil {
				continue
			}
			for _, name := range slices.Sorted(maps.Keys(fu.scope(fu.root))) {
				d := fu.scope(fu.root)[name]
				if d.kind != declVariable && d.kind != declFunction || !l.reaches(fu, d, *around) {
					continue
				}
				out = append(out, file)
				next = append(next, l.importersOf(file, name)...)
			}
		}
		out = append(out, next...)
		files = next
	}
	return out
}

// typing are the files that name the class around a method: a parameter with
// its type may be an instance.
func (l *linker) typing(u *unit, n *parse.Node) []string {
	body := u.parents[n]
	if body == nil || body.Kind != "class_body" {
		return nil
	}
	return l.importersOf(u.file, l.rootName(u, u.parents[body]))
}

// reaches reports a name whose value, or what its function gives, is the
// object or an instance of the class at around.
func (l *linker) reaches(u *unit, d *decl, around loc) bool {
	is := func(v value) bool {
		if v.kind == instance {
			l.steps = 0
			c, ok := l.classOf(v, 0)
			return ok && c.at == around
		}
		return v.kind == object && v.at == around
	}
	l.steps = 0
	for _, v := range l.declared(u, d, nil, 0) {
		if is(v) {
			return true
		}
		if v.kind != function {
			continue
		}
		fu, fn := l.node(v.at)
		if fn == nil {
			continue
		}
		for _, r := range returnsOf(fu, fn) {
			if slices.ContainsFunc(l.read(fu, r, v.env), is) {
				return true
			}
		}
	}
	return false
}

// omitted reports a parameter that some caller gives nothing for, so that its
// default value counts; also one of a function without a caller that was read.
func (l *linker) omitted(d defaultUse) bool {
	if v, ok := l.omits[d]; ok {
		return v
	}
	callers := l.callers(d.fn)
	out := len(callers) == 0
	for _, c := range callers {
		if _, n := l.node(c.at); n != nil {
			args := argumentsOf(n)
			out = out || len(args) <= d.index || slices.ContainsFunc(args, func(a *parse.Node) bool { return a.Kind == "spread_element" }) || plain(args[d.index]).Text == "undefined"
		}
	}
	l.omits[d] = out
	return out
}

// dead reports a function whose name stands nowhere else in the repository
// outside tests: nothing calls it.
func (l *linker) dead(fn loc) bool {
	u, n := l.node(fn)
	if n == nil {
		return false
	}
	name := l.rootName(u, n)
	if name == "" || name == "default" {
		return false
	}
	word := regexp.MustCompile(`(?:^|[^\w$])` + regexp.QuoteMeta(name) + `(?:[^\w$]|$)`)
	l.lookFor(word)
	for file, source := range l.in.Sources {
		if !scriptFile(file) && !componentFile(file) || l.test(file) || !bytes.Contains(source, []byte(name)) {
			continue
		}
		if file != fn.file {
			if word.Match(source) {
				l.rests(file)
				return false
			}
			continue
		}
		count := 0
		var visit func(*parse.Node)
		visit = func(x *parse.Node) {
			if len(x.Children) == 0 && x.Kind != "comment" && x.Text == name {
				count++
			}
			for _, c := range x.Children {
				visit(c)
			}
		}
		visit(u.root)
		if count > 1 {
			return false
		}
	}
	return true
}

type importer struct{ file, module string }

// importersOf are the files that import a name from a file, or the file as a
// whole, also through files that export it again.
func (l *linker) importersOf(file, name string) []string {
	if l.passing == nil {
		l.passing = map[string][]string{}
		for f, x := range l.in.TypeScript {
			for _, c := range x.ExportClauses {
				if c.Module == "" {
					continue
				}
				if to, ok := l.module(f, c.Module); ok && !slices.Contains(l.passing[to], f) {
					l.passing[to] = append(l.passing[to], f)
				}
			}
		}
	}
	l.rests(file)
	from := map[string]bool{file: true}
	names := []string{name, "*", "default"}
	// export { ipc as bus }
	aliases := func(file string) {
		for _, c := range l.in.TypeScript[file].ExportClauses {
			if alias := c.Alias; alias != "" && !slices.Contains(names, alias) && (slices.Contains(names[:1], c.Name) || slices.Contains(names[3:], c.Name)) {
				names = append(names, alias)
			}
		}
	}
	aliases(file)
	for queue := []string{file}; len(queue) > 0 && len(from) < 200; queue = queue[1:] {
		for _, f := range l.passing[queue[0]] {
			if !from[f] {
				from[f] = true
				l.rests(f)
				aliases(f)
				queue = append(queue, f)
			}
		}
	}
	var out []string
	for _, export := range names {
		byTarget, ok := l.importersTo[export]
		if !ok {
			byTarget = map[string][]int{}
			for i, x := range l.importers[export] {
				if to, ok := l.module(x.file, x.module); ok {
					byTarget[to] = append(byTarget[to], i)
				}
			}
			if l.importersTo == nil {
				l.importersTo = map[string]map[string][]int{}
			}
			l.importersTo[export] = byTarget
		}
		var found []int
		for f := range from {
			found = append(found, byTarget[f]...)
		}
		slices.Sort(found)
		for _, i := range found {
			x := l.importers[export][i]
			l.rests(x.file)
			out = append(out, x.file)
		}
	}
	return out
}

// rootName is the module-level name through which another file reaches a
// function: its own, or that of the object or class that holds it.
func (l *linker) rootName(u *unit, n *parse.Node) string {
	name := ""
	for p := n; p != nil; p = u.parents[p] {
		switch p.Kind {
		case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration", "variable_declarator":
			if f := p.Fields["name"]; f != nil && f.Kind != "object_pattern" && f.Kind != "array_pattern" {
				name = f.Text
			}
		case "assignment_expression":
			// exports.register = ...
			if left := plain(p.Fields["left"]); left != nil && p.Fields["right"] != nil {
				text := strings.TrimPrefix(left.Text, "module.")
				if rest, ok := strings.CutPrefix(text, "exports."); ok && !strings.Contains(rest, ".") {
					name = rest
				} else if text == "exports" && name == "" {
					name = "default"
				}
			}
		case "export_statement":
			if hasToken(p, "default") {
				return "default"
			}
		}
	}
	return name
}

// callsOf are the calls of a function in one file. names are those it may be
// called by; a name that an import, a constant or a parameter gives is read.
func (l *linker) callsOf(file string, fn loc, names map[string]bool) []pageCall {
	u := l.unit(file)
	if u == nil {
		return nil
	}
	var out []pageCall
	for _, n := range l.constructions(u) {
		if n.Kind == "call_expression" {
			c := calleeOf(n)
			if c == nil {
				continue
			}
			if c.Kind == "super" {
				if !names["constructor"] {
					continue
				}
			} else if !names[nameOf(c)] {
				if c.Kind != "identifier" {
					continue
				}
				d := u.lookup(c, c.Text)
				if d == nil || d.kind == declImport && !names[d.export] || d.kind != declImport && d.kind != declVariable && d.kind != declParameter {
					continue
				}
				if d.kind == declVariable && (d.value == nil || isFunction(plain(d.value))) {
					continue
				}
			}
		} else if !names["constructor"] {
			continue
		}
		var found []value
		callee := l.known(l.calleeValues(u, n))
		for _, v := range callee {
			if v.kind == function && v.at == fn {
				found = append(found, v)
			}
		}
		if len(found) > 0 {
			c := pageCall{at: u.at(n), mixed: slices.ContainsFunc(callee, func(v value) bool { return v.kind == unknown })}
			if c.by = byOf(found); c.by == (loc{}) && len(callee) > len(found) {
				c.by = c.at
			}
			if len(found) == 1 {
				// Of several, none is known to be the one.
				c.env = found[0].env
			}
			out = append(out, c)
		}
	}
	return out
}
