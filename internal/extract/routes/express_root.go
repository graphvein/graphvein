package routes

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Which Express apps are served at their own root (row EX-R1 of
// docs/extract/routes.md). An app that no read `use` mounts is one only when
// it is served there, or when nothing shows that other code takes it. Code that
// takes it in a form no row reads (vhost(host, app), a mount method of the
// program's own, a require that is called at once) may mount it anywhere and
// run a login check in front of it: its routes then have no path and the
// routers above them are not known.

var appName = regexp.MustCompile(`[A-Za-z_$][\w$]*`)

// placing collects, for the apps of r that are neither served nor mounted, the
// code that takes them.
type placing struct {
	r     *resolver
	rules testscope.Rules
	// open are the apps whose place is asked for.
	open map[string]bool
	// other are the folders of package.json files with an app that is served.
	served map[string]bool
	// taken are the apps that code no row reads may mount; used the apps each
	// file uses in a form that is read.
	taken map[string]bool
	used  map[string]map[string]bool
	// homes are what the modules of the open apps give away; stems the same
	// modules by the path a require may write.
	homes map[string][]given
	stems map[string][]string
	// functions finds the functions that apps are given to.
	functions *shapeBuilder
}

// unplacedApps are the apps that may be mounted by code that is not read.
func (r *resolver) unplacedApps(rules testscope.Rules, mounted map[string]bool, served map[string]bool) map[string]bool {
	p := &placing{r: r, rules: rules, open: map[string]bool{}, served: map[string]bool{}, taken: map[string]bool{}, used: map[string]map[string]bool{}}
	for key, kind := range r.objects {
		if kind != "app" {
			continue
		}
		if _, own := served[key]; own {
			if !p.test(r.objectFiles[key]) {
				p.served[p.folder(r.objectFiles[key])] = true
			}
		} else if !mounted[key] {
			p.open[key] = true
		}
	}
	if len(p.open) == 0 {
		return p.taken
	}
	// Resolving may create objects (an inline express() call): they are none
	// of the program's named ones.
	before := map[string]bool{}
	for key := range r.objects {
		before[key] = true
	}
	files := facts.Paths(r.files)
	for _, file := range files {
		p.calls(file)
	}
	p.homes, p.stems = map[string][]given{}, map[string][]string{}
	for _, key := range slices.Sorted(maps.Keys(p.open)) {
		home := r.objectFiles[key]
		if p.taken[key] {
			continue
		}
		names, whole := p.exported(home, key)
		if p.homes[home] == nil {
			stem := strings.TrimSuffix(home, path.Ext(home))
			for _, at := range slices.Compact([]string{home, stem, strings.TrimSuffix(stem, "/index")}) {
				p.stems[at] = append(p.stems[at], home)
			}
		}
		p.homes[home] = append(p.homes[home], given{key: key, names: names, whole: whole})
	}
	for _, file := range files {
		p.imports(file)
	}
	for key := range r.objects {
		if !before[key] {
			delete(r.objects, key)
			delete(r.objectFiles, key)
		}
	}
	return p.taken
}

func (p *placing) test(file string) bool {
	return testscope.Classify(file, p.rules) == testscope.Test
}

// leftOut reports a file that says nothing about where an app is served: a test
// starts the program's app as it likes.
func (p *placing) leftOut(file, key string) bool {
	return p.test(file) && !p.test(p.r.objectFiles[key])
}

// folder is the folder of the package.json that governs a file.
func (p *placing) folder(file string) string {
	for d := path.Dir(file); ; d = path.Dir(d) {
		if _, ok := p.r.files[joinDir(d, "package.json")]; ok || d == "." || d == "/" {
			return d
		}
	}
}

// apps are the apps an expression gives: itself, or what a call of the
// function it names would.
func (p *placing) apps(file string, scope int, e facts.RouteExpr) []string {
	switch e.Kind {
	case "identifier", "member_expression", "call_expression", "await_expression":
	case "arrow_function", "function_expression":
		// lazyUse("/admin", () => admin): the function hands the app over.
		m := handsOver.FindStringSubmatch(e.Text)
		if m == nil {
			return nil
		}
		e = facts.RouteExpr{Kind: "identifier", Name: m[1] + m[2], Offset: e.Offset}
	default:
		return nil
	}
	v := p.r.resolve(file, scope, e, 0, nil)
	switch v.kind {
	case "app", "router":
		return []string{v.key}
	case "function":
		var out []string
		for _, x := range v.returns {
			if w := p.r.resolve(v.file, v.scope, x, 1, nil); w.kind == "app" || w.kind == "router" {
				out = append(out, w.key)
			}
		}
		return out
	}
	return nil
}

// within are the apps in an argument, at any depth.
func (p *placing) within(file string, scope int, e facts.RouteExpr, depth int) []string {
	out := p.apps(file, scope, e)
	if len(out) > 0 || depth > 6 {
		return out
	}
	for _, a := range e.Args {
		out = append(out, p.within(file, scope, a, depth+1)...)
	}
	for _, a := range e.Parts() {
		out = append(out, p.within(file, scope, a, depth+1)...)
	}
	for _, k := range e.Keys() {
		if a, ok := e.Properties()[k]; ok {
			out = append(out, p.within(file, scope, a, depth+1)...)
		}
	}
	return out
}

// handsOver matches a function that only returns a name.
var handsOver = regexp.MustCompile(`^(?:async\s*)?(?:(?:\([^()]*\)|[A-Za-z_$][\w$]*)\s*=>\s*(?:([A-Za-z_$][\w$]*)\s*$|\{\s*return\s+)|function\b[^(]*\([^()]*\)\s*\{\s*return\s+)(?:([A-Za-z_$][\w$]*)\s*;?\s*\})?$`)

// listed are the apps in a list or an object as it is written: one with texts in
// it is kept as text only.
func (p *placing) listed(file string, scope int, e facts.RouteExpr) []string {
	held := p.within(file, scope, e, 0)
	if len(e.Text) < 4000 {
		for _, name := range slices.Compact(slices.Sorted(slices.Values(appName.FindAllString(e.Text, -1)))) {
			held = append(held, p.apps(file, scope, facts.RouteExpr{Kind: "identifier", Name: name})...)
		}
	}
	return held
}

// unread reports an object of the program whose methods are not read: this, a
// parameter, what a constructor or a call gives. A module and an object that is
// written out are none.
func (p *placing) unread(file string, scope int, e facts.RouteExpr) bool {
	for e.Kind == "member_expression" && e.Object != nil {
		e = *e.Object
	}
	if e.Kind == "this" {
		return true
	}
	if e.Kind != "identifier" {
		return false
	}
	b, _, ok := p.r.binding(file, scope, e.Name)
	if !ok || b.Module != "" {
		return false
	}
	switch v := b.Value; v.Kind {
	case "object", "array", "literal", "function", "arrow_function", "function_expression", "static_class", "class", "member_expression", "identifier":
		return false
	case "call_expression", "await_expression":
		return !strings.Contains(v.Text, "require(") && !strings.Contains(v.Text, "import(")
	}
	return true
}

func (p *placing) uses(file, key string) {
	if p.used[file] == nil {
		p.used[file] = map[string]bool{}
	}
	for ok := true; ok; key, ok = p.r.madeFrom[key] {
		// The object of a factory's call stands for the one of its body.
		p.used[file][key] = true
	}
}

// calls reads the calls of a file that take an app: one that another app or
// router takes part in may mount it, and so may one beside an app that is
// served. A call that gets an app on its own (configure(app)) sets it up.
func (p *placing) calls(file string) {
	data := p.r.files[file].Routes
	if data == nil {
		return
	}
	for _, c := range data.Calls {
		for _, key := range p.apps(file, c.Scope, c.Receiver) {
			p.uses(file, key)
		}
	}
	starts := p.startsList(file)
	for scope, s := range data.Scopes {
		for _, b := range s.Bindings {
			if b.Value.Kind != "array" && b.Value.Kind != "object" {
				continue
			}
			// const mounts = [["/admin", admin]]
			held := p.listed(file, scope, b.Value)
			for _, key := range held {
				if p.uses(file, key); p.open[key] && !p.leftOut(file, key) && p.served[p.folder(file)] && !starts {
					p.taken[key] = true
				}
			}
		}
	}
	for _, c := range data.Clients {
		e := c.Expression
		if e.Kind != "call_expression" && e.Kind != "new_expression" || e.Object == nil {
			continue
		}
		if o := e.Object; o.Kind == "member_expression" && o.Object != nil && (o.Object.Kind == "array" || o.Object.Kind == "object" || o.Object.Kind == "call_expression" && strings.HasPrefix(o.Object.Text, "Object.")) {
			// [["/admin", admin]].forEach(([path, app]) => root.use(path, app))
			for _, key := range p.listed(file, c.Scope, *o.Object) {
				if p.uses(file, key); p.open[key] && !p.leftOut(file, key) && p.served[p.folder(file)] && !starts {
					p.taken[key] = true
				}
			}
		}
		var takes, party []string
		for _, a := range e.Args {
			takes = append(takes, p.within(file, c.Scope, a, 0)...)
		}
		if e.Object.Kind == "member_expression" && e.Object.Object != nil {
			party = p.apps(file, c.Scope, *e.Object.Object)
			for _, key := range party {
				p.uses(file, key)
			}
		}
		if len(takes) == 0 {
			continue
		}
		for _, key := range takes {
			p.uses(file, key)
			if !p.open[key] || p.leftOut(file, key) || p.serves(file, c.Scope, *e.Object, e.Args, key) {
				continue
			}
			alone := !slices.ContainsFunc(append(slices.Clone(takes), party...), func(o string) bool { return o != key })
			if !alone || p.served[p.folder(file)] || e.Object.Kind == "member_expression" && p.unread(file, c.Scope, *e.Object) {
				p.taken[key] = true
			}
		}
	}
}

// firebaseServes is the member that serves an app as a function of Firebase, also
// behind functions.region("...").
var firebaseServes = regexp.MustCompile(`\.https\s*\.onRequest$`)

// serves reports a function that only serves the app it is given: one of a
// package, or one of the repository that calls listen on it or hands it on to such
// a function, and gives it to nothing else.
func (p *placing) serves(file string, scope int, callee facts.RouteExpr, args []facts.RouteExpr, key string) bool {
	if firebaseServes.MatchString(callee.Text) {
		return true
	}
	v := p.r.resolve(file, scope, callee, 0, nil)
	if v.kind == "import" {
		name := v.file + "#" + v.name
		return tsServes[name] || tsServes[strings.Replace(name, "#default.", "#", 1)]
	}
	if p.functions == nil {
		p.functions = newShapeBuilder(&shapeLinker{r: &resolver{files: p.r.files, objects: map[string]string{}, objectFiles: map[string]string{}, objectScopes: map[string]int{}, modules: p.r.modules}, depth: routeshape.DefaultDepth, rules: p.rules}, &routeInfo{}, &routeshape.Shape{})
	}
	ref, why := p.functions.function(file, scope, callee, "", 0)
	if v.file, v.scope = ref.file, ref.scope; why != "" || p.r.files[v.file].Routes == nil {
		return false
	}
	scopes := p.r.files[v.file].Routes.Scopes
	if v.scope <= 0 || v.scope >= len(scopes) || !scopes[v.scope].Function {
		return false
	}
	// The names of the app in the function: a parameter, or a member of one.
	names := map[string]bool{}
	for i, a := range args {
		if i >= len(scopes[v.scope].Params) {
			break
		}
		prm := scopes[v.scope].Params[i]
		if slices.Contains(p.apps(file, scope, a), key) && prm.Name != "" {
			names[prm.Name] = true
			continue
		}
		for _, k := range a.Keys() {
			if x, ok := a.Properties()[k]; ok && slices.Contains(p.apps(file, scope, x), key) && prm.Props[k] != "" {
				names[prm.Props[k]] = true
			}
		}
	}
	if len(names) == 0 {
		return false
	}
	is := func(e facts.RouteExpr) bool { return e.Kind == "identifier" && names[e.Name] }
	var holds func(facts.RouteExpr) bool
	holds = func(e facts.RouteExpr) bool {
		if is(e) || slices.ContainsFunc(e.Parts(), holds) {
			return true
		}
		for _, x := range e.Properties() {
			if holds(x) {
				return true
			}
		}
		return false
	}
	inside := func(at int) bool {
		for ; at > 0; at = scopes[at].Parent {
			if at == v.scope {
				return true
			}
		}
		return false
	}
	for at, s := range scopes {
		for _, b := range s.Bindings {
			if inside(at) && holds(b.Value) {
				return false
			}
		}
	}
	found := false
	for _, c := range p.r.files[v.file].Routes.Clients {
		e := c.Expression
		if !inside(c.Scope) || e.Object == nil {
			continue
		}
		if e.Object.Kind == "member_expression" && e.Object.Object != nil && is(*e.Object.Object) && e.Object.Name == "listen" {
			found = true
		}
		if !slices.ContainsFunc(e.Args, holds) {
			continue
		}
		if !p.servesParameter(v.file, c.Scope, *e.Object, e.Args, is) {
			return false
		}
		found = true
	}
	return found
}

// servesParameter is serves for a name that stands for the app inside a function.
func (p *placing) servesParameter(file string, scope int, callee facts.RouteExpr, args []facts.RouteExpr, is func(facts.RouteExpr) bool) bool {
	v := p.r.resolve(file, scope, callee, 0, nil)
	name := v.file + "#" + v.name
	return firebaseServes.MatchString(callee.Text) || v.kind == "import" && slices.ContainsFunc(args, is) && (tsServes[name] || tsServes[strings.Replace(name, "#default.", "#", 1)])
}

// startsList reports a file that calls listen on what it takes out of a list,
// and mounts nothing it doesn't show to be an app: the list holds servers.
func (p *placing) startsList(file string) bool {
	starts := false
	for _, c := range p.r.files[file].Routes.Clients {
		e := c.Expression
		o := e.Object
		if e.Kind != "call_expression" || o == nil || o.Kind != "member_expression" || o.Object == nil {
			continue
		}
		switch o.Name {
		case "listen":
			starts = starts || len(p.apps(file, c.Scope, *o.Object)) == 0
		case "use", "lazyUse", "mount":
			for _, a := range e.Args {
				if (a.Kind == "identifier" || a.Kind == "member_expression" || a.Kind == "subscript_expression") && len(p.apps(file, c.Scope, a)) == 0 {
					return false
				}
			}
		}
	}
	return starts
}

// given is what the module of an open app gives away.
type given struct {
	key   string
	names map[string]bool
	whole bool
}

// imports reads which modules a file loads: one that gives an app which the file
// uses in no form that is read may be mounted there.
func (p *placing) imports(file string) {
	f := p.r.files[file]
	if f.Routes == nil || p.listens(file) {
		return
	}
	take := func(home string, asked func(given) bool) {
		if home == file {
			return
		}
		for _, g := range p.homes[home] {
			if p.open[g.key] && !p.taken[g.key] && !p.used[file][g.key] && !p.leftOut(file, g.key) && (g.whole || len(g.names) > 0) && asked(g) {
				p.taken[g.key] = true
			}
		}
	}
	all := func(given) bool { return true }
	for _, s := range f.Routes.Scopes {
		for _, b := range s.Bindings {
			if b.Module == "" {
				continue
			}
			x := p.r.modules.ImportBinding(file, b.Module, b.Export, "")
			switch {
			case x.File != "":
				take(x.File, func(g given) bool { return x.Namespace || g.names[x.Name] })
			case !x.External:
				take(p.r.modules.Resolve(file, b.Module).File, all)
			}
		}
	}
	for _, c := range f.Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || (e.Object.Kind != "identifier" || e.Object.Name != "require") && e.Object.Text != "import" || len(e.Args) != 1 {
			continue
		}
		if e.Args[0].Kind != "literal" {
			p.computed(file, e.Args[0].Text)
			continue
		}
		for _, home := range p.targets(file, e) {
			member, ok := takenMember(f.Routes, e.Offset)
			// const { helper } = require("./server") takes no app.
			take(home, func(g given) bool { return !ok || g.whole || g.names[member] })
		}
	}
}

// loadedFolder finds the folder in the text of a module's path that a program
// puts together: "./mods/" + name, `./mods/${name}`, path.join(__dirname, "mods", name).
var loadedFolder = regexp.MustCompile("^[\"'`](\\.{1,2}/[^\"'`$]*)|__dirname\\s*,\\s*[\"'`]([^\"'`$]+)|__dirname\\s*\\+\\s*[\"'`]/([^\"'`$]*)|\\$\\{__dirname\\}/([^\"'`$]*)|^[\"'`](@/[^\"'`$]*)")

// computed takes the apps that a module whose path is put together may give:
// those below its fixed folder, and without one all of a package with another app
// that is served, but for those that a file uses in a form that is read.
func (p *placing) computed(file, text string) {
	folder := ""
	if m := loadedFolder.FindStringSubmatch(text); m != nil && !strings.HasPrefix(m[0][1:], "@/") {
		for _, part := range m[1:] {
			if part != "" {
				folder = part
			}
		}
		if strings.HasPrefix(folder, ".") || !strings.Contains(m[0], ",") {
			// The last part may be the start of a name: "./mods/admin-" + x
			folder = folder[:strings.LastIndexByte(folder, '/')+1]
		}
		folder = path.Join(path.Dir(file), folder)
		if strings.HasPrefix(folder, "..") {
			folder = ""
		}
	}
	for home, list := range p.homes {
		if home == file || folder != "" && folder != "." && !strings.HasPrefix(home, folder+"/") || folder == "" && (p.folder(home) != p.folder(file) || !p.served[p.folder(home)]) {
			continue
		}
		for _, g := range list {
			if !p.leftOut(file, g.key) && (g.whole || len(g.names) > 0) && !p.elsewhere(g.key, home) {
				p.taken[g.key] = true
			}
		}
	}
}

// elsewhere reports an app that another file than its own uses in a form that is
// read.
func (p *placing) elsewhere(key, home string) bool {
	for file, keys := range p.used {
		if file != home && keys[key] {
			return true
		}
	}
	return false
}

// targets are the homes that a require stands for.
func (p *placing) targets(file string, e facts.RouteExpr) []string {
	if target, _ := p.r.requiredFile(file, e.Args[0].Name, e.Offset); target != "" {
		return []string{target}
	}
	spec := e.Args[0].Name
	if !strings.HasPrefix(spec, ".") {
		return nil
	}
	base := path.Join(path.Dir(file), spec)
	return append(slices.Clone(p.stems[base]), p.stems[strings.TrimSuffix(base, path.Ext(base))]...)
}

// listens reports a file that serves something it doesn't show to be an app, and
// has no app of its own: what it loads is what it serves.
//
//	const app = (await import("./app.js")).default; app.listen(port)
func (p *placing) listens(file string) bool {
	if len(p.used[file]) > 0 {
		return false
	}
	return slices.ContainsFunc(p.r.files[file].Routes.Clients, func(c facts.ClientCall) bool {
		o := c.Expression.Object
		return c.Expression.Kind == "call_expression" && o != nil && o.Kind == "member_expression" && o.Name == "listen"
	})
}

// takenMember is the one member that a declaration reads from the require that
// starts at an offset.
func takenMember(data *facts.RouteFacts, offset int) (string, bool) {
	for _, s := range data.Scopes {
		for _, b := range s.Bindings {
			if v := b.Value; v.Kind == "member_expression" && v.Object != nil && v.Object.Kind == "call_expression" && v.Object.Offset == offset {
				return v.Name, true
			}
		}
	}
	return "", false
}

// exported are the names under which a module gives the app key away, or a
// function that makes it. whole says that the module's value may be it.
func (p *placing) exported(home, key string) (names map[string]bool, whole bool) {
	f := p.r.files[home]
	own := map[string]bool{}
	for scope, s := range f.Routes.Scopes {
		for name := range s.Bindings {
			if slices.Contains(p.apps(home, scope, facts.RouteExpr{Kind: "identifier", Name: name}), key) {
				own[name] = true
			}
		}
	}
	names = map[string]bool{}
	for name := range f.Exports {
		if own[name] {
			names[name] = true
		}
	}
	for _, c := range f.ExportClauses {
		if c.Module == "" && own[c.Name] {
			// The resolver names an export by its declaration.
			names[c.Name], names[c.Alias] = true, true
		}
	}
	// A function that is exported without a name and makes the app.
	inside := p.r.objectScopes[key] != 0
	if _, ok := f.Exports["default"]; ok && inside && len(own) == 0 {
		names["default"], names["default.function"] = true, true
	}
	x := f.Routes.CommonJS
	if x == nil {
		return names, false
	}
	if x.Unread {
		return names, true
	}
	if m := x.Module; m != nil {
		switch {
		case m.Kind == "object":
			whole = m.Spread()
			for name, e := range m.Properties() {
				if e.Kind == "identifier" && own[e.Name] || inside && isFunctionExpression(e) {
					names[name] = true
				}
			}
		case m.Kind == "identifier":
			whole = own[m.Name]
		default:
			whole = true
		}
	}
	for name, e := range x.Members {
		if e.Kind != "identifier" && e.Kind != "literal" || own[e.Name] {
			names[name] = true
		}
	}
	return names, whole
}

func isFunctionExpression(e facts.RouteExpr) bool {
	return e.Kind == "arrow_function" || e.Kind == "function_expression"
}
