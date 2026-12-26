package sqlalchemy

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
)

// record converts a table into the kit's record; the kit then resolves its
// foreign keys within the group (SA-L2), compares it with migration sets
// (SA-L3) and emits it (SA-L1).
func (t *table) record(l *linker) *models.Table {
	attrs := map[string]any{"ddl_hooks": t.ddlHooks}
	if t.cls != nil {
		attrs["class"] = t.cls.rec.Identity
		attrs["form"] = "declarative"
		if t.parent != nil {
			// Joined inheritance: the parent's table (null when its
			// table is not known). Code-to-table linking reads it.
			attrs["inherits"] = l.inheritedTable(*t.parent)
		}
		for k, v := range l.classLoads(t.cls.key, t) {
			attrs[k] = v
		}
		if list := l.singleTable(t); len(list) > 0 {
			// The single-table subclasses whose rows the table holds.
			attrs["single_table"] = list
		}
	} else {
		attrs["form"] = "core"
	}
	r := &models.Table{
		Identity: t.identity, File: t.file, Name: t.name, Model: t.model, ModelLine: t.modelLine,
		ModelIdentity: t.modelIdentity, Span: t.span, Schema: t.schema, SchemaKnown: t.schemaKnown, Test: t.test,
		ColumnsComplete: t.colsComplete, ConstraintsComplete: t.consComplete, PrimaryKeyOpen: t.pkOpen,
		ElementsUnknown: t.elementsUnknown, Reasons: t.reasons, Uniques: t.uniques, Indexes: t.indexes, Checks: t.checks,
		Attributes: attrs, ByName: map[string]*models.Column{},
	}
	if len(t.checks) > 0 {
		// CHECK constraints are listed as written; the oracle does not
		// compare them.
		r.Verification = models.VerificationMapped
	}
	if t.pkc && !t.pkOpen {
		r.PrimaryKey = append([]string(nil), t.pkOrder...)
	}
	single := map[string]map[string]bool{"unique": {}, "index": {}}
	for _, u := range t.uniques {
		if cols, _ := u["columns"].([]string); len(cols) == 1 {
			single["unique"][cols[0]] = true
		}
	}
	for _, ix := range t.indexes {
		cols, _ := ix["columns"].([]string)
		if len(cols) == 1 {
			single["index"][cols[0]] = true
			if ix["unique"] == true {
				single["unique"][cols[0]] = true
			}
		}
	}
	for _, c := range t.columns {
		rc := c.record(t, single)
		r.Columns = append(r.Columns, rc)
		r.ByName[rc.Name] = rc
	}
	return r
}

// assumedName is the inferred tier of a column whose name rests on SA-V7,
// with the assumption's text for the column's call.
func (c *column) assumedName() *models.Inferred {
	return &models.Inferred{Assumes: []string{"SA-V7"}, Texts: []string{strings.Replace(columnNameText, "<file:line>", fmt.Sprintf("%s:%d", c.file, c.line), 1)},
		Evidence: "unchecked", Confidence: 0.3}
}

// record converts one column; single holds the single-column unique
// constraints and indexes the table lists.
func (c *column) record(t *table, single map[string]map[string]bool) *models.Column {
	rc := &models.Column{Name: c.name, Attribute: c.attr, File: c.file, Line: c.line, Reasons: append([]models.Reason(nil), c.reasons...),
		Attributes: map[string]any{"type": nil, "length": nil, "timezone": nil, "precision": nil, "scale": nil, "nullable": nil,
			"primary_key": nil, "index": nil, "unique": nil, "default": nil, "server_default": nil},
		Claims: map[string]models.ClaimSource{}}
	claim := func(fact string, v any, row string) {
		if v == nil {
			return
		}
		rc.Attributes[fact] = v
		rc.Claims[fact] = models.ClaimSource{Row: row}
	}
	claim("name", c.name, c.nameRow)
	// Type facts per dialect (T1, SA-C1, SA-C2, SA-C4).
	for _, d := range Dialects {
		for fact, v := range c.types[d] {
			rc.SetDialectFact(d, fact, v, models.ClaimSource{Row: c.typeRow})
		}
	}
	// Primary key (SA-C5, SA-X1).
	pk := c.pk
	switch {
	case c.inPKC:
		pk = boolp(true)
		claim("primary_key", true, "SA-X1")
	case t.pkOpen:
		pk = nil
		rc.Reasons = append(rc.Reasons, models.Reason{Row: "SA-X1", Fact: models.Fact("primary_key"), File: c.file, Line: c.line, Reason: "the table's primary key is not known"})
	case pk != nil:
		claim("primary_key", *pk, "SA-C5")
	}
	// Nullability (SA-C3): one value, or per dialect for a primary key
	// that is nullable in the metadata.
	switch v, why, perDialect := c.nullableFact(pk); {
	case why != "":
		rc.Reasons = append(rc.Reasons, models.Reason{Row: "SA-C3", Fact: models.Fact("nullable"), File: c.file, Line: c.line, Reason: why})
	case perDialect:
		tag("SA-C3")
		for _, d := range Dialects {
			rc.SetDialectFact(d, "nullable", d == "sqlite", models.ClaimSource{Row: "SA-C3"})
		}
	default:
		tag("SA-C3")
		claim("nullable", v, "SA-C3")
	}
	// index and unique (SA-C5): the column's own flag; false only when the
	// table's constraint set is complete and lists no single-column one.
	for _, f := range []struct {
		name string
		v    *bool
	}{{"index", c.index}, {"unique", c.unique}} {
		switch {
		case f.v == nil:
		case *f.v:
			claim(f.name, true, "SA-C5")
		case t.consComplete && !t.elementsUnknown && !single[f.name][c.name]:
			claim(f.name, false, "SA-C5")
		}
	}
	// Python-side default (SA-C5); the oracle cannot see it: mapped.
	if c.defaultKind != nil {
		rc.Attributes["default"] = c.defaultKind
		rc.Claims["default"] = models.ClaimSource{Row: "SA-C5", Verification: models.VerificationMapped}
		if c.defaultKind == "scalar" {
			rc.Attributes["default_value"] = c.defaultValue
		}
	}
	// Server default per dialect (SA-C5).
	for _, d := range Dialects {
		switch {
		case !c.serverDefault && c.unreadServer:
			// An unread part of the call may set one (SA-M10).
		case c.serverDefault:
			rc.SetDialectFact(d, "server_default", true, models.ClaimSource{Row: "SA-C5"})
			if c.serverDefaultText != nil {
				rc.SetDialectFact(d, "server_default_text", *c.serverDefaultText, models.ClaimSource{Row: "SA-C5"})
			}
		case d == "postgresql" && (c.autoincrement || c.intLike && (pk == nil || *pk)):
			// A SERIAL primary key (or autoincrement=) has a sequence
			// default on postgresql: not claimed.
		default:
			rc.SetDialectFact(d, "server_default", false, models.ClaimSource{Row: "SA-C5"})
		}
	}
	if c.nameAssumed != "" {
		rc.Inferred = c.assumedName()
		rc.Claims["name"] = models.ClaimSource{Row: "SA-M10", Verification: models.VerificationMapped}
	}
	if c.unreadArg != "" && len(c.fks) > 0 && !c.fkUnknown {
		rc.Reasons = append(rc.Reasons, models.Reason{Row: "SA-M10", Fact: models.Fact("foreign_keys"), File: c.file, Line: c.line, Reason: c.unreadArg + ", which may add another foreign key"})
	}
	if c.fkUnknown || c.unreadArg != "" && len(c.fks) == 0 {
		rc.ForeignKeysUnknown = true
	} else {
		rc.Claims["foreign_keys"] = models.ClaimSource{Row: "SA-C6"}
		for _, fk := range c.fks {
			x := *fk
			rc.ForeignKeys = append(rc.ForeignKeys, &x)
		}
	}
	return rc
}

// nullableFact is SA-C3: nullable= when literal, a PrimaryKeyConstraint's
// columns not null, else the annotation's optionality, else not
// primary_key. A primary key that is nullable in the metadata (an
// optional or nullable=True primary key) differs by dialect (perDialect):
// create_all leaves it nullable on sqlite, and postgresql makes every
// primary key column NOT NULL (oracle cases f1_optional_pk,
// sa_c3_dialect_nullable). When whether the column is a primary key is
// not known, neither value is.
func (c *column) nullableFact(pk *bool) (v any, why string, perDialect bool) {
	const pkUnknown = "nullable in the metadata, and whether the column is a primary key (not null on postgresql) is not known"
	switch {
	case c.nullableKw:
		if c.nullable == nil {
			return nil, "nullable= is not a literal", false
		}
		if *c.nullable {
			if pk == nil {
				return nil, pkUnknown, false
			}
			if *pk {
				return nil, "", true
			}
		}
		return *c.nullable, "", false
	case c.nullableOpen != "":
		return nil, c.nullableOpen, false
	case c.inPKC:
		return false, "", false
	case c.typeOpen != "" && (pk == nil || !*pk) && (c.optional == nil || *c.optional):
		// An unread positional argument may be an Identity, which makes
		// the column not null.
		return nil, c.typeOpen, false
	case c.annotated:
		if c.optional == nil {
			return nil, "the annotation's optionality is not read", false
		}
		if !*c.optional {
			return false, "", false
		}
		if pk == nil {
			return nil, pkUnknown, false
		}
		if *pk {
			return nil, "", true
		}
		return true, "", false
	case pk == nil:
		return nil, "primary_key is not known", false
	}
	return !*pk, "", false
}

// inheritedTable is the table a joined-inheritance class's parent maps to:
// the parent's own table, or the table its single-table parent joins; nil
// when it is not known or not claimed.
func (l *linker) inheritedTable(k classKey) any {
	for i := 0; i < 64; i++ {
		d, ok := l.built[k]
		if !ok || d.unknown != "" || d.failed {
			return nil
		}
		if d.table != nil {
			if d.table.refused != "" {
				return nil
			}
			return d.table.identity
		}
		if d.parent == nil {
			return nil
		}
		k = *d.parent
	}
	return nil
}
