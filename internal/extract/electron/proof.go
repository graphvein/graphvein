package electron

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// A link to the main process is a fact only by proof (row EL-L1): from the
// registration to the top of a module that the app loads there is one way of
// statements that run one after another, direct calls of functions of the
// project, and callbacks that always run once. A condition that is written on
// the way makes it inferred (EL-L10), a way that is not read to the top, too
// (EL-L11).

// maxCalls is how many calls of the project's functions a proof goes through.
const maxCalls = 5

type proof struct {
	ok bool
	// condition is the condition on the way, holds what it must be and calls
	// the call or registration that stands under it.
	condition loc
	holds     bool
	calls     loc
	// at is the registration, for a way that was not read.
	at loc
	// uncalled is a function on the way that nothing calls.
	uncalled loc
}

// prove follows a registration of ipcMain up to the top of a module.
func (l *linker) prove(s *site, frames []pageCall, checks []check, e *env) proof {
	// loops also holds the conditions that were read for the channel.
	loops := map[loc]bool{}
	for _, c := range checks {
		for _, cond := range l.passed(c, e) {
			loops[cond] = true
		}
		if c.need.kind == turn {
			loops[c.stop] = true
		}
	}
	at := s.at
	used := make([]bool, len(frames))
	for again := true; again; {
		// The way inside a function that takes the channel, up to its start.
		again = false
		u, n := l.node(at)
		if n == nil {
			return proof{at: s.at}
		}
		p, fn := l.climb(u, n, loops)
		if p.condition != (loc{}) {
			return p
		}
		if !p.ok || fn == nil {
			break
		}
		for i, f := range frames {
			if !used[i] && f.target == u.at(fn) {
				used[i], again, at = true, true, f.at
				break
			}
		}
	}
	p := l.wayUp(at, loops, 0, map[loc]bool{})
	if !p.ok && p.condition == (loc{}) {
		p.at = s.at
	}
	return p
}

// wayUp goes from a place through the function around it to the callers.
func (l *linker) wayUp(at loc, loops map[loc]bool, depth int, seen map[loc]bool) proof {
	u, n := l.node(at)
	if n == nil {
		return proof{}
	}
	p, fn := l.climb(u, n, loops)
	if p.condition != (loc{}) || !p.ok {
		return p
	}
	if fn == nil {
		app, known := l.apps.of(at.file)
		return proof{ok: known && l.loaded(app)[at.file]}
	}
	key := u.at(fn)
	if seen[key] || depth >= maxCalls {
		return proof{}
	}
	if done, ok := l.proofs[key]; ok && len(loops) == 0 {
		return done
	}
	seen[key] = true
	defer delete(seen, key)
	best := proof{}
	// unread says that a way was begun and not read to its end, uncalled that
	// one ends at a function that nothing calls.
	unread, uncalled := false, loc{}
	try := func(next loc, by loc) bool {
		var got proof
		if by != (loc{}) {
			got = proof{condition: by, holds: true, calls: next}
		} else {
			got = l.wayUp(next, nil, depth+1, seen)
		}
		if got.ok {
			best = got
			return true
		}
		switch {
		case got.uncalled != (loc{}):
			uncalled = got.uncalled
			return false
		case got.condition == (loc{}):
			unread = true
		}
		if best.condition == (loc{}) {
			best = got
		}
		return false
	}
	callers := l.callers(key)
	for _, c := range callers {
		if c.at.file == key.file && c.at.start >= key.start && c.at.end <= key.end {
			// It calls itself.
			continue
		}
		unread = unread || c.via != nil
		if c.via == nil && !l.test(c.at.file) && try(c.at, c.by) {
			break
		}
	}
	if !best.ok {
		for _, c := range l.startedBy(u, fn) {
			if try(c, loc{}) {
				break
			}
		}
	}
	if !best.ok && best.condition == (loc{}) && !unread {
		if uncalled == (loc{}) && l.uncalled(u, fn) {
			uncalled = key
		}
		best.uncalled = uncalled
	}
	if depth == 0 && len(loops) == 0 || best.ok {
		if l.proofs == nil {
			l.proofs = map[loc]proof{}
		}
		l.proofs[key] = best
	}
	return best
}

// climb goes from a place to the function around it, nil for the top of the
// module, through what surely runs before and around it.
func (l *linker) climb(u *unit, n *parse.Node, loops map[loc]bool) (proof, *parse.Node) {
	under := func(cond *parse.Node, want bool) (proof, *parse.Node) {
		return proof{condition: u.at(cond), holds: want, calls: u.at(n)}, nil
	}
	tried := false
	for x, p := n, u.parents[n]; p != nil; x, p = p, u.parents[p] {
		if isFunction(p) {
			if p.Kind == "function_declaration" || p.Kind == "method_definition" {
				return proof{ok: true}, p
			}
			// (async () => { ... })() and LIST.forEach((x) => ...)
			q := outer(u, p)
			if q != nil && q.Kind == "call_expression" && plain(q.Fields["function"]) == p {
				p = q
				continue
			}
			if q != nil && q.Kind == "arguments" && loops[u.at(u.parents[q])] {
				p = u.parents[q]
				continue
			}
			if call := readyCall(u, p); call != nil {
				p = call
				continue
			}
			return proof{ok: true}, p
		}
		switch p.Kind {
		case "program":
			if g, want, ok := l.before(u, p, x, loops, tried); !ok {
				if g == nil {
					return proof{}, nil
				}
				return under(g, want)
			}
			return proof{ok: true}, nil
		case "statement_block":
			if g, want, ok := l.before(u, p, x, loops, tried || u.parents[p] != nil && u.parents[p].Kind == "try_statement"); !ok {
				if g == nil {
					return proof{}, nil
				}
				return under(g, want)
			}
		case "if_statement", "ternary_expression":
			cond := p.Fields["condition"]
			if x == cond {
				continue
			}
			want := x == p.Fields["consequence"]
			other := p.Fields["alternative"]
			if !want {
				other = p.Fields["consequence"]
			}
			if loops[u.at(cond)] || l.once(guard{u: u, cond: cond, want: want, body: x}) || other != nil && ends(other) {
				continue
			}
			return under(cond, want)
		case "binary_expression":
			if x == p.Fields["right"] && (hasToken(p, "&&") || hasToken(p, "||") || hasToken(p, "??")) {
				return under(p.Fields["left"], hasToken(p, "&&"))
			}
		case "for_in_statement":
			if !loops[u.at(p)] && x != p.Fields["right"] {
				return under(p.Fields["right"], true)
			}
		case "switch_case", "switch_default":
			if of := u.parents[u.parents[p]]; !loops[u.at(of)] {
				return under(of.Fields["value"], true)
			}
		case "while_statement", "for_statement":
			if cond := p.Fields["condition"]; cond != nil && x != cond {
				return under(cond, true)
			}
		case "catch_clause":
			return proof{}, nil
		case "try_statement":
			tried = tried || x == p.Fields["body"]
		case "await_expression":
			// What is awaited runs at once.
		case "expression_statement", "lexical_declaration", "variable_declaration", "variable_declarator", "export_statement", "return_statement", "arguments", "call_expression", "new_expression", "member_expression",
			"parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "else_clause", "finally_clause", "assignment_expression", "pair", "object", "array", "sequence_expression", "unary_expression", "labeled_statement", "do_statement", "spread_element", "type_assertion":
		default:
			return proof{}, nil
		}
	}
	return proof{ok: true}, nil
}

// before looks at the statements of a block in front of x: one that may leave
// is a condition, one that waits for anything but the start of the app makes
// the way unknown.
func (l *linker) before(u *unit, block, x *parse.Node, read map[loc]bool, tried bool) (cond *parse.Node, want, ok bool) {
	list := children(block)
	for i, s := range list {
		if s == x {
			return nil, false, true
		}
		if s.Kind == "if_statement" {
			yes, no := s.Fields["consequence"], s.Fields["alternative"]
			for _, side := range []struct {
				n    *parse.Node
				want bool
			}{{yes, false}, {no, true}} {
				if side.n == nil || !leaving(side.n, tried) {
					continue
				}
				if read[u.at(s.Fields["condition"])] || l.once(guard{u: u, cond: s.Fields["condition"], want: side.want, exits: list[i+1:]}) {
					continue
				}
				return s.Fields["condition"], side.want, false
			}
		} else if leaving(s, tried) {
			return nil, false, false
		}
		if waits(s) {
			return nil, false, false
		}
	}
	return nil, false, true
}

var quits = regexp.MustCompile(`^(?:app\.(?:quit|exit)|process\.(?:exit|abort)|(?:electron|\w+)\.app\.(?:quit|exit))\s*\(`)

// ends reports a branch that ends the app: nothing is sent after it.
func ends(n *parse.Node) bool {
	found := false
	var visit func(*parse.Node)
	visit = func(x *parse.Node) {
		if found || isFunction(x) || x.Kind == "if_statement" || x.Kind == "ternary_expression" {
			return
		}
		if x.Kind == "call_expression" && quits.MatchString(x.Text) || x.Kind == "throw_statement" {
			found = true
			return
		}
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit(n)
	return found
}

// leaving reports a statement that may leave the block around it. A throw is
// an end only where a try catches it; a branch that ends the app is none.
func leaving(n *parse.Node, tried bool) bool {
	if isFunction(n) || n.Kind == "class_declaration" || n.Kind == "class" {
		return false
	}
	switch n.Kind {
	case "return_statement", "break_statement", "continue_statement":
		return true
	case "throw_statement":
		return tried
	case "statement_block":
		if !tried && ends(n) {
			return false
		}
	case "for_statement", "for_in_statement", "while_statement", "do_statement", "switch_statement":
		return strings.Contains(n.Text, "return") && slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return returns(c) })
	}
	return slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return leaving(c, tried) })
}

func returns(n *parse.Node) bool {
	if isFunction(n) {
		return false
	}
	return n.Kind == "return_statement" || slices.ContainsFunc(n.Children, returns)
}

var ready = regexp.MustCompile(`^(?:\w+\.)?app\s*\.\s*whenReady\s*\(\s*\)$`)

// waits reports an await in a statement for anything but app.whenReady().
func waits(n *parse.Node) bool {
	if isFunction(n) {
		return false
	}
	if n.Kind == "await_expression" {
		c := children(n)
		if len(c) != 1 || !ready.MatchString(c[0].Text) {
			return true
		}
	}
	return slices.ContainsFunc(n.Children, waits)
}

// readyCall is the call that hands a function to the start of the app:
// app.whenReady().then(f), app.on("ready", f).
func readyCall(u *unit, f *parse.Node) *parse.Node {
	args := outer(u, f)
	if args == nil || args.Kind != "arguments" {
		return nil
	}
	call := u.parents[args]
	c := calleeOf(call)
	if c == nil || c.Kind != "member_expression" {
		return nil
	}
	list := argumentsOf(call)
	switch nameOf(c) {
	case "then":
		if plain(list[0]) == f && ready.MatchString(c.Fields["object"].Text) {
			return call
		}
	case "on", "once":
		if event, ok := literal(list[0]); ok && event == "ready" && len(list) > 1 && plain(list[1]) == f && appObject.MatchString(c.Fields["object"].Text) {
			return call
		}
	}
	return nil
}

var appObject = regexp.MustCompile(`^(?:\w+\.)?app$`)

// startedBy are the calls that hand a function by its name to the start of
// the app.
func (l *linker) startedBy(u *unit, fn *parse.Node) []loc {
	at := u.at(fn)
	root := l.rootName(u, fn)
	files := []string{u.file}
	if root != "" {
		files = append(files, l.importersOf(u.file, root)...)
	}
	sort.Strings(files)
	var out []loc
	for _, file := range slices.Compact(files) {
		if l.test(file) || !bytes.Contains(l.in.Sources[file], []byte("eady")) || !readyWord.Match(l.in.Sources[file]) {
			continue
		}
		fu := l.unit(file)
		if fu == nil {
			continue
		}
		for _, c := range fu.calls {
			for _, a := range argumentsOf(c) {
				f := plain(a)
				if f == nil || isFunction(f) || f.Kind != "identifier" && f.Kind != "member_expression" || readyCall(fu, f) == nil {
					continue
				}
				if slices.ContainsFunc(l.fresh(fu, f), func(v value) bool { return v.kind == function && v.at == at }) {
					out = append(out, fu.at(c))
				}
			}
		}
	}
	return out
}

var readyWord = regexp.MustCompile(`whenReady|["']ready["']`)

// loaded are the modules an app loads when it starts: its main file and what
// that imports by import statements, exports and require calls of the top
// level.
func (l *linker) loaded(app string) map[string]bool {
	if out, ok := l.loadedBy[app]; ok {
		return out
	}
	out := map[string]bool{}
	if l.loadedBy == nil {
		l.loadedBy = map[string]map[string]bool{}
	}
	l.loadedBy[app] = out
	queue := l.mainFiles(app)
	for _, file := range queue {
		out[file] = true
	}
	for ; len(queue) > 0; queue = queue[1:] {
		file := queue[0]
		add := func(module string) {
			if to, ok := l.module(file, module); ok && !out[to] && scriptFile(to) {
				out[to] = true
				queue = append(queue, to)
			}
		}
		x := l.in.TypeScript[file]
		for _, i := range x.Imports {
			if !i.TypeOnly && !importsAtRun(l.in.Sources[file], i.Module) {
				add(i.Module)
			}
		}
		for _, c := range x.ExportClauses {
			if c.Module != "" && !c.TypeOnly {
				add(c.Module)
			}
		}
		if !bytes.Contains(l.in.Sources[file], []byte("require(")) {
			// It rests on the file's imports alone (memo.Imports).
			continue
		}
		u := l.unit(file)
		if u == nil {
			continue
		}
		for _, c := range u.calls {
			f := calleeOf(c)
			if f == nil || f.Text != "require" || !l.nodeRequire(u, f) || len(argumentsOf(c)) != 1 {
				continue
			}
			spec, ok := literal(argumentsOf(c)[0])
			if !ok {
				continue
			}
			if p, fn := l.climb(u, c, nil); p.ok && fn == nil {
				add(spec)
			}
		}
	}
	return out
}

var configText = regexp.MustCompile(`["'\x60]([\w@./-]+)["'\x60]`)

// mainFiles are the files Electron starts for an app: `main` of its manifest,
// or the source that the bundler builds it from.
func (l *linker) mainFiles(app string) []string {
	main := l.mainOf(app)
	if main == "" {
		main = "index.js"
	}
	main = path.Clean(main)
	for _, end := range []string{"", ".js", ".ts", ".mjs", ".cjs", "/index.js", "/index.ts"} {
		if file := path.Join(app, main+end); l.isScript(file) {
			return []string{file}
		}
	}
	var starters []string
	for _, file := range l.scripts() {
		if in, ok := l.apps.of(file); ok && in == app && scriptFile(file) && !l.test(file) && namesElectron(l.in.Sources[file]) && startsApp(l.in.Sources[file]) {
			starters = append(starters, file)
		}
	}
	if hits := builtFrom(main, app, starters); len(hits) == 1 {
		return hits
	}
	// The entry in the configuration of the bundler.
	var out []string
	for file, source := range l.in.Sources {
		in, ok := l.apps.of(file)
		base := path.Base(file)
		if !ok || in != app || !strings.Contains(base, "config") && !strings.Contains(base, "build") || !scriptFile(file) && path.Ext(file) != ".json" || l.test(file) {
			continue
		}
		for _, m := range configText.FindAllSubmatch(source, -1) {
			for _, dir := range []string{path.Dir(file), app} {
				if to := path.Join(dir, string(m[1])); slices.Contains(starters, to) && !slices.Contains(out, to) {
					l.rests(file)
					out = append(out, to)
				}
			}
		}
	}
	sort.Strings(out)
	if len(out) != 1 {
		return nil
	}
	return out
}

func (l *linker) isScript(file string) bool {
	_, ok := l.in.TypeScript[file]
	return ok && scriptFile(file)
}
