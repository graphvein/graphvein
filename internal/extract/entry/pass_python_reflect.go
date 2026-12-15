package entry

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Startup reflection on targets the pass cannot identify (claim file
// entry-python.md, rows EPY-R1..EPY-R4): a store into `sys.modules`, a
// meta-path finder or path hook installed, `exec`/`eval` with a
// namespace, and a use of `globals()`, `vars()` or `locals()` move every
// record of the program to EA-1 instead of refusing it, unless the form
// provably reaches what the claims depend on (then the program claims
// nothing, as before). Which targets count as reaching the claims is
// bounded per form (pyReflectRecord, pyRun.hookAffects).

// pyEA1Rows are the grammar refusal rows a record's classification may
// move to EA-1: the namespace stores (PYG-313), the references of
// `sys.modules`, `globals()`, `vars()` and `locals()` (PYG-308 of those
// kinds) and `exec`/`eval` (PYG-305, PYG-306). Every other row that
// reaches the whole program keeps the refusal.
var pyEA1Rows = map[string]bool{"PYG-305": true, "PYG-306": true, "PYG-308": true, "PYG-313": true}

// pyEA1Kinds are the refusal kinds of PYG-308 the classification reads.
var pyEA1Kinds = map[string]bool{"sys.modules": true, "globals": true, "vars": true, "locals": true}

// pyModuleName matches a candidate module name: dotted identifiers,
// optionally ending with a dot (a prefix the program tests imports
// against).
var pyModuleName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*\.?$`)

// pyNamespaceWrites are the methods of a namespace dictionary that change
// it; pyNamespaceReads those that only read it.
var (
	pyNamespaceWrites = map[string]bool{"__setitem__": true, "__delitem__": true, "pop": true, "setdefault": true}
	pyNamespaceReads  = map[string]bool{"get": true, "__getitem__": true, "__contains__": true}
)

// pyHook is a meta-path finder or path hook the program installs
// (`sys.meta_path.insert(0, F())`): its candidate targets are the string
// literals of the record that installs it and of the finder's class.
type pyHook struct {
	f    *pyFile
	rec  int
	cf   *pyFile // the file of the finder's class, or nil
	cls  int     // the class body record of the finder
	site string
}

// hook records a meta-path finder or path hook the program installs: a
// call of a `sys.meta_path` or `sys.path_hooks` method (or a store into
// them, hookStore); the finder's class when an argument is an instance of
// a repository class made there.
func (r *pyRun) hook(fr *pyFrame, a *pyArgs) {
	if fr == nil || r.quiet > 0 {
		return
	}
	h := pyHook{f: fr.f, rec: fr.rec, site: fmt.Sprintf("%s record %d (%s)", fr.f.path, fr.rec, fr.f.e.Funcs[fr.rec].Name)}
	rec := fr.f.e.Funcs[fr.rec]
	for _, x := range a.posX {
		if x.Kind != facts.PyRef || x.Ref < 1 || x.Ref > len(rec.Calls) {
			continue
		}
		callee := rec.Calls[x.Ref-1].Call.Object
		if callee == nil || callee.Kind != facts.PyIdent {
			continue
		}
		v := r.lookup(fr, callee.Name)
		if cf := r.p.file(v.file); v.k == pvFunc && cf != nil && v.rec > 0 && v.rec < len(cf.e.Funcs) && cf.e.Funcs[v.rec].Kind == facts.PyFuncClass {
			h.cf, h.cls = cf, v.rec
		}
	}
	r.hooks = append(r.hooks, h)
}

// reflectVerdict is the classification of a record's reflective forms.
type reflectVerdict struct {
	refuse bool
	why    string
}

// claimFiles are the repository files the program's claims depend on:
// those that bind a library object, hold a registration site, a handler,
// a callback or a lifespan of one, and every file whose first import in
// the program led to one of them (GPY-10: the importing module runs the
// imported one), up to the program's own file.
func (r *pyRun) claimFiles() map[string]bool {
	if r.depends != nil {
		return r.depends
	}
	d := map[string]bool{r.prog.file: true}
	add := func(file string) {
		for file != "" && !d[file] {
			d[file] = true
			file = r.importer[file]
		}
	}
	addVal := func(v pyVal) {
		if v.k == pvFunc && v.file != "" {
			add(v.file)
		}
	}
	for file, names := range r.bound {
		if len(names) > 0 {
			add(file)
		}
	}
	for _, o := range r.objs {
		if o.site.f != nil {
			add(o.site.f.path)
		}
		addVal(o.fn)
		addVal(o.lifespan)
		for _, cb := range o.callbacks {
			addVal(cb)
		}
		for _, t := range o.tools {
			addVal(t.fn)
			if t.site.f != nil {
				add(t.site.f.path)
			}
		}
		for _, reg := range o.regs {
			if reg.site.f != nil {
				add(reg.site.f.path)
			}
		}
	}
	r.depends = d
	return d
}

// nameMatches reports a file whose module is the dotted name c or, with
// below, a file inside the package c (a name ending with a dot is a
// package prefix): by the absolute name the program imported the file
// under, and for a file the program reached only by a relative import or
// as its own file, by its path (`a/b.py` or `a/b/__init__.py` at any
// depth, which may match more).
func (r *pyRun) nameMatches(c, file string, below bool) bool {
	if name, ok := r.nameOf(file); ok {
		pkg := strings.HasSuffix(c, ".")
		c = strings.TrimSuffix(c, ".")
		return !pkg && name == c || (below || pkg) && strings.HasPrefix(name, c+".")
	}
	return pyNameMatches(c, file, below)
}

// nameOf is the absolute module name the program imported a file under,
// or for a file it did not import by an absolute name (a relative import,
// a package's `__main__.py` run with `-m`), its package's name and its own
// (the package `a/b/__init__.py` imported as `x.b` names `a/b/c.py`
// `x.b.c`).
func (r *pyRun) nameOf(file string) (string, bool) {
	if name, ok := r.fileNames[file]; ok {
		return name, true
	}
	dir, base := path.Split(file)
	if base == "__init__.py" || !strings.HasSuffix(base, ".py") {
		return "", false
	}
	if pkg, ok := r.fileNames[dir+"__init__.py"]; ok {
		return pkg + "." + strings.TrimSuffix(base, ".py"), true
	}
	return "", false
}

// pyNameMatches is nameMatches by path.
func pyNameMatches(c, file string, below bool) bool {
	pkg := strings.HasSuffix(c, ".")
	rel := strings.ReplaceAll(strings.TrimSuffix(c, "."), ".", "/")
	if rel == "" {
		return false
	}
	file = "/" + file
	if !pkg && (strings.HasSuffix(file, "/"+rel+".py") || strings.HasSuffix(file, "/"+rel+"/__init__.py")) {
		return true
	}
	return (below || pkg) && strings.Contains(file, "/"+rel+"/")
}

// pyLibraryName reports the main module or an admitted library's module.
func pyLibraryName(c string) bool {
	c = strings.TrimSuffix(c, ".")
	return c == "__main__" || facts.PyEntryLibrary(c) != ""
}

// writeAffects reports a module name whose replacement in `sys.modules`
// (or interception by a finder) reaches the claims: the main module, an
// admitted library's module, or a module the claims depend on or a
// package above one.
func (r *pyRun) writeAffects(names []string) (string, bool) {
	d := r.claimFiles()
	for _, c := range names {
		if pyLibraryName(c) {
			return c, true
		}
		for file := range d {
			if r.nameMatches(c, file, true) {
				return c, true
			}
		}
	}
	return "", false
}

// readAffects reports a module name whose module object, read from
// `sys.modules`, holds a library object or is the library's or the main
// module.
func (r *pyRun) readAffects(names []string) (string, bool) {
	for _, c := range names {
		if pyLibraryName(c) {
			return c, true
		}
		for file, objs := range r.bound {
			if len(objs) > 0 && r.nameMatches(c, file, false) {
				return c, true
			}
		}
	}
	return "", false
}

// namespaceAffects reports a module whose namespace a write through
// globals(), vars(), locals() or exec reaches the claims: a file the
// claims depend on, or one whose bindings hold a library module, member or
// object (a rebinding changes what its later code calls).
func (r *pyRun) namespaceAffects(file string) bool {
	if r.claimFiles()[file] {
		return true
	}
	for _, m := range r.mods {
		if m.f.path != file {
			continue
		}
		for _, v := range m.env {
			switch v.k {
			case pvLib, pvObj, pvBound, pvDeco:
				return true
			}
		}
	}
	return false
}

// pyStrings collects the candidate module names among the string literals
// of an expression tree.
func pyStrings(x *facts.PyExpr, out map[string]bool) {
	if x == nil {
		return
	}
	if x.Kind == facts.PyString && pyModuleName.MatchString(x.Value) {
		out[x.Value] = true
	}
	pyStrings(x.Object, out)
	pyStrings(x.Index, out)
	for i := range x.Args {
		pyStrings(&x.Args[i], out)
	}
}

// pyRecordRoots calls visit with every expression tree a record holds and
// whether it is the target of a store ("=", "del", augmented).
func pyRecordRoots(rec *facts.PyEntryFunc, visit func(x *facts.PyExpr, store bool)) {
	for i := range rec.Bindings {
		visit(rec.Bindings[i].Value, false)
		visit(rec.Bindings[i].Pattern, false)
	}
	for i := range rec.Calls {
		visit(&rec.Calls[i].Call, false)
	}
	for i := range rec.Stores {
		visit(&rec.Stores[i].Target, true)
		visit(rec.Stores[i].Value, false)
	}
	for i := range rec.Returns {
		visit(rec.Returns[i].Value, false)
	}
	for i := range rec.Raises {
		visit(rec.Raises[i].Value, false)
	}
	for i := range rec.Blocks {
		visit(rec.Blocks[i].Cond, false)
	}
}

// candidates are the candidate module names of a record that writes or
// reads a target it does not name: the string literals of the record, of
// the records it is written in and of its module's body.
func (r *pyRun) candidates(f *pyFile, rec int) []string {
	out := map[string]bool{}
	for x := rec; x >= 0 && x < len(f.e.Funcs); {
		pyRecordRoots(&f.e.Funcs[x], func(e *facts.PyExpr, _ bool) { pyStrings(e, out) })
		if x == 0 {
			break
		}
		parent := f.e.Funcs[x].Parent - 1
		if parent >= x {
			break
		}
		x = parent
	}
	if rec != 0 {
		pyRecordRoots(&f.e.Funcs[0], func(e *facts.PyExpr, _ bool) { pyStrings(e, out) })
	}
	var names []string
	for n := range out {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// pySysModules reports `sys.modules` (also through an attribute chain or
// a name bound to the sys module elsewhere: aliased reports whether the
// base is no plain `sys`).
func pySysModules(x *facts.PyExpr) (ok, aliased bool) {
	if x == nil || x.Kind != facts.PyAttr || x.Name != "modules" || x.Object == nil {
		return false, false
	}
	switch o := x.Object; o.Kind {
	case facts.PyIdent:
		return true, o.Name != "sys"
	case facts.PyAttr:
		return o.Name == "sys", true
	}
	return false, false
}

// reflectRecord classifies the reflective forms of one record the program
// ran (rows EPY-R1, EPY-R3, EPY-R4): every occurrence of `sys.modules`
// and every namespace call must be placed by a read form, and every
// refusal of the record must be one of them; then
//
//   - a store or delete of `sys.modules[k]` (also `pop`, `setdefault`,
//     `__setitem__`, `__delitem__`) refuses when k names, by a literal,
//     `__name__` or a candidate literal of the record (an unnamed key),
//     the main module, an admitted library's module, or a module the
//     claims depend on or a package above one (writeAffects);
//   - a read of `sys.modules[k]` (`get`, `__getitem__`, `__contains__`)
//     refuses when k names the main module, a library's module or a module
//     binding a library object (readAffects);
//   - any other use of `sys.modules` (iterated, handed on, `update`,
//     `clear`) refuses;
//   - `globals()`, `vars()`, `locals()` (no argument) and `exec`/`eval`
//     reach the namespace of the record's module: a write (a subscript
//     store, a changing method, `exec`/`eval`, the namespace handed on)
//     refuses when the module is one the claims depend on or binds a
//     library module, member or object (namespaceAffects); a read refuses
//     when the module binds a library object. `vars(x)` refuses when x is
//     a name bound to a library object or to a module binding one, and
//     `locals()`/`vars()` in a function reach only its own namespace (PEP
//     667: nothing of the module);
//
// and otherwise the program's records name EA-1.
func (r *pyRun) reflectRecord(f *pyFile, rec int) reflectVerdict {
	key := fmt.Sprintf("%s\x00%d", f.path, rec)
	if v, ok := r.verdicts[key]; ok {
		return v
	}
	v := r.classify(f, rec)
	r.verdicts[key] = v
	return v
}

func (r *pyRun) classify(f *pyFile, rec int) reflectVerdict {
	fn := &f.e.Funcs[rec]
	refuse := func(format string, a ...any) reflectVerdict {
		return reflectVerdict{refuse: true, why: fmt.Sprintf(format, a...) + fmt.Sprintf(" in %s record %d (%s)", f.path, rec, fn.Name)}
	}
	// The refusals of the record the classification must place.
	want := map[string]int{}
	exec305 := false
	for _, ref := range f.e.Refusals {
		// Every refusal of the record, also in blocks that never run: each
		// occurrence the walk below places is counted wherever it is.
		if ref.Func-1 != rec || !pyGlobalRefusals[ref.Row] {
			continue
		}
		switch {
		case ref.Row == "PYG-308" && pyEA1Kinds[ref.Kind]:
			want[ref.Kind]++
		case ref.Row == "PYG-313":
			want["store"]++
		case ref.Row == "PYG-305" || ref.Row == "PYG-306":
			want["exec"]++
			exec305 = exec305 || ref.Row == "PYG-305"
		default:
			if !r.boundedReach(f, ref) {
				return refuse("%s %s", ref.Row, ref.Kind)
			}
		}
	}
	got := map[string]int{}
	var writes, reads []string
	unnamedWrite, unnamedRead := false, false
	nsWrite, nsRead := false, false
	bad := ""
	keyNames := func(k *facts.PyExpr) ([]string, bool) {
		switch {
		case k == nil:
			return nil, false
		case k.Kind == facts.PyString:
			return []string{k.Value}, true
		case k.Kind == facts.PyIdent && k.Name == "__name__":
			// The module itself: its file's dotted path.
			return []string{pyFileModule(f.path)}, true
		}
		return nil, false
	}
	// Namespace calls of the record, by 1 + their index.
	nsCalls := map[int]string{}
	for i, c := range fn.Calls {
		if c.Call.Object != nil && c.Call.Object.Kind == facts.PyIdent {
			switch name := c.Call.Object.Name; name {
			case "globals", "vars", "locals":
				nsCalls[i+1] = name
				got[name]++
				if name != "globals" && len(c.Call.Args) > 0 {
					// vars(x): x's namespace.
					a := c.Call.Args[0]
					if len(c.Call.Args) != 1 || a.Kind != facts.PyIdent {
						bad = "vars() of an expression"
					} else if r.boundObject(f, a.Name) {
						bad = "vars() of a name bound to a library object or its module"
					}
					nsCalls[i+1] = "vars(x)"
				} else if name != "globals" && rec > 0 && fn.Kind == facts.PyFuncFunction {
					nsCalls[i+1] = "locals"
				}
			case "exec", "eval":
				got["exec"]++
			}
		}
	}
	nsUse := func(ref int, write bool) {
		switch nsCalls[ref] {
		case "locals", "vars(x)":
		default:
			if write {
				nsWrite = true
			} else {
				nsRead = true
			}
		}
	}
	// placed marks the namespace call results used by a read form.
	placed := map[int]bool{}
	var walk func(x, parent *facts.PyExpr, store bool)
	walk = func(x, parent *facts.PyExpr, store bool) {
		if x == nil {
			return
		}
		if ok, aliased := pySysModules(x); ok {
			if aliased {
				bad = "sys.modules through an alias"
			}
			switch {
			case parent != nil && parent.Kind == facts.PyCompare && (parent.Name == "in" || parent.Name == "not in") && len(parent.Args) == 2 &&
				&parent.Args[1] == x:
				// `k in sys.modules` yields a boolean: no marker there (the
				// reach row of PYG-308).
				return
			}
			got["sys.modules"]++
			switch {
			case parent != nil && parent.Kind == facts.PyIndex && parent.Object == x:
				names, named := keyNames(parent.Index)
				if store {
					writes = append(writes, names...)
					unnamedWrite = unnamedWrite || !named
					got["store"]++
				} else {
					reads = append(reads, names...)
					unnamedRead = unnamedRead || !named
				}
			default:
				bad = "a use of sys.modules the rows do not read"
			}
			pyWalkArgs(x, walk, false)
			return
		}
		if x.Kind == facts.PyRef && parent != nil {
			if _, ok := nsCalls[x.Ref]; ok {
				switch {
				case parent.Kind == facts.PyIndex && parent.Object == x:
					nsUse(x.Ref, store)
					if store {
						got["store"]++
					}
					placed[x.Ref] = true
				case parent.Kind == facts.PyCompare && (parent.Name == "in" || parent.Name == "not in"):
					nsUse(x.Ref, false)
					placed[x.Ref] = true
				}
			}
		}
		if x.Kind == facts.PyCall && x.Object != nil && x.Object.Kind == facts.PyAttr && x.Object.Object != nil {
			recv, m := x.Object.Object, x.Object.Name
			if ok, aliased := pySysModules(recv); ok {
				if aliased {
					bad = "sys.modules through an alias"
				}
				got["sys.modules"]++
				var k *facts.PyExpr
				if len(x.Args) > 0 {
					k = &x.Args[0]
				}
				names, named := keyNames(k)
				switch {
				case pyNamespaceWrites[m]:
					writes = append(writes, names...)
					unnamedWrite = unnamedWrite || !named
				case pyNamespaceReads[m]:
					reads = append(reads, names...)
					unnamedRead = unnamedRead || !named
				default:
					bad = "sys.modules." + m
				}
				for i := range x.Args {
					walk(&x.Args[i], x, false)
				}
				return
			}
			if recv.Kind == facts.PyRef {
				if _, ok := nsCalls[recv.Ref]; ok {
					switch {
					case pyNamespaceWrites[m] || m == "update" || m == "clear" || m == "popitem":
						nsUse(recv.Ref, true)
					case pyNamespaceReads[m] || m == "keys" || m == "items" || m == "values" || m == "copy":
						nsUse(recv.Ref, false)
					default:
						nsUse(recv.Ref, true)
					}
					placed[recv.Ref] = true
				}
			}
		}
		pyWalkArgs(x, walk, false)
	}
	// A module read from sys.modules and written: `m = sys.modules[k]`
	// (or `get`) then `m.name = v`, or `sys.modules[k].name = v`, writes
	// the module k.name names (the attribute an import of it reads).
	moduleOf := func(x *facts.PyExpr) ([]string, bool, bool) {
		if x == nil {
			return nil, false, false
		}
		if x.Kind == facts.PyIndex {
			if ok, _ := pySysModules(x.Object); ok {
				names, named := keyNames(x.Index)
				return names, named, true
			}
		}
		if x.Kind == facts.PyRef && x.Ref >= 1 && x.Ref <= len(fn.Calls) {
			c := &fn.Calls[x.Ref-1].Call
			if c.Object != nil && c.Object.Kind == facts.PyAttr && pyNamespaceReads[c.Object.Name] {
				if ok, _ := pySysModules(c.Object.Object); ok && len(c.Args) > 0 {
					names, named := keyNames(&c.Args[0])
					return names, named, true
				}
			}
		}
		return nil, false, false
	}
	read := map[string][]string{}
	readNamed := map[string]bool{}
	for _, bd := range fn.Bindings {
		if len(bd.Names) == 1 && bd.Pattern == nil {
			if names, named, ok := moduleOf(bd.Value); ok {
				read[bd.Names[0]], readNamed[bd.Names[0]] = names, named
			}
		}
	}
	for _, st := range fn.Stores {
		t := st.Target
		if t.Kind != facts.PyAttr || t.Object == nil {
			continue
		}
		names, named, ok := moduleOf(t.Object)
		if !ok && t.Object.Kind == facts.PyIdent {
			names, ok = read[t.Object.Name]
			named = readNamed[t.Object.Name]
		}
		if !ok {
			continue
		}
		for _, n := range names {
			writes = append(writes, n+"."+t.Name)
		}
		unnamedWrite = unnamedWrite || !named
	}
	pyRecordRoots(fn, func(x *facts.PyExpr, store bool) {
		if x == nil {
			return
		}
		if store {
			// The store target itself: its object is the namespace.
			if x.Kind == facts.PyIndex && x.Object != nil {
				walk(x.Object, x, true)
				walk(x.Index, x, false)
				return
			}
		}
		walk(x, nil, false)
	})
	// A namespace call whose result no read form places is handed on
	// (bound, passed, returned): a write the pass cannot follow.
	for ref := range nsCalls {
		if !placed[ref] {
			nsUse(ref, true)
		}
	}
	if got["exec"] > 0 {
		// exec/eval run code in the module's namespace (PYG-305) or in one
		// built for the call (PYG-306): either may rebind the module's
		// names through `global`; the code itself is EA-1.
		if exec305 {
			nsWrite = true
		}
	}
	for row, n := range map[string]int{"EPY-R1": got["sys.modules"], "EPY-R3": got["exec"], "EPY-R4": got["globals"] + got["vars"] + got["locals"]} {
		if n > 0 {
			r.p.b.Tag(row)
		}
	}
	if bad != "" {
		return refuse("%s", bad)
	}
	// Each occurrence has its marker: a count that differs is an
	// occurrence the walk did not place (a `for` over sys.modules, a
	// default of a nested definition, ...).
	for _, k := range []string{"sys.modules", "globals", "vars", "locals", "store", "exec"} {
		if got[k] != want[k] {
			return refuse("%d %s refusals, %d placed", want[k], k, got[k])
		}
	}
	if unnamedWrite {
		writes = append(writes, r.candidates(f, rec)...)
	}
	if unnamedRead {
		reads = append(reads, r.candidates(f, rec)...)
	}
	if c, ok := r.writeAffects(writes); ok {
		return refuse("sys.modules write of %q, a module the claims depend on", c)
	}
	if c, ok := r.readAffects(reads); ok {
		return refuse("sys.modules read of %q, a module holding a library object", c)
	}
	if nsWrite && r.namespaceAffects(f.path) {
		return refuse("a namespace write in a module the claims depend on")
	}
	if nsRead && len(r.bound[f.path]) > 0 {
		return refuse("a namespace read in a module binding a library object")
	}
	return reflectVerdict{why: fmt.Sprintf("%s record %d (%s)", f.path, rec, fn.Name)}
}

// pyWalkArgs walks the children of an expression.
func pyWalkArgs(x *facts.PyExpr, walk func(x, parent *facts.PyExpr, store bool), store bool) {
	walk(x.Object, x, false)
	walk(x.Index, x, false)
	for i := range x.Args {
		walk(&x.Args[i], x, false)
	}
}

// boundObject reports a module-level name of the file bound to a library
// object, or to a repository module that binds one.
func (r *pyRun) boundObject(f *pyFile, name string) bool {
	if len(r.bound[f.path][name]) > 0 {
		return true
	}
	if target, ok := r.modules[f.path][name]; ok && len(r.bound[target]) > 0 {
		return true
	}
	return false
}

// pyFileModule is the dotted path of a file's module relative to the
// nearest directory that is no package (a file name `x.py` gives `x`,
// `a/b/__init__.py` gives `b` at worst): only its last parts are used to
// match names (pyNameMatches matches at any depth).
func pyFileModule(file string) string {
	file = strings.TrimSuffix(file, ".py")
	file = strings.TrimSuffix(file, "/__init__")
	return strings.ReplaceAll(file, "/", ".")
}

// hookAffects classifies a meta-path finder or path hook the program
// installs (row EPY-R2): it may intercept any later import, so it refuses
// when a candidate name (a string literal of the installing record, its
// enclosing records and module body, and of the finder class's records)
// names the main module, a library's module, or a module the claims
// depend on, a package above one or a package below which one lies;
// otherwise the program's records name EA-1.
func (r *pyRun) hookAffects(h pyHook) (string, bool) {
	r.p.b.Tag("EPY-R2")
	names := r.candidates(h.f, h.rec)
	if h.cf != nil {
		out := map[string]bool{}
		for i := range h.cf.e.Funcs {
			if h.cf.inRecord(i, h.cls) {
				pyRecordRoots(&h.cf.e.Funcs[i], func(e *facts.PyExpr, _ bool) { pyStrings(e, out) })
			}
		}
		for n := range out {
			names = append(names, n)
		}
		sort.Strings(names)
	}
	return r.writeAffects(names)
}
