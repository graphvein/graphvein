package routes

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/secretclass"
)

// Paths written behind a value the code does not fix (T150; rows UP-1, UP-12
// and UP-23 of docs/contract/claims/unknown-prefix-paths.md): a server that
// puts a configured base path in front of its routes writes
// r.Get(cfg.BaseURL+"/cart", h), r.Route(path.Join(base, "/v1"), f) or
// http.StripPrefix(cfg.BaseURL, r). The part behind the value is known. The
// value becomes a hop with its own expression as its name, so every route
// behind it shares one "prefix unknown" and one question in Help.

// goBaseAssumption is stated on every path these forms give: the value holds
// a path and nothing else.
const goBaseAssumption = "GR-V11"

// goBased is an expression read as one unread value and a known path.
type goBased struct {
	// value is the unread expression, name its text.
	value *facts.GoExpr
	name  string
	// tail is the known path behind it ("" when there is none), method a
	// request method written in front of it ("GET "+base+"/cart").
	tail, method string
	literal      bool
	// several says that the name may hold more than one value, or one the
	// code does fix; private that nobody should be asked for it (a secret,
	// or one path segment behind a "/"). Neither is named or asked about.
	several, private bool
}

// asked reports a value the views may name and Help may ask for.
func (b goBased) asked() bool { return !b.several && !b.private }

// text is the expression as the messages show it.
func (b goBased) text() string {
	out := b.name
	if b.method != "" {
		out = `"` + b.method + ` "+` + out
	}
	if b.tail != "" {
		out += `+"` + b.tail + `"`
	}
	return out
}

// goCallsOf reports a call pkg.F(...) of the standard package at path.
func (l *goLinker) goCallsOf(at goAt, e *facts.GoExpr, pkg string, names ...string) bool {
	c := e.Callee
	if e.Kind != facts.GoCall || c == nil || c.Kind != facts.GoSelector || !goHasString(names, c.Name) {
		return false
	}
	imp, ok := l.importOf(at, c.Object)
	return ok && imp.path == pkg && imp.files == nil
}

// based reads e as one unread value and a known path behind it. Two unread
// values, or an unread value behind a known one, are not read.
func (l *goLinker) based(at goAt, e *facts.GoExpr, depth int) (goBased, bool) {
	if depth > 8 {
		return goBased{}, false
	}
	switch {
	case e.Kind == facts.GoBinary:
		return l.basedSum(at, e, depth)
	case l.goCallsOf(at, e, "path", "Join") && len(e.Args) > 0:
		return l.basedJoin(at, e, depth)
	case l.goCallsOf(at, e, "strings", "TrimSuffix", "TrimRight") && len(e.Args) == 2:
		if cut, _, ok := l.constant(at, &e.Args[1]); !ok || cut != "/" {
			break
		}
		b, ok := l.based(at, &e.Args[0], depth+1)
		b.tail = strings.TrimSuffix(b.tail, "/")
		return b, ok
	case e.Kind == facts.GoIdentifier:
		n := l.lookup(at, e.Name)
		switch n.kind {
		case "local":
			bd := n.rec.fn.Bindings[n.decl]
			if w := l.writes(n, e.Name); len(w) == 1 && w[0] == n.decl && len(bd.Values) == len(bd.Names) && (bd.Kind == facts.GoBindDefine || bd.Kind == facts.GoBindVar) {
				value := &bd.Values[hasName(bd.Names, e.Name)]
				where := goAt{n.rec, bd.Block, goStart(bd.Span)}
				if b, ok := l.based(where, value, depth+1); ok {
					b.several = b.several || goLooped(n.rec, bd.Block)
					return b, true
				}
			}
		case "param":
			if v, from, found := l.onlyArgument(n); found {
				if _, _, ok := l.constant(from, v); !ok {
					if b, ok := l.based(from, v, depth+1); ok {
						return b, true
					}
				}
			}
		case "result":
		case "package":
			if n.pkgVar == nil {
				return goBased{}, false
			}
		default:
			if n.kind != "" || !l.unvalued(at.rec.file, e.Name) {
				return goBased{}, false
			}
		}
	case e.Kind == facts.GoSelector, e.Kind == facts.GoCall:
	default:
		return goBased{}, false
	}
	several := !l.oneValue(at, e)
	name := goValueText(e)
	if name == "" || strings.Contains(name, "?") {
		return goBased{}, false
	}
	return goBased{value: e, name: name, literal: true, several: several, private: goSecretName(e)}, true
}

// goSecretName reports a value whose name says that it is a secret.
func goSecretName(e *facts.GoExpr) bool {
	for ; e != nil; e = e.Object {
		if secretclass.SecretWord(e.Name) || e.Kind == facts.GoCall && e.Callee != nil && goSecretName(e.Callee) {
			return true
		}
		for i := range e.Args {
			if a := &e.Args[i]; a.Kind == facts.GoString && secretclass.SecretWord(a.Value) || a.Kind != facts.GoString && goSecretName(a) {
				return true
			}
		}
	}
	return false
}

// goLooped reports a block inside a for statement or a function literal of its
// own, whose bindings hold a new value each time.
func goLooped(rec *goRecord, block int) bool {
	fn := rec.fn
	for b := block; b > 0 && b < len(fn.Blocks); b = fn.Blocks[b].Parent {
		if fn.Blocks[b].Kind == facts.GoBlockFor {
			return true
		}
	}
	return false
}

// oneValue reports that a name, or the first name of a member, holds one value
// that the code does not fix, wherever the function reads it: no loop binds
// it, it is not written again, and a parameter gets it from one call.
func (l *goLinker) oneValue(at goAt, e *facts.GoExpr) bool {
	for e.Kind == facts.GoSelector && e.Object != nil {
		if _, isImport := l.importOf(at, e.Object); isImport {
			return true
		}
		if l.stored(at.rec.file, e.Name) || !l.memberBefore(at, e.Name) {
			return false
		}
		if e.Object.Kind == facts.GoIdentifier {
			// The object: only what writes the name counts, not which
			// call passes it (one configuration, usually).
			n := l.lookup(at, e.Object.Name)
			switch n.kind {
			case "local":
				bd := n.rec.fn.Bindings[n.decl]
				return len(l.writes(n, e.Object.Name)) == 1 && !goLooped(n.rec, bd.Block) && (bd.Kind == facts.GoBindDefine || bd.Kind == facts.GoBindVar)
			case "param":
				return len(l.writes(n, e.Object.Name)) == 0
			}
			return true
		}
		e = e.Object
	}
	if e.Kind != facts.GoIdentifier {
		return true
	}
	n := l.lookup(at, e.Name)
	switch n.kind {
	case "local":
		bd := n.rec.fn.Bindings[n.decl]
		w := l.writes(n, e.Name)
		if len(w) != 1 || w[0] != n.decl || goLooped(n.rec, bd.Block) || bd.Kind != facts.GoBindDefine && bd.Kind != facts.GoBindVar || len(bd.Values) == 0 {
			return false
		}
		if len(bd.Values) == len(bd.Names) {
			if _, _, ok := l.constant(goAt{n.rec, bd.Block, goStart(bd.Span)}, &bd.Values[hasName(bd.Names, e.Name)]); ok {
				return false
			}
		}
		return true
	case "param":
		if len(l.writes(n, e.Name)) > 0 || !l.calledOnce(n.rec) {
			return false
		}
		if v, from, found := l.onlyArgument(n); found {
			_, _, known := l.constant(from, v)
			return !known
		}
		return true
	case "package", "":
		return l.writtenBefore(at, e.Name)
	}
	return true
}

// writtenBefore reports that the function writes a package variable at most
// once, outside loops, and not after the use.
func (l *goLinker) writtenBefore(at goAt, name string) bool {
	count := 0
	for _, rec := range l.records[at.rec.file] {
		if rec.decl != at.rec.decl {
			continue
		}
		for _, bd := range rec.fn.Bindings {
			if hasName(bd.Names, name) < 0 || bd.Kind != facts.GoBindAssign && bd.Kind != facts.GoBindRangeAssign {
				continue
			}
			if n := l.lookup(goAt{rec, bd.Block, goStart(bd.Span)}, name); n.kind != "package" && n.kind != "" {
				continue
			}
			count++
			if rec != at.rec || goLooped(rec, bd.Block) || !at.pos.after(bd.Span) {
				return false
			}
		}
	}
	return count <= 1
}

// memberBefore is writtenBefore for a field of this name.
func (l *goLinker) memberBefore(at goAt, field string) bool {
	count := 0
	for _, rec := range l.records[at.rec.file] {
		if rec.decl != at.rec.decl {
			continue
		}
		for _, bd := range rec.fn.Bindings {
			if bd.Target == nil || bd.Target.Name != field {
				continue
			}
			count++
			if rec != at.rec || goLooped(rec, bd.Block) || !at.pos.after(bd.Span) {
				return false
			}
		}
	}
	return count <= 1
}

// stored reports a store into a field of this name in the file.
func (l *goLinker) stored(file, field string) bool {
	g := l.files[file].Go
	if g == nil {
		return false
	}
	owned := func(owners map[string][]string) bool {
		for _, fields := range owners {
			if goHasString(fields, field) {
				return true
			}
		}
		return false
	}
	return g.Names["."+field].Stores > 0 || owned(g.StoreOwners) || g.Routes != nil && (owned(g.Routes.StoreOwners) || g.Routes.Unkept["=."+field] > 0)
}

// calledOnce reports a named function that production code calls from one
// place outside loops, and uses in no other way.
func (l *goLinker) calledOnce(rec *goRecord) bool {
	if rec == nil || rec.parent != nil || rec.fn == nil {
		return false
	}
	calls, other := 0, false
	l.nameUsesOf(rec, func(file string, u facts.GoNameUse) {
		if goTestFile(file) && !goTestFile(rec.file) {
			return
		}
		calls += u.Calls
		other = other || u.Values > 0
		for _, c := range u.Callers {
			other = other || c.Repeat
		}
	})
	return calls <= 1 && !other
}

// onlyArgument is what the one call of a function gives a parameter, when the
// payload holds that call.
func (l *goLinker) onlyArgument(n goName) (*facts.GoExpr, goAt, bool) {
	if len(l.writes(n, n.rec.fn.Params[n.decl].Name)) > 0 || !l.calledOnce(n.rec) {
		return nil, goAt{}, false
	}
	key := fmt.Sprintf("%s#%d", n.rec.key, n.decl)
	if l.arguments == nil {
		l.arguments = map[string]goArgument{}
		l.indexArguments()
	}
	a, ok := l.arguments[key]
	return a.value, a.at, ok
}

// goArgument is one argument of a call and where it is read.
type goArgument struct {
	value *facts.GoExpr
	at    goAt
}

// indexArguments keeps the arguments of every captured call of a named
// function, once for all.
func (l *goLinker) indexArguments() {
	keep := func(at goAt, e *facts.GoExpr) {
		rec := l.calledRecord(at, e)
		if rec == nil || goTestFile(at.rec.file) && !goTestFile(rec.file) {
			return
		}
		for i := range e.Args {
			if i < len(rec.fn.Params) && !rec.fn.Params[i].Variadic {
				l.arguments[fmt.Sprintf("%s#%d", rec.key, i)] = goArgument{&e.Args[i], at}
			}
		}
	}
	var walk func(at goAt, e *facts.GoExpr)
	walk = func(at goAt, e *facts.GoExpr) {
		if e == nil || e.Kind == facts.GoFuncLit {
			return
		}
		if e.Kind == facts.GoCall {
			keep(at, e)
		}
		walk(at, e.Object)
		walk(at, e.Callee)
		walk(at, e.Left)
		walk(at, e.Right)
		for i := range e.Args {
			walk(at, &e.Args[i])
		}
		for i := range e.Elements {
			walk(at, &e.Elements[i].Value)
		}
	}
	for _, file := range facts.Paths(l.files) {
		for _, rec := range l.records[file] {
			for i := range rec.fn.Calls {
				c := &rec.fn.Calls[i]
				walk(goAt{rec, c.Block, goStart(c.Span)}, &c.Call)
			}
			for i := range rec.fn.Bindings {
				for j := range rec.fn.Bindings[i].Values {
					walk(goAt{rec, rec.fn.Bindings[i].Block, goStart(rec.fn.Bindings[i].Span)}, &rec.fn.Bindings[i].Values[j])
				}
			}
			for i := range rec.fn.Returns {
				for j := range rec.fn.Returns[i].Values {
					walk(goAt{rec, rec.fn.Returns[i].Block, goStart(rec.fn.Returns[i].Span)}, &rec.fn.Returns[i].Values[j])
				}
			}
		}
	}
}

// goValueText is the text of a name, a member or a call.
func goValueText(e *facts.GoExpr) string {
	switch {
	case e == nil:
		return "?"
	case e.Text != "":
		return e.Text
	case e.Kind == facts.GoSelector:
		return goValueText(e.Object) + "." + e.Name
	case e.Kind == facts.GoCall:
		args := make([]string, 0, len(e.Args))
		for i := range e.Args {
			if text := goValueText(&e.Args[i]); text != "?" {
				args = append(args, text)
				continue
			}
			args = append(args, "...")
		}
		return goValueText(e.Callee) + "(" + strings.Join(args, ",") + ")"
	}
	return goExprText(e)
}

// unvalued reports a package-level variable of file's package whose
// declaration states no value the payload keeps (row RN-unvalued).
func (l *goLinker) unvalued(file, name string) bool {
	for _, p := range l.ownFiles(file) {
		if g := l.files[p].Go; g != nil && hasName(g.Unvalued, name) >= 0 {
			return true
		}
	}
	return false
}

// basedSum reads a "+" chain: an optional method or "/", the unread value,
// then constants.
func (l *goLinker) basedSum(at goAt, e *facts.GoExpr, depth int) (goBased, bool) {
	var parts []*facts.GoExpr
	var flat func(x *facts.GoExpr) bool
	flat = func(x *facts.GoExpr) bool {
		if x == nil || len(parts) > 16 {
			return false
		}
		if x.Kind != facts.GoBinary {
			parts = append(parts, x)
			return true
		}
		return x.Value == "+" && flat(x.Left) && flat(x.Right)
	}
	if !flat(e) {
		return goBased{}, false
	}
	var b goBased
	found := false
	front, tail, literal := "", "", true
	for _, x := range parts {
		text, lit, ok := l.constant(at, x)
		switch {
		case ok && found:
			tail += text
			literal = literal && lit
		case ok:
			front += text
		case found:
			return goBased{}, false
		default:
			if b, found = l.based(at, x, depth+1); !found {
				return goBased{}, false
			}
		}
	}
	if !found || b.method != "" && front != "" {
		return goBased{}, false
	}
	if method, rest, ok := strings.Cut(front, " "); ok && goGinMethod.MatchString(method) {
		b.method, front = method, strings.TrimLeft(rest, " ")
	}
	if front != "" && front != "/" || b.tail == "" && tail != "" && !strings.HasPrefix(tail, "/") {
		return goBased{}, false
	}
	b.tail += tail
	if front == "/" {
		// One path segment, not a base path.
		b.name, b.private = `"/"+`+b.name, true
	}
	b.literal = b.literal && literal
	return b, goPlainTail(b.tail)
}

// goPlainTail reports a known path whose segments stay as written: no "." or
// ".." and no empty one inside.
func goPlainTail(tail string) bool {
	parts := strings.Split(tail, "/")
	for i, p := range parts {
		if p == "." || p == ".." || p == "" && i > 0 && i < len(parts)-1 {
			return false
		}
	}
	return true
}

// basedJoin reads path.Join(value, "a", "b") as the value and /a/b.
func (l *goLinker) basedJoin(at goAt, e *facts.GoExpr, depth int) (goBased, bool) {
	args := e.Args
	for len(args) > 0 {
		if text, _, ok := l.constant(at, &args[0]); !ok || text != "" && text != "/" {
			break
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return goBased{}, false
	}
	b, ok := l.based(at, &args[0], depth+1)
	if !ok || b.method != "" || !goPlainTail(b.tail) {
		return goBased{}, false
	}
	joined := b.tail
	for i := range args[1:] {
		text, lit, ok := l.constant(at, &args[1+i])
		if !ok || !goPlainTail(strings.Trim("/"+text, "/")) {
			return goBased{}, false
		}
		joined += "/" + text
		b.literal = b.literal && lit
	}
	if b.tail = path.Clean("/" + joined); b.tail == "/" {
		b.tail = ""
	}
	return b, true
}

// patternBase is a registration's pattern read as a value and a known path
// (row UP-12); named allows a method in front, which net/http's patterns
// and chi's Handle take.
func (l *goLinker) patternBase(at goAt, e *facts.GoExpr, named bool) (goBased, bool) {
	b, ok := l.based(at, e, 0)
	if !ok || b.tail == "" || b.method != "" && !named {
		return goBased{}, false
	}
	return b, true
}

// basedOn puts a registration behind its unread value: on one child of each
// of its routers for the value, shared by every registration of the function
// that writes the same one.
func (l *goLinker) basedOn(at goAt, reg *goRegistration, b goBased, pattern *facts.GoExpr, span contract.Span) {
	var out []string
	for _, parent := range reg.objects {
		out = append(out, l.object(goObject{id: at.rec.key + "/base " + mountKeyText(b.name) + "<" + parent, framework: l.objects[parent].framework, kind: goBaseKind, file: at.rec.file, span: span, parent: parent, prefix: b.value, at: at, expr: b.value}))
	}
	for _, id := range out {
		value := b
		value.tail, value.method = "", ""
		if old := l.objects[id].based; old != nil {
			value.several = value.several || old.several
			value.private = value.private || old.private
		}
		l.objects[id].based = &value
	}
	reg.objects = out
	reg.written = goArgText(*pattern)
	if reg.written == "" || b.method != "" {
		// The stored text has no spaces: "GET "+base would read as "GET"+base.
		reg.written = b.text()
	}
}

// goBaseKind is the kind of the child basedOn makes.
const goBaseKind = "base"

// realObjects are a registration's routers as the source names them.
func (l *goLinker) realObjects(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if o := l.objects[id]; o != nil && o.kind == goBaseKind {
			id = o.parent
		}
		out = append(out, id)
	}
	return out
}

// baseHop records the hop of a prefix that is not a constant. A known path at
// its end stays with the routes below it (hop.tail); the hop is then the value
// alone, one for the routers in on, when the value may be asked for.
func (l *goLinker) baseHop(at goAt, site string, call, prefix *facts.GoExpr, span contract.Span, form string, on ...string) *mountHop {
	b, ok := l.based(at, prefix, 0)
	return l.basedHop(at, site, call, b, ok, span, form, on)
}

// basedHop is baseHop for a prefix already read (ok) as b.
func (l *goLinker) basedHop(at goAt, site string, call *facts.GoExpr, b goBased, ok bool, span contract.Span, form string, on []string) *mountHop {
	if h := l.hops[site]; h != nil {
		return h
	}
	h := l.hopAt(at, site, call, span, "route_prefix_unresolved")
	h.form = form
	if !ok || b.method != "" {
		return h
	}
	if !b.several {
		h.setting = b.name
	}
	h.tail = b.tail
	if b.tail == "" && form != upFormPattern {
		// The hop's own text asks for the prefix, as before; never for a
		// secret.
		h.hidden = b.private && !strings.HasPrefix(b.name, `"/"+`)
		return h
	}
	h.assume = []string{goBaseAssumption}
	if form != upFormPattern {
		h.replaces, h.known = h.oldKey(goHopText(call, false)), b.tail
	}
	if !b.asked() {
		h.hidden = true
		return h
	}
	h.text, h.full = b.name, b.name
	h.on = strings.Join(l.pathOwners(on), "\n")
	return h
}

// oldKey is the key a hop of this text had before its known path was read, for
// an answer given then.
func (h *mountHop) oldKey(text string) string {
	return facts.ID("mount", h.file, h.function+" "+mountKeyText(text))
}

// pathOwners are the routers whose paths the given ones share: a chi Group or
// With child adds none.
func (l *goLinker) pathOwners(ids []string) []string {
	var out []string
	for _, id := range ids {
		for o := l.objects[id]; o != nil && (o.kind == "with" || o.kind == "group") && o.parent != ""; o = l.objects[id] {
			id = o.parent
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// stripperCall reads a call of a module function that only strips a prefix
// from the request path (payload row RW-strip): its prefix argument and the
// index of its handler argument.
func (l *goLinker) stripperCall(at goAt, e *facts.GoExpr) (prefix *facts.GoExpr, handler int, ok bool) {
	c := e.Callee
	if c == nil || len(e.Args) != 2 {
		return nil, 0, false
	}
	var files []string
	switch c.Kind {
	case facts.GoIdentifier:
		if l.lookup(at, c.Name).kind != "func" {
			return nil, 0, false
		}
		files = l.ownFiles(at.rec.file)
	case facts.GoSelector:
		imp, isImport := l.importOf(at, c.Object)
		if !isImport || imp.files == nil {
			return nil, 0, false
		}
		files = imp.files
	default:
		return nil, 0, false
	}
	if !slices.ContainsFunc(files, func(p string) bool {
		g := l.files[p].Go
		return g != nil && slices.ContainsFunc(g.Strippers, func(s facts.GoStripper) bool { return s.Name == c.Name })
	}) {
		return nil, 0, false
	}
	param := -1
	for _, p := range files {
		g := l.files[p].Go
		if g == nil || !l.declaresFunc(p, c.Name) {
			continue
		}
		found := false
		for _, s := range g.Strippers {
			if s.Name == c.Name {
				if param >= 0 {
					// Two declarations (build variants).
					return nil, 0, false
				}
				param, found = s.Param, true
			}
		}
		if !found {
			return nil, 0, false
		}
	}
	if param < 0 {
		return nil, 0, false
	}
	return &e.Args[1-param], param, true
}

// declaresFunc reports a package-level function of a file.
func (l *goLinker) declaresFunc(file, name string) bool {
	for _, n := range l.files[file].Nodes {
		if n.Kind == "function" && n.QualifiedName == name {
			return true
		}
	}
	return false
}

// stripRefusal says why a known path cannot be taken off, or stand in front of
// the paths behind it (row GR-C6); "" when it can.
func stripRefusal(text string) string {
	switch {
	case !strings.HasPrefix(text, "/"):
		return "prefix does not start with '/', so no request path has it"
	case strings.HasSuffix(text, "/"):
		return "prefix ends with '/', so the inner handler sees a path without its leading '/'"
	case strings.ContainsAny(text, "{}*:"):
		return "prefix holds template syntax"
	}
	return ""
}

// stripHop records the hop of a prefix stripped where the router is served
// (row UP-23), when the prefix is a value the code does not fix; above is the
// known path taken off before it.
func (l *goLinker) stripHop(at goAt, site string, call, prefix *facts.GoExpr, span contract.Span, form, above string) *mountHop {
	if _, _, ok := l.constant(at, prefix); ok {
		return nil
	}
	b, ok := l.based(at, prefix, 0)
	if !ok || b.method != "" || b.tail != "" && stripRefusal(b.tail) != "" {
		return nil
	}
	site += above
	h := l.hopAt(at, site, call, span, "route_prefix_unresolved")
	if strings.Contains(h.text, "?") {
		// The value stands in a longer expression.
		h.text = goExprText(call.Callee) + "(" + b.text() + ")"
		h.full = h.text
	}
	h.form, h.tail, h.above, h.site = form, b.tail, above, site
	if !b.several {
		h.setting = b.name
	}
	h.hidden = !b.asked()
	h.assume = []string{goBaseAssumption}
	return h
}

// behindStrip is the hop h with one more known path taken off below it.
func (l *goLinker) behindStrip(h *mountHop, text string) *mountHop {
	site := h.site + "+" + text
	if x := l.hops[site]; x != nil {
		return x
	}
	x := *h
	x.site, x.tail = site, h.tail+text
	x.text, x.full = h.text+`+"`+text+`"`, h.full+`+"`+text+`"`
	l.hops[site] = &x
	return &x
}
