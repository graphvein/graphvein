package routes

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// The owners of field stores (rows RN-stores and RN-owners of
// docs/lang/go-routes.md; contract rows GR-F1-GR-F3). A store into a
// field of the same NAME of another struct type writes no router field of
// this one, so the audit of a field counts:
//
//   - every store whose owner type the payload does not prove, in a
//     package that can hold a value of the struct (storesOutside);
//   - every proven store whose type does not resolve, by the module's
//     syntax, to struct declarations that declare the field themselves (a
//     promoted field, an alias, a defined type of a non-struct
//     expression);
//   - the stores into the field's own struct type;
//   - the stores into another struct type with the same field names in the
//     same order: Go converts a pointer between types of identical
//     underlying type, so such a store may write this struct.
//
// Everything else is a store into a different variable.

// goStoreOwner is what a proven store owner resolves to.
type goStoreOwner struct {
	// key is the struct's key (structKey); empty for a type of a package
	// outside the repository, which is none of its structs.
	key      string
	resolved bool
}

// goStoreSite is where stores of one field name appear in one file.
type goStoreSite struct {
	file string
	// owner is the struct key of a proven owner, empty otherwise; reflect
	// marks a FieldByName lookup.
	owner   string
	reflect bool
	// selected are the other names selected on an owner of unstated type.
	selected []string
	// pointer is the field a store of the whole struct goes through.
	pointer string
	// shape is the field list of an unkeyed literal of an unnamed struct type.
	shape string
	n     int
}

// typeImport resolves the package name of a qualified type written in any
// Go file: the files of a package of a module in the repository, or
// outside for the standard library and the packages of other modules.
func (l *goLinker) typeImport(file, name string) (files []string, outside bool) {
	names, ok := l.typeImports[file]
	if !ok {
		names = map[string]goTypeImport{}
		// An outside package may be named otherwise than its path ends. The
		// file compiles, so a name no import here is known to bind is such a
		// package's, unless an import of the repository was not read.
		unnamed, unread := false, false
		for _, imp := range l.files[file].Imports {
			if golang.CheckImportPath(imp.Module) != nil {
				unread = true
				continue
			}
			t := goTypeImport{}
			pkg := ""
			inside := false
			for base, module := range l.modules {
				dir, ok := golang.ModuleImportDir(base, module, imp.Module)
				if !ok {
					continue
				}
				inside = true
				n, targets, refusal := golang.ImportPackage(file, dir, l.files)
				if refusal != "" || n == "" || t.files != nil {
					// Two modules hold the path (or none does): unread.
					t.files, pkg = nil, ""
					break
				}
				t.files, pkg = targets, n
			}
			// A replace may build the path from another directory of the
			// repository (T126 review 4, X6): the type is not read.
			for _, dir := range golang.ReplacedImportDirs(l.replaced, imp.Module) {
				if len(l.goPackage(dir).Files) > 0 {
					inside, t.files, pkg = true, nil, ""
				}
			}
			t.outside = !inside
			unnamed = unnamed || t.outside && !imp.ExplicitAlias
			unread = unread || inside && t.files == nil
			for alias := range imp.Bindings {
				if alias == "." || alias == "_" {
					continue
				}
				if !imp.ExplicitAlias && pkg != "" {
					alias = pkg
				}
				if _, twice := names[alias]; twice {
					t = goTypeImport{}
				}
				names[alias] = t
			}
		}
		names[""] = goTypeImport{outside: unnamed && !unread}
		if l.typeImports == nil {
			l.typeImports = map[string]map[string]goTypeImport{}
		}
		l.typeImports[file] = names
	}
	t, bound := names[name]
	if !bound {
		t = names[""]
	}
	return t.files, t.outside
}

type goTypeImport struct {
	files []string
	// outside marks a package of no module of the repository.
	outside bool
}

// storeType is the struct a named type T or pkg.T written in file
// declares in the repository, with its files.
func (l *goLinker) storeType(file, name string) (files []string, typ string, outside bool) {
	pkg, t, qualified := strings.Cut(name, ".")
	if !qualified {
		if strings.HasSuffix(file, "_test.go") && strings.HasSuffix(l.files[file].Package, "_test") {
			// An external test package declares its own types, which no
			// payload holds.
			return nil, "", false
		}
		return l.ownFiles(file), name, false
	}
	files, outside = l.typeImport(file, pkg)
	return files, t, outside
}

// structDecls are the declarations of struct typ in files; ok is false
// when the name is declared any other way (an alias, a defined type) or
// not at all.
func (l *goLinker) structDecls(files []string, typ string) (out []goStructDecl, ok bool) {
	for _, p := range files {
		g := l.files[p].Go
		if g == nil {
			continue
		}
		for i := range g.Types {
			if g.Types[i].Name == typ {
				return nil, false
			}
		}
		for i := range g.Structs {
			if g.Structs[i].Name == typ {
				out = append(out, goStructDecl{file: p, s: &g.Structs[i]})
			}
		}
	}
	return out, len(out) > 0
}

type goStructDecl struct {
	file string
	s    *facts.GoStruct
}

// structFieldOf is the field a declaration declares under name itself: a
// named field, or an embedded one by its type's name.
func structFieldOf(s *facts.GoStruct, name string) *facts.GoField {
	for i := range s.Fields {
		f := &s.Fields[i]
		if hasName(f.Names, name) >= 0 || f.Embedded && goEmbeddedName(&f.Type) == name {
			return f
		}
	}
	return nil
}

// goEmbeddedName is the field name of an embedded type T, *T, pkg.T or
// T[...].
func goEmbeddedName(t *facts.GoExpr) string {
	for t != nil && t.Kind == facts.GoPointer {
		t = t.Object
	}
	if t == nil || t.Kind != facts.GoIdentifier && t.Kind != facts.GoSelector {
		return ""
	}
	return t.Name
}

// storeOwner resolves a proven owner (T, pkg.T, or a path of fields and
// elements below one, T#a.[].b) of a store into field name.
func (l *goLinker) storeOwner(file, owner, name string) goStoreOwner {
	base, below, _ := strings.Cut(owner, "#")
	var steps []string
	if below != "" {
		steps = strings.Split(below, ".")
	}
	cur := goNamedExpr(base)
	for _, step := range steps {
		next, nextFile, outside, ok := l.typeStep(file, cur, step)
		if outside {
			return goStoreOwner{resolved: true}
		}
		if !ok {
			return goStoreOwner{}
		}
		cur, file = next, nextFile
	}
	if name == facts.GoWholeStore && l.basicType(file, cur) {
		return goStoreOwner{resolved: true}
	}
	text := goTypeText(cur)
	if text == "" {
		return goStoreOwner{}
	}
	files, typ, outside := l.storeType(file, text)
	if outside {
		// A package outside the repository names no type of it.
		return goStoreOwner{resolved: true}
	}
	decls, ok := l.structDecls(files, typ)
	if !ok {
		// A store into a whole value of a defined type that is no struct.
		return goStoreOwner{resolved: name == facts.GoWholeStore && l.noStruct(files, typ)}
	}
	for _, d := range decls {
		if name != facts.GoWholeStore && structFieldOf(d.s, name) == nil {
			return goStoreOwner{}
		}
	}
	return goStoreOwner{key: path.Dir(files[0]) + "#" + typ, resolved: true}
}

// basicType reports a type expression written in file, or a pointer to
// one, that is a slice, array, map, function, interface, channel or
// predeclared type.
func (l *goLinker) basicType(file string, t *facts.GoExpr) bool {
	for t != nil && t.Kind == facts.GoPointer {
		t = t.Object
	}
	if t == nil {
		return false
	}
	switch t.Kind {
	case facts.GoSlice, facts.GoArray, facts.GoMap, facts.GoFuncType, facts.GoInterface, facts.GoChan:
		return true
	case facts.GoIdentifier:
		return goBasicTypes[t.Name] && !l.declaresType(l.ownFiles(file), t.Name)
	}
	return false
}

// goBasicTypes are the predeclared types that are no struct.
var goBasicTypes = map[string]bool{
	"bool": true, "string": true, "byte": true, "rune": true, "uintptr": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true, "error": true, "any": true,
}

// noStruct reports that every declaration of typ in files is a defined type
// written as a slice, array, map, function, interface, channel or basic
// type.
func (l *goLinker) noStruct(files []string, typ string) bool {
	found := false
	for _, p := range files {
		g := l.files[p].Go
		if g == nil {
			continue
		}
		for i := range g.Types {
			if t := &g.Types[i]; t.Name == typ {
				if t.Alias || !l.basicType(p, &t.Type) {
					return false
				}
				found = true
			}
		}
	}
	return found
}

// goNamedExpr is the type expression of T or pkg.T.
func goNamedExpr(name string) *facts.GoExpr {
	if pkg, t, ok := strings.Cut(name, "."); ok {
		return &facts.GoExpr{Kind: facts.GoSelector, Object: &facts.GoExpr{Kind: facts.GoIdentifier, Name: pkg}, Name: t}
	}
	return &facts.GoExpr{Kind: facts.GoIdentifier, Name: name}
}

// goElementType is the element type of a slice, array or map type.
func goElementType(t *facts.GoExpr) *facts.GoExpr {
	switch t.Kind {
	case facts.GoSlice, facts.GoArray:
		return t.Object
	case facts.GoMap:
		return t.Right
	}
	return nil
}

// typeStep is the type of a field or element of a type t written in file,
// by its declarations in the repository, which must agree. outside reports
// a type of a package outside it, whose fields and elements are outside
// too.
func (l *goLinker) typeStep(file string, t *facts.GoExpr, step string) (next *facts.GoExpr, nextFile string, outside, ok bool) {
	for t != nil && t.Kind == facts.GoPointer {
		t = t.Object
	}
	if t == nil {
		return nil, "", false, false
	}
	if e := goElementType(t); e != nil {
		return e, file, false, step == facts.GoElementStep
	}
	text := goTypeText(t)
	if text == "" {
		return nil, "", false, false
	}
	files, typ, outside := l.storeType(file, text)
	if outside {
		return nil, "", true, true
	}
	take := func(e *facts.GoExpr, params []string, in string) bool {
		if e == nil || goMentions(e, params) || next != nil && (goExprKey(next) != goExprKey(e) || l.typeScope(nextFile, e) != l.typeScope(in, e)) {
			return false
		}
		next, nextFile = e, in
		return true
	}
	if step == facts.GoElementStep {
		for _, p := range files {
			g := l.files[p].Go
			if g == nil {
				continue
			}
			for i := range g.Structs {
				if g.Structs[i].Name == typ {
					return nil, "", false, false
				}
			}
			for i := range g.Types {
				if n := &g.Types[i]; n.Name == typ && (n.Alias || !take(goElementType(&n.Type), n.TypeParams, p)) {
					return nil, "", false, false
				}
			}
		}
		return next, nextFile, false, next != nil
	}
	decls, known := l.structDecls(files, typ)
	if !known {
		return nil, "", false, false
	}
	for _, d := range decls {
		f := structFieldOf(d.s, step)
		if f == nil || !take(&f.Type, d.s.TypeParams, d.file) {
			return nil, "", false, false
		}
	}
	return next, nextFile, false, true
}

// typeScope names what a type's package name means in file, so that two
// declarations in different files are compared by package.
func (l *goLinker) typeScope(file string, t *facts.GoExpr) string {
	text := goTypeText(t)
	pkg, _, qualified := strings.Cut(text, ".")
	if !qualified {
		return path.Dir(file)
	}
	files, outside := l.typeImport(file, pkg)
	if len(files) > 0 {
		return path.Dir(files[0])
	}
	if outside {
		return "outside"
	}
	return file
}

// goMentions reports a type expression naming one of names.
func goMentions(t *facts.GoExpr, names []string) bool {
	if t == nil || len(names) == 0 {
		return false
	}
	if t.Kind == facts.GoIdentifier && hasName(names, t.Name) >= 0 {
		return true
	}
	if goMentions(t.Object, names) || goMentions(t.Left, names) || goMentions(t.Right, names) {
		return true
	}
	for i := range t.Args {
		if goMentions(&t.Args[i], names) {
			return true
		}
	}
	return false
}

// goTypeText is T or pkg.T of a type expression T, *T, pkg.T or *pkg.T;
// empty for every other form.
func goTypeText(t *facts.GoExpr) string {
	for t != nil && t.Kind == facts.GoPointer {
		t = t.Object
	}
	switch {
	case t == nil:
	case t.Kind == facts.GoIdentifier:
		return t.Name
	case t.Kind == facts.GoSelector && t.Object != nil && t.Object.Kind == facts.GoIdentifier:
		return t.Object.Name + "." + t.Name
	}
	return ""
}

// storeElsewhere records a kept write in file at of field name whose stated type t
// (written in file) is a qualified type of a package outside the
// repository or of another module in it: a store into that type, no store of
// unproven owner. An unqualified type may be one a function declares, so it
// proves nothing here.
func (l *goLinker) storeElsewhere(at, file string, t *facts.GoExpr, name string) bool {
	text := goTypeText(t)
	if !strings.Contains(text, ".") {
		return false
	}
	o := l.storeOwner(file, text, name)
	if !o.resolved {
		return false
	}
	if o.key != "" {
		if l.keptStores == nil {
			l.keptStores = map[string][]goStoreSite{}
		}
		l.keptStores[name] = append(l.keptStores[name], goStoreSite{file: at, owner: o.key, n: 1})
	}
	return true
}

// storesOutside counts the store-position uses of the struct field key
// (structField's key of field name) that no kept write holds (rows
// RN-stores and RN-owners, T126 review 2, V1), for a read in file from. A
// field GR-F1 or GR-F2 reads, and every field on an owner's path, must
// have none: a tuple assignment, an op-assignment, &x.f, a write in a file
// the route gate does not keep or a FieldByName lookup may give the field
// another router. Not counted are:
//
//   - a store into a proven other struct (goStoreOwner);
//   - a store whose owner's type has a field or method the struct has not
//     (lacksName);
//   - a store of unproven owner in a package that reaches no package in
//     which a type of the struct's kin is written, or that no package
//     links with the struct's (reachesKin);
//   - an unkeyed literal of an unnamed struct type whose field names, in
//     order, are not the struct's (T150);
//   - a store in a _test.go file, for a read outside one: go build leaves
//     the file out of the program.
//
// fieldIndex has run.
func (l *goLinker) storesOutside(from, key, name string) int {
	key = strings.TrimSuffix(key, "."+name)
	sites, ok := l.storeSites[name]
	if !ok {
		sites = append(sites, l.keptStores[name]...)
		for _, file := range facts.Paths(l.files) {
			g := l.files[file].Go
			if g == nil {
				continue
			}
			// A store into a whole struct stores into the field too.
			open, owners := g.Names["."+name].Stores+g.Names["."+facts.GoWholeStore].Stores, g.StoreOwners
			if g.Routes != nil {
				open, owners = g.Routes.Unkept["=."+name]+g.Routes.Unkept["=."+facts.GoWholeStore], g.Routes.StoreOwners
			}
			for owner, fields := range owners {
				stored := name
				if hasName(fields, name) < 0 {
					stored = facts.GoWholeStore
				}
				if hasName(fields, stored) < 0 {
					continue
				}
				if owner == facts.GoReflectOwner {
					sites = append(sites, goStoreSite{file: file, reflect: true, n: 1})
					continue
				}
				if names, ok := strings.CutPrefix(owner, facts.GoSelectedOwner); ok {
					sites = append(sites, goStoreSite{file: file, selected: strings.Split(names, ","), n: 1})
					continue
				}
				if shape, ok := strings.CutPrefix(owner, facts.GoShapeOwner); ok {
					sites = append(sites, goStoreSite{file: file, shape: shape, n: 1})
					continue
				}
				if f, ok := strings.CutPrefix(owner, facts.GoPointerOwner); ok {
					f, from, _ := strings.Cut(f, "@")
					if _, _, outside := l.storeType(file, from); from != "" && outside {
						// A field of an outside type, its type arguments
						// may be inferred: any type the file can write.
						open++
						continue
					}
					sites = append(sites, goStoreSite{file: file, pointer: f, n: 1})
					continue
				}
				switch o := l.storeOwner(file, owner, stored); {
				case !o.resolved:
					// A type path that is not read still ends in the field
					// *y.f names.
					if _, path, ok := strings.Cut(owner, "#"); ok && stored == facts.GoWholeStore {
						if f := path[strings.LastIndex(path, ".")+1:]; f != facts.GoElementStep {
							sites = append(sites, goStoreSite{file: file, pointer: f, n: 1})
							continue
						}
					}
					open++
				case o.key != "":
					sites = append(sites, goStoreSite{file: file, owner: o.key, n: 1})
				}
			}
			if open > 0 {
				sites = append(sites, goStoreSite{file: file, n: open})
			}
		}
		if l.storeSites == nil {
			l.storeSites = map[string][]goStoreSite{}
		}
		l.storeSites[name] = sites
	}
	dir, _, _ := strings.Cut(key, "#")
	n := 0
	for _, s := range sites {
		switch {
		case goTestFile(s.file) && !goTestFile(from):
		case s.reflect:
			n += s.n
		case s.owner != "":
			if s.owner == key || l.sameFields(s.owner, key) {
				n += s.n
			}
		case s.shape != "":
			// Go lets such a value become a named struct only when both have
			// the same underlying type, whatever embeds the struct.
			if lists := l.fieldLists(key); (len(lists) == 0 || lists[s.shape]) && l.reachesKin(s.file, key) {
				n += s.n
			}
		case s.pointer != "":
			if (s.pointer == "?" || l.pointsTo(s.pointer, key)) && l.meets(s.file, dir) {
				n += s.n
			}
		case l.reachesKin(s.file, key) && !l.lacksName(key, s.selected):
			n += s.n
		}
	}
	return n
}

// pointsTo reports that a field named field of some struct type of the
// repository has the struct key as its type or behind a pointer (or a type
// its values convert to, kinTypes), or a type this cannot tell, that no
// struct type of the repository has such a field, or that a file gives a
// type of another module such a type argument (T126 review 4, X4): a store
// to *y.field may then write the struct.
func (l *goLinker) pointsTo(field, key string) bool {
	id := field + " " + key
	if v, ok := l.pointed[id]; ok {
		return v
	}
	kin := l.kinTypes(key)
	bare := map[string]bool{}
	for k := range kin {
		_, name, _ := strings.Cut(k, "#")
		bare[name] = true
	}
	found, declared := false, false
	for file, f := range l.files {
		if f.Go == nil {
			continue
		}
		for _, x := range f.Go.InnerFields {
			name, t, _ := strings.Cut(x, " ")
			declared = declared || name == field
			found = found || name == field && (t == "?" || l.namesKin(file, t, kin, bare))
		}
		for _, x := range f.Go.OutsideArgs {
			// Any field of an outside type may have its type argument's type.
			t, arg, _ := strings.Cut(x, " ")
			_, _, outside := l.storeType(file, t)
			found = found || outside && (arg == "?" || l.namesKin(file, arg, kin, bare))
		}
		for i := range f.Go.Structs {
			s := &f.Go.Structs[i]
			d := structFieldOf(s, field)
			if d == nil {
				continue
			}
			declared = true
			e := &d.Type
			for e != nil && e.Kind == facts.GoPointer {
				e = e.Object
			}
			found = found || goMentions(e, s.TypeParams) || l.namesKinArg(file, e, kin, bare) || e == nil || e.Kind == facts.GoUnknown || e.Kind == facts.GoStructType
		}
	}
	if l.pointed == nil {
		l.pointed = map[string]bool{}
	}
	// A field no struct type of the repository declares is an outside type's.
	l.pointed[id] = found || !declared
	return l.pointed[id]
}

// lacksName reports that a value the names are selected on is no struct key
// (T126 review 3, W1 and W2): one of names is neither a field nor a method
// of the struct, of a type a value of it converts to or is an alias of
// (kinTypes), and no struct type of the repository embeds one of those, so
// the name is no promoted one of a wrapper either. A struct with an
// embedded field may have a promoted name itself and lacks none.
func (l *goLinker) lacksName(key string, names []string) bool {
	if len(names) == 0 {
		return false
	}
	has, ok := l.structNames[key]
	if !ok {
		has = l.namesOf(key)
		if l.structNames == nil {
			l.structNames = map[string]map[string]bool{}
		}
		l.structNames[key] = has
	}
	if has == nil {
		return false
	}
	for _, name := range names {
		if !has[name] {
			return true
		}
	}
	return false
}

// namesOf are the field and method names lacksName compares with; nil when
// they do not decide.
func (l *goLinker) namesOf(key string) map[string]bool {
	dir, typ, _ := strings.Cut(key, "#")
	decls, known := l.structDecls(l.goPackage(dir).Files, typ)
	if !known {
		return nil
	}
	has := map[string]bool{}
	for _, d := range decls {
		for i := range d.s.Fields {
			if d.s.Fields[i].Embedded {
				return nil
			}
			for _, f := range d.s.Fields[i].Names {
				has[f] = true
			}
		}
	}
	kin := l.kinTypes(key)
	bare := map[string]bool{}
	for k := range kin {
		_, name, _ := strings.Cut(k, "#")
		bare[name] = true
	}
	for file, f := range l.files {
		if f.Go == nil {
			continue
		}
		for _, e := range f.Go.Embeds {
			if l.namesKin(file, e, kin, bare) {
				return nil
			}
		}
		for _, n := range f.Nodes {
			if n.Kind != "method" {
				continue
			}
			if t, m, ok := strings.Cut(n.QualifiedName, "."); ok && kin[path.Dir(file)+"#"+t] {
				has[m] = true
			}
		}
	}
	return has
}

// namesKin reports a type T or pkg.T written in file that is one of kin.
// One whose package is not read is, when its bare name is.
func (l *goLinker) namesKin(file, text string, kin, bare map[string]bool) bool {
	files, t, outside := l.storeType(file, text)
	if outside {
		return false
	}
	if len(files) > 0 && l.declaresType(files, t) {
		return kin[path.Dir(files[0])+"#"+t]
	}
	return bare[t] || bare[text]
}

// declaresType reports a package-level type typ in files.
func (l *goLinker) declaresType(files []string, typ string) bool {
	for _, p := range files {
		g := l.files[p].Go
		if g == nil {
			continue
		}
		for i := range g.Types {
			if g.Types[i].Name == typ {
				return true
			}
		}
		for i := range g.Structs {
			if g.Structs[i].Name == typ {
				return true
			}
		}
	}
	return false
}

// kinTypes are the types whose values may be the struct key's: the struct,
// the struct types with the same field names (sameFields: a pointer
// converts between them), and every alias of and type defined by one of
// them, in any package.
func (l *goLinker) kinTypes(key string) map[string]bool {
	if kin, ok := l.kin[key]; ok {
		return kin
	}
	kin := map[string]bool{key: true}
	for file, f := range l.files {
		if f.Go == nil {
			continue
		}
		for i := range f.Go.Structs {
			if k := path.Dir(file) + "#" + f.Go.Structs[i].Name; !kin[k] && l.sameFields(k, key) {
				kin[k] = true
			}
		}
	}
	for grown := true; grown; {
		grown = false
		bare := map[string]bool{}
		for k := range kin {
			_, name, _ := strings.Cut(k, "#")
			bare[name] = true
		}
		for file, f := range l.files {
			if f.Go == nil {
				continue
			}
			for i := range f.Go.Types {
				t := &f.Go.Types[i]
				k := path.Dir(file) + "#" + t.Name
				if kin[k] {
					continue
				}
				e := &t.Type
				for e != nil && e.Kind == facts.GoPointer {
					e = e.Object
				}
				if l.namesKinArg(file, e, kin, bare) || e != nil && e.Kind == facts.GoStructType {
					kin[k], grown = true, true
				}
			}
		}
	}
	if l.kin == nil {
		l.kin = map[string]map[string]bool{}
	}
	l.kin[key] = kin
	return kin
}

func goTestFile(file string) bool { return strings.HasSuffix(file, "_test.go") }

// untypedStore reports a kept write of field name of unproven owner that
// may write the struct field key for a read in file from (storesOutside's
// rules).
func (l *goLinker) untypedStore(from, key, name string) bool {
	key = strings.TrimSuffix(key, "."+name)
	for file := range l.untypedWrites[name] {
		if (!goTestFile(file) || goTestFile(from)) && l.reachesKin(file, key) {
			return true
		}
	}
	return false
}

// kinDirs are the directories in which a type whose values may be the struct
// key's is written: those of kinTypes, and those of the local and anonymous
// struct types with the struct's field names in the same order.
func (l *goLinker) kinDirs(key string) map[string]bool {
	if dirs, ok := l.kinAt[key]; ok {
		return dirs
	}
	dirs := map[string]bool{}
	for k := range l.kinTypes(key) {
		dir, _, _ := strings.Cut(k, "#")
		dirs[dir] = true
	}
	shapes := l.fieldLists(key)
	for file, f := range l.files {
		if f.Go == nil {
			continue
		}
		for _, x := range f.Go.InnerStructs {
			if shapes[x] {
				dirs[path.Dir(file)] = true
			}
		}
	}
	if l.kinAt == nil {
		l.kinAt = map[string]map[string]bool{}
	}
	l.kinAt[key] = dirs
	return dirs
}

// reachesKin reports that an expression in file may have a type whose values
// may be the struct key's (T126 review 4, X1): a static type is written in
// the expression's own package or in one it reaches. Generic code is the
// exception, its types are written where it is used (meets).
//
// The value also has to be the struct's own: some package reaches both.
func (l *goLinker) reachesKin(file, key string) bool {
	dir, _, _ := strings.Cut(key, "#")
	if l.reaches(file, dir) {
		return true
	}
	for kin := range l.kinDirs(key) {
		if l.reaches(file, kin) {
			return l.meets(file, dir)
		}
	}
	return false
}

// reaches reports that the package of file is in directory to or imports
// it through packages of the repository's modules, by the imports of every
// Go file of each directory (whatever its build constraints). An imported
// package is built without its _test.go files, so only a _test.go file's
// own directory adds theirs. A file no go.mod governs reaches everything.
func (l *goLinker) reaches(file, to string) bool {
	if l.dirImports == nil {
		l.dirImports = map[string]map[string]bool{}
		l.dirReach = map[string]map[string]bool{}
		for file, f := range l.files {
			if f.Go == nil {
				continue
			}
			dir := goBuildDir(file)
			if l.dirImports[dir] == nil {
				l.dirImports[dir] = map[string]bool{}
			}
			if _, module := golang.ModuleAt(file, l.modules); module == "" || golang.CheckImportPath(module) != nil {
				l.dirImports[dir]["*"] = true
			}
			for _, imp := range f.Imports {
				for base, module := range l.modules {
					if d, ok := golang.ModuleImportDir(base, module, imp.Module); ok {
						l.dirImports[dir][d] = true
					}
				}
				for _, d := range golang.ReplacedImportDirs(l.replaced, imp.Module) {
					l.dirImports[dir][d] = true
				}
			}
		}
	}
	seen := l.reachOf(goBuildDir(file))
	return seen[to] || seen["*"]
}

// reachOf is the set of directories a key of dirImports reaches.
func (l *goLinker) reachOf(from string) map[string]bool {
	seen, ok := l.dirReach[from]
	if !ok {
		own := strings.TrimSuffix(from, " test")
		seen = map[string]bool{from: true, own: true}
		for queue := []string{from, own}; len(queue) > 0; {
			d := queue[0]
			queue = queue[1:]
			for next := range l.dirImports[d] {
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
		l.dirReach[from] = seen
	}
	return seen
}

// meets reports that some package reaches both the package of file and
// directory to: only such a package can call a generic function of file with
// a type of to, or use a generic type of file with one. The _test.go files
// count as packages only for a file that is one.
func (l *goLinker) meets(file, to string) bool {
	if l.reaches(file, to) {
		return true
	}
	from := path.Dir(file)
	id := goBuildDir(file) + " " + to
	if v, ok := l.met[id]; ok {
		return v
	}
	if l.met == nil {
		l.met = map[string]bool{}
	}
	for d := range l.dirImports {
		if strings.HasSuffix(d, " test") && !goTestFile(file) {
			continue
		}
		if seen := l.reachOf(d); seen["*"] || seen[from] && seen[to] {
			l.met[id] = true
			return true
		}
	}
	l.met[id] = false
	return false
}

// goBuildDir is a Go file's key in dirImports: its directory, with a mark
// for the _test.go files.
func goBuildDir(file string) string {
	if goTestFile(file) {
		return path.Dir(file) + " test"
	}
	return path.Dir(file)
}

// sameFields reports two struct types some declarations of which have the
// same field names in the same order (a necessary condition of identical
// underlying types).
func (l *goLinker) sameFields(a, b string) bool {
	id := a + " " + b
	if v, ok := l.same[id]; ok {
		return v
	}
	if l.same == nil {
		l.same = map[string]bool{}
	}
	x, same := l.fieldLists(a), false
	for k := range l.fieldLists(b) {
		same = same || x[k]
	}
	l.same[id] = same
	return same
}

// fieldLists are the field names in order, space-separated, of each
// declaration of the struct key.
func (l *goLinker) fieldLists(key string) map[string]bool {
	dir, typ, _ := strings.Cut(key, "#")
	out := map[string]bool{}
	decls, _ := l.structDecls(l.goPackage(dir).Files, typ)
	for _, d := range decls {
		var fields []string
		for i := range d.s.Fields {
			if f := &d.s.Fields[i]; f.Embedded {
				fields = append(fields, goEmbeddedName(&f.Type))
			} else {
				fields = append(fields, f.Names...)
			}
		}
		out[strings.Join(fields, " ")] = true
	}
	return out
}

// namesKinArg reports a type expression, or one behind its pointers, that is
// one of kin or an instantiated type with a type argument that mentions one:
// a value of it may hold a pointer to the struct.
func (l *goLinker) namesKinArg(file string, t *facts.GoExpr, kin, bare map[string]bool) bool {
	for t != nil && t.Kind == facts.GoPointer {
		t = t.Object
	}
	if t == nil {
		return false
	}
	if text := goTypeText(t); text != "" {
		return l.namesKin(file, text, kin, bare)
	}
	if t.Kind != facts.GoIndex {
		return false
	}
	if l.namesKinArg(file, t.Object, kin, bare) {
		return true
	}
	for i := range t.Args {
		if l.mentionsKin(file, &t.Args[i], kin, bare) {
			return true
		}
	}
	return false
}

// mentionsKin reports a type expression that names one of kin anywhere.
func (l *goLinker) mentionsKin(file string, t *facts.GoExpr, kin, bare map[string]bool) bool {
	if t == nil {
		return false
	}
	if t.Kind == facts.GoUnknown || t.Kind == facts.GoStructType {
		return true
	}
	if text := goTypeText(t); text != "" {
		return l.namesKin(file, text, kin, bare)
	}
	if l.mentionsKin(file, t.Object, kin, bare) || l.mentionsKin(file, t.Left, kin, bare) || l.mentionsKin(file, t.Right, kin, bare) {
		return true
	}
	for i := range t.Args {
		if l.mentionsKin(file, &t.Args[i], kin, bare) {
			return true
		}
	}
	return false
}
