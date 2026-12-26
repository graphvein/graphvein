package routes

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Handlers through a wrapper (row SH-E51), and branches that ask for the
// request's method, address or path parameters (row SH-E42).

// asyncHandlers are the packages whose module is such a wrapper, read at
// every release: they call the function once with the request, the
// response and next, and give a rejection to next.
var asyncHandlers = map[string]string{"express-async-handler": "0.0.1 to 1.2.0"}

// wrapped reports the call of a wrapper's inner function to the function
// it wraps.
func (r fnRef) wrapped(e facts.ShapeEvent) bool {
	return r.wraps != nil && e.Callee != nil && e.Callee.Kind == "identifier" && e.Callee.Name == r.param
}

// throughWrapper is the function a wrapper's call gives (row SH-E51):
// callee(arg), where callee is a repository function of the accepted shape
// or a package of asyncHandlers, and arg a proven function that is no
// wrapper's result itself.
func (b *shapeBuilder) throughWrapper(file string, scope int, call facts.RouteExpr, label string, line int) (fnRef, bool) {
	if len(call.Args) != 1 || call.Object == nil || b.wrapping > 0 {
		return fnRef{}, false
	}
	var w fnRef
	name := whitespace(call.Object.Text)
	if v := b.l.resolve(file, scope, *call.Object); v.kind != "import" || asyncHandlers[v.file] == "" || strings.TrimPrefix(v.name, "default.") != "default" && v.name != "*" {
		t, why := b.function(file, scope, *call.Object, name, line)
		if why != "" || t.fn == nil || !t.fn.Wraps {
			return fnRef{}, false
		}
		w = t
		name = t.step.Function
	}
	b.wrapping++
	defer func() { b.wrapping-- }()
	h, why := b.function(file, scope, call.Args[0], label, line)
	if why != "" || h.wraps != nil || h.plain {
		return fnRef{}, false
	}
	if w.fn != nil {
		inner := b.l.byOffsetRef(w.file, w.fn.ReturnFn, name, line)
		if inner.fn == nil {
			return fnRef{}, false
		}
		if !inner.fn.Params[0].Rest {
			inner.wraps, inner.param = &h, w.fn.Params[0].Name
			b.tag("SH-E51")
			return b.register(inner), true
		}
	}
	if h.fn == nil {
		return fnRef{}, false
	}
	b.tag("SH-E51")
	h.plain = true
	h.via = []routeshape.Step{{File: file, Line: max(line, 1), Function: name}}
	return h, true
}

// passesOn reports whether a middleware may pass a request on to the
// handler: ref calls next, or gives it to something that may.
func (b *shapeBuilder) passesOn(ref fnRef, next, depth int) bool {
	if ref.wraps != nil {
		return b.passesOn(*ref.wraps, next, depth)
	}
	fn := ref.fn
	if fn == nil {
		return false
	}
	if usesArguments(fn) > 0 || depth > b.l.depth {
		return true
	}
	for i, p := range fn.Params {
		if p.Rest || i == next && p.Name == "" {
			return true // a pattern or a rest parameter: not read
		}
	}
	for _, e := range fn.Events {
		if e.Param != next || !reachesHandler(e) {
			continue
		}
		if e.Kind == "pass" && len(e.Path) == 0 && !e.Transformed && b.bodyLibrary(ref, e) == nil {
			if t, stop, _ := b.target(ref, e); stop == "" && !b.passesOn(t, e.Arg, depth+1) {
				continue
			}
		}
		return true
	}
	return false
}

// throughAgain is where the handler reaches the response through its
// request once more (`res.req.res`).
func (b *shapeBuilder) throughAgain(ref fnRef) routeshape.Step {
	if ref.wraps != nil {
		return b.throughAgain(*ref.wraps)
	}
	if ref.fn == nil {
		return routeshape.Step{}
	}
	for _, ev := range ref.fn.Events {
		if ev.Param == 1 && len(ev.Path) > 1 && ev.Path[0] == "req" && exContains(ev.Path[1:], "res") {
			return routeshape.Step{File: ref.file, Line: ev.Line, Function: ref.step.Function}
		}
	}
	return routeshape.Step{}
}

// requestAt records that parameter param of a function holds the request.
func (b *shapeBuilder) requestAt(fn routeshape.Step, param int) {
	for _, p := range b.requests[fn] {
		if p == param {
			return
		}
	}
	b.requests[fn] = append(b.requests[fn], param)
}

func (b *shapeBuilder) holdsRequest(fn routeshape.Step, param int) bool {
	for _, p := range b.requests[fn] {
		if p == param {
			return true
		}
	}
	return false
}

// asks reports a function that reads the request's method or path, or uses
// the result of one it gives the request to that does.
func (b *shapeBuilder) asks(fn routeshape.Step, seen map[routeshape.Step]bool) bool {
	if b.tested[fn] {
		return true
	}
	if seen[fn] {
		return false
	}
	seen[fn] = true
	for _, t := range b.asked[fn] {
		if b.asks(t, seen) {
			return true
		}
	}
	return false
}

// underPathTest reports an event in a branch whose condition uses a path
// parameter of the request.
func (b *shapeBuilder) underPathTest(ref fnRef, i int) bool {
	if b.mw || b.info.framework != "express" {
		return false
	}
	for _, r := range ref.fn.Regions {
		if r.Path > 0 && r.From <= i && i < r.To && b.holdsRequest(ref.step, r.Path-1) {
			return true
		}
	}
	return false
}

// neverRuns reports an event no request of the route reaches: it lies in
// a branch whose condition fails for each of them, or after one that
// always leaves the function and whose condition always holds.
func (b *shapeBuilder) neverRuns(ref fnRef, i int) bool {
	if b.mw || b.info.framework != "express" {
		return false
	}
	regions := ref.fn.Regions
	in := func(r facts.ShapeRegion, k int) bool { return r.From <= k && k < r.To }
	for x, r := range regions {
		result := b.regionTest(ref, x)
		if result == 0 {
			continue
		}
		if in(r, i) {
			if result < 0 {
				return true
			}
			continue
		}
		if result < 0 || !r.Exits || i < r.To {
			continue
		}
		// What leaves the branch leaves the function around it, unless a
		// try statement catches it there.
		same := true
		for y, o := range regions {
			if y != x && o.From <= r.From && r.To <= o.To && (o.Fn || o.Try || o.Branch || o.Loop || o.Finally > 0) && !in(o, i) {
				same = false
			}
		}
		for _, o := range regions {
			if o.Finally > 0 && in(o, i) {
				same = false
			}
		}
		if same {
			return true
		}
	}
	return false
}

// regionTest is 1 for a branch every request of the route takes, -1 for
// one none does, 0 when that is not known.
func (b *shapeBuilder) regionTest(ref fnRef, x int) int {
	r := ref.fn.Regions[x]
	if r.Test != nil {
		return b.decide(ref, *r.Test)
	}
	if r.Else > 0 {
		if t := ref.fn.Regions[r.Else-1].Test; t != nil {
			return -b.decide(ref, *t)
		}
	}
	return 0
}

// decide answers a condition for every request of the route.
func (b *shapeBuilder) decide(ref fnRef, t facts.ShapeTest) int {
	switch t.Op {
	case "!":
		return -b.decide(ref, t.Args[0])
	case "&&", "||":
		// && is false when a part is, || true when a part is.
		strong := -1
		if t.Op == "||" {
			strong = 1
		}
		out := -strong
		for _, a := range t.Args {
			switch b.decide(ref, a) {
			case strong:
				return strong
			case 0:
				out = 0
			}
		}
		return out
	case "is", "starts", "set":
		if !b.holdsRequest(ref.step, t.Param) || b.l.rewritten(strings.SplitN(t.Name, ".", 2)[0]) {
			return 0
		}
	default:
		return 0
	}
	name, below := t.Name, ""
	if strings.HasPrefix(name, "params.") {
		name, below = "params", strings.TrimPrefix(name, "params.")
	}
	switch name {
	case "method":
		method, _ := b.info.node.Attributes["method"].(string)
		switch {
		case t.Op != "is" || method == "ANY" || method == "":
			return 0
		case method == "GET" && (t.Value == "GET" || t.Value == "HEAD"):
			return 0
		case method == t.Value:
			return 1
		}
		return -1
	case "params":
		if b.info.above || len(b.templates) == 0 {
			return 0
		}
		if b.info.call != nil && b.info.call.Pattern == nil && len(b.info.call.Args) > 0 && t.Op == "set" && b.info.call.Args[0].Kind == "literal" && exContains(segments(b.info.call.Args[0].Name), ":"+below) {
			return 1
		}
		for _, p := range b.templates {
			if strings.Contains(p, "{"+below+"}") || strings.Contains(p, "*") {
				return 0
			}
		}
		return -1
	}
	if b.info.above || len(b.templates) == 0 {
		return 0
	}
	for _, p := range b.templates {
		segs := segments(p)
		last := 0
		if name != "originalUrl" {
			// The address below a router's mount.
			last = len(segs)
		}
		for i := 0; i <= last; i++ {
			if mayBe("/"+strings.Join(segs[i:], "/"), t) {
				return 0
			}
		}
	}
	return -1
}

// mayBe reports whether the address of a request of the template p may
// equal, or start with, the test's value. Routing ignores case and a
// trailing slash.
func mayBe(p string, t facts.ShapeTest) bool {
	literal, open := p, false
	if i := strings.IndexByte(p, '{'); i >= 0 {
		literal, open = p[:i], true
	}
	if strings.Contains(p, "*") {
		open = true
	}
	literal, value := strings.ToLower(literal), strings.ToLower(t.Value)
	n := min(len(literal), len(value))
	if literal[:n] != value[:n] {
		return false
	}
	if len(value) <= len(literal) {
		return t.Op == "starts" || open || strings.Trim(literal[len(value):], "/") == ""
	}
	rest := value[len(literal):]
	if open {
		return true
	}
	rest = strings.TrimPrefix(rest, "/")
	return rest == "" || rest[0] == '?' && !t.Cut
}

// rewritten reports that code of the repository writes a member of a
// request that the address or the method is read from.
func (l *shapeLinker) rewritten(name string) bool {
	if l.rewrites == nil {
		l.rewrites = map[string]bool{}
		for file, f := range l.r.files {
			if f.Shape == nil || l.testFile(file) {
				continue
			}
			for _, fn := range f.Shape.Functions {
				for _, ev := range fn.Events {
					if ev.Kind == "assign" && len(ev.Path) > 0 {
						l.rewrites[ev.Path[0]] = true
					}
				}
			}
		}
	}
	return l.rewrites[name] || name != "params" && l.rewrites["url"]
}

// dropReplaced leaves the bodies res.json writes out when the repository
// sets Express's `json replacer`: it may remove, add or rename fields.
func (b *shapeBuilder) dropReplaced() {
	if b.info.framework != "express" || !b.l.jsonReplacer() {
		return
	}
	items := b.shape.Responses.Items[:0]
	for _, it := range b.shape.Responses.Items {
		if it.Schema != nil && it.Schema.Type != routeshape.TypeString && it.Schema.Type != routeshape.TypeNull {
			if it.Provenance.Kind == routeshape.Returned {
				continue
			}
			it.Schema = nil
		}
		items = append(items, it)
	}
	b.shape.Responses.Items = items
}

// jsonReplacer reports that the repository sets the application setting
// `json replacer`.
func (l *shapeLinker) jsonReplacer() bool {
	if l.replacer != nil {
		return *l.replacer
	}
	found := false
	for file, f := range l.r.files {
		if f.Routes == nil || l.testFile(file) {
			continue
		}
		for _, c := range f.Routes.Clients {
			e := c.Expression
			if e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Name == "set" && len(e.Args) == 2 && e.Args[0].Kind == "literal" && e.Args[0].Name == "json replacer" ||
				e.Kind == "config_mutation" && len(e.Parts()) == 1 && strings.Contains(e.Parts()[0].Text, "json replacer") {
				found = true
			}
		}
	}
	l.replacer = &found
	return found
}

// patches are the ones of patchedResponse that reach this route: a method
// written on the response of one app reaches the routes of that app and of
// the apps and routers mounted below it.
func (b *shapeBuilder) patches() []routeshape.Step {
	all := b.l.patchedResponse()
	if len(all) == 0 {
		return nil
	}
	var above map[string]bool
	known := false
	if b.info.call != nil {
		if v := b.l.resolve(b.info.node.File, b.info.call.Scope, b.info.call.Receiver); v.kind == "app" || v.kind == "router" {
			above, known = b.l.appsAbove(v.key)
		}
	}
	var out []routeshape.Step
	for _, p := range all {
		if p.app == "" || !known || above[p.app] {
			out = append(out, p.at)
		}
	}
	return out
}

// appsAbove are the objects a request of an app or router may have come
// through, itself included; false when no app is among them: then the
// mounts are not all known.
func (l *shapeLinker) appsAbove(key string) (map[string]bool, bool) {
	if l.mounts == nil {
		l.mounts = map[string][]string{}
		for _, file := range facts.Paths(l.r.files) {
			data := l.r.files[file].Routes
			if data == nil {
				continue
			}
			for _, c := range data.Calls {
				if c.Method != "use" {
					continue
				}
				from := l.resolve(file, c.Scope, c.Receiver)
				for _, a := range c.Args {
					if to := l.resolve(file, c.Scope, a); to.kind == "app" || to.kind == "router" {
						l.mounts[to.key] = append(l.mounts[to.key], from.key)
					}
				}
			}
		}
	}
	out := map[string]bool{}
	known := true
	app := false
	var walk func(k string)
	walk = func(k string) {
		if out[k] {
			return
		}
		out[k] = true
		app = app || l.r.objects[k] == "app"
		for _, up := range l.mounts[k] {
			if up == "" {
				known = false
				continue
			}
			walk(up)
		}
	}
	walk(key)
	return out, known && app
}
