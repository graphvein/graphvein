package sqlalchemy

import (
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file computes a claimed class table's "eager_loads" attribute
// (T101 review finding F11): the other tables the ORM reads when it loads
// the class as an entity (a select of the class, Session.get, refresh),
// through
//
//   - a relationship of the class's method resolution order whose loader
//     strategy loads with the entity: lazy="joined", "selectin",
//     "subquery", "immediate" or lazy=False, or a lazy= that is not a
//     literal (it may be one of them); a backref(...) with such a lazy=
//     gives the target class that relationship;
//   - a mapped subclass whose __mapper_args__ has polymorphic_load (any
//     value: "inline" joins its table, "selectin" runs a second SELECT);
//
// each followed to the target's table, its joined-inheritance ancestors
// and its own eager loads. A target, secondary table or subclass that
// does not resolve to a claimed table makes the list unknown (nil). Code
// to table linking reads the attribute: such a site is partial, with the
// listed tables as candidates (docs/extract/table-access.md). Members the
// front end does not read are not looked into (a known gap).

// eagerInfo is one class's eager-load closure.
type eagerInfo struct {
	tables    map[string]bool
	eager     bool
	open      bool
	computing bool
}

// eagerLoads returns a class table's eager loads: eager false when the
// ORM loads nothing beyond the class's own table (and its joined
// ancestors), else the sorted identities (nil when not known).
func (l *linker) eagerLoads(k classKey, t *table) (eager bool, ids []string) {
	l.eagerSetup()
	e := l.eagerOf(k, 0)
	if !e.eager {
		return false, nil
	}
	if e.open || l.eagerOpenAll {
		return true, nil
	}
	ids = []string{}
	for id := range e.tables {
		if id != t.identity {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		// Only the class's own table (a self-referential relationship).
		return false, nil
	}
	sort.Strings(ids)
	return true, ids
}

// eagerSetup indexes, once, the reverse relationships eager backrefs
// create.
func (l *linker) eagerSetup() {
	if l.eager != nil {
		return
	}
	l.eager = map[classKey]*eagerInfo{}
	l.backrefs = map[classKey][]classKey{}
	for _, k := range l.builtKeys() {
		d := l.built[k]
		if d.cls == nil || d.failed {
			continue
		}
		for _, rel := range l.relationships(d.cls) {
			b, ok := kw(rel.call, "backref")
			if !ok || b.Kind != "call" || l.canon(rel.owner.file, rel.owner.rec.Scope, &b) != "sqlalchemy.orm.backref" {
				continue
			}
			if lazyStrategy(&b) == lazyNo {
				continue
			}
			target, ok := l.relTarget(rel, l.classify(k).g)
			if !ok {
				l.eagerOpenAll = true
				continue
			}
			l.backrefs[target] = append(l.backrefs[target], k)
		}
	}
}

func (l *linker) builtKeys() []classKey {
	keys := make([]classKey, 0, len(l.built))
	for k := range l.built {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.file != b.file {
			return a.file < b.file
		}
		if a.scope != b.scope {
			return a.scope < b.scope
		}
		return a.name < b.name
	})
	return keys
}

// relation is one relationship(...) member of a class.
type relation struct {
	owner *classRec
	m     *facts.PythonModelMember
	call  *facts.PythonModelExpr
}

// relationships lists a class body's relationship(...) members: assigned
// or annotated values, and declared_attr methods that return one.
func (l *linker) relationships(cr *classRec) []relation {
	var out []relation
	for i := range cr.rec.Members {
		m := &cr.rec.Members[i]
		if m.Value == nil || m.Value.Kind != "call" {
			continue
		}
		if m.Kind != "assign" && m.Kind != "annotated" && m.Kind != "method" {
			continue
		}
		switch l.canon(cr.file, cr.rec.Scope, m.Value) {
		case "sqlalchemy.orm.relationship", "sqlalchemy.orm.dynamic_loader":
			out = append(out, relation{owner: cr, m: m, call: m.Value})
		}
	}
	return out
}

type lazyKind int

const (
	lazyNo lazyKind = iota
	lazyYes
	lazyMaybe
)

// lazyStrategy reads a relationship's or backref's lazy= (relationship()
// defaults to "select"; dynamic_loader is "dynamic").
func lazyStrategy(call *facts.PythonModelExpr) lazyKind {
	if strings.HasSuffix(call.Name, "dynamic_loader") {
		return lazyNo
	}
	v, ok := kw(call, "lazy")
	if !ok {
		return lazyNo
	}
	if v.Kind == "literal" {
		switch v.LitKind {
		case "str":
			switch v.Literal {
			case "joined", "selectin", "subquery", "immediate":
				return lazyYes
			case "select", "noload", "raise", "raise_on_sql", "dynamic", "write_only":
				return lazyNo
			}
		case "bool":
			if v.Literal == "False" {
				return lazyYes
			}
			return lazyNo
		case "none":
			return lazyNo
		}
	}
	return lazyMaybe
}

// eagerOf computes a class's eager-load closure.
func (l *linker) eagerOf(k classKey, depth int) *eagerInfo {
	if e, ok := l.eager[k]; ok {
		if e.computing {
			return &eagerInfo{}
		}
		return e
	}
	e := &eagerInfo{tables: map[string]bool{}, computing: true}
	l.eager[k] = e
	defer func() { e.computing = false }()
	if depth > 20 {
		e.eager, e.open = true, true
		return e
	}
	mro, why := l.mro(k, 0)
	if why != "" {
		e.eager, e.open = true, true
		return e
	}
	g := l.classify(k).g
	load := func(target classKey) {
		e.eager = true
		t := l.ownerTable(target, 0)
		if t == nil || t.refused != "" {
			e.open = true
			return
		}
		e.tables[t.identity] = true
		for p := target; ; {
			d := l.decide(p)
			if d.table == nil || d.table.parent == nil {
				break
			}
			pid, _ := l.inheritedTable(*d.table.parent).(string)
			if pid == "" {
				e.open = true
				break
			}
			e.tables[pid] = true
			p = *d.table.parent
		}
		sub := l.eagerOf(target, depth+1)
		if sub.eager {
			e.open = e.open || sub.open
			for id := range sub.tables {
				e.tables[id] = true
			}
		}
	}
	for _, me := range mro {
		if me.key == nil {
			continue
		}
		cr := l.classes[*me.key]
		if cr == nil {
			continue
		}
		for _, rel := range l.relationships(cr) {
			if lazyStrategy(rel.call) == lazyNo {
				continue
			}
			target, ok := l.relTarget(rel, g)
			if !ok {
				e.eager, e.open = true, true
				continue
			}
			load(target)
			if v, ok := kw(rel.call, "secondary"); ok {
				id, ok := l.secondaryTable(cr, g, v)
				if !ok {
					e.open = true
					continue
				}
				e.tables[id] = true
			}
		}
		for _, m := range cr.rec.Members {
			if m.Name == "__mapper_args__" && l.argsOf(k, *me.key) && !mapperArgsLoadNothing(&m) {
				// with_polymorphic, properties and any other key not
				// known to load nothing may load other tables.
				e.eager, e.open = true, true
			}
		}
	}
	for _, src := range l.backrefs[k] {
		load(src)
	}
	// Subclasses loaded with the class (polymorphic_load).
	for _, sk := range l.builtKeys() {
		if sk == k {
			continue
		}
		d := l.built[sk]
		if d.cls == nil || d.failed || !l.inherits(sk, k) || !hasMapperKey(d.cls, "polymorphic_load") {
			continue
		}
		load(sk)
	}
	return e
}

// inherits reports whether class sub has class k in its method resolution
// order.
func (l *linker) inherits(sub, k classKey) bool {
	mro, why := l.mro(sub, 0)
	if why != "" {
		return false
	}
	for _, e := range mro[1:] {
		if e.key != nil && *e.key == k {
			return true
		}
	}
	return false
}

// argsOf reports whether class k takes the __mapper_args__ of a class of
// its method resolution order: its own or an unmapped base's; SQLAlchemy
// does not pass on those of a mapped class.
func (l *linker) argsOf(k, base classKey) bool {
	if k == base {
		return true
	}
	d := l.built[base]
	return d == nil || d.table == nil && d.parent == nil
}

func hasMapperKey(cr *classRec, key string) bool {
	for _, m := range cr.rec.Members {
		if m.Name != "__mapper_args__" || m.Value == nil || m.Value.Kind != "dict" {
			continue
		}
		for _, k := range m.Value.Keys {
			if k.Kind == "literal" && k.Literal == key {
				return true
			}
		}
	}
	return false
}

var annotationTarget = regexp.MustCompile(`^(?:(?:typing\.)?(?:List|Set|list|set|Optional|WriteOnlyMapped|DynamicMapped)\[)?["']?([A-Za-z_][A-Za-z0-9_]*)["']?(?:\s*\|\s*None)?\]?$`)

// relTarget resolves a relationship's target class: the first positional
// argument (a class name or a string the declarative registry of group g
// resolves to one class), else the Mapped[...] annotation.
func (l *linker) relTarget(rel relation, g *group) (classKey, bool) {
	cr := rel.owner
	if len(rel.call.Args) > 0 {
		return l.classNamed(cr, g, rel.call.Args[0])
	}
	ann := rel.m.Annotation
	if ann == nil || ann.Kind != "subscript" || len(ann.Args) != 1 {
		return classKey{}, false
	}
	a := ann.Args[0]
	for a.Kind == "subscript" && len(a.Args) == 1 {
		a = a.Args[0]
	}
	if a.Kind == "union" {
		var keep []facts.PythonModelExpr
		for _, x := range a.Args {
			if !(x.Kind == "literal" && x.LitKind == "none") && x.Name != "None" {
				keep = append(keep, x)
			}
		}
		if len(keep) != 1 {
			return classKey{}, false
		}
		a = keep[0]
	}
	if a.Kind == "literal" && a.LitKind == "str" {
		m := annotationTarget.FindStringSubmatch(strings.TrimSpace(a.Literal))
		if m == nil {
			return classKey{}, false
		}
		a = facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: m[1]}
	}
	return l.classNamed(cr, g, a)
}

// classNamed resolves a class reference: a name (Python resolution) or a
// string naming exactly one mapped class of group g (the declarative
// registry of the class being loaded, also for a mixin's relationship).
func (l *linker) classNamed(cr *classRec, g *group, e facts.PythonModelExpr) (classKey, bool) {
	switch {
	case e.Kind == "name":
		r := l.resolveName(cr.file, cr.rec.Scope, e.Name)
		if r.class != nil {
			return *r.class, true
		}
	case e.Kind == "literal" && e.LitKind == "str":
		var hit []classKey
		for _, k := range l.builtKeys() {
			if k.name == e.Literal && l.classify(k).g == g && g != nil {
				hit = append(hit, k)
			}
		}
		if len(hit) == 1 {
			return hit[0], true
		}
	}
	return classKey{}, false
}

// secondaryTable resolves a relationship's secondary= to a claimed table
// of group g: a table name string or a Core table binding.
func (l *linker) secondaryTable(cr *classRec, g *group, v facts.PythonModelExpr) (string, bool) {
	switch {
	case v.Kind == "literal" && v.LitKind == "str" && g != nil:
		var hit []*table
		for _, t := range g.tables {
			if t.name == v.Literal && t.schema == nil {
				hit = append(hit, t)
			}
		}
		if len(hit) == 1 && hit[0].refused == "" {
			return hit[0].identity, true
		}
	case v.Kind == "name":
		b := l.resolveName(cr.file, cr.rec.Scope, v.Name).binding
		if t := l.coreBindings[b.File+"#"+b.Name]; t != nil && t.refused == "" && b.File != "" {
			return t.identity, true
		}
	}
	return "", false
}

// nonLoadingMapperKeys are the Mapper parameters that never make a load
// of the class read another table (polymorphic_load is read above;
// with_polymorphic, properties and the inheritance parameters are not
// here).
var nonLoadingMapperKeys = map[string]bool{"polymorphic_on": true, "polymorphic_identity": true, "polymorphic_load": true,
	"polymorphic_abstract": true, "eager_defaults": true, "version_id_col": true, "version_id_generator": true,
	"confirm_deleted_rows": true, "batch": true, "passive_deletes": true, "passive_updates": true, "always_refresh": true,
	"column_prefix": true, "include_properties": true, "exclude_properties": true, "primary_key": true, "legacy_is_orphan": true}

// mapperArgsLoadNothing reports a literal __mapper_args__ dict whose keys
// are all nonLoadingMapperKeys.
func mapperArgsLoadNothing(m *facts.PythonModelMember) bool {
	if m.Kind != "assign" || m.Value == nil || m.Value.Kind != "dict" {
		return false
	}
	for _, k := range m.Value.Keys {
		if k.Kind != "literal" || k.LitKind != "str" || !nonLoadingMapperKeys[k.Literal] {
			return false
		}
	}
	return true
}
