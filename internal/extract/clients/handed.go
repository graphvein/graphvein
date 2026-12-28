package clients

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// HandedPathRows are the rows of the handed path claim contract
// (docs/extract/clients.md, "Paths handed to a function, a hook or a
// component") in table order, the default HP-U last. TestHPContract keeps
// this list, the table and the fixture 1:1.
var HandedPathRows = []string{"HP-1", "HP-2", "HP-3", "HP-4", "HP-5", "HP-6", "HP-7", "HP-U"}

var handedTagHook func(row string)

// SetHandedPathTagHook installs (or, with nil, removes) the hook every
// handed path branch reports its row to. Tests only.
func SetHandedPathTagHook(hook func(row string)) { handedTagHook = hook }

func handedTag(row string) {
	if handedTagHook != nil {
		handedTagHook(row)
	}
}

const (
	// maxHandedDepth bounds the functions between the caller that writes
	// the path and the one that sends the request.
	maxHandedDepth = 4
	// maxHandedWays bounds the requests of one function its callers give
	// the path of.
	maxHandedWays = 4
	// maxHandedVisits bounds the calls looked at for one caller.
	maxHandedVisits = 16
)

// handedStep is a call inside a function that takes the function's own
// parameter on: the request itself, or a call of the next function.
type handedStep struct {
	file string
	call facts.ClientCall
	// request is what is sent when next is nil.
	request request
	next    *handedHelper
	// path names the parameter that holds the path: its position, then the
	// keys of the property (`0.url`).
	path string
	// segment says that a written segment and a `/` stand before the path.
	segment bool
	// function is where the function around the call starts, up to which the
	// conditions around the call are read.
	function int
}

// handedHelper is a function whose callers give the path of its request.
type handedHelper struct {
	identity, file string
	params         []facts.ClientParameter
	// scope is the URL scope its parameters are bound in.
	scope int
	steps []handedStep
}

// handedCall is the request of one caller.
type handedCall struct {
	file   string
	call   facts.ClientCall
	helper *handedHelper
	// read is the request, once it was read.
	read *handedReading
}

// handedPaths is what the pass found: the callers' requests by site, the
// requests of the functions they go through, and the JSX elements among the
// callers by file.
type handedPaths struct {
	reader   *handedReader
	calls    map[string]*handedCall
	inner    map[string]bool
	elements map[string][]facts.ClientCall
}

// handedReader follows the paths.
type handedReader struct {
	r *resolver
	// taken are the functions the wrapper rows and the declarations of
	// graphvein.yaml read.
	taken map[string]bool
	sites map[string][]callSite
	// functions are the functions of a file by the route scope of their
	// parameters.
	functions map[string]map[int]string
	helpers   map[string]*handedHelper
	guards    map[string][]handedGuard
	// outside is the environment of a caller: a call no other one is in.
	outside *environment
	// finding is set while functions are read without a caller: conditions
	// say nothing then, and no file is parsed for them.
	finding bool
	// visits and ways count the calls and requests read for one caller, over
	// says that they are too many.
	visits, ways int
	over         bool
}

// handedGuard is a condition a call stands under, and what it must be for
// the call to run.
type handedGuard struct {
	condition *parse.Node
	want      string
}

// handedPathsOf follows the paths handed to functions, hooks and components
// (rows HP-1 to HP-U). requests are the calls read already, pending the SWR
// calls whose key is not read in their own function.
func (r *resolver) handedPathsOf(requests, swr, pending map[string]request, wrappers map[string]wrapper, declared map[string]declaredWrapper, targets map[string]string, bridges []contract.Edge, answered func(handedStep, *handedReader) bool) handedPaths {
	x := &handedReader{r: r, taken: map[string]bool{}, functions: map[string]map[int]string{}, helpers: map[string]*handedHelper{}, guards: map[string][]handedGuard{}, outside: &environment{handed: &handedFrame{}}}
	out := handedPaths{reader: x, calls: map[string]*handedCall{}, inner: map[string]bool{}, elements: map[string][]facts.ClientCall{}}
	for id := range wrappers {
		x.taken[id] = true
	}
	for id := range declared {
		x.taken[id] = true
	}
	x.finding = true
	var order []*handedHelper
	reached := map[*handedHelper]int{}
	add := func(s handedStep, depth int) *handedHelper {
		h := x.helper(s)
		if h == nil {
			return nil
		}
		if _, known := reached[h]; !known {
			reached[h] = depth
			order = append(order, h)
		}
		return h
	}
	files := facts.Paths(r.files)
	for _, file := range files {
		d := r.files[file].Routes
		if d == nil || len(d.Parameters) == 0 {
			continue
		}
		for _, c := range d.Clients {
			site := siteKey(file, c.Span)
			for _, list := range []map[string]request{requests, swr, pending} {
				if q, ok := list[site]; ok && (q.library == "fetch" || q.library == "axios") && q.reported == "" {
					add(handedStep{file: file, call: c, request: q}, 1)
				}
			}
		}
	}
	if len(order) == 0 {
		return out
	}
	x.sites = siteIndex(r.files, x.withModuleCalls(targets))
	passed, bare := x.showElements(bridges)
	// between are the calls that hand a path on, with the function around
	// each.
	between := map[string]*handedHelper{}
	for i := 0; i < len(order); i++ {
		h := order[i]
		if reached[h] >= maxHandedDepth {
			continue
		}
		for _, s := range x.sites[h.identity] {
			site := siteKey(s.file, s.call.Span)
			if _, read := requests[site]; read || !x.reaches(h, s) {
				continue
			}
			if outer := add(handedStep{file: s.file, call: s.call, next: h}, reached[h]+1); outer != nil {
				between[site] = outer
			}
		}
	}
	x.finding = false
	// The outermost functions first: a call inside one that no caller gives a
	// path is a call of its own.
	silent := map[*handedHelper]bool{}
	for _, h := range slices.Backward(order) {
		// A path that only tests give says nothing about the application.
		tested := x.inTests(h.file)
		var found []*handedCall
		path := false
		if slices.ContainsFunc(h.steps, func(s handedStep) bool { return s.segment && answered(s, x) }) {
			// `/items/${id}` with a route `/items/:id`: a segment.
			handedTag("HP-U")
			silent[h] = true
			continue
		}
		for _, s := range x.sites[h.identity] {
			site := siteKey(s.file, s.call.Span)
			_, read := requests[site]
			if read || between[site] != nil && !silent[between[site]] || out.calls[site] != nil || !x.reaches(h, s) {
				continue
			}
			call := &handedCall{file: s.file, call: s.call, helper: h}
			given, slash := x.givesPath(call)
			path = path || slash && (tested || !x.inTests(s.file))
			if given {
				found = append(found, call)
			}
		}
		if !path || !slices.ContainsFunc(found, func(c *handedCall) bool { return x.reading(c).known }) {
			// No caller gives a path that is read: the request stays the
			// function's own.
			handedTag("HP-U")
			silent[h] = true
			continue
		}
		for _, call := range found {
			out.calls[siteKey(call.file, call.call.Span)] = call
			if call.call.Expression.Kind == "jsx_element" {
				out.elements[call.file] = append(out.elements[call.file], call.call)
			}
		}
		if len(found) > 0 && !passed[h.identity] && !(bare[h.identity] && x.ownPath(h)) {
			h.requests(0, func(s handedStep) { out.inner[siteKey(s.file, s.call.Span)] = true })
		}
	}
	return out
}

// withModuleCalls adds the calls outside every function, which have no call
// edge: `export const api = { list: () => send({ path: '/items' }) }`.
func (x *handedReader) withModuleCalls(targets map[string]string) map[string]string {
	out := maps.Clone(targets)
	for _, file := range facts.Paths(x.r.files) {
		d := x.r.files[file].Routes
		if d == nil {
			continue
		}
		for _, c := range d.Clients {
			site := siteKey(file, c.Span)
			if out[site] != "" || c.Expression.Kind != "call_expression" || c.Expression.Object == nil {
				continue
			}
			if kind, _, _, err := contract.ParseIdentity(c.Owner); err != nil || kind == "function" || kind == "method" {
				continue
			}
			if target := x.r.moduleTarget(file, c.Scope, *c.Expression.Object); target != "" {
				out[site] = target
			}
		}
	}
	return out
}

// moduleTarget is the function a name, or a member of a module's names
// (`import * as api`), stands for.
func (r *resolver) moduleTarget(file string, scope int, callee expr) string {
	if callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind != "identifier" {
		return r.functionTarget(file, scope, callee)
	}
	b, _, bound := r.binding(file, scope, callee.Object.Name)
	if !bound || b.Module == "" || b.Export != "*" {
		return ""
	}
	target := r.modules.ImportBinding(file, b.Module, b.Export, callee.Name)
	if target.External || target.Ambiguous || target.Identity == "" {
		return ""
	}
	if kind, _, _, err := contract.ParseIdentity(target.Identity); err != nil || kind != "function" {
		return ""
	}
	return target.Identity
}

// requests visits the requests a function sends for its callers.
func (h *handedHelper) requests(depth int, visit func(handedStep)) {
	if depth >= maxHandedDepth {
		return
	}
	for _, s := range h.steps {
		if s.next == nil {
			visit(s)
		} else {
			s.next.requests(depth+1, visit)
		}
	}
}

func (x *handedReader) inTests(file string) bool {
	return testscope.Classify(file, x.r.woRules) == testscope.Test
}

// ownPath reports a function that has a path of its own for a caller that
// gives none.
func (x *handedReader) ownPath(h *handedHelper) bool {
	given, _ := x.givesPath(&handedCall{file: h.file, helper: h})
	return given
}

// showElements adds the elements that show a component to its call sites.
// It returns the functions that are handed on as a value, whose callers are
// not all known, and the components shown somewhere without an attribute.
func (x *handedReader) showElements(bridges []contract.Edge) (passed, bare map[string]bool) {
	shown := map[string]string{}
	passed, bare = map[string]bool{}, map[string]bool{}
	for _, e := range bridges {
		switch e.Kind {
		case "renders":
			for _, v := range e.Evidence {
				shown[siteKey(v.File, v.Span)] = e.Target
			}
		case "passes_function":
			passed[e.Target] = true
		}
	}
	for _, file := range facts.Paths(x.r.files) {
		if d := x.r.files[file].Routes; d != nil {
			for _, c := range d.Elements {
				site := siteKey(file, c.Span)
				if target := shown[site]; target != "" {
					x.sites[target] = append(x.sites[target], callSite{file, c})
					delete(shown, site)
				}
			}
		}
	}
	for _, target := range shown {
		bare[target] = true
	}
	return passed, bare
}

// reaches reports a call that runs the function, not another one of its name
// (row LF-3).
func (x *handedReader) reaches(h *handedHelper, s callSite) bool {
	return s.call.Expression.Kind == "jsx_element" || x.r.invokes(s.file, s.call, wrapper{file: h.file, scope: h.steps[0].call.Scope})
}

// functionScopes are the function scopes around a scope, innermost first.
func functionScopes(scopes []facts.RouteScope, at int) []int {
	var out []int
	for at > 0 && at < len(scopes) {
		if scopes[at].Function {
			out = append(out, at)
		}
		at = scopes[at].Parent
	}
	return out
}

// helper finds the function around a call, the innermost one, whose
// parameter holds the path of the request the call makes, and adds the call
// to its steps.
func (x *handedReader) helper(s handedStep) *handedHelper {
	d := x.r.files[s.file].Routes
	if x.functions[s.file] == nil {
		x.functions[s.file] = map[int]string{}
		for id, at := range d.ParameterScopes {
			x.functions[s.file][at] = id
		}
	}
	routes, urls := functionScopes(d.Scopes, s.call.Scope), functionScopes(d.URLScopes, s.call.URLScope)
	if len(routes) != len(urls) {
		return nil
	}
	for i, at := range routes {
		id := x.functions[s.file][at]
		if id == "" || x.taken[id] || len(d.Parameters[id]) == 0 {
			continue
		}
		h := x.helpers[id]
		if h == nil {
			h = &handedHelper{identity: id, file: s.file, params: d.Parameters[id], scope: urls[i]}
		}
		s.function = d.Scopes[at].Start
		var read bool
		if s.path, s.segment, read = x.handedParameter(h, s); s.path == "" {
			if read {
				handedTag("HP-U")
				return nil
			}
			continue
		}
		if len(h.steps) >= maxHandedWays || len(h.steps) > 0 && h.steps[0].path != s.path || !x.r.ownName(s.file, s.function) {
			handedTag("HP-U")
			return nil
		}
		handedTag("HP-1")
		if i > 0 || s.request.swr {
			handedTag("HP-2")
		}
		if s.next != nil {
			handedTag("HP-4")
		}
		x.helpers[id] = h
		h.steps = append(h.steps, s)
		return h
	}
	return nil
}

// handedParameter names the parameter of a function that holds the path of
// the request a call inside it makes, "" for none; read says that the
// address does read a parameter.
func (x *handedReader) handedParameter(h *handedHelper, s handedStep) (path string, segment, read bool) {
	arguments := make([]handedValue, len(h.params))
	for i := range arguments {
		arguments[i].values = valueSet{unknownValue(expr{Kind: handedParameter, Name: strconv.Itoa(i)})}
	}
	ev := newEvaluation(x.r)
	x.visits, x.ways, x.over = 0, 0, false
	for _, sent := range x.sent(ev, s, x.frame(h, arguments), 0) {
		values := x.address(ev, sent)
		for _, v := range values {
			if sent.step.request.swr && v.emptyKey() {
				continue
			}
			name, behind, ok := pathParameter(v)
			segment = segment || behind
			for _, p := range v.pieces {
				read = read || p.expression.Kind == handedParameter
			}
			if !ok || path != "" && path != name || x.r.fromReturned(h.file, h.identity, v) {
				return "", false, read
			}
			path = name
		}
	}
	if ev.exhausted || x.over {
		return "", false, true
	}
	return path, segment, read
}

// pathParameter names the parameter an address takes its path from: it
// stands first or behind a base or a text, not in the query, and what
// follows it is text, whole segments or the query. segment says that a
// written segment and a `/` stand before it, as in `/items/${id}`: whether it
// is a path there is seen from the routes and the callers.
func pathParameter(v urlValue) (name string, segment, ok bool) {
	at := -1
	known := ""
	for i, p := range v.pieces {
		if p.expression.Kind == handedParameter && !p.literal {
			at = i
			break
		}
		if !p.literal && i > 0 || p.literal && strings.ContainsAny(p.text, "?#") {
			return "", false, false
		}
		known += p.text
	}
	if at < 0 {
		return "", false, false
	}
	before := ""
	after := v.pieces[at+1:]
	for i, p := range after {
		if p.literal {
			before += p.text
			if strings.ContainsAny(p.text, "?#") {
				break
			}
			continue
		}
		if !strings.HasSuffix(before, "/") {
			return "", false, false
		}
		if p.expression.Kind == handedParameter && i+1 < len(after) && (!after[i+1].literal || !strings.HasPrefix(after[i+1].text, "/") && !strings.HasPrefix(after[i+1].text, "?")) {
			// Another parameter is a segment only alone between slashes.
			return "", false, false
		}
		before = ""
	}
	return v.pieces[at].expression.Name, known != "/" && strings.HasSuffix(known, "/"), true
}

// frame is a call of a function with the arguments.
func (x *handedReader) frame(h *handedHelper, arguments []handedValue) *environment {
	d := x.r.files[h.file].Routes
	f := &handedFrame{file: h.file, scope: h.scope, start: d.Scopes[d.ParameterScopes[h.identity]].Start, names: map[string]handedName{}}
	own := evaluationContext{file: h.file, scope: h.scope}
	for i, p := range h.params {
		argument := handedValue{}
		if i < len(arguments) {
			argument = arguments[i]
		}
		if p.Name != "" && !p.Written {
			f.names[p.Name] = handedName{argument: argument, def: p.Default}
		}
		if p.Pattern == nil || p.Pattern.Written {
			continue
		}
		if argument.absent() {
			argument = handedValue{at: own, e: p.Pattern.Default}
		}
		var taken []string
		for _, q := range p.Pattern.Properties {
			taken = append(taken, q.Key)
			f.names[q.Name] = handedName{argument: argument, key: q.Key, def: q.Default}
		}
		if p.Pattern.Rest != "" {
			f.names[p.Pattern.Rest] = handedName{argument: argument, rest: true, taken: taken}
		}
	}
	return &environment{values: map[string]localValue{}, handed: f}
}

// handedArguments are the values a call gives, read in the context of the call.
func handedArguments(c facts.ClientCall, at evaluationContext) []handedValue {
	out := make([]handedValue, 0, len(c.Expression.Args))
	spread := false
	for _, a := range c.Expression.Args {
		spread = spread || a.Kind == "spread_element"
		if spread {
			// The positions behind a spread are not known.
			out = append(out, handedValue{values: valueSet{unknownValue(a)}})
			continue
		}
		out = append(out, handedValue{at: at, e: a})
	}
	return out
}

// handedRequest is a request with the context it is sent in, and the calls
// on the way to it.
type handedRequest struct {
	step handedStep
	at   evaluationContext
	way  []handedStep
}

// sent lists the requests a step leads to in a call: the one it is, or those
// of the function it calls. A step a condition of the call rules out sends
// nothing.
func (x *handedReader) sent(ev *evaluation, s handedStep, env *environment, depth int) []handedRequest {
	at := evaluationContext{file: s.file, scope: s.call.URLScope, env: env, route: s.call.Scope}
	if x.visits++; x.visits > maxHandedVisits {
		x.over = true
	}
	if x.over || depth >= maxHandedDepth || !x.finding && !x.runs(ev, s, at) {
		return nil
	}
	if s.next == nil {
		if x.ways++; x.ways > maxHandedWays {
			x.over = true
			return nil
		}
		if s.request.keyScope > 0 {
			at.scope = s.request.keyScope
		}
		return []handedRequest{{step: s, at: at, way: []handedStep{s}}}
	}
	var out []handedRequest
	inside := x.frame(s.next, handedArguments(s.call, at))
	for _, next := range s.next.steps {
		for _, q := range x.sent(ev, next, inside, depth+1) {
			q.way = append([]handedStep{s}, q.way...)
			out = append(out, q)
		}
	}
	return out
}

// address evaluates the address of a request.
func (x *handedReader) address(ev *evaluation, q handedRequest) valueSet {
	ev.paths, ev.keys = true, q.step.request.swr
	defer func() { ev.keys = false }()
	unread := valueSet{unknownValue(expr{Kind: "unknown"})}
	if q.step.request.swr && !x.plainHook(ev, q) {
		return unread
	}
	if configured(q.step) {
		entry, state := ev.entry(handedValue{at: q.at, e: q.step.request.config}, "url")
		if state != entryPresent {
			return unread
		}
		return ev.read(entry)
	}
	return ev.expression(q.at, q.step.request.url)
}

// configured reports an axios request whose address is an entry of its
// config, `axios({ url })` or `client.request({ url })`.
func configured(s handedStep) bool {
	q := s.request
	args := s.call.Expression.Args
	return q.library == "axios" && !q.swr && q.wrapper == "" && len(args) > 0 && q.config.Kind != "" && q.config.Offset == args[0].Offset && q.url.Offset != args[0].Offset
}

// plainHook reports an SWR call whose options, given by the caller, name no
// other fetcher and no middleware.
func (x *handedReader) plainHook(ev *evaluation, q handedRequest) bool {
	args := q.step.call.Expression.Args
	at := evaluationContext{file: q.step.file, scope: q.step.call.URLScope, env: q.at.env, route: q.step.call.Scope}
	for _, a := range args[min(1, len(args)):] {
		given := ev.fromHanded(at, a)
		for _, k := range a.Keywords() {
			if k.Value.Kind == "spread_element" && len(k.Value.Parts()) == 1 {
				given = given || ev.fromHanded(at, k.Value.Parts()[0])
			}
		}
		if !given {
			continue
		}
		for _, key := range []string{"fetcher", "use"} {
			if entry, state := ev.entry(handedValue{at: at, e: a}, key); state == entryUnknown || state == entryPresent && !handedOnly(entry) {
				return false
			}
		}
	}
	return true
}

// handedOnly reports a value that only a caller decides.
func handedOnly(v handedValue) bool {
	return len(v.values) == 1 && len(v.values[0].pieces) == 1 && v.values[0].pieces[0].expression.Kind == handedParameter
}

// runs reports whether the conditions around a step allow it in this call.
func (x *handedReader) runs(ev *evaluation, s handedStep, at evaluationContext) bool {
	for _, g := range x.conditions(s) {
		if got := ev.holds(at, typescript.URLExpression(g.condition)); got != "" && got != g.want {
			handedTag("HP-7")
			return false
		}
	}
	return true
}

// conditions lists the conditions between a function and a call in it: of
// the branches around the call, and of a branch before it that leaves.
func (x *handedReader) conditions(s handedStep) []handedGuard {
	key := siteKey(s.file, s.call.Span)
	if out, ok := x.guards[key]; ok {
		return out
	}
	var out []handedGuard
	if t := x.r.objectTree(s.file); t != nil {
		start, end := s.call.Expression.Offset, s.call.Expression.Offset+len(s.call.Expression.Text)
		inside := func(n *parse.Node) bool { return n != nil && int(n.Start) <= start && int(n.End) >= end }
		within := false
		for n := t.root; n != nil; {
			within = within || int(n.Start) == s.function && functionLike(n)
			var next *parse.Node
			for _, c := range n.Children {
				if inside(c) {
					next = c
				}
			}
			if within {
				out = append(out, branches(n, next, inside)...)
			}
			n = next
		}
	}
	x.guards[key] = out
	return out
}

func functionLike(n *parse.Node) bool { return functionKind(n) || n.Kind == "method_definition" }

// branches are the conditions a node puts on its child next.
func branches(n, next *parse.Node, inside func(*parse.Node) bool) []handedGuard {
	var out []handedGuard
	switch n.Kind {
	case "if_statement", "ternary_expression":
		if inside(n.Fields["consequence"]) {
			out = append(out, handedGuard{n.Fields["condition"], "true"})
		} else if inside(n.Fields["alternative"]) {
			out = append(out, handedGuard{n.Fields["condition"], "false"})
		}
	case "binary_expression":
		if inside(n.Fields["right"]) {
			if slices.Contains(n.Tokens, "&&") {
				out = append(out, handedGuard{n.Fields["left"], "true"})
			} else if slices.Contains(n.Tokens, "||") {
				out = append(out, handedGuard{n.Fields["left"], "false"})
			}
		}
	case "statement_block":
		if next != nil && next.Kind == "function_declaration" {
			// Declared before the block runs: it may be called above the
			// branch that leaves.
			return nil
		}
		for _, c := range n.Children {
			if c == next {
				break
			}
			if c.Kind == "if_statement" && c.Fields["alternative"] == nil && endsFunction(c.Fields["consequence"]) {
				out = append(out, handedGuard{c.Fields["condition"], "false"})
			}
		}
	}
	return out
}

// endsFunction reports a branch that ends the function.
func endsFunction(n *parse.Node) bool {
	if n != nil && n.Kind == "statement_block" && len(n.Children) > 0 {
		n = n.Children[len(n.Children)-1]
	}
	return n != nil && (n.Kind == "return_statement" || n.Kind == "throw_statement")
}

// requestsOf are the requests a caller sends through the function it calls.
func (x *handedReader) requestsOf(ev *evaluation, c *handedCall) (*environment, []handedRequest) {
	x.visits, x.ways, x.over = 0, 0, false
	at := evaluationContext{file: c.file, scope: c.call.URLScope, env: x.outside, route: c.call.Scope}
	arguments := handedArguments(c.call, at)
	keys := strings.Split(c.helper.steps[0].path, ".")
	if i, _ := strconv.Atoi(keys[0]); i < len(arguments) {
		arguments[i].given, arguments[i].path = true, keys[1:]
	}
	env := x.frame(c.helper, arguments)
	var out []handedRequest
	for _, s := range c.helper.steps {
		out = append(out, x.sent(ev, s, env, 0)...)
	}
	return env, out
}

// pathOf is the argument a caller gives for the path, and its values with
// the parameter's default.
func (x *handedReader) pathOf(ev *evaluation, c *handedCall, env *environment) (handedValue, valueSet) {
	keys := strings.Split(c.helper.steps[0].path, ".")
	at, _ := strconv.Atoi(keys[0])
	f := env.handed
	arguments := handedArguments(c.call, evaluationContext{file: c.file, scope: c.call.URLScope, env: x.outside, route: c.call.Scope})
	var argument handedValue
	if at < len(arguments) {
		argument = arguments[at]
	}
	own := evaluationContext{file: c.helper.file, scope: c.helper.scope, env: env}
	p := c.helper.params[at]
	keys = keys[1:]
	if p.Pattern != nil && len(keys) > 0 {
		for _, q := range p.Pattern.Properties {
			if q.Key == keys[0] && len(keys) == 1 {
				value, _ := ev.entry(argument, q.Key)
				return value, ev.handedValues(f, own, f.names[q.Name], expr{Kind: "unknown"})
			}
		}
	}
	for _, key := range keys {
		next, state := ev.entry(argument, key)
		if state == entryUnknown {
			return handedValue{}, valueSet{unknownValue(expr{Kind: "unknown"})}
		}
		argument = next
	}
	return argument, ev.orDefault(own, ev.read(argument), p.Default)
}

// givesPath reports whether a caller gives a path at all (no request is sent
// for one that is left out or empty), and whether it writes a path.
func (x *handedReader) givesPath(c *handedCall) (given, slash bool) {
	ev := newEvaluation(x.r)
	env, sent := x.requestsOf(ev, c)
	if len(sent) == 0 {
		return false, false
	}
	_, values := x.pathOf(ev, c, env)
	for _, v := range values {
		if v.emptyKey() {
			continue
		}
		given = true
		text := ""
		for _, p := range v.pieces {
			if p.literal {
				text += p.text
			} else {
				text += "x"
			}
		}
		slash = slash || writesPath(text)
	}
	return given, slash
}

// writesPath reports an address with a path of its own: more than an origin
// (`https://api.example.com`) and more than one bare word.
func writesPath(text string) bool {
	text, _, _ = strings.Cut(text, "?")
	if origin := absolute.FindString(text); origin != "" {
		_, text, _ = strings.Cut(text[len(origin):], "/")
		return text != ""
	}
	at := strings.Index(text, "/")
	return at >= 0 && strings.Trim(text, "/") != ""
}

// handedReading is a caller's request, read.
type handedReading struct {
	request request
	method  string
	static  bool
	values  valueSet
	ev      *evaluation
	// known is false when the address stays unread.
	known bool
}

// reading reads the request of a caller. When the function sends several
// that differ, its address and method stay unread.
func (x *handedReader) reading(c *handedCall) *handedReading {
	if c.read == nil {
		out := x.readRequest(c)
		c.read = &out
	}
	return c.read
}

func (x *handedReader) readRequest(c *handedCall) handedReading {
	ev := newEvaluation(x.r)
	env, sent := x.requestsOf(ev, c)
	over := x.over
	path, given := x.pathOf(ev, c, env)
	var out handedReading
	// A path no part of which is read is not one segment of an address.
	same := !over && !slices.ContainsFunc(given, func(v urlValue) bool { return !v.emptyKey() && !x.startsRead(c, v) })
	for i, q := range sent {
		values := x.placed(c, q, x.address(ev, q))
		method, static := x.method(ev, q)
		request := x.settled(ev, q)
		if i == 0 {
			out = handedReading{request: request, method: method, static: static, values: values}
			for _, s := range q.way {
				ev.addEvidence(s.file, &s.call.Span)
			}
			continue
		}
		same = same && method == out.method && static == out.static && request.library == out.request.library && reflect.DeepEqual(plainValues(values), plainValues(out.values))
	}
	out.known = same && !ev.exhausted
	if !out.known {
		handedTag("HP-U")
		out.values, out.method, out.static = valueSet{unknownValue(expr{Kind: "unknown"})}, "DYNAMIC", false
	}
	out.ev = ev
	out.request.wrapper = c.helper.identity
	out.request.handed = true
	out.request.url = path.e
	if text := compact(path.e.Text); text == "" {
		out.request.url = expr{Kind: "unknown"}
		if len(given) == 1 && given[0].kind == "string" && allLiteral(given[0].pieces) {
			// An entry of a constant, or the function's default.
			out.request.url.Text = "'" + given[0].text + "'"
		} else {
			out.request.url.Text = c.unread()
		}
	}
	return out
}

// unread is the text shown for a path that is not read: the argument that
// may hold it, or the name of the attribute.
func (c *handedCall) unread() string {
	keys := strings.Split(c.helper.steps[0].path, ".")
	if at, _ := strconv.Atoi(keys[0]); c.call.Expression.Kind != "jsx_element" && at < len(c.call.Expression.Args) {
		return c.call.Expression.Args[at].Text
	}
	return keys[len(keys)-1]
}

// startsRead reports a path that starts with a text or a base address.
func (x *handedReader) startsRead(c *handedCall, v urlValue) bool {
	first := slices.IndexFunc(v.pieces, func(p piece) bool { return !p.literal || p.text != "" })
	if v.kind != "string" || first < 0 {
		return false
	}
	p := v.pieces[first]
	if p.literal {
		return true
	}
	home := evaluationContext{file: c.file, scope: c.call.URLScope}
	if p.home != nil {
		home = *p.home
	}
	return len(v.pieces) > first+1 && x.closed(home, p.expression).Kind != "orval_parameter"
}

func plainValues(values valueSet) []string {
	var out []string
	for _, v := range values {
		out = append(out, valueKey(v))
	}
	return out
}

// placed closes the pieces of an address that are not the caller's: a base
// of the function keeps its name, any other becomes a parameter, so nothing
// of the caller's file is read under their name.
func (x *handedReader) placed(c *handedCall, q handedRequest, values valueSet) valueSet {
	out := make(valueSet, 0, len(values))
	for _, v := range values {
		v.pieces = slices.Clone(v.pieces)
		for i := range v.pieces {
			p := &v.pieces[i]
			if p.literal {
				continue
			}
			home := q.at
			if p.home != nil {
				home = *p.home
			}
			if home.file == c.file && (home.env == nil || home.env == x.outside) {
				p.home = nil
				continue
			}
			p.expression, p.home = x.closed(home, p.expression), nil
		}
		out = append(out, v)
	}
	return out
}

func (x *handedReader) closed(home evaluationContext, e expr) expr {
	switch e.Kind {
	case "environment_base", classBaseKind, documentBaseKind, runtimeBaseKind:
		return e
	}
	if base, ok := x.r.classBase(home.file, e); ok {
		return base
	}
	text := e.Text
	if text == "" {
		text = e.Name
	}
	local := false
	if e.Kind == "identifier" {
		_, at, bound, _ := newEvaluation(x.r).binding(home, e.Name)
		local = bound && at != 0
	}
	if !local && x.r.baseShaped(home.file, 0, e) {
		return expr{Kind: "environment_base", Name: e.Name, Text: text}
	}
	return expr{Kind: "orval_parameter", Name: dynamicName(e), Text: text}
}

// method reads the method of a request in a call, as the client would.
func (x *handedReader) method(ev *evaluation, q handedRequest) (string, bool) {
	request := q.step.request
	const unread = "DYNAMIC"
	if request.swr {
		return "GET", true
	}
	entry := func(key string) (valueSet, presence) {
		if request.config.Kind == "" {
			return nil, entryAbsent
		}
		v, state := ev.entry(handedValue{at: q.at, e: request.config}, key)
		if state != entryPresent {
			return nil, state
		}
		return ev.read(v), state
	}
	one := func(values valueSet) (string, bool) {
		text := ""
		for i, v := range values {
			now := "GET"
			if v.kind != "undefined" {
				if v.kind != "string" || !allLiteral(v.pieces) || v.text == "" {
					return unread, false
				}
				now = v.text
			}
			if i > 0 && now != text {
				return unread, false
			}
			text = now
		}
		return text, text != ""
	}
	if request.library == "fetch" {
		if m := x.r.fetchMethod(q.step.file, q.step.call.URLScope, request.config, request.wrapper == ""); m.Kind == "literal" {
			return m.Name, true
		}
		values, state := entry("method")
		if state == entryUnknown {
			return unread, false
		}
		text, ok := "GET", true
		if state == entryPresent {
			if text, ok = one(values); ok {
				text, ok = fetchMethodToken(text)
			}
		}
		if ok && (text == "GET" || text == "HEAD") {
			// A GET with a body is not sent (row FI-5).
			body, state := entry("body")
			ok = state == entryAbsent
			if state == entryPresent {
				ok = !slices.ContainsFunc(body, func(v urlValue) bool { return v.kind != "undefined" && v.kind != "null" })
			}
		}
		if !ok {
			return unread, false
		}
		return text, true
	}
	if !configured(q.step) && request.method.Kind != "" && request.method.Kind != "dynamic" {
		if text, ok := one(ev.value(q.at, request.method)); ok {
			return strings.ToUpper(text), true
		}
		return unread, false
	}
	values, state := entry("method")
	switch state {
	case entryAbsent:
		return "GET", true
	case entryPresent:
		if text, ok := one(values); ok {
			return strings.ToUpper(text), true
		}
	}
	return unread, false
}

// settled is a request as the caller sends it: the entries of its config that
// move the address are read in the function, the others are left out.
func (x *handedReader) settled(ev *evaluation, q handedRequest) request {
	out := q.step.request
	out.method, out.keyScope, out.pending = expr{}, 0, false
	if out.library != "axios" || out.config.Kind == "" {
		out.config, out.options = expr{}, nil
		return out
	}
	config := expr{Kind: "object"}.WithProperties(map[string]expr{})
	out.options = nil
	for _, key := range []string{"baseURL", "allowAbsoluteUrls"} {
		entry, state := ev.entry(handedValue{at: q.at, e: out.config}, key)
		if state == entryAbsent {
			continue
		}
		value := expr{Kind: "unknown", Text: key}
		if state == entryPresent {
			if values := ev.read(entry); len(values) == 1 {
				if values[0].kind == "undefined" {
					continue
				}
				if values[0].kind == "string" && allLiteral(values[0].pieces) {
					value = expr{Kind: "literal", Name: values[0].text, Text: "'" + values[0].text + "'"}
				}
			}
		}
		config.Properties()[key] = value
	}
	out.config = config
	return out
}

// expansionOf is parameterExpansion, also for a request whose path the call
// gives to a function: the value is put into the call's arguments.
func (r *resolver) expansionOf(handed handedPaths, file string, c facts.ClientCall, q request, method string, static bool, basePaths map[string]string, envBases map[string]config.EnvBase) func(parameter, value string) (map[string]any, *evaluation) {
	call := handed.calls[siteKey(file, c.Span)]
	if call == nil || !q.handed {
		return r.parameterExpansion(file, c, q, method, static, basePaths, envBases)
	}
	return func(parameter, value string) (map[string]any, *evaluation) {
		with := *call
		with.read = nil
		args := make([]expr, len(c.Expression.Args))
		for i, a := range c.Expression.Args {
			args[i] = substitute(a, map[string]expr{parameter: {Kind: "literal", Name: value, Text: value}})
		}
		with.call.Expression.Args = args
		got := handed.reader.reading(&with)
		attrs, ev := r.addressAttributes(file, c.Scope, c.URLScope, got.request, method, static, basePaths, got.ev, got.values)
		applyEnvBase(attrs, ev, envBases)
		return attrs, ev
	}
}
