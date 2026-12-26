package sqlalchemy

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file writes what a class table's record tells code-to-table linking
// about the statements SQLAlchemy builds for the class (docs/extract/
// table-access.md, "Python rows"): the tables a load of the class also
// reads, its relationships, and its query attribute.

// classLoads are the attributes of one mapped class whose rows are in table
// t, the class's own or, for a single-table subclass, its parent's:
//
//   - eager_loads: the tables read when the class is loaded (eager.go);
//   - polymorphic_loads: the tables every SELECT on the class joins, also
//     one of a column or a count (with_polymorphic, a subclass's
//     polymorphic_load="inline"); null when not known;
//   - property_loads: true when loading the class may evaluate an SQL
//     expression of the class that is not read (column_property);
//   - relationships: the class's relationships;
//   - query_attribute: how the class has a query attribute.
func (l *linker) classLoads(k classKey, t *table) map[string]any {
	out := map[string]any{}
	if eager, ids := l.eagerLoads(k, t); eager {
		out["eager_loads"] = nilOr(ids)
	}
	if joined, ids := l.polymorphicLoads(k, t); joined {
		out["polymorphic_loads"] = nilOr(ids)
	}
	if l.propertyLoads(k) {
		out["property_loads"] = true
	}
	if list := l.relationshipFacts(k, t); len(list) > 0 {
		out["relationships"] = list
	}
	if q := l.queryAttribute(k, t.g); q != "" {
		out["query_attribute"] = q
	}
	return out
}

func nilOr(ids []string) any {
	if ids == nil {
		return nil
	}
	return ids
}

// singleTable lists the single-table subclasses of a table's class with
// their own class attributes, by class identity.
func (l *linker) singleTable(t *table) []map[string]any {
	var out []map[string]any
	for _, k := range l.builtKeys() {
		d := l.built[k]
		if d.cls == nil || d.table != nil || d.parent == nil || d.failed || d.unknown != "" || d.cls.rec.Identity == "" || l.ownerTable(k, 0) != t {
			continue
		}
		e := l.classLoads(k, t)
		e["class"] = d.cls.rec.Identity
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["class"].(string) < out[j]["class"].(string) })
	return out
}

// polymorphicLoads reports the tables SQLAlchemy joins in every SELECT on
// the class.
func (l *linker) polymorphicLoads(k classKey, t *table) (bool, []string) {
	mro, why := l.mro(k, 0)
	if why != "" {
		return true, nil
	}
	for _, e := range mro {
		if e.key == nil || l.classes[*e.key] == nil || !l.argsOf(k, *e.key) {
			continue
		}
		for _, m := range l.classes[*e.key].rec.Members {
			if m.Name == "__mapper_args__" && !mapperKeysKnown(&m) || m.Name == "__mapper_args__" && hasMapperKey(l.classes[*e.key], "with_polymorphic") {
				return true, nil
			}
		}
	}
	joined, open := false, false
	ids := map[string]bool{}
	for _, sk := range l.builtKeys() {
		d := l.built[sk]
		if sk == k || d.cls == nil || d.failed || !l.inherits(sk, k) || !inlineLoad(d.cls) {
			continue
		}
		st := l.ownerTable(sk, 0)
		switch {
		case st == nil || st.refused != "":
			joined, open = true, true
		case st != t:
			joined = true
			ids[st.identity] = true
		}
	}
	if open || !joined {
		return joined, nil
	}
	out := []string{}
	for id := range ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return true, out
}

// mapperKeysKnown reports a __mapper_args__ that is a dict with literal
// keys, so that with_polymorphic is seen when it is there.
func mapperKeysKnown(m *facts.PythonModelMember) bool {
	if m.Kind != "assign" || m.Value == nil || m.Value.Kind != "dict" {
		return false
	}
	for _, k := range m.Value.Keys {
		if _, ok := litStr(k); !ok {
			return false
		}
	}
	return true
}

// inlineLoad reports a subclass whose polymorphic_load is, or may be,
// "inline".
func inlineLoad(cr *classRec) bool {
	for _, m := range cr.rec.Members {
		if m.Name != "__mapper_args__" || m.Value == nil {
			continue
		}
		for i, k := range m.Value.Keys {
			if s, ok := litStr(k); ok && s == "polymorphic_load" && i < len(m.Value.Args) {
				v, literal := litStr(m.Value.Args[i])
				return !literal || v != "selectin"
			}
		}
	}
	return false
}

// propertyLoads reports a class with a member that may be an SQL expression
// SQLAlchemy evaluates with every load: a column_property of anything but a
// column, or a member or base that is not read.
func (l *linker) propertyLoads(k classKey) bool {
	mro, why := l.mro(k, 0)
	if why != "" {
		return true
	}
	for _, e := range mro {
		if e.opaque {
			return true
		}
		if e.key == nil {
			continue
		}
		cr := l.classes[*e.key]
		if cr == nil || !cr.rec.MembersCaptured {
			if l.bodyCalls(*e.key) {
				return true
			}
			continue
		}
		for i := range cr.rec.Members {
			if l.propertyMember(cr, &cr.rec.Members[i]) {
				return true
			}
		}
	}
	return false
}

// bodyCalls reports a class body, not in the payload, that assigns a call's
// result or an unread value.
func (l *linker) bodyCalls(k classKey) bool {
	p := l.in.Python[k.file].Python
	if p == nil || k.scope >= len(p.Scopes) {
		return true
	}
	body := p.Scopes[k.scope].Bindings[k.name].ClassScope
	if body <= 0 || body >= len(p.Scopes) {
		return true
	}
	for name, b := range p.Scopes[body].Bindings {
		if !isDunder(name) && b.Import == nil && (b.Value.Kind == "call" || b.Value.Kind == "binary_operator") {
			return true
		}
	}
	return false
}

func (l *linker) propertyMember(cr *classRec, m *facts.PythonModelMember) bool {
	v := m.Value
	if isDunder(m.Name) || v == nil || m.Kind != "assign" && m.Kind != "annotated" && m.Kind != "method" {
		return false
	}
	switch v.Kind {
	case "literal", "dict", "list", "tuple", "lambda", "subscript", "union":
		return false
	case "name":
		r := l.resolveName(cr.file, cr.rec.Scope, v.Name)
		if callee, _, _, ok := l.callBinding(r.binding); ok && callee != "" {
			// metadata = my_metadata: what the name was made by.
			return callee == "sqlalchemy.orm.column_property"
		}
		return r.class == nil && r.canonical == "" && !baseSettings[m.Name] && r.binding.Syntax.Value.Kind != "function_definition"
	case "call":
		if callee, _, _, why := l.columnExpr(cr.file, cr.rec.Scope, v); why != "" || columnCallees[callee] {
			return false
		}
		c := l.canon(cr.file, cr.rec.Scope, v)
		switch {
		case noColumnCallees[c] || schemaItems[c] || c == "sqlalchemy.orm.deferred" || strings.HasPrefix(c, "sqlalchemy.ext.indexable.") || strings.HasPrefix(c, "sqlalchemy.orm.scoped_session"):
			return false
		case c == "sqlalchemy.orm.composite" || c == "sqlalchemy.orm.column_property":
			for i := range v.Args {
				if v.Args[i].Kind != "call" {
					return true
				}
				if callee, _, _, _ := l.columnExpr(cr.file, cr.rec.Scope, &v.Args[i]); !columnCallees[callee] {
					return true
				}
			}
			return false
		}
		if strings.HasSuffix(v.Name, ".query_property") {
			return false
		}
		if r := l.resolveName(cr.file, cr.rec.Scope, v.Name); r.class != nil {
			return !l.plainAttribute(*r.class, 0)
		}
	}
	return true
}

// baseSettings are the attributes a declarative base reads as settings.
var baseSettings = map[string]bool{"metadata": true, "registry": true, "type_annotation_map": true, "query_class": true}

// plainAttribute reports a repository class whose instances are no mapped
// property: every base is such a class, the builtin object, or
// SQLAlchemy's index_property or hybrid_property, whose SQL is used only
// where a statement names the attribute.
func (l *linker) plainAttribute(k classKey, depth int) bool {
	p := l.in.Python[k.file].Python
	if depth > 10 || p == nil || k.scope >= len(p.Scopes) {
		return false
	}
	for _, base := range p.Scopes[k.scope].Bindings[k.name].Bases {
		name := baseName(base)
		if name == "" {
			return false
		}
		r := l.resolveName(k.file, k.scope, name)
		switch {
		case r.class != nil && l.plainAttribute(*r.class, depth+1):
		case r.canonical == "builtins.object" || r.canonical == "sqlalchemy.ext.indexable.index_property" || r.canonical == "sqlalchemy.ext.hybrid.hybrid_property":
		default:
			return false
		}
	}
	return true
}

// relationshipKeywords are the relationship() parameters that leave its
// join condition to the foreign keys.
var relationshipKeywords = map[string]bool{"back_populates": true, "backref": true, "lazy": true, "uselist": true, "cascade": true,
	"passive_deletes": true, "passive_updates": true, "order_by": true, "viewonly": true, "overlaps": true, "secondary": true,
	"innerjoin": true, "single_parent": true, "doc": true, "info": true, "collection_class": true, "sync_backref": true,
	"cascade_backrefs": true, "init": true, "repr": true, "default": true, "default_factory": true, "compare": true, "kw_only": true, "hash": true,
	"active_history": true, "enable_typechecks": true, "distinct_target_key": true, "bake_queries": true, "omit_join": true, "load_on_pending": true}

// relationshipFacts lists a class's relationships by name: the target's
// table, the secondary table, and local_key when the relationship is
// many-to-one over one foreign key of the class's own table. Then
// SQLAlchemy compares it (Item.owner == user) by that key and reads no other
// table. target is null when it, or how it is joined, is not read.
func (l *linker) relationshipFacts(k classKey, t *table) []map[string]any {
	mro, why := l.mro(k, 0)
	if why != "" {
		return nil
	}
	seen := map[string]bool{}
	var out []map[string]any
	for _, e := range mro {
		if e.key == nil || l.classes[*e.key] == nil {
			continue
		}
		for _, rel := range l.relationships(l.classes[*e.key]) {
			if seen[rel.m.Name] {
				continue
			}
			seen[rel.m.Name] = true
			f := map[string]any{"name": rel.m.Name, "target": nil}
			out = append(out, f)
			plain := true
			for _, kwd := range rel.call.Keywords {
				plain = plain && relationshipKeywords[kwd.Name]
			}
			target, ok := l.relTarget(rel, t.g)
			tt := (*table)(nil)
			if ok {
				tt = l.ownerTable(target, 0)
			}
			if !plain || tt == nil || tt.refused != "" || tt.g != t.g {
				continue
			}
			if v, has := kw(rel.call, "secondary"); has {
				id, ok := l.secondaryTable(rel.owner, t.g, v)
				if !ok {
					continue
				}
				f["secondary"] = id
			} else if tt != t && t.parent == nil && keysTo(t, tt) == 1 && keysTo(tt, t) == 0 {
				f["local_key"] = true
			}
			f["target"] = tt.identity
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out
}

// keysTo counts a table's foreign keys to another; a column whose keys are
// not read counts as two (their number is not known).
func keysTo(t, to *table) int {
	n := 0
	seen := map[string]bool{}
	for _, c := range t.columns {
		if c.fkUnknown {
			n += 2
		}
		for _, fk := range c.fks {
			key := strings.Join(fk.Columns, ",")
			if fk.Table == to.name && sameSchema(fk.Schema, to.schema) && (key == "" || !seen[key]) {
				seen[key] = true
				n++
			}
		}
	}
	return n
}

// queryAttribute says how a class has a query attribute: "default" for
// Flask-SQLAlchemy's Model.query and for one set once, for the class or a
// base, by <scoped session>.query_property(); "custom" when it uses a query
// class of the repository; "unread" when a query attribute is set in a way
// that is not read; "" when the class has none, or binds the name itself.
func (l *linker) queryAttribute(k classKey, g *group) string {
	order, why := l.mro(k, 0)
	if why != "" {
		return ""
	}
	out, custom := "", g.kind == groupFlask && g.queryClass
	if g.kind == groupFlask {
		out = "default"
	}
	for _, e := range order {
		if e.opaque {
			return ""
		}
		if e.key == nil {
			continue
		}
		p := l.in.Python[e.key.file].Python
		if p == nil || e.key.scope >= len(p.Scopes) {
			return ""
		}
		body := p.Scopes[e.key.scope].Bindings[e.key.name].ClassScope
		if body <= 0 || body >= len(p.Scopes) {
			return ""
		}
		if b, own := p.Scopes[body].Bindings["query"]; own {
			if v := l.bodyValue(*e.key, "query"); v != nil && b.Count == 1 {
				return l.queryProperty(e.key.file, e.key.scope, *v)
			}
			return ""
		}
		if _, own := p.Scopes[body].Bindings["query_class"]; own {
			custom = true
		}
		custom = custom || l.assignedQuery("class:"+e.id()+".query_class") != ""
		if v := l.assignedQuery("class:" + e.id()); v != "" {
			return v
		}
	}
	if v := l.assignedQuery("group:" + g.key); v != "" {
		return v
	}
	if out != "" && custom {
		return "custom"
	}
	return out
}

func (l *linker) bodyValue(k classKey, name string) *facts.PythonModelExpr {
	cr := l.classes[k]
	if cr == nil {
		return nil
	}
	for i := range cr.rec.Members {
		if m := &cr.rec.Members[i]; m.Name == name && (m.Kind == "assign" || m.Kind == "annotated") && m.Value != nil && m.Value.Kind == "call" && strings.HasSuffix(m.Value.Name, ".query_property") {
			return m.Value
		}
	}
	return nil
}

// queryProperty reads <session>.query_property([query class]).
func (l *linker) queryProperty(file string, scope int, v facts.PythonModelExpr) string {
	session, ok := strings.CutSuffix(v.Name, ".query_property")
	if v.Kind != "call" || !ok {
		return "unread"
	}
	callee, _, _, ok := l.callBinding(l.resolveName(file, scope, session).binding)
	switch {
	case !ok || callee != "sqlalchemy.orm.scoped_session":
		return "unread"
	case len(v.Args)+len(v.Keywords) > 0:
		return "custom"
	}
	return "default"
}

// assignedQuery is what the assignments <X>.query = ... of the repository
// make of the query attribute of a class or a declarative base; several, or
// one that runs only on some path, are not read.
func (l *linker) assignedQuery(key string) string {
	if l.queryAssigned == nil {
		l.queryAssigned = map[string]string{}
		for _, file := range facts.Paths(l.in.Python) {
			p := l.in.Python[file].Python
			if p == nil || p.Models == nil || !p.ModelsValid() {
				continue
			}
			for _, a := range p.Models.QueryAttributes {
				r := l.resolveName(file, 0, a.Receiver)
				target := ""
				if r.class != nil {
					target = "class:" + mroEntry{key: r.class}.id()
				} else if callee, _, bfile, ok := l.callBinding(r.binding); ok && declarativeBaseCallee(callee) {
					target = "group:base:" + bfile + "#" + r.binding.Name
				}
				if target == "" {
					continue
				}
				if a.Attribute == "query_class" {
					l.queryAssigned[target+".query_class"] = "custom"
					continue
				}
				v := l.queryProperty(file, 0, a.Value)
				if _, twice := l.queryAssigned[target]; twice || a.Conditional {
					v = "unread"
				}
				l.queryAssigned[target] = v
			}
		}
	}
	return l.queryAssigned[key]
}
