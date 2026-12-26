package routes

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Routers only a test server serves (contract row GR-C6). A router is read
// as test scope only when every use of it is one of a closed list; any other
// use may serve it, and it keeps its production paths.

// goOwnServing are the router methods that serve their receiver, and the
// members that hand its server or handler out, by framework.
var goOwnServing = map[string][]string{
	goGin:  {"Run", "RunTLS", "RunListener", "RunUnix", "RunFd", "RunQUIC", "Handler"},
	goEcho: {"Start", "StartTLS", "StartAutoTLS", "StartH2CServer", "StartServer", "Server", "TLSServer", "Listener", "TLSListener"},
}

// goServesReceiver reports a router method that is no registration, group
// or setting: it serves the router, or no row says what it does.
func goServesReceiver(name string) bool {
	switch name {
	case "Mount", "Route", "Group", "With", "Host", "StrictSlash", "SkipClean", "UseEncodedPath":
		return false
	}
	if name == "ServeHTTP" || strings.HasPrefix(name, "Run") || strings.HasPrefix(name, "Start") {
		return true
	}
	return !goEchoOwnMethods[name] && !goMuxOwnMethods[name] && !goRouterOwnMethods[name]
}

// goTop is the declaration a record belongs to.
func goTop(rec *goRecord) *goRecord {
	for rec.parent != nil {
		rec = rec.parent
	}
	return rec
}

// routerTree is a router with everything registered through it: its
// groups, the parameters it is bound to and the routers mounted on it.
func (l *goLinker) routerTree(root string) map[string]bool {
	in := map[string]bool{root: true}
	for changed := true; changed; {
		changed = false
		add := func(id string) {
			if !in[id] {
				in[id], changed = true, true
			}
		}
		for id, o := range l.objects {
			if in[o.parent] {
				add(id)
			}
		}
		for _, b := range l.bindings {
			if in[b.object] {
				add(b.param)
			}
		}
		for _, c := range l.compositions {
			for _, p := range c.parents {
				if in[p] {
					for _, child := range c.children {
						add(child)
					}
				}
			}
		}
	}
	return in
}

// onlyTests reports a router that nothing but test servers can serve. Each
// router of its tree is made in the same function, and each name that holds
// one is used only as the receiver of a registration, group or setting, as a
// mounted router, as the router parameter of a module function (its uses are
// read in turn), as the value of a local, as a test server's handler and,
// when only test servers call the function that makes it (testFactory), as
// its result. With wrapped set, whatever a test server's argument does with
// it counts as the test server's.
func (l *goLinker) onlyTests(root string, wrapped bool) bool {
	made := l.createdIn[root]
	if made == nil || made.fn == nil || goTestFile(made.file) {
		return false
	}
	tree := l.routerTree(root)
	byKey := map[string]*goRecord{}
	for _, recs := range l.records {
		for _, r := range recs {
			byKey[r.key] = r
		}
	}
	read := map[*goRecord]bool{goTop(made): true}
	for id := range tree {
		o := l.objects[id]
		if o == nil || len(l.served[id]) > 0 {
			return false
		}
		switch o.kind {
		case "ctor", "zero":
			if m := l.createdIn[id]; m == nil || goTop(m) != goTop(made) {
				return false
			}
		case "param":
			key, ok := strings.CutPrefix(id, "param:")
			at := strings.LastIndex(key, "#")
			if !ok || at < 0 || strings.HasPrefix(key[at:], "#field") || byKey[key[:at]] == nil {
				return false
			}
			read[goTop(byKey[key[:at]])] = true
		case "route", "group", "with", "ginGroup":
		default:
			return false
		}
	}
	u := goTestUses{l: l, tree: tree, wrapped: wrapped}
	files := map[string]bool{}
	for rec := range read {
		files[rec.file] = true
		for _, r := range l.records[rec.file] {
			if goTop(r) == rec && !u.record(r, r == made && l.testFactory(made)) {
				return false
			}
		}
	}
	// The calls of a router's own methods are not all kept: a file that
	// names a serving one may serve it.
	names := append([]string{"ServeHTTP"}, goOwnServing[l.objects[root].framework]...)
	for file := range files {
		for _, name := range names {
			if n := l.files[file].Go.Names["."+name]; n.Calls+n.Values > 0 {
				return false
			}
		}
	}
	return true
}

// goTestUses reads the uses of a router tree (onlyTests).
type goTestUses struct {
	l       *goLinker
	tree    map[string]bool
	wrapped bool
}

// record reads one record; result says that a return may hand the router
// out.
func (u goTestUses) record(rec *goRecord, result bool) bool {
	fn := rec.fn
	for _, bd := range fn.Bindings {
		at := goAt{rec, bd.Block, goStart(bd.Span)}
		for i := range bd.Values {
			ctx := u.l.bindingCtx(at, bd, i)
			local := bd.Target == nil && (ctx.kind == goEscLocal || ctx.kind == goEscDiscard)
			if !u.value(at, &bd.Values[i], local) {
				return false
			}
		}
	}
	for _, ret := range fn.Returns {
		for i := range ret.Values {
			if !u.value(goAt{rec, ret.Block, goStart(ret.Span)}, &ret.Values[i], result) {
				return false
			}
		}
	}
	for i := range fn.Calls {
		c := &fn.Calls[i]
		if !u.value(goAt{rec, c.Block, goStart(c.Span)}, &c.Call, true) {
			return false
		}
	}
	for i := range fn.Escapes {
		x := &fn.Escapes[i]
		if !u.value(goAt{rec, x.Block, goStart(x.Span)}, &x.Value, u.l.testServerArgument(rec, x)) {
			return false
		}
	}
	return true
}

// holds reports a value that is a router of the tree.
func (u goTestUses) holds(at goAt, e *facts.GoExpr) bool {
	for _, id := range u.l.eval(at, e, "testuse").objects {
		if u.tree[id] {
			return true
		}
	}
	return false
}

// registers reports a call that registers on or mounts at a router of the
// tree.
func (u goTestUses) registers(at goAt, c *facts.GoExpr) bool {
	if c.Name == "Mount" {
		return true
	}
	for _, id := range u.l.eval(at, c.Object, "testuse").objects {
		if u.tree[id] && goRegisters(u.l.objects[id].framework, c.Name) {
			return true
		}
	}
	return false
}

// value reads an expression; free says that a router may go where its value
// goes.
func (u goTestUses) value(at goAt, e *facts.GoExpr, free bool) bool {
	if e == nil {
		return true
	}
	all := func(list ...*facts.GoExpr) bool {
		for _, x := range list {
			if !u.value(at, x, false) {
				return false
			}
		}
		return true
	}
	switch e.Kind {
	case facts.GoIdentifier:
		return free || !u.holds(at, e)
	case facts.GoUnary:
		return u.value(at, e.Object, free && e.Value == "&")
	case facts.GoSelector:
		if e.Object == nil {
			return true
		}
		if _, ok := u.l.importOf(at, e.Object); ok {
			return true
		}
		return u.value(at, e.Object, free && e.Name == "ServeHTTP")
	case facts.GoCall:
		return u.call(at, e, free)
	case facts.GoComposite:
		return u.composite(at, e)
	case facts.GoFuncLit:
		if e.Func != 0 {
			// Read as its own record.
			return true
		}
		for _, name := range e.Uses {
			if u.holds(at, &facts.GoExpr{Kind: facts.GoIdentifier, Name: name}) {
				return false
			}
		}
		return true
	}
	if !all(e.Object, e.Callee, e.Left, e.Right) {
		return false
	}
	for i := range e.Args {
		if !u.value(at, &e.Args[i], false) {
			return false
		}
	}
	for i := range e.Elements {
		if !u.value(at, &e.Elements[i].Value, false) {
			return false
		}
	}
	return true
}

// composite reads a literal: an httptest.Server's Config is a test server's
// handler, any other element keeps the router.
func (u goTestUses) composite(at goAt, e *facts.GoExpr) bool {
	test := false
	if t := e.Type; t != nil && t.Kind == facts.GoSelector && t.Name == "Server" {
		imp, ok := u.l.importOf(at, t.Object)
		test = ok && imp.path == "net/http/httptest"
	}
	for i := range e.Elements {
		v := &e.Elements[i].Value
		if test {
			if v.Kind == facts.GoUnary && v.Value == "&" && v.Object != nil {
				v = v.Object
			}
			if v.Kind == facts.GoComposite && u.l.httpServerType(at, v.Type) {
				for j := range v.Elements {
					if !u.value(at, &v.Elements[j].Value, true) {
						return false
					}
				}
				continue
			}
		}
		if !u.value(at, v, false) {
			return false
		}
	}
	return true
}

// call reads a call.
func (u goTestUses) call(at goAt, e *facts.GoExpr, free bool) bool {
	c := e.Callee
	if c == nil {
		return false
	}
	if u.l.constructor(at, e) != "" {
		// A router made where it is passed on has no name to follow.
		return free
	}
	args := func(ok func(i int) bool) bool {
		for i := range e.Args {
			if !u.value(at, &e.Args[i], ok(i)) {
				return false
			}
		}
		return true
	}
	none := func(int) bool { return false }
	if c.Kind == facts.GoSelector && c.Object != nil {
		if imp, ok := u.l.importOf(at, c.Object); ok && imp.files == nil {
			if goTestServer(imp, c.Name) {
				return u.wrapped || args(func(i int) bool { return i == 0 })
			}
			return args(none)
		} else if !ok && u.holds(at, c.Object) {
			registers := u.registers(at, c)
			return (registers || !goServesReceiver(c.Name)) && u.value(at, c.Object, true) &&
				args(func(int) bool { return registers })
		} else if !ok && !u.value(at, c.Object, false) {
			return false
		}
	}
	rec := u.l.calledRecord(at, e)
	return args(func(i int) bool {
		// A router parameter GR-O4 binds: its uses are read there.
		return rec != nil && u.tree["param:"+rec.key+"#"+strconv.Itoa(i)]
	})
}
