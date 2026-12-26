package entry

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// staticType reads the static type of an expression from the module's
// declarations (T147): the type as it is written, and where. Go fixes the
// type of a variable at its declaration, so no assignment changes it. The
// forms are a closed list; any other form, a declaration that differs
// between builds and anything a library declares have no type here.
//
//   - a name: the declared type of a parameter, receiver, result or var; the
//     type of the value a local or package-level var is declared with; the
//     key or element type of the container a range clause runs over; the
//     type of a pointer the function assigns to it elsewhere
//   - x.f: the declared type of a struct field written in the struct itself
//   - x[i]: the element type of a slice, array or map
//   - f(...): the declared result of a module function or method; new(T),
//     make(T, ...), append(x, ...)
//   - &x, *x, T{...}
func (p *goPass) staticType(at goAt, e *facts.GoExpr, depth int) (*facts.GoExpr, goAt, bool) {
	if e == nil || depth > goMaxDepth {
		return nil, goAt{}, false
	}
	switch e.Kind {
	case facts.GoIdentifier:
		if at.declared(e.Name) {
			return p.localType(at, e.Name, depth+1)
		}
		return p.packageVarStatic(at, e.Name, depth+1)
	case facts.GoComposite:
		return e.Type, at, e.Type != nil
	case facts.GoUnary:
		t, tat, ok := p.staticType(at, e.Object, depth+1)
		switch {
		case !ok:
		case e.Value == "&":
			return &facts.GoExpr{Kind: facts.GoPointer, Object: t}, tat, true
		case e.Value == "*":
			t, tat, ok = p.shape(tat, t)
			return t.Object, tat, ok && t.Kind == facts.GoPointer && t.Object != nil
		}
	case facts.GoSelector:
		if _, ok := p.pkg(at, e.Object); ok {
			return nil, goAt{}, false
		}
		t, tat, ok := p.staticType(at, e.Object, depth+1)
		if !ok {
			return nil, goAt{}, false
		}
		return p.fieldStatic(tat, t, e.Name)
	case facts.GoIndex:
		t, tat, ok := p.staticType(at, e.Object, depth+1)
		if !ok {
			return nil, goAt{}, false
		}
		_, elem, tat, ok := p.elements(tat, t)
		return elem, tat, ok
	case facts.GoCall:
		return p.resultStatic(at, e, 0, depth+1)
	}
	return nil, goAt{}, false
}

// localType is staticType for a name the record chain declares: its
// innermost declaration in scope.
func (p *goPass) localType(at goAt, name string, depth int) (*facts.GoExpr, goAt, bool) {
	var r *goRec
	pos := at.pos
	for r = at.rec; r != nil && !r.inScope(name, pos); r = r.parent {
		pos = r.f.Span
	}
	if r == nil {
		return nil, goAt{}, false
	}
	var types []*facts.GoExpr
	params := append(append([]facts.GoParam(nil), r.f.Params...), r.f.Results...)
	if r.f.Receiver != nil {
		params = append(params, *r.f.Receiver)
	}
	for i := range params {
		if params[i].Name != name {
			continue
		}
		t := &params[i].Type
		if params[i].Variadic {
			t = &facts.GoExpr{Kind: facts.GoSlice, Object: t}
		}
		types = append(types, t)
	}
	// Several declarations in scope are of nested blocks: the innermost one
	// hides the others and the parameters. In one block only the first
	// declares the name (`x, err := f()` after `x, y := g()` assigns x).
	var found *facts.GoBinding
	index := 0
	for i := range r.f.Bindings {
		b := &r.f.Bindings[i]
		if b.Kind == facts.GoBindAssign || b.Kind == facts.GoBindRangeAssign || b.Kind == facts.GoBindHandler {
			continue
		}
		j := slices.Index(b.Names, name)
		if j < 0 || !bindingInScope(r, b, pos) {
			continue
		}
		if found != nil {
			if !bindingsPlaced(r, pos) {
				return nil, goAt{}, false
			}
			inner, outer := r.f.BlockSpans[b.Block], r.f.BlockSpans[found.Block]
			if b.Block == found.Block && !goBefore(b.Span, found.Span) || b.Block != found.Block && !goBefore(outer, inner) {
				continue
			}
		}
		found, index = b, j
	}
	switch {
	case found != nil:
		if len(types) > 0 && !bindingsPlaced(r, pos) {
			return nil, goAt{}, false
		}
	case len(types) == 1:
		return types[0], r.at(0), true
	default:
		return nil, goAt{}, false
	}
	// Each declaration is read once per question: a name asked again while
	// it is read (`x = append(x, v)`) has no type there, and one read before
	// keeps its answer, so names assigned to each other cost one step each.
	key := goBoundName{found, index}
	if v, done := p.localTypeMemo[key]; done {
		return v.t, v.at, v.t != nil
	}
	outermost := len(p.localTypeMemo) == 0
	p.localTypeMemo[key] = goTypeAt{}
	goStep()
	t, tat, ok := p.bindingType(r, found, index, depth)
	if !ok {
		t, tat, ok = p.assignedType(r, name, depth)
	}
	if !ok {
		t = nil
	}
	p.localTypeMemo[key] = goTypeAt{t, tat}
	if outermost {
		// A name read inside a cycle may have a type when asked alone.
		clear(p.localTypeMemo)
	}
	return t, tat, ok
}

// goBoundName is one name of a declaration; goTypeAt a type expression and
// where it is written (t nil: no type).
type goBoundName struct {
	binding *facts.GoBinding
	index   int
}

type goTypeAt struct {
	t  *facts.GoExpr
	at goAt
}

// assignedType is the type of a value the function assigns to a local whose
// own declaration states no type the pass reads (`p, ok := v.(*T)` and then
// `p = &x`): a variable that can be stored through is a pointer, and Go
// assigns a pointer only to a variable of a type with the same pointee. The
// name must have one declaration in the record, its parameters, results and
// receiver included: the assignment may be to another one.
func (p *goPass) assignedType(r *goRec, name string, depth int) (*facts.GoExpr, goAt, bool) {
	declared := 0
	for i := range r.f.Bindings {
		if b := &r.f.Bindings[i]; slices.Contains(b.Names, name) && b.Kind != facts.GoBindAssign && b.Kind != facts.GoBindRangeAssign && b.Kind != facts.GoBindHandler {
			declared++
		}
	}
	for _, prm := range append(append([]facts.GoParam(nil), r.f.Params...), r.f.Results...) {
		if prm.Name == name {
			declared++
		}
	}
	if r.f.Receiver != nil && r.f.Receiver.Name == name {
		declared++
	}
	if declared != 1 {
		return nil, goAt{}, false
	}
	for i := range r.f.Bindings {
		b := &r.f.Bindings[i]
		j := slices.Index(b.Names, name)
		if j < 0 || b.Kind != facts.GoBindAssign || len(b.Values) != len(b.Names) {
			continue
		}
		if t, tat, ok := p.staticType(r.atPos(b.Block, b.Span), &b.Values[j], depth+1); ok && t.Kind == facts.GoPointer {
			return t, tat, true
		}
	}
	return nil, goAt{}, false
}

// bindingType is staticType for the name a declaration binds at index.
func (p *goPass) bindingType(r *goRec, found *facts.GoBinding, index, depth int) (*facts.GoExpr, goAt, bool) {
	bat := r.atPos(found.Block, found.Span)
	switch {
	case found.Kind == facts.GoBindVar && found.Type != nil:
		return found.Type, bat, true
	case found.Kind == facts.GoBindRange && len(found.Values) == 1:
		t, tat, ok := p.staticType(bat, &found.Values[0], depth+1)
		if !ok {
			return nil, goAt{}, false
		}
		key, elem, tat, ok := p.elements(tat, t)
		if index == 0 {
			elem = key
		}
		return elem, tat, ok && elem != nil
	case found.Kind != facts.GoBindDefine && found.Kind != facts.GoBindVar:
		return nil, goAt{}, false
	case len(found.Values) == len(found.Names):
		return p.staticType(bat, &found.Values[index], depth+1)
	case len(found.Values) == 1 && found.Values[0].Kind == facts.GoCall:
		return p.resultStatic(bat, &found.Values[0], index, depth+1)
	case len(found.Values) == 1 && found.Values[0].Kind == facts.GoIndex && index == 0:
		// v, ok := m[k]
		return p.staticType(bat, &found.Values[0], depth+1)
	}
	return nil, goAt{}, false
}

// bindingsPlaced reports that the scope of r's declarations at pos can be
// told: the position and every block's span are known.
func bindingsPlaced(r *goRec, pos contract.Span) bool {
	return pos != (contract.Span{}) && len(r.f.BlockSpans) == len(r.f.Blocks)
}

// bindingInScope reports a declaration in scope at pos: it ends before pos
// and its block holds pos (goRec.inScope for one binding). Where the scope
// cannot be told every declaration counts.
func bindingInScope(r *goRec, b *facts.GoBinding, pos contract.Span) bool {
	if !bindingsPlaced(r, pos) {
		return true
	}
	if b.Block < 0 || b.Block >= len(r.f.BlockSpans) {
		return false
	}
	bs := r.f.BlockSpans[b.Block]
	return goEndsBefore(b.Span, pos) && !goBefore(pos, bs) && goBefore(pos, goSpanEnd(bs))
}

// packageVarStatic is staticType for a package-level var of the own
// package that one file declares.
func (p *goPass) packageVarStatic(at goAt, name string, depth int) (*facts.GoExpr, goAt, bool) {
	var t *facts.GoExpr
	tat := goAt{}
	for _, f := range p.ownFiles(at.file) {
		g := p.files[f].Go
		if g == nil || g.Entry == nil {
			continue
		}
		for i := range g.Entry.Vars {
			v := &g.Entry.Vars[i]
			for j, n := range v.Names {
				if n != name {
					continue
				}
				if t != nil {
					return nil, goAt{}, false
				}
				ok := v.Type != nil
				t, tat = v.Type, goAt{file: f}
				if !ok && len(v.Values) == len(v.Names) {
					t, tat, ok = p.staticType(goAt{file: f}, &v.Values[j], depth+1)
				}
				if !ok || t == nil {
					return nil, goAt{}, false
				}
			}
		}
	}
	return t, tat, t != nil
}

// resultStatic is the type of result number index of a call.
func (p *goPass) resultStatic(at goAt, call *facts.GoExpr, index, depth int) (*facts.GoExpr, goAt, bool) {
	c := callee(*call)
	if c == nil {
		return nil, goAt{}, false
	}
	if c.Kind == facts.GoIdentifier && index == 0 && len(call.Args) > 0 && p.builtin(at, c.Name) {
		switch c.Name {
		case "new":
			return &facts.GoExpr{Kind: facts.GoPointer, Object: &call.Args[0]}, at, true
		case "make":
			return &call.Args[0], at, true
		case "append":
			return p.staticType(at, &call.Args[0], depth+1)
		}
		return nil, goAt{}, false
	}
	decls := p.declsOf(at, c)
	if len(decls) != 1 || index >= len(decls[0].f.Results) {
		return nil, goAt{}, false
	}
	return &decls[0].f.Results[index].Type, decls[0].at(0), true
}

// shape follows a type's name to the type literal the module declares it
// over: the type itself when it is no name or names a struct.
func (p *goPass) shape(at goAt, t *facts.GoExpr) (*facts.GoExpr, goAt, bool) {
	for depth := 0; t != nil && depth <= goMaxDepth; depth++ {
		if t.Kind != facts.GoIdentifier && t.Kind != facts.GoSelector {
			return t, at, true
		}
		u, uat, ok := p.underlying(at, t)
		if !ok {
			return t, at, true
		}
		t, at = u, uat
	}
	return &facts.GoExpr{Kind: facts.GoUnknown}, at, false
}

// elements is the key and element type of a slice, array (or a pointer to
// one) or map type. The key of a slice or array is an int: nil here.
func (p *goPass) elements(at goAt, t *facts.GoExpr) (key, elem *facts.GoExpr, tat goAt, ok bool) {
	t, at, ok = p.shape(at, t)
	if !ok {
		return nil, nil, goAt{}, false
	}
	if t.Kind == facts.GoPointer {
		if t, at, ok = p.shape(at, t.Object); !ok || t.Kind != facts.GoArray {
			return nil, nil, goAt{}, false
		}
	}
	switch t.Kind {
	case facts.GoSlice, facts.GoArray:
		return nil, t.Object, at, t.Object != nil
	case facts.GoMap:
		return t.Left, t.Right, at, t.Right != nil
	}
	return nil, nil, goAt{}, false
}

// fieldStatic is the declared type of field name of a struct type or a
// pointer to one: a field written in the struct itself (a promoted field is
// not read), in the one declaration every build selects.
func (p *goPass) fieldStatic(at goAt, t *facts.GoExpr, name string) (*facts.GoExpr, goAt, bool) {
	t, at, ok := p.shape(at, t)
	if ok && t.Kind == facts.GoPointer {
		t, at, ok = p.shape(at, t.Object)
	}
	if !ok {
		return nil, goAt{}, false
	}
	switch t.Kind {
	case facts.GoStructType:
		for i := range t.Elements {
			if el := &t.Elements[i]; el.Key != nil && el.Key.Name == name {
				return &el.Value, at, true
			}
		}
	case facts.GoIdentifier, facts.GoSelector:
		nt, ok := p.namedType(at, t)
		if !ok || nt.lib != "" {
			return nil, goAt{}, false
		}
		cands := p.typeDecls(nt)
		if len(cands) != 1 || cands[0].s == nil || len(cands[0].s.TypeParams) > 0 {
			return nil, goAt{}, false
		}
		for i := range cands[0].s.Fields {
			for _, n := range cands[0].s.Fields[i].Names {
				if n == name {
					return &cands[0].s.Fields[i].Type, goAt{file: cands[0].file}, true
				}
			}
		}
	}
	return nil, goAt{}, false
}

// pointsAside reports a pointer that points to no command the rows prove,
// whatever its type (T147): a local bound once to an address &x, or a
// parameter for which every call of the function in the repository passes
// one (the only proof for a generic `func set[T any](p *T, v T)`, whose
// type is the caller's). A proven command is a literal held by names only,
// and the closed world refuses the address of such a name, so &x is a
// field, an element or a variable of its own. &T{...} creates the pointee:
// pointeeNoCommand reads its type. A name whose own address is taken may be
// written through it and is neither.
func (p *goPass) pointsAside(at goAt, ptr *facts.GoExpr) bool {
	aside, d, j := p.asidePointer(at, ptr)
	return aside || d != nil && p.argsAside(goParamRef{d, j})
}

// asidePointer reads one pointer expression: it points aside, or it is
// parameter j of the declaration d and points where the callers' arguments
// do (d nil: neither).
func (p *goPass) asidePointer(at goAt, ptr *facts.GoExpr) (aside bool, d *goRec, j int) {
	if goAddress(ptr) {
		return true, nil, 0
	}
	if ptr == nil || ptr.Kind != facts.GoIdentifier {
		return false, nil, 0
	}
	r := at.scope(ptr.Name)
	if r == nil || p.addressTaken(r, ptr.Name) {
		return false, nil, 0
	}
	if v, _, index, ok := p.binding(at, ptr.Name); ok {
		return index == 0 && goAddress(v), nil, 0
	}
	if r.decl != r || r.f.Receiver != nil || p.assignedIn(r, ptr.Name) {
		return false, nil, 0
	}
	for _, b := range r.f.Bindings {
		if slices.Contains(b.Names, ptr.Name) {
			return false, nil, 0
		}
	}
	for j := range r.f.Params {
		if r.f.Params[j].Name == ptr.Name && !r.f.Params[j].Variadic {
			return false, r, j
		}
	}
	return false, nil, 0
}

// goAddress reports &x with x a name, a selector or an index expression.
func goAddress(e *facts.GoExpr) bool {
	return e != nil && e.Kind == facts.GoUnary && e.Value == "&" && e.Object != nil &&
		(e.Object.Kind == facts.GoIdentifier || e.Object.Kind == facts.GoSelector || e.Object.Kind == facts.GoIndex)
}

// addressTaken reports &name in the record that declares name or in a
// function literal inside it.
func (p *goPass) addressTaken(rec *goRec, name string) bool {
	for _, r := range p.records[rec.file] {
		inside := false
		for x := r; x != nil && !inside; x = x.parent {
			inside = x == rec
		}
		if !inside {
			continue
		}
		for i := range r.f.Uses {
			if u := &r.f.Uses[i]; u.Addr && u.Name == name && len(u.Path) == 0 {
				return true
			}
		}
		// A file kept for its calls only has no uses: its trees are read.
		taken := false
		p.recordExprs(r, func(_ goAt, e *facts.GoExpr) { taken = taken || goTakesAddress(e, name, 0) })
		if taken {
			return true
		}
	}
	return false
}

// goTakesAddress reports &name anywhere in an expression, or a tree the
// reducer cut.
func goTakesAddress(e *facts.GoExpr, name string, depth int) bool {
	if e == nil {
		return false
	}
	if depth > facts.GoMaxDepth {
		return true
	}
	if e.Kind == facts.GoUnary && e.Value == "&" && e.Object != nil && e.Object.Kind == facts.GoIdentifier && e.Object.Name == name {
		return true
	}
	for _, x := range []*facts.GoExpr{e.Object, e.Callee, e.Left, e.Right} {
		if goTakesAddress(x, name, depth+1) {
			return true
		}
	}
	for i := range e.Args {
		if goTakesAddress(&e.Args[i], name, depth+1) {
			return true
		}
	}
	for i := range e.Elements {
		if goTakesAddress(e.Elements[i].Key, name, depth+1) || goTakesAddress(&e.Elements[i].Value, name, depth+1) {
			return true
		}
	}
	return false
}

// goStepHook, set by tests, is called for each argument argsAside reads,
// each local localType reads and each module type noCommandByValue reads:
// their number must grow with the code, not with its paths.
var goStepHook func()

func goStep() {
	if goStepHook != nil {
		goStepHook()
	}
}

// goParamRef is parameter j of a declaration.
type goParamRef struct {
	d *goRec
	j int
}

// argsAside reports a parameter for which every call of its function passes
// nil or a pointer that points to no proven command. Every use of the
// function's name in a non-test file of the repository must be a call the
// pass resolves to this declaration (GoFacts.Names counts them in every
// file): a use as a value or with explicit type arguments refuses it.
//
// The parameters callers pass on are read with one worklist, each once: a
// parameter is refused when an argument of its own is, or when it receives
// a refused parameter. The answers of all parameters read are kept, so the
// whole pass reads each call's argument once, however the functions call
// each other.
func (p *goPass) argsAside(start goParamRef) bool {
	if v, ok := p.asideMemo[start]; ok {
		return v
	}
	receivers := map[goParamRef][]goParamRef{}
	work, seen := []goParamRef{start}, map[goParamRef]bool{start: true}
	var refused []goParamRef
	for len(work) > 0 {
		x := work[len(work)-1]
		work = work[:len(work)-1]
		own := p.allCallsRead(x.d)
		for _, s := range p.callSites(x.d) {
			if !own {
				break
			}
			goStep()
			args := s.call.Call.Args
			if len(args) != len(x.d.f.Params) || args[x.j].Kind == facts.GoSpread {
				own = false
				break
			}
			at := s.rec.atPos(s.call.Block, s.call.Span)
			a := &args[x.j]
			if p.isNil(at, a) || p.pointeeNoCommand(at, a) {
				continue
			}
			aside, d, j := p.asidePointer(at, a)
			from := goParamRef{d, j}
			switch {
			case aside:
			case d == nil:
				own = false
			default:
				if v, done := p.asideMemo[from]; done {
					own = v
					continue
				}
				receivers[from] = append(receivers[from], x)
				if !seen[from] {
					seen[from] = true
					work = append(work, from)
				}
			}
		}
		if !own {
			refused = append(refused, x)
		}
	}
	for x := range seen {
		p.asideMemo[x] = true
	}
	for len(refused) > 0 {
		x := refused[len(refused)-1]
		refused = refused[:len(refused)-1]
		if !p.asideMemo[x] {
			continue
		}
		p.asideMemo[x] = false
		refused = append(refused, receivers[x]...)
	}
	return p.asideMemo[start]
}

// goUseCount totals GoFacts.Names over the repository's non-test Go files:
// the calls and other uses of a package's function, by its import path or,
// inside the package, by its folder.
type goUseCount struct {
	calls, values map[string]int
	// unread are the packages some file imports in a way whose uses the
	// counts miss.
	unread map[string]bool
}

// useCounts builds the totals once.
func (p *goPass) useCounts() *goUseCount {
	if p.uses != nil {
		return p.uses
	}
	c := &goUseCount{calls: map[string]int{}, values: map[string]int{}, unread: map[string]bool{}}
	for file, f := range p.files {
		if f.Go == nil || goTest(file) || !strings.HasSuffix(file, ".go") || !goBuilt(file, f) {
			continue
		}
		for name, u := range f.Go.Names {
			switch {
			case strings.HasPrefix(name, "."):
				continue
			case !strings.HasPrefix(name, "imp:"):
				name = path.Dir(file) + "\x00" + name
			}
			c.calls[name] += u.Calls
			c.values[name] += u.Values
		}
		for _, imp := range f.Imports {
			_, dot := imp.Bindings["."]
			if name, _, held := p.repoPackage(imp.Module); dot || held && !imp.ExplicitAlias && name != path.Base(imp.Module) {
				// The capture counts pkg.F under the import path's last
				// element: a package of another name is not counted.
				c.unread[imp.Module] = true
			}
		}
	}
	p.uses = c
	return c
}

// allCallsRead reports a function whose every use in the repository's
// non-test files is a call callSites lists.
func (p *goPass) allCallsRead(d *goRec) bool {
	dir := path.Dir(d.file)
	base, module := golang.ModuleAt(d.file, p.modules)
	if module == "" {
		return false
	}
	own := module
	if rel := strings.Trim(strings.TrimPrefix(dir, base), "/"); rel != "" && rel != "." {
		own += "/" + rel
	}
	c := p.useCounts()
	inside, outside := dir+"\x00"+d.f.Name, "imp:"+own+"."+d.f.Name
	return !c.unread[own] && c.values[inside]+c.values[outside] == 0 && c.calls[inside]+c.calls[outside] == len(p.callSites(d))
}

// repoPackage returns the files of a package another module of the
// repository holds (T147), and whether the repository holds its module: the
// pass reads such a type where it is declared, since it may be an alias of
// cobra's Command. held with no files is a package the index did not read.
func (p *goPass) repoPackage(importPath string) (name string, files []string, held bool) {
	if v, ok := p.repoPackages[importPath]; ok {
		return v.name, v.files, v.held
	}
	var v goRepoPackage
	for dir, module := range p.modules {
		if d, ok := golang.ModuleImportDir(dir, module, importPath); ok {
			v.held = true
			// An importer of another folder reads the non-test files.
			if n, targets, refusal := golang.ImportPackage(path.Join(d, "importer", "x.go"), d, p.files); refusal == "" && n != "" {
				v.name = n
				v.files = append(v.files, p.builtOnly(targets)...)
			}
		}
	}
	slices.Sort(v.files)
	p.repoPackages[importPath] = v
	return v.name, v.files, v.held
}

type goRepoPackage struct {
	name  string
	files []string
	held  bool
}

// libNoCommand reports a library type that holds no command by value: not
// cobra's Command and, for a package of a module the repository holds, what
// the declaration there says. An alias of Command that a module outside the
// repository declares is not seen (a known gap of the row).
func (p *goPass) libNoCommand(nt goType, depth int) bool {
	if nt.lib == goCobra && nt.name == "Command" {
		return false
	}
	if _, files, held := p.repoPackage(nt.lib); held {
		t := goType{name: nt.name, files: files}
		return p.noCommandByValue(t, depth+1) || p.genericNoCommand(t, depth+1)
	}
	return true
}

// packageDirs returns the folders of the packages that the packages in dirs
// reach through their imports, dirs included, across the modules of the
// repository, and whether one of them imports cobra.
func (p *goPass) packageDirs(dirs ...string) (map[string]bool, bool) {
	out, work, cobra := map[string]bool{}, slices.Clone(dirs), false
	for _, d := range dirs {
		out[d] = true
	}
	for len(work) > 0 {
		d := work[len(work)-1]
		work = work[:len(work)-1]
		for _, f := range p.byDir[d] {
			for _, imp := range p.files[f].Imports {
				if imp.Module == goCobra {
					cobra = true
					continue
				}
				_, files, _ := p.repoPackage(imp.Module)
				for _, x := range files {
					if t := path.Dir(x); !out[t] {
						out[t] = true
						work = append(work, t)
					}
				}
			}
		}
	}
	return out, cobra
}

// crossMarks adds to a module's marks those of the other repository modules
// its build compiles, when a package of the module reaches the marked file
// through its imports (T147): `shared.Put(root.Root(), v)` stores in code of
// another module. A store can only write a command when its type can name
// one: in a function with type parameters or types of its own, or in a
// package that reaches cobra.
func (p *goPass) crossMarks(marks map[string][]goModuleMark, add func(module string, m goModuleMark)) {
	type addition struct {
		module string
		m      goModuleMark
	}
	var out []addition
	cobra := map[string]bool{}
	for _, module := range p.sortedModules() {
		var reach map[string]bool
		for _, other := range p.buildModules(module) {
			if other == module || len(marks[other]) == 0 {
				continue
			}
			if reach == nil {
				var dirs []string
				p.closure(module) // builds byDir
				for d, files := range p.byDir {
					if p.moduleOf(files[0]) == module {
						dirs = append(dirs, d)
					}
				}
				reach, _ = p.packageDirs(dirs...)
			}
			for _, m := range marks[other] {
				if m.what == "args" || !reach[path.Dir(m.file)] {
					continue // os.Args has its own rule
				}
				if m.store && !(m.rec != nil && len(p.localTypes(m.rec)) > 0) {
					dir := path.Dir(m.file)
					if _, done := cobra[dir]; !done {
						_, cobra[dir] = p.packageDirs(dir)
					}
					if !cobra[dir] {
						continue
					}
				}
				out = append(out, addition{module, m})
			}
		}
	}
	for _, a := range out {
		add(a.module, a.m)
	}
}

// sortedModules lists the repository's module folders in order.
func (p *goPass) sortedModules() []string {
	out := make([]string, 0, len(p.modules))
	for dir := range p.modules {
		out = append(out, dir)
	}
	sort.Strings(out)
	return out
}

// goModuleMark is one mark of a module: a field, a child list or another
// part of a command that code the rows do not follow may change.
type goModuleMark struct {
	what  string
	file  string
	line  int
	rec   *goRec
	store bool
	// does says what the line does, for the notice.
	does string
}

// place writes where the mark is ("cmd/root.go line 12").
func (m goModuleMark) place() string { return fmt.Sprintf("%s line %d", m.file, m.line) }

// goNameSet is a list of names as a set.
func goNameSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

// recordExprs calls f for every expression tree a record keeps: the values
// of its bindings and stores, its calls and its returned values.
func (p *goPass) recordExprs(r *goRec, f func(goAt, *facts.GoExpr)) {
	for i := range r.f.Calls {
		c := &r.f.Calls[i]
		f(r.atPos(c.Block, c.Span), &c.Call)
	}
	for i := range r.f.Bindings {
		b := &r.f.Bindings[i]
		for k := range b.Values {
			f(r.atPos(b.Block, b.Span), &b.Values[k])
		}
	}
	for i := range r.f.Stores {
		s := &r.f.Stores[i]
		f(r.atPos(s.Block, s.Span), &s.Value)
	}
	for i := range r.f.Returns {
		ret := &r.f.Returns[i]
		for k := range ret.Values {
			f(r.atPos(ret.Block, ret.Span), &ret.Values[k])
		}
	}
}

// goFieldAddress is &of.field, where field decides part of a command when
// of is one: what is the mark it sets.
type goFieldAddress struct {
	of          *facts.GoExpr
	field, what string
}

// goFieldAddresses lists the addresses of command fields in an expression
// whose owner is no name chain: a call's result, an element.
func goFieldAddresses(e *facts.GoExpr, out []goFieldAddress, depth int) []goFieldAddress {
	if e == nil || depth > facts.GoMaxDepth {
		return out
	}
	if e.Kind == facts.GoUnary && e.Value == "&" {
		last := true
		for x := e.Object; x != nil && (x.Kind == facts.GoSelector || x.Kind == facts.GoIndex); x = x.Object {
			if x.Kind == facts.GoSelector && x.Object != nil {
				what := ""
				switch f := x.Name; {
				case f == "Aliases":
					what = f
				case f == "CompletionOptions":
					what = "completion"
				case last && (f == goFieldUse || f == "Hidden" || f == "Deprecated" || f == goFieldRun || f == goFieldRunE):
					what = f
				case last && f == "GroupID":
					what = "group"
				}
				if _, _, name := goRoot(x.Object); what != "" && !name {
					out = append(out, goFieldAddress{of: x.Object, field: x.Name, what: what})
				}
			}
			last = false
		}
	}
	for _, x := range []*facts.GoExpr{e.Object, e.Callee, e.Left, e.Right} {
		out = goFieldAddresses(x, out, depth+1)
	}
	for i := range e.Args {
		out = goFieldAddresses(&e.Args[i], out, depth+1)
	}
	for i := range e.Elements {
		out = goFieldAddresses(&e.Elements[i].Value, out, depth+1)
	}
	return out
}

// staticOther is provenOther by the static type: a module type, or a
// pointer to one, whose fields reach no library value.
func (p *goPass) staticOther(at goAt, e *facts.GoExpr) bool {
	t, tat, ok := p.staticType(at, e, 0)
	if !ok {
		return false
	}
	nt, ok := p.namedType(tat, t)
	return ok && nt.lib == "" && p.moduleOnly(nt, 0)
}
