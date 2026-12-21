package sqlalchemy

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// site is SA-X2 (X1 and L8 of python-models.md): a post-definition
// mutation site or DDL hook takes completeness away from the tables it
// may reach, never adds a fact. A site that resolves to no table read
// here (another front end's class, a value) changes nothing; one that does
// not resolve reaches every production table.
func (l *linker) site(file string, s facts.PythonModelSite) {
	tag("SA-X2")
	test := testscope.Classify(file, l.in.Tests) == testscope.Test
	var targets []*table
	resolved := true
	switch s.Kind {
	case "constraint_call":
		for _, a := range s.Args {
			list := []facts.PythonModelExpr{a}
			if a.Kind == "list" || a.Kind == "tuple" {
				list = a.Args
			}
			for _, x := range list {
				if x.Kind == "literal" && x.LitKind == "str" {
					continue
				}
				ts, ok := l.siteReceiver(file, s.Scope, x.Name)
				if !ok {
					resolved = false
				}
				targets = append(targets, ts...)
			}
		}
	default:
		targets, resolved = l.siteReceiver(file, s.Scope, s.Receiver.Name)
	}
	if !resolved {
		if test {
			return
		}
		targets = nil
		for _, g := range l.order {
			for _, t := range g.tables {
				if !t.test {
					targets = append(targets, t)
				}
			}
		}
	}
	why := fmt.Sprintf("%s at %s:%d", s.Kind, file, s.Line)
	for _, t := range targets {
		if test && !t.test {
			continue
		}
		switch s.Kind {
		case "ddl_hook":
			t.ddlHooks = true
		case "attribute_assign":
			if identityTarget(s.Receiver.Name) {
				if t.refused == "" {
					t.refused = why + " may rename the table, its schema or a column"
					l.notClaimed(t.file, t.modelLine, "model table "+t.model, "SA-X2", t.refused)
				}
				continue
			}
			t.partial("SA-X2", file, s.Line, why, true, true)
			t.elementsUnknown, t.pkOpen = true, true
			for _, c := range t.columns {
				c.fkUnknown = true
			}
		case "append_column":
			t.partial("SA-X2", file, s.Line, why, true, true)
			t.pkOpen = true
			for _, c := range t.columns {
				c.fkUnknown = true
			}
		default:
			// append_constraint, set_add and constraint_call add a
			// constraint; what it may change depends on its kind
			// (Revision 3.1 of python-models.md).
			t.partial("SA-X2", file, s.Line, why, false, true)
			kind := l.siteConstraint(file, s)
			if kind == "primary_key" || kind == "unknown" {
				t.pkOpen = true
			}
			if kind == "foreign_key" || kind == "unknown" {
				for _, c := range t.columns {
					c.fkUnknown = true
				}
			}
		}
	}
}

// siteConstraint proves the kind of constraint a site adds: a resolved
// UniqueConstraint, Index or CheckConstraint call leaves the primary key
// and the foreign keys alone ("other"); a PrimaryKeyConstraint or
// ForeignKeyConstraint changes one of them; anything else is "unknown".
func (l *linker) siteConstraint(file string, s facts.PythonModelSite) string {
	var e *facts.PythonModelExpr
	switch s.Kind {
	case "constraint_call":
		e = &facts.PythonModelExpr{Kind: "call", Name: s.Receiver.Name}
	case "append_constraint", "set_add":
		if len(s.Args) != 1 || len(s.Keywords) != 0 || s.Args[0].Kind != "call" {
			return "unknown"
		}
		e = &s.Args[0]
	default:
		return "unknown"
	}
	switch l.canon(file, s.Scope, e) {
	case "sqlalchemy.UniqueConstraint", "sqlalchemy.Index", "sqlalchemy.CheckConstraint":
		return "other"
	case "sqlalchemy.PrimaryKeyConstraint":
		return "primary_key"
	case "sqlalchemy.ForeignKeyConstraint":
		return "foreign_key"
	}
	return "unknown"
}

// identityTarget reports an attribute assignment that may change a
// table's name, schema or fullname or a column's name or key (Rev 3.2 of
// python-models.md): anything but a value attribute of a column or a
// table attribute that keeps the identity.
func identityTarget(dotted string) bool {
	if dotted == "" {
		return true
	}
	parts := strings.Split(dotted, ".")
	rest := parts[1:]
	for i, p := range parts {
		if p == "__table__" {
			rest = parts[i+1:]
			break
		}
	}
	switch {
	case len(rest) == 1:
		return !tableKeepAttrs[rest[0]]
	case len(rest) >= 3 && (rest[0] == "c" || rest[0] == "columns"):
		return !columnKeepAttrs[rest[2]]
	}
	return true
}

var tableKeepAttrs = map[string]bool{"comment": true, "info": true, "primary_key": true, "indexes": true, "constraints": true, "foreign_keys": true}

var columnKeepAttrs = map[string]bool{"nullable": true, "type": true, "default": true, "server_default": true, "onupdate": true,
	"server_onupdate": true, "primary_key": true, "index": true, "unique": true, "autoincrement": true, "comment": true,
	"doc": true, "info": true, "foreign_keys": true}

// siteReceiver resolves a site's receiver to tables: `C.__table__...` or
// `C.<attr>` for a mapped class, `t...` for a Core table binding. ok is
// false when the head does not resolve; a head that resolves to anything
// this front end does not read (another front end's class, a module) is
// ok with no tables.
func (l *linker) siteReceiver(file string, scope int, dotted string) ([]*table, bool) {
	if dotted == "" {
		return nil, false
	}
	head := strings.Split(dotted, ".")[0]
	r := l.resolveName(file, scope, head)
	switch {
	case r.class != nil:
		ci := l.classify(*r.class)
		if ci.state != stMapped && ci.state != stRefused {
			return nil, ci.state == stPlain
		}
		if t := l.ownerTable(*r.class, 0); t != nil {
			return []*table{t}, true
		}
		if l.decide(*r.class).unknown == "" {
			return nil, true
		}
		// A class whose decision is not known may be a single-table
		// subclass: its __table__ is the mapped base's.
		mro, why := l.mro(*r.class, 0)
		if why != "" {
			return nil, false
		}
		for i := 1; i < len(mro); i++ {
			if mro[i].key != nil && l.roleOf(mro[i], i) == roleMapped {
				if t := l.ownerTable(*mro[i].key, 0); t != nil {
					return []*table{t}, true
				}
				break
			}
		}
		return nil, true
	case r.canonical != "":
		return nil, true
	}
	b := r.binding
	if b.File == "" || b.External {
		return nil, false
	}
	if t := l.coreBindings[b.File+"#"+b.Name]; t != nil {
		return []*table{t}, true
	}
	return nil, false
}
