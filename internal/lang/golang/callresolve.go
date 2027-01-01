package golang

import (
	"go/ast"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file decides which declared function or method a call reaches: rows
// GS-T1 to GS-T6 (the declared type of a value) and GS-C1 to GS-C4 (the
// call) of docs/lang/go-structure.md, from the syntax callsyntax.go kept.
// docs/lang/go-calls-audit.md lists every other meaning of the same text.
//
// Every step has one way out: a name, type or member that is not decided
// gives the zero value, and a call that starts from it claims nothing.

// callNode is one node of a file's payload; parts are numbers of nodes.
type callNode struct {
	kind  byte
	name  string
	parts []int
}

// callFile is one file as its calls and declarations are read.
type callFile struct {
	path  string
	nodes []callNode
	// values holds each node's meaning once it is known; state says whether
	// it is (a node being read again depends on itself: not decided).
	values []callValue
	state  []byte
	// own is the package the file belongs to. tests is the package whose
	// _test.go declarations the file sees: its own for a test file, the
	// tested one for an external test file, nil otherwise.
	own, tests *callPackage
	// imports are the names of the file's decided imports, nil for a
	// package outside the module.
	imports map[string]*callPackage
	// unnamed are the paths of the imports whose name is not known.
	unnamed []string
	// dots counts the file's dot imports, dot is the last decided one.
	dots int
	dot  *callPackage
}

// callDecl is one package-level declaration or method.
type callDecl struct {
	kind byte
	name string
	file *callFile
	node int
	test bool
}

// callPackage is the set of declarations one package name stands for.
type callPackage struct {
	names map[string][]*callDecl
	// methods are the methods by receiver type and name, those declared
	// with an alias as receiver under the type it denotes.
	methods map[string]map[string][]*callDecl
	// unread are method names on a receiver that is not decided.
	unread map[string]bool
	// partial: a file of the directory was not read at all.
	partial bool
	// types are the package's types that some call has named.
	types map[*callDecl]*callNamed
}

// callNamed is a declared type.
type callNamed struct {
	pkg  *callPackage
	decl *callDecl
}

// callType is a declared type, or a written one (file and node), behind a
// number of pointers. The zero value is a type that is not decided.
type callType struct {
	named *callNamed
	file  *callFile
	node  int
	stars int
}

func (t callType) known() bool { return t.named != nil || t.node != 0 }

// What an expression is.
const (
	isUnknown = iota
	isType
	isValue
	isFunction // a declared function or method, or a method of an interface
)

type callValue struct {
	mode byte
	typ  callType
	// decl is the declaration of a function or method; nil for a method of
	// an interface. file and node are its results.
	decl *callDecl
	file *callFile
	node int
}

// callResolver reads the calls of one link run.
type callResolver struct {
	links    *callLinker
	modules  map[string]string
	copies   *ModuleCopies
	unread   map[string]bool // directories with a Go file that was not read
	packages map[string]GoPackage
	files    map[string]*callFile
	built    map[string]*callPackage
	// identities are the functions and methods of a file by name.
	identities map[string]map[string]string
	depth      int
}

func newCallResolver(files map[string]facts.Facts, modules map[string]string, found Repository) *callResolver {
	unread := slices.Clone(found.Unread)
	r := &callResolver{links: &callLinker{files: files, pairs: map[[2]string]buildPair{}}, modules: modules, copies: NewModuleCopies(files, found.Sources, found.Vendor, modules), unread: map[string]bool{}, packages: map[string]GoPackage{}, files: map[string]*callFile{}, built: map[string]*callPackage{}, identities: map[string]map[string]string{}}
	// A file without a payload may declare anything (row P14): one that was
	// too large, was not parsed in time, or that go/parser rejects.
	for p, f := range files {
		if f.Go == nil || f.Go.Calls == nil {
			unread = append(unread, p)
		}
	}
	for _, p := range unread {
		if name := path.Base(p); strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".") {
			r.unread[path.Dir(p)] = true
		}
	}
	return r
}

func (r *callResolver) packageOf(dir string) GoPackage {
	pkg, ok := r.packages[dir]
	if !ok {
		pkg = Package(dir, r.links.files)
		r.packages[dir] = pkg
	}
	return pkg
}

// build reads the declarations of the files as one package; key names it.
func (r *callResolver) build(key, dir string, files, tests []string) *callPackage {
	if p := r.built[key]; p != nil {
		return p
	}
	p := &callPackage{names: map[string][]*callDecl{}, methods: map[string]map[string][]*callDecl{}, unread: map[string]bool{}, types: map[*callDecl]*callNamed{}, partial: r.unread[dir]}
	r.built[key] = p
	var methods []*callDecl
	read := func(paths []string, test bool) {
		for _, file := range paths {
			g := r.links.files[file].Go
			if g == nil || g.Calls == nil {
				p.partial = true
				continue
			}
			f := r.file(file)
			for line := range strings.SplitSeq(g.Calls.Decls, "\n") {
				if line == "" {
					continue
				}
				name, node, _ := strings.Cut(line[1:], " ")
				number, _ := strconv.Atoi(node)
				if number < 0 || number >= len(f.nodes) {
					number = 0
				}
				d := &callDecl{kind: line[0], name: name, file: f, node: number, test: test}
				if d.kind == declMethod {
					methods = append(methods, d)
				} else {
					p.names[name] = append(p.names[name], d)
				}
			}
		}
	}
	read(files, false)
	read(tests, true)
	for _, d := range methods {
		receiver, name, _ := strings.Cut(d.name, ".")
		if t := p.names[receiver]; slices.ContainsFunc(t, func(d *callDecl) bool { return d.kind == declAlias }) {
			receiver = ""
			if len(t) == 1 {
				receiver = p.denoted(t[0], 0)
			}
		}
		if receiver == "" || receiver == "?" {
			p.unread[name] = true
			continue
		}
		if p.methods[receiver] == nil {
			p.methods[receiver] = map[string][]*callDecl{}
		}
		p.methods[receiver][name] = append(p.methods[receiver][name], d)
	}
	return p
}

// denoted follows an alias used as a receiver to the package's type it
// denotes: = T, = *T, = T[...] and aliases of those.
func (p *callPackage) denoted(d *callDecl, depth int) string {
	for n := d.node; n != 0; {
		node := d.file.nodes[n]
		switch node.kind {
		case nodeStar, nodeIndex:
			n = node.parts[0]
			continue
		case nodeName:
			if to := p.names[node.name]; len(to) == 1 && depth < 16 {
				if to[0].kind == declAlias {
					return p.denoted(to[0], depth+1)
				}
				return node.name
			}
		}
		break
	}
	return ""
}

// file reads a file's nodes, its package and its imports.
func (r *callResolver) file(name string) *callFile {
	if f := r.files[name]; f != nil {
		return f
	}
	f := &callFile{path: name, imports: map[string]*callPackage{}}
	r.files[name] = f
	if g := r.links.files[name].Go; g != nil && g.Calls != nil {
		f.nodes = parseCallNodes(g.Calls.Nodes)
		f.values, f.state = make([]callValue, len(f.nodes)), make([]byte, len(f.nodes))
	}
	return f
}

// callParts is the number of parts each node kind has at least.
var callParts = map[byte]int{nodeName: 0, nodeSelect: 1, nodeCall: 2, nodeIndex: 1, nodeRange: 2, nodeReceive: 1, nodeMade: 1, nodeStar: 1, nodeAddress: 1, nodeValue: 1, nodeHeld: 1, nodeList: 1, nodeMap: 2, nodeChan: 1, nodeFunc: 0, nodeStruct: 0, nodeIface: 0, nodeField: 1, nodeEmbed: 1}

// parseCallNodes reads the payload's lines; node 0 is the unread one. A
// damaged payload gives no node: nothing of the file is read.
func parseCallNodes(text string) []callNode {
	out := make([]callNode, 1, 2+strings.Count(text, "\n"))
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			continue
		}
		name, rest, _ := strings.Cut(line[1:], " ")
		n := callNode{kind: line[0], name: name}
		if rest != "" {
			n.parts = make([]int, 0, 1+strings.Count(rest, " "))
			for w := range strings.SplitSeq(rest, " ") {
				part, err := strconv.Atoi(w)
				if err != nil || part < 0 || part >= len(out) && !(len(n.parts) == 1 && (n.kind == nodeCall || n.kind == nodeRange)) {
					return out[:1]
				}
				n.parts = append(n.parts, part)
			}
		}
		if least, ok := callParts[n.kind]; !ok || len(n.parts) < least {
			return out[:1]
		}
		out = append(out, n)
	}
	return out
}

// open prepares a file whose calls or declarations are read: the package it
// belongs to and what its imports name.
func (r *callResolver) open(name string) *callFile {
	f := r.file(name)
	if f.own != nil {
		return f
	}
	dir := path.Dir(name)
	pkg := r.packageOf(dir)
	own := OwnPackageFiles(name, pkg, r.links.files)
	switch {
	case pkg.Refusal != "":
		// No build decides the directory: the files with the caller's
		// package clause are read as one package, as OwnPackageFiles does.
		clause := r.links.files[name].Package
		var files, tests []string
		for _, p := range dirGoFiles(dir, r.links.files) {
			if r.links.files[p].Package != clause {
				continue
			}
			if strings.HasSuffix(p, "_test.go") {
				tests = append(tests, p)
			} else {
				files = append(files, p)
			}
		}
		f.own = r.build(dir+" "+clause, dir, files, tests)
		if strings.HasSuffix(name, "_test.go") {
			f.tests = f.own
		}
	case len(own) == 1 && own[0] == name && !hasWord(pkg.Files, name) && !hasWord(pkg.Tests, name) && !hasWord(pkg.XTests, name):
		f.own = r.build(name, name, own, nil)
	case hasWord(pkg.XTests, name):
		f.own = r.build(dir+" _test", dir, pkg.XTests, nil)
		f.tests = r.build(dir, dir, pkg.Files, pkg.Tests)
	default:
		f.own = r.build(dir, dir, pkg.Files, pkg.Tests)
		if hasWord(pkg.Tests, name) {
			f.tests = f.own
		}
	}
	base, module := ModuleAt(name, r.modules)
	for _, imp := range r.links.files[name].Imports {
		alias := ""
		if imp.ExplicitAlias {
			for a := range imp.Bindings {
				alias = a
			}
		}
		var to *callPackage
		if CheckImportPath(imp.Module) == nil {
			if dir, ok := r.importDir(name, base, module, imp.Module); ok {
				if decided, targets, refusal := r.packageOf(dir).ImportedBy(name, dir, r.links.files); refusal == "" && len(targets) > 0 {
					in := r.packageOf(dir)
					to = r.build(dir, dir, in.Files, in.Tests)
					if !imp.ExplicitAlias {
						alias = decided
					}
				}
			}
		}
		switch alias {
		case "_":
		case ".":
			f.dots++
			f.dot = to
		case "":
			f.unnamed = append(f.unnamed, imp.Module)
		default:
			f.imports[alias] = to
		}
	}
	return f
}

// reads reports an import of file whose package is read, of its own module or
// another one of the repository.
func (r *callResolver) reads(file, name string) bool {
	return r.open(file).imports[name] != nil
}

// importDir is the folder of a package an import names: one of the file's
// own module, or one of another module of the repository that every build of
// the file takes from its folder (ModuleCopies).
func (r *callResolver) importDir(file, base, module, importPath string) (string, bool) {
	if dir, ok := ModuleImportDir(base, module, importPath); ok && !nestedModule(base, dir, r.modules) {
		if pkg := r.packageOf(dir); pkg.Refusal != "" || pkg.Name != "" {
			return dir, true
		}
	}
	dir, relation := r.copies.ImportDir(file, importPath)
	return dir, FromFolder(relation)
}

// value is the meaning of node n of a file.
func (r *callResolver) value(f *callFile, n int) callValue {
	if n <= 0 || n >= len(f.nodes) {
		return callValue{}
	}
	switch f.state[n] {
	case 1:
		return callValue{}
	case 2:
		return f.values[n]
	}
	if r.depth >= maxCallDepth {
		return callValue{}
	}
	r.depth++
	defer func() { r.depth-- }()
	f.state[n] = 1
	v := r.read(f, n)
	f.values[n], f.state[n] = v, 2
	return v
}

func (r *callResolver) read(f *callFile, n int) callValue {
	node := f.nodes[n]
	var x callValue
	if len(node.parts) > 0 && node.kind != nodeSelect && node.kind != nodeMap && node.kind != nodeFunc && node.kind != nodeStruct && node.kind != nodeIface {
		x = r.value(f, node.parts[0])
	}
	switch node.kind {
	case nodeName:
		return r.name(f, node.name, false)
	case nodeSelect:
		if base := f.nodes[node.parts[0]]; base.kind == nodeName {
			if to, ok := f.imports[base.name]; ok {
				return r.member(f, to, node.name)
			}
			x = r.name(f, base.name, true)
		} else {
			x = r.value(f, node.parts[0])
		}
		if x.mode != isValue {
			return callValue{}
		}
		return r.selected(f, x.typ, node.name)
	case nodeStar:
		switch x.mode {
		case isType:
			x.typ.stars++
			return x
		case isValue:
			return asValue(callValue{mode: isType, typ: r.pointee(x.typ)})
		}
		return callValue{}
	case nodeAddress:
		if x.mode != isValue {
			return callValue{}
		}
		x.typ.stars++
		return x
	case nodeValue:
		return typedBy("GS-T1", asValue(x))
	case nodeHeld:
		return held(x)
	case nodeIndex:
		if x.mode != isValue {
			return x // an instantiation
		}
		return r.element(x.typ, 1)
	case nodeRange:
		if x.mode != isValue || node.parts[1] > 1 {
			return callValue{}
		}
		t := r.underlying(x.typ)
		if t.node != 0 && t.file.nodes[t.node].kind == nodeChan {
			return r.received(t)
		}
		return r.element(x.typ, node.parts[1])
	case nodeReceive:
		if x.mode != isValue {
			return callValue{}
		}
		return r.received(r.underlying(x.typ))
	case nodeMade:
		if len(f.own.names[node.name]) > 0 || f.own.partial || x.mode == isValue && node.name == "make" {
			return callValue{}
		}
		if x.typ.known() && node.name == "new" {
			x.typ.stars++
		}
		if x.mode == isValue {
			return x
		}
		return typedBy("GS-T1", asValue(x))
	case nodeCall:
		i := node.parts[1]
		if x.mode == isType {
			if i != 0 {
				return callValue{}
			}
			return typedBy("GS-T1", asValue(x))
		}
		if x.mode == isValue {
			t := r.underlying(x.typ)
			if t.node == 0 {
				return callValue{}
			}
			x.file, x.node = t.file, t.node
		}
		if x.node == 0 {
			return callValue{}
		}
		results := x.file.nodes[x.node]
		if results.kind != nodeFunc || i >= len(results.parts) {
			return callValue{}
		}
		return typedBy("GS-T5", asValue(r.value(x.file, results.parts[i])))
	case nodeList, nodeMap, nodeChan, nodeFunc, nodeStruct, nodeIface:
		return callValue{mode: isType, typ: callType{file: f, node: n}}
	}
	return callValue{}
}

// typedBy reports the row that gave a value its type.
func typedBy(row string, x callValue) callValue {
	if x.mode == isValue {
		structureTag(row)
	}
	return x
}

// held is what a variable declared with the value x holds. A variable may be
// assigned another function later, so a call of it names no declaration.
func held(x callValue) callValue {
	if x.mode == isType {
		return callValue{}
	}
	x.decl = nil
	return x
}

// asValue is a value of the type x.
func asValue(x callValue) callValue {
	if x.mode != isType || !x.typ.known() {
		return callValue{}
	}
	return callValue{mode: isValue, typ: x.typ}
}

// pointee is the type *x has for x of type t: the type a pointer points to,
// also a declared pointer type's.
func (r *callResolver) pointee(t callType) callType {
	for range 16 {
		if t.stars > 0 {
			t.stars--
			return t
		}
		if t.named == nil {
			break
		}
		d := t.named.decl
		v := r.value(d.file, d.node)
		if v.mode != isType {
			break
		}
		t = v.typ
	}
	return callType{}
}

// underlying is the written type a type stands on; the declared type itself
// is left behind, with its methods.
func (r *callResolver) underlying(t callType) callType {
	for range 16 {
		if t.named == nil {
			return t
		}
		d := t.named.decl
		v := r.value(d.file, d.node)
		if v.mode != isType {
			return callType{}
		}
		t = v.typ
	}
	return callType{}
}

// element is an element (i 1) or a key (i 0) of a list or map.
func (r *callResolver) element(t callType, i int) callValue {
	t = r.underlying(t)
	if t.node == 0 {
		return callValue{}
	}
	node := t.file.nodes[t.node]
	switch {
	case node.kind == nodeMap:
		return typedBy("GS-T6", asValue(r.value(t.file, node.parts[i])))
	case node.kind == nodeList && i == 1:
		return typedBy("GS-T6", asValue(r.value(t.file, node.parts[0])))
	}
	return callValue{}
}

// received is what a channel type holds.
func (r *callResolver) received(t callType) callValue {
	if t.node == 0 || t.file.nodes[t.node].kind != nodeChan {
		return callValue{}
	}
	return typedBy("GS-T6", asValue(r.value(t.file, t.file.nodes[t.node].parts[0])))
}

// name is what a name no function declares means in a file. qualifier: the
// name stands before a dot, where an import may have it.
func (r *callResolver) name(f *callFile, name string, qualifier bool) callValue {
	d, always := r.declared(f, f.own, name)
	if d == nil {
		if always && f.dots == 1 && f.dot != nil && ast.IsExported(name) {
			return r.member(f, f.dot, name)
		}
		return callValue{}
	}
	if !always {
		// Some build has the file without the declaration: the name must
		// have no other meaning there.
		if f.own.partial || goPredeclared[name] || f.dots > 0 && ast.IsExported(name) {
			return callValue{}
		}
		for _, p := range f.unnamed {
			if qualifier && strings.Contains(p, name) {
				return callValue{}
			}
		}
	}
	return r.meaning(d, f.own)
}

// declared finds the one declaration of a package-level name that is built
// with the file. always: every build with the file holds it; with no
// declaration, always says that none is built with the file.
func (r *callResolver) declared(f *callFile, p *callPackage, name string) (found *callDecl, always bool) {
	for _, d := range p.names[name] {
		if d.test && f.tests != p {
			continue
		}
		b := r.links.pair(f.path, d.file.path)
		if !b.together {
			continue
		}
		if found != nil {
			return nil, false
		}
		found, always = d, b.always
	}
	return found, found == nil || always
}

// member is an exported name of an imported package.
func (r *callResolver) member(f *callFile, p *callPackage, name string) callValue {
	if p == nil || !ast.IsExported(name) {
		return callValue{}
	}
	d, always := r.declared(f, p, name)
	if d == nil || !always && p.partial {
		return callValue{}
	}
	return r.meaning(d, p)
}

// meaning is what a package-level declaration declares.
func (r *callResolver) meaning(d *callDecl, p *callPackage) callValue {
	r.open(d.file.path)
	switch d.kind {
	case declType:
		t := p.types[d]
		if t == nil {
			t = &callNamed{pkg: p, decl: d}
			p.types[d] = t
		}
		return callValue{mode: isType, typ: callType{named: t}}
	case declFunc:
		return callValue{mode: isFunction, decl: d, file: d.file, node: d.node}
	}
	if d.kind == declAlias {
		return r.value(d.file, d.node)
	}
	return typedBy("GS-T4", held(r.value(d.file, d.node)))
}

// callMember is a field or method found in a type: a method's declaration,
// or the node of a field's type or of an interface method's signature.
type callMember struct {
	decl      *callDecl
	file      *callFile
	node      int
	signature bool
}

// selected is x.name for a value x of type t, seen from file f.
func (r *callResolver) selected(f *callFile, t callType, name string) callValue {
	if t.stars > 1 {
		return callValue{} // a pointer to a pointer has no fields and methods
	}
	m, decided := r.lookup(f, t, name, nil)
	if m == nil || !decided || (m.decl != nil || m.signature) && t.named != nil && r.pointee(callType{named: t.named}).known() {
		return callValue{} // a declared pointer type has the fields only
	}
	switch {
	case m.decl != nil:
		b := r.links.pair(f.path, m.decl.file.path)
		if !b.together {
			return callValue{}
		}
		if !b.always {
			// A build without the method: nothing else may have the name.
			if other, decided := r.lookup(f, t, name, m.decl); other != nil || !decided {
				return callValue{}
			}
		}
		r.open(m.decl.file.path)
		return callValue{mode: isFunction, decl: m.decl, file: m.decl.file, node: m.decl.node}
	case m.signature:
		return callValue{mode: isFunction, file: m.file, node: m.node}
	}
	return typedBy("GS-T3", asValue(r.value(m.file, m.node)))
}

// lookup finds the field or method name at the smallest depth of t (Go
// specification, "Selectors"), leaving out the method except. decided is
// false when a type that is not read may have the name at a smaller depth,
// or when two have it.
func (r *callResolver) lookup(f *callFile, t callType, name string, except *callDecl) (found *callMember, decided bool) {
	exported := ast.IsExported(name)
	seen := map[*callNamed]bool{}
	level := []callType{t}
	unread := false
	for len(level) > 0 {
		var hits []callMember
		var next []callType
		nextUnread := false
		// The types an interface embeds join its own level.
		for i := 0; i < len(level); i++ {
			t := level[i]
			if n := t.named; n != nil {
				if seen[n] {
					continue
				}
				seen[n] = true
				if exported || n.pkg == f.own {
					if n.pkg.unread[name] {
						return nil, false
					}
					own := 0
					for _, d := range n.pkg.methods[n.decl.name][name] {
						if d == except || d.file.path != f.path && !r.links.pair(f.path, d.file.path).together {
							continue
						}
						if d.test && f.tests != n.pkg {
							return nil, false
						}
						own++
						hits = append(hits, callMember{decl: d})
					}
					if own == 0 && n.pkg.partial {
						nextUnread = true
					}
				}
			}
			u := r.underlying(t)
			if u.node == 0 {
				nextUnread = true
				continue
			}
			node := u.file.nodes[u.node]
			if node.kind != nodeStruct && node.kind != nodeIface {
				continue
			}
			visible := exported || u.file.own == f.own
			for _, part := range node.parts {
				field := u.file.nodes[part]
				if field.name == name && visible && !(node.kind == nodeIface && field.kind == nodeEmbed) {
					hits = append(hits, callMember{file: u.file, node: field.parts[0], signature: node.kind == nodeIface})
				}
				if field.kind != nodeEmbed {
					continue
				}
				e := r.value(u.file, field.parts[0]) // the zero type when not read
				switch {
				case node.kind == nodeStruct:
					next = append(next, e.typ)
				case r.interfaceType(e.typ):
					level = append(level, e.typ)
				default:
					nextUnread = true
				}
			}
		}
		if unread && len(hits) > 0 || len(hits) > 1 {
			return nil, false
		}
		if len(hits) == 1 {
			return &hits[0], true
		}
		unread = unread || nextUnread
		level = next
	}
	return nil, !unread
}

// interfaceType reports a type that is read as an interface.
func (r *callResolver) interfaceType(t callType) bool {
	t = r.underlying(t)
	return t.node != 0 && t.file.nodes[t.node].kind == nodeIface
}

// target is the identity of the declared function or method that a call
// with callee node n of a file reaches, or "", and the row that says so.
func (r *callResolver) target(f *callFile, n int) (identity, row string) {
	v := r.value(f, n)
	if v.mode != isFunction || v.decl == nil {
		return "", ""
	}
	path := v.decl.file.path
	identities, ok := r.identities[path]
	if !ok {
		identities = map[string]string{}
		for _, node := range r.links.files[path].Nodes {
			if node.Kind == "function" || node.Kind == "method" {
				identities[node.QualifiedName] = node.Identity
			}
		}
		r.identities[path] = identities
	}
	return identities[v.decl.name], r.row(f, n, v.decl)
}

// row names the contract row of a claimed call.
func (r *callResolver) row(f *callFile, n int, d *callDecl) string {
	node := f.nodes[n]
	for node.kind == nodeIndex {
		node = f.nodes[node.parts[0]]
	}
	if d.kind == declMethod {
		x := r.value(f, node.parts[0])
		if x.typ.named != nil {
			_, name, _ := strings.Cut(d.name, ".")
			if slices.Contains(x.typ.named.pkg.methods[x.typ.named.decl.name][name], d) {
				return "GS-C1"
			}
		}
		return "GS-C4"
	}
	if node.kind == nodeSelect {
		return "GS-C3"
	}
	return "GS-C2"
}
