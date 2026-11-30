package rust

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// methodClaimHook observes each claimed method call with its rows (the
// lookup row, then the typing rows from the receiver inward; the oracle
// test stratifies by them).
var methodClaimHook func(file string, span contract.Span, rows, target string)

// methodCallsOff disables the rows (the corpus diff test links twice).
var methodCallsOff bool

// methodCandidate is an inherent method of a type.
type methodCandidate struct {
	identity, file, module string
	crate                  *rustCrate
	info                   facts.RustMethod
}

type declared struct {
	file string
	typ  facts.RustDeclaredType
	vis  string // a field's visibility (row RM-T8)
}

// owner is the module a struct is declared in, for field access (row RM-T8).
type owner struct {
	crate  *rustCrate
	module string
}

// methodResolver resolves method calls by receiver type (T099,
// docs/lang/rust-method-calls.md) against the current inventory. It is
// built once per link pass.
type methodResolver struct {
	r *ModuleResolver
	// inherent maps a type identity and a method name to the type's
	// inherent methods of that name.
	inherent map[string]map[string][]methodCandidate
	// unresolvedImpl counts, by receiver name and method name, inherent
	// methods whose impl self type does not resolve: such a name is never
	// claimed for a type of that receiver name.
	unresolvedImpl map[string]bool
	returns        map[string]declared
	fields         map[string]map[string]declared
	traitNames     map[string]bool
	// foreign marks the types implementing a trait outside the scanned code
	// and the standard library (row RM-2); foreignName the receiver names of
	// trait impls whose self type does not resolve.
	foreign      map[string]bool
	foreignName  map[string]bool
	importsClean map[string]bool
	calls        map[string]map[contract.Span]facts.RustMethodCall
	// aliases are the module-level type aliases and the paths they name;
	// aliased marks the types an inherent impl is written on through an
	// alias (row RM-1, T109), keyed by the type the alias resolves to.
	aliases map[string]declared
	aliased map[string]bool
	// itemMacros marks the modules (crate root file "#" qualified name)
	// with a module-level macro invocation outside stdMacros (T109).
	itemMacros map[string]bool
	// owners are the declaring modules of structs (row RM-T8).
	owners map[string]owner
	// macroRules holds, per crate root file, the `macro_rules!` names of
	// the crate's files; opaque marks the types carrying an attribute or
	// derive macro; traitsOpaque is set when a trait carries an attribute
	// macro or holds a macro in its body (T109 Revision 1), by crate root
	// file.
	macroRules   map[string]map[string]bool
	opaque       map[string]bool
	traitsOpaque map[string]bool
}

func identityKind(id string) string {
	kind, _, _, _ := contract.ParseIdentity(id)
	return kind
}

func newMethodResolver(r *ModuleResolver) *methodResolver {
	m := &methodResolver{r: r, inherent: map[string]map[string][]methodCandidate{}, unresolvedImpl: map[string]bool{},
		returns: map[string]declared{}, fields: map[string]map[string]declared{}, traitNames: map[string]bool{},
		foreign: map[string]bool{}, foreignName: map[string]bool{}, importsClean: map[string]bool{},
		calls: map[string]map[contract.Span]facts.RustMethodCall{}, aliases: map[string]declared{}, aliased: map[string]bool{},
		itemMacros: map[string]bool{}, owners: map[string]owner{}, macroRules: map[string]map[string]bool{}, opaque: map[string]bool{}, traitsOpaque: map[string]bool{}}
	for _, p := range facts.Paths(r.files) {
		f := r.files[p]
		for _, n := range f.Nodes {
			if n.Kind != "struct" || localNode(n) {
				continue
			}
			for _, c := range r.members[p] {
				if mqs := moduleNames(c.tree, p, attribute(n, "module"), contract.Span{}); len(mqs) > 0 {
					m.owners[n.Identity] = owner{c, mqs[0]}
					break
				}
			}
		}
		for _, n := range f.Nodes {
			if n.Kind != "macro" {
				continue
			}
			for _, c := range r.members[p] {
				if m.macroRules[c.root] == nil {
					m.macroRules[c.root] = map[string]bool{}
				}
				m.macroRules[c.root][n.Name] = true
			}
		}
		if f.Rust == nil || f.Rust.Methods == nil {
			continue
		}
		for id, t := range f.Rust.Methods.Aliases {
			m.aliases[id] = declared{file: p, typ: t}
		}
		if f.Rust.Methods.TraitMacro {
			m.markTraitsOpaque(p)
		}
		spans := append([]contract.Span(nil), f.Rust.Methods.ItemMacros...)
		for _, it := range f.Rust.Methods.Items {
			switch it.Kind {
			case "struct_item", "enum_item", "union_item":
				// T109 Revision 2: only an attribute macro changes the
				// type; a derive emits new items only.
				if m.typeMacro(p, it) {
					m.opaque[it.Identity] = true
				}
			}
			if !m.macroItem(p, it) {
				continue
			}
			spans = append(spans, it.Span)
			if it.Kind == "trait_item" {
				m.markTraitsOpaque(p)
			}
		}
		for _, span := range spans {
			scope := r.ScopeAt(p, span)
			s := f.Rust.Scopes[scope]
			for _, c := range r.members[p] {
				for _, q := range moduleNames(c.tree, p, s.Module, s.Span) {
					m.itemMacros[c.root+"#"+q] = true
				}
			}
		}
	}
	for _, p := range facts.Paths(r.files) {
		f := r.files[p]
		if f.Rust == nil || f.Rust.Methods == nil {
			continue
		}
		rm := f.Rust.Methods
		for id, t := range rm.Returns {
			m.returns[id] = declared{file: p, typ: t}
		}
		for id, fs := range rm.Fields {
			m.fields[id] = map[string]declared{}
			for name, f := range fs {
				m.fields[id][name] = declared{file: p, typ: f.Type, vis: f.Visibility}
			}
		}
		for _, n := range rm.TraitMethods {
			m.traitNames[n] = true
		}
		if len(rm.Calls) > 0 {
			m.calls[p] = map[contract.Span]facts.RustMethodCall{}
			for _, c := range rm.Calls {
				m.calls[p][c.Span] = c
			}
		}
		for _, n := range f.Nodes {
			info, ok := rm.Methods[n.Identity]
			if n.Kind != "method" || !ok || localNode(n) || attribute(n, "trait") != "" {
				continue
			}
			found := false
			for _, c := range r.members[p] {
				for _, mq := range moduleNames(c.tree, p, attribute(n, "module"), contract.Span{}) {
					ms := r.moduleBinding(c, mq).Scope
					recv := r.path(c, mq, ms, p, attribute(n, "receiver_path"))
					if identityKind(recv.Identity) == "type_alias" && !recv.Ambiguous {
						// T109: an impl written on an alias refuses the
						// type the alias resolves to, for every method.
						if id, name := m.aliasTarget(recv.Identity, 0); id != "" {
							m.aliased[id] = true
							found = true
						} else if name != "" {
							m.unresolvedImpl[name+"."+n.Name] = true
						}
						continue
					}
					switch identityKind(recv.Identity) {
					case "struct", "enum", "union":
					default:
						continue
					}
					if recv.Ambiguous {
						continue
					}
					found = true
					byName := m.inherent[recv.Identity]
					if byName == nil {
						byName = map[string][]methodCandidate{}
						m.inherent[recv.Identity] = byName
					}
					dup := false
					for _, e := range byName[n.Name] {
						dup = dup || e.identity == n.Identity
					}
					if !dup {
						byName[n.Name] = append(byName[n.Name], methodCandidate{identity: n.Identity, file: p, module: mq, crate: c, info: info})
					}
				}
			}
			if !found {
				m.unresolvedImpl[lastSegment(attribute(n, "receiver"))+"."+n.Name] = true
			}
		}
	}
	for _, p := range facts.Paths(r.files) {
		f := r.files[p]
		if f.Rust == nil || f.Rust.Methods == nil {
			continue
		}
		for _, ti := range f.Rust.Methods.TraitImpls {
			if ti.Derive && m.builtinShadowed(p, ti.Type.Span, "derive") {
				// T109 Revision 4: `derive` may name another attribute
				// macro, which may rewrite the type and emit items.
				if rid, rok := m.typeIDOf(p, ti.Type, false); rok {
					m.opaque[rid] = true
					m.foreign[rid] = true
				}
				scope := r.ScopeAt(p, ti.Type.Span)
				s := f.Rust.Scopes[scope]
				for _, c := range r.members[p] {
					for _, q := range moduleNames(c.tree, p, s.Module, s.Span) {
						m.itemMacros[c.root+"#"+q] = true
					}
				}
			}
			if ti.Derive && builtinShadowable(ti.Trait) && m.builtinShadowed(p, ti.Type.Span, ti.Trait) {
				// T109 Revision 3: a standard derive name that may name
				// another derive is an unlisted derive (module rule).
				scope := r.ScopeAt(p, ti.Type.Span)
				s := f.Rust.Scopes[scope]
				for _, c := range r.members[p] {
					for _, q := range moduleNames(c.tree, p, s.Module, s.Span) {
						m.itemMacros[c.root+"#"+q] = true
					}
				}
			}
			if ti.Derive && m.listedDerive(p, ti.Type.Span, ti.Trait) {
				// T109 Revision 1: a listed derive's trait methods.
				for _, n := range listedDeriveMethods {
					m.traitNames[n] = true
				}
			}
			id, ok := m.typeID(p, ti.Type)
			if !ok {
				if rid, rok := m.typeIDOf(p, ti.Type, false); rok {
					// T109 Revision 3: a type refused for its attribute
					// macro still resolves; its trait impls mark it, not
					// every type of its name.
					m.foreign[rid] = true
					continue
				}
				m.foreignName[lastSegment(ti.Type.Path)] = true
				continue
			}
			if !m.knownTrait(p, ti) {
				m.foreign[id] = true
			}
		}
	}
	return m
}

// markTraitsOpaque records that the crates holding file have a trait whose
// method names are not known (T109 Revision 1).
func (m *methodResolver) markTraitsOpaque(file string) {
	for _, c := range m.r.members[file] {
		m.traitsOpaque[c.root] = true
	}
}

// opaqueTraits reports whether a crate holding file has a trait carrying an
// attribute macro or a macro in its body (row RM-2, T109 Revision 1): such
// a trait is in scope in its crate and wherever a `use` brings it, which
// cleanImports checks for the crates the file imports from.
func (m *methodResolver) opaqueTraits(file string) bool {
	for _, c := range m.r.members[file] {
		if m.traitsOpaque[c.root] {
			return true
		}
	}
	return false
}

// aliasTarget follows a type alias to the struct, enum or union it names;
// when it reaches none, it returns the last segment of the path it could
// not follow.
func (m *methodResolver) aliasTarget(id string, depth int) (string, string) {
	d, ok := m.aliases[id]
	if !ok || depth > 8 {
		return "", ""
	}
	b := m.r.Resolve(d.file, m.r.ScopeAt(d.file, d.typ.Span), d.typ.Path)
	if b.Ambiguous {
		return "", lastSegment(d.typ.Path)
	}
	switch identityKind(b.Identity) {
	case "struct", "enum", "union":
		return b.Identity, ""
	case "type_alias":
		if t, name := m.aliasTarget(b.Identity, depth+1); t != "" || name != "" {
			return t, name
		}
	}
	return "", lastSegment(d.typ.Path)
}

// macroModule reports whether the module of a position has a module-level
// macro invocation outside stdMacros (T109).
func (m *methodResolver) macroModule(file string, span contract.Span) bool {
	f := m.r.files[file].Rust
	if len(m.itemMacros) == 0 || f == nil {
		return false
	}
	s := f.Scopes[m.r.ScopeAt(file, span)]
	for _, c := range m.r.members[file] {
		for _, q := range moduleNames(c.tree, file, s.Module, s.Span) {
			if m.itemMacros[c.root+"#"+q] {
				return true
			}
		}
	}
	return false
}

// globShadowable reports whether a segment of a type path is looked up in
// a module with an item macro and is not supplied there by an item, a
// child module or an explicit import (T109): it comes from a glob import
// (or the extern prelude), which a macro-declared item would shadow.
func (m *methodResolver) globShadowable(file string, scope int, path string) bool {
	f := m.r.files[file].Rust
	if len(m.itemMacros) == 0 || f == nil || strings.HasPrefix(path, "::") {
		return false
	}
	parts := strings.Split(path, "::")
	for _, c := range m.r.members[file] {
		for _, q := range moduleNames(c.tree, file, f.Scopes[scope].Module, f.Scopes[scope].Span) {
			if m.globSegment(c, q, parts) {
				return true
			}
		}
	}
	return false
}

func (m *methodResolver) globSegment(c *rustCrate, q string, parts []string) bool {
	return m.pathShadowable(c, q, parts, 0)
}

// pathShadowable walks a path from module q of crate c and reports whether
// a segment is shadowable (chainShadowable).
func (m *methodResolver) pathShadowable(c *rustCrate, q string, parts []string, depth int) bool {
	if depth > 16 {
		return true
	}
	i := 0
	switch parts[0] {
	case "":
		// `::name`: the extern prelude, no module glob.
		return false
	case "crate":
		q, i = "", 1
	case "self":
		i = 1
	case "super":
		for i < len(parts) && parts[i] == "super" {
			if j := strings.LastIndex(q, "."); j >= 0 {
				q = q[:j]
			} else {
				q = ""
			}
			i++
		}
	}
	plain := i == 0
	for ; i < len(parts); i++ {
		// The first segment of a `use` path (an import followed, depth > 0)
		// that only the extern prelude supplies cannot be shadowed by a
		// macro-expanded item: rustc reports the ambiguity (E0659; probed
		// with rustc 1.97). A type path's first segment can.
		if m.chainShadowable(c, q, parts[i], depth, plain && i == 0 && depth > 0) {
			return true
		}
		if i == len(parts)-1 {
			break
		}
		b := m.r.lookup(c, q, parts[i])
		if !b.IsModule || b.crate == nil {
			return false
		}
		c, q = b.crate, b.module
	}
	return false
}

// chainShadowable reports whether a name of module q is supplied only
// through a glob import in a module with an item macro, following the
// module's explicit imports and glob imports to the module that declares
// the name (T109 Revision 3: `use super::Foo` or `use super::*` in a child
// of such a module reaches the shadowable name too).
func (m *methodResolver) chainShadowable(c *rustCrate, q, name string, depth int, useFirst bool) bool {
	if depth > 16 {
		return true
	}
	mb := m.r.moduleBinding(c, q)
	f := m.r.files[mb.File].Rust
	if mb.File == "" || f == nil || mb.Scope < 0 || mb.Scope >= len(f.Scopes) {
		return m.itemMacros[c.root+"#"+q]
	}
	s := f.Scopes[mb.Scope]
	if len(s.Items[name]) > 0 || m.r.moduleBinding(c, facts.Join(q, name)).File != "" {
		return false
	}
	explicit := false
	for _, imp := range s.Imports {
		target, ok := imp.Bindings[name]
		if !ok || name == "_" || name == "*" {
			continue
		}
		explicit = true
		if m.pathShadowable(c, q, strings.Split(target, "::"), depth+1) {
			return true
		}
	}
	if explicit {
		return false
	}
	macro := m.itemMacros[c.root+"#"+q]
	if macro && !useFirst {
		return true
	}
	for _, imp := range s.Imports {
		if !strings.HasSuffix(imp.Module, "*") {
			continue
		}
		base := m.r.path(c, q, mb.Scope, mb.File, strings.TrimSuffix(strings.TrimSuffix(imp.Module, "*"), "::"))
		if !base.IsModule || base.crate == nil {
			if macro {
				// An external glob may supply the name.
				return true
			}
			continue
		}
		if v := m.r.lookup(base.crate, base.module, name); bindingKey(v) != "" || v.declared {
			if macro || m.chainShadowable(base.crate, base.module, name, depth+1, false) {
				return true
			}
		}
	}
	return false
}

func stdCrate(external string) bool {
	switch strings.Split(external, "::")[0] {
	case "std", "core", "alloc":
		return true
	}
	return false
}

// knownTrait reports whether a trait impl's trait is declared in the scanned
// code or by the standard library (row RM-2).
func (m *methodResolver) knownTrait(file string, ti facts.RustTraitImpl) bool {
	if ti.Macro {
		// T109 Revision 1: an attribute macro may rewrite the impl.
		return false
	}
	if ti.Derive {
		name := ti.Trait
		for _, p := range []string{"std::", "core::", "::std::", "::core::"} {
			if rest, ok := strings.CutPrefix(name, p); ok && !strings.Contains(rest, "::") {
				name = rest
			}
		}
		return stdDerives[name] && !m.builtinShadowed(file, ti.Type.Span, name) || m.listedDerive(file, ti.Type.Span, ti.Trait)
	}
	scope := m.r.ScopeAt(file, ti.Type.Span)
	b := m.r.ResolveImport(file, scope, ti.Trait)
	if b.refused != "" || b.Ambiguous {
		return false
	}
	if b.External != "" {
		return stdCrate(b.External)
	}
	return identityKind(b.Identity) == "trait"
}

// typeID resolves a declared type path to an in-repository struct, enum or
// union: the path resolver and import resolution must agree.
func (m *methodResolver) typeID(file string, t facts.RustDeclaredType) (string, bool) {
	return m.typeIDOf(file, t, true)
}

// typeIDOf is typeID; withOpaque false resolves a type that carries an
// attribute macro too.
func (m *methodResolver) typeIDOf(file string, t facts.RustDeclaredType, withOpaque bool) (string, bool) {
	scope := m.r.ScopeAt(file, t.Span)
	b := m.r.Resolve(file, scope, t.Path)
	switch identityKind(b.Identity) {
	case "struct", "enum", "union":
	default:
		return "", false
	}
	if b.Ambiguous {
		return "", false
	}
	s := m.r.ResolveImport(file, scope, t.Path)
	if s.refused != "" || s.Ambiguous || s.Identity != b.Identity {
		return "", false
	}
	if m.globShadowable(file, scope, t.Path) || withOpaque && m.opaque[b.Identity] {
		// T109 Revision 1: an attribute or derive macro on the type may
		// rewrite it.
		return "", false
	}
	return b.Identity, true
}

// cleanImports reports whether no `use` of the file can bring a trait of a
// non-standard external crate into scope (row RM-2): every leaf resolves,
// to the scanned code or a standard-library crate, and no glob reaches
// outside the standard library.
func (m *methodResolver) cleanImports(file string) bool {
	if v, ok := m.importsClean[file]; ok {
		return v
	}
	clean := true
	for _, imp := range m.r.files[file].Imports {
		glob := strings.HasSuffix(imp.Module, "::*") || imp.Module == "*"
		b := m.r.ResolveImport(file, m.r.ScopeAt(file, imp.Span), strings.TrimSuffix(imp.Module, "::*"))
		switch {
		case b.refused != "" || b.Ambiguous:
			clean = false
		case b.External != "":
			clean = clean && stdCrate(b.External)
		case b.File == "":
			clean = false
		case glob:
			clean = false
		case m.opaqueTraits(b.File):
			// T109 Revision 1: the import reaches a crate with a trait
			// whose method names are not known.
			clean = false
		}
		for alias := range imp.Bindings {
			if alias == "_" {
				clean = clean && b.External != "" && stdCrate(b.External)
			}
		}
	}
	m.importsClean[file] = clean
	return clean
}

// typed is a receiver type: an in-repository type identity and its form.
type typed struct {
	id, form string
}

func (m *methodResolver) declaredTyped(file string, t facts.RustDeclaredType) (typed, bool) {
	id, ok := m.typeID(file, t)
	return typed{id, t.Form}, ok
}

// typeOf types a receiver expression (rows RM-T1..RM-T8).
func (m *methodResolver) typeOf(file string, rv *facts.RustRecv, depth int) (typed, bool) {
	if rv == nil || depth > 16 {
		return typed{}, false
	}
	switch rv.Kind {
	case "type":
		return m.declaredTyped(file, rv.Type)
	case "let":
		return m.typeOf(file, rv.Base, depth+1)
	case "call":
		scope := m.r.ScopeAt(file, rv.Span)
		b := m.r.Resolve(file, scope, rv.Name)
		if k := identityKind(b.Identity); k != "function" && k != "method" || b.Ambiguous {
			return typed{}, false
		}
		ret, ok := m.returns[b.Identity]
		if !ok {
			return typed{}, false
		}
		return m.declaredTyped(ret.file, ret.typ)
	case "method":
		base, ok := m.typeOf(file, rv.Base, depth+1)
		if !ok {
			return typed{}, false
		}
		id, _ := m.lookup(file, rv.Span, base, rv.Name)
		if id == "" {
			return typed{}, false
		}
		ret, ok := m.returns[id]
		if !ok {
			return typed{}, false
		}
		return m.declaredTyped(ret.file, ret.typ)
	case "field":
		base, ok := m.typeOf(file, rv.Base, depth+1)
		if !ok {
			return typed{}, false
		}
		d, ok := m.fields[base.id][rv.Name]
		if !ok {
			return typed{}, false
		}
		// T109: an inaccessible field falls through, by auto-deref, to a
		// Deref target's field, which no row reads.
		o, ok := m.owners[base.id]
		if d.vis != "pub" && (!ok || !m.accessible(file, rv.Span, d.vis, o.crate, o.module)) {
			return typed{}, false
		}
		return m.declaredTyped(d.file, d.typ)
	}
	return typed{}, false
}

// accessible reports whether a method or field of visibility vis, declared
// in module module of crate c, is accessible from a call site (rows RM-1,
// RM-T8): pub; pub(crate) from the same crate; anything else only from the
// declaring module or a module inside it.
func (m *methodResolver) accessible(file string, span contract.Span, vis string, c *rustCrate, module string) bool {
	if vis == "pub" {
		return true
	}
	f := m.r.files[file].Rust
	scope := m.r.ScopeAt(file, span)
	if f == nil || scope < 0 || scope >= len(f.Scopes) {
		return false
	}
	names := moduleNames(c.tree, file, f.Scopes[scope].Module, f.Scopes[scope].Span)
	if len(names) == 0 {
		return false
	}
	if vis == "crate" {
		return true
	}
	for _, q := range names {
		if module != "" && q != module && !strings.HasPrefix(q, module+".") {
			return false
		}
	}
	return true
}

// lookup finds the method a call resolves to (rows RM-1, RM-2) and the row.
func (m *methodResolver) lookup(file string, span contract.Span, t typed, name string) (string, string) {
	cands := m.inherent[t.id][name]
	if len(cands) != 1 || m.unresolvedImpl[typeName(t.id)+"."+name] {
		return "", ""
	}
	c := cands[0]
	if c.info.Blocked || c.info.Partial || m.aliased[t.id] || !m.accessible(file, span, c.info.Visibility, c.crate, c.module) {
		return "", ""
	}
	exact := map[string]string{"": selfValue, "&": selfRef, "&mut": selfMut}
	if exact[t.form] == c.info.Self {
		return c.identity, "RM-1"
	}
	if t.form != "" || c.info.Self != selfRef && c.info.Self != selfMut {
		return "", ""
	}
	if stdTraitMethods[name] || m.traitNames[name] || m.foreign[t.id] || m.foreignName[typeName(t.id)] || !m.cleanImports(file) || m.macroModule(file, span) || m.opaqueTraits(file) {
		return "", ""
	}
	return c.identity, "RM-2"
}

// typeName is the last segment of a type identity's qualified name.
func typeName(id string) string {
	_, _, q, _ := contract.ParseIdentity(id)
	parts := strings.Split(q, ".")
	return parts[len(parts)-1]
}

// resolve returns the method a method call resolves to, "" when the call
// is no method call these rows claim (default branch D).
func (m *methodResolver) resolve(file string, call facts.Call) string {
	if methodCallsOff {
		return ""
	}
	mc, ok := m.calls[file][call.Span]
	if !ok {
		return ""
	}
	for _, a := range mc.FnAttrs {
		// T109 Revision 2: every attribute macro on the enclosing function
		// must be a reviewed attribute macro.
		if ok, _ := m.reviewedAttribute(file, mc.Span, a, mc.BodyNames); !ok {
			methodTag("D")
			return ""
		}
	}
	for _, x := range mc.Macros {
		// T109 Revision 1: every macro the claim depends on must be a
		// reviewed external macro.
		if !m.exemptMacro(file, x) {
			methodTag("D")
			return ""
		}
	}
	t, ok := m.typeOf(file, &mc.Recv, 0)
	if !ok {
		methodTag("D")
		return ""
	}
	id, row := m.lookup(file, call.Span, t, mc.Name)
	if id == "" {
		methodTag("D")
		return ""
	}
	rows := []string{row}
	for rv := &mc.Recv; rv != nil; rv = rv.Base {
		methodTag(rv.Row)
		rows = append(rows, rv.Row)
	}
	methodTag(row)
	if methodClaimHook != nil {
		methodClaimHook(file, call.Span, strings.Join(rows, " "), id)
	}
	return id
}

// existingCallRow is the row of a call the path resolver binds: RM-E1 for
// `self.m()` (named Type::m by the extractor), RM-E2 for path calls.
func existingCallRow(call facts.Call) string {
	if call.StaticName != "" {
		return "RM-E1"
	}
	return "RM-E2"
}
