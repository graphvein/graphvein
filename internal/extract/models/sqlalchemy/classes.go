package sqlalchemy

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// cstate is a class's place in a declarative mapping.
type cstate int

const (
	// stUnknown: a base does not resolve; the class is not discovered.
	stUnknown cstate = iota
	// stPlain: not declarative (a plain class, an external chain).
	stPlain
	// stRoot: a declarative base; it owns a group.
	stRoot
	// stAbstract: a declarative class with `__abstract__ = True`.
	stAbstract
	// stMapped: a mapped class (a table or a single-table subclass).
	stMapped
	// stRefused: declarative, but a row refuses it (D or a marker).
	stRefused
)

type cinfo struct {
	state     cstate
	g         *group
	row, why  string
	computing bool
	// dataclass marks MappedAsDataclass in the bases' chain.
	dataclass bool
}

// baseKinds of one base expression.
type baseKind int

const (
	bkUnresolved baseKind = iota
	bkExtNone             // an external class without SQLAlchemy members (object, typing.Generic)
	bkExtUnknown          // any other external class: its members are not read
	bkRootSA              // DeclarativeBase, DeclarativeBaseNoMeta
	bkDataclass           // MappedAsDataclass
	bkGroup               // db.Model or a name bound by declarative_base()
	bkRepo                // a repository class
	bkU1                  // DeferredReflection, a name bound by automap_base()
	bkRefused             // a declarative base form SA-K1 refuses
)

type baseRef struct {
	kind baseKind
	key  classKey
	g    *group
	ext  string
	why  string
	// names are the names an audited external mixin defines (SA-K4).
	names []string
}

var extNoMembers = map[string]bool{"builtins.object": true, "typing.Generic": true}

// baseOf resolves one base expression of a class.
func (l *linker) baseOf(cr *classRec, b facts.PythonModelExpr) baseRef {
	if b.Kind != "name" && b.Kind != "subscript" || b.Name == "" {
		return baseRef{kind: bkUnresolved, why: "a base that is not a dotted name"}
	}
	if i := strings.LastIndex(b.Name, "."); i > 0 && b.Name[i+1:] == "Model" {
		if g := l.dbInstance(cr.file, cr.rec.Scope, b.Name[:i]); g != nil {
			return baseRef{kind: bkGroup, g: g, ext: "flask_sqlalchemy.Model"}
		}
	}
	r := l.resolveName(cr.file, cr.rec.Scope, b.Name)
	switch {
	case r.canonical == "sqlalchemy.orm.DeclarativeBase" || r.canonical == "sqlalchemy.orm.DeclarativeBaseNoMeta":
		return baseRef{kind: bkRootSA, ext: r.canonical}
	case r.canonical == "sqlalchemy.orm.MappedAsDataclass":
		return baseRef{kind: bkDataclass, ext: r.canonical}
	case r.canonical == "sqlalchemy.ext.declarative.DeferredReflection":
		return baseRef{kind: bkU1, ext: r.canonical, why: "DeferredReflection"}
	case extNoMembers[r.canonical]:
		return baseRef{kind: bkExtNone, ext: r.canonical}
	case auditedMixins[r.canonical].pkg != "":
		a := auditedMixins[r.canonical]
		if ok, why := l.audited(cr.file, a); !ok {
			return baseRef{kind: bkExtUnknown, ext: r.canonical, why: why}
		}
		tag("SA-K4")
		return baseRef{kind: bkExtNone, ext: r.canonical, names: a.names}
	case r.canonical != "":
		return baseRef{kind: bkExtUnknown, ext: r.canonical}
	case r.class != nil:
		return baseRef{kind: bkRepo, key: *r.class}
	}
	// A name bound to a call: declarative_base() / automap_base().
	callee, call, file, ok := l.callBinding(r.binding)
	if !ok {
		return baseRef{kind: bkUnresolved, why: "base " + b.Name + " does not resolve"}
	}
	switch callee {
	case "sqlalchemy.orm.declarative_base", "sqlalchemy.ext.declarative.declarative_base":
		return baseRef{kind: bkGroup, g: l.declarativeBase(r.binding, file, call)}
	case "sqlalchemy.ext.automap.automap_base":
		return baseRef{kind: bkU1, why: "automap_base()"}
	case "sqlalchemy.orm.registry.generate_base":
		return baseRef{kind: bkRefused, why: "registry().generate_base()"}
	}
	return baseRef{kind: bkUnresolved, why: "base " + b.Name + " is bound to a call the rows do not read"}
}

func declarativeBaseCallee(callee string) bool {
	return callee == "sqlalchemy.orm.declarative_base" || callee == "sqlalchemy.ext.declarative.declarative_base"
}

// declarativeBase returns the group of a name bound to declarative_base()
// in file, made on first use.
func (l *linker) declarativeBase(b python.Binding, file string, call callText) *group {
	key := "base:" + file + "#" + b.Name
	g := l.groups[key]
	if g != nil {
		return g
	}
	g = l.newGroup(key, file, b.Name, groupBase)
	for _, k := range call.keywords {
		if k == "metadata" {
			l.useMetadata(g, file, 0, call.values[k], l.bindingLine(b))
			continue
		}
		g.refuse("SA-K1", file, l.bindingLine(b), "declarative_base() keyword "+k+" is not read")
	}
	if call.positional > 0 || call.splat {
		g.refuse("SA-K1", file, l.bindingLine(b), "declarative_base() arguments the rows do not read")
	}
	return g
}

// classify places a class in a declarative mapping (SA-K1's discovery).
func (l *linker) classify(k classKey) *cinfo {
	if ci, ok := l.info[k]; ok {
		if ci.computing {
			return &cinfo{state: stUnknown, why: "cyclic bases"}
		}
		return ci
	}
	ci := &cinfo{computing: true}
	l.info[k] = ci
	defer func() { ci.computing = false }()
	cr := l.classes[k]
	if cr == nil {
		// No record: G2 records every class with a base, keyword or
		// decorator, so this one has none.
		ci.state = stPlain
		return ci
	}
	var groups []*group
	root, unknown, u1, refused := false, "", "", ""
	for _, b := range cr.rec.Bases {
		br := l.baseOf(cr, b)
		switch br.kind {
		case bkUnresolved:
			unknown = br.why
		case bkRootSA:
			root = true
		case bkDataclass:
			ci.dataclass = true
		case bkGroup:
			groups = appendGroup(groups, br.g)
		case bkU1:
			u1 = br.why
		case bkRefused:
			refused = br.why
		case bkRepo:
			bi := l.classify(br.key)
			ci.dataclass = ci.dataclass || bi.dataclass
			switch bi.state {
			case stRoot, stAbstract, stMapped:
				groups = appendGroup(groups, bi.g)
			case stRefused:
				if bi.g != nil {
					groups = appendGroup(groups, bi.g)
				}
				if refused == "" {
					refused = "a base is refused (" + bi.why + ")"
				}
			case stUnknown:
				unknown = bi.why
			}
		}
	}
	switch {
	case u1 != "":
		ci.state, ci.row, ci.why = stRefused, "SA-U1", "tables defined at run time ("+u1+"), not read"
		return ci
	case root && len(groups) == 0:
		key := "base:" + cr.file + "#" + cr.rec.Name
		g := l.groups[key]
		if g == nil {
			g = l.newGroup(key, cr.file, cr.rec.Name, groupBase)
			l.rootMembers(g, cr)
		}
		ci.state, ci.g = stRoot, g
		return ci
	case root || len(groups) > 1:
		ci.state, ci.row, ci.why = stRefused, "SA-K1", "bases from more than one declarative base"
		if len(groups) > 0 {
			ci.g = groups[0]
		}
		return ci
	case refused != "":
		ci.state, ci.row, ci.why = stRefused, "SA-K1", refused
		if len(groups) > 0 {
			ci.g = groups[0]
		}
		return ci
	case len(groups) == 0 && unknown != "":
		ci.state, ci.why = stUnknown, unknown
		return ci
	case len(groups) == 0:
		ci.state = stPlain
		return ci
	}
	ci.g = groups[0]
	ci.state = stMapped
	for _, m := range cr.rec.Members {
		if m.Name != "__abstract__" || m.Kind != "assign" && m.Kind != "annotated" {
			continue
		}
		if m.Value != nil && m.Value.Kind == "literal" && m.Value.LitKind == "bool" {
			if m.Value.Literal == "True" {
				ci.state = stAbstract
			}
		} else {
			ci.state, ci.row, ci.why = stRefused, "D", "__abstract__ is not a literal"
		}
	}
	return ci
}

func appendGroup(gs []*group, g *group) []*group {
	for _, x := range gs {
		if x == g {
			return gs
		}
	}
	return append(gs, g)
}

// rootMembers reads a declarative base's own settings: `metadata =
// <MetaData binding>` (SA-K1), `type_annotation_map` (SA-K2), `registry`
// (refused); its column members are copied like a mixin's (SA-M5).
func (l *linker) rootMembers(g *group, cr *classRec) {
	for _, m := range cr.rec.Members {
		switch {
		case m.Name == "metadata" && (m.Kind == "assign" || m.Kind == "annotated"):
			if m.Value == nil || m.Value.Kind != "name" {
				g.refuse("SA-K1", cr.file, m.Line, "metadata is not a name of a MetaData binding")
				continue
			}
			l.useMetadataName(g, cr.file, cr.rec.Scope, m.Value.Name, m.Line)
		case m.Name == "type_annotation_map" && (m.Kind == "assign" || m.Kind == "annotated"):
			l.typeAnnotationMap(g, cr, m)
		case m.Name == "registry" || m.Name == "__tablename__" || m.Name == "__table__" || m.Name == "__table_args__":
			g.refuse("SA-K1", cr.file, m.Line, "declarative base member "+m.Name+" is not read")
		}
	}
	if len(cr.rec.Decorators) > 0 || len(cr.rec.Keywords) > 0 {
		g.refuse("SA-K1", cr.file, cr.rec.Line, "a decorated declarative base or one with class keywords")
	}
	if cr.rec.Conditional {
		g.refuse("SA-K1", cr.file, cr.rec.Line, "a conditional declarative base")
	}
}

// useMetadataName points a group's metadata at a module-level MetaData
// binding, so Core tables on that binding join the group (SA-K1).
func (l *linker) useMetadataName(g *group, file string, scope int, name string, line int) {
	r := l.resolveName(file, scope, name)
	callee, call, bfile, ok := l.callBinding(r.binding)
	if !ok || callee != "sqlalchemy.MetaData" {
		g.refuse("SA-K1", file, line, "metadata "+name+" is not a module-level MetaData() binding")
		return
	}
	key := "md:" + bfile + "#" + r.binding.Name
	if other := l.mdOwner(key); other != nil && other != g {
		g.refuse("SA-K1", file, line, "metadata "+name+" is shared with another declarative base")
		return
	}
	l.groups[key] = g
	g.metadata = key
	if l.conventionKeys[key] {
		g.namesUnknown = true
	}
	l.metadataSettings(g, bfile, l.bindingLine(r.binding), call)
}

func (l *linker) mdOwner(key string) *group { return l.groups[key] }

// useMetadata reads a `metadata=<name>` keyword value text.
func (l *linker) useMetadata(g *group, file string, scope int, value string, line int) {
	value = strings.TrimSpace(value)
	for i := 0; i < len(value); i++ {
		if !isIdent(value[i], i == 0) && value[i] != '.' {
			g.refuse("SA-K1", file, line, "metadata= is not a name")
			return
		}
	}
	l.useMetadataName(g, file, scope, value, line)
}

// metadataSettings reads MetaData(...)'s keywords: naming_convention makes
// the constraint and index names unknown (Q10); any other argument (a
// default schema, an unread binding) refuses the group.
func (l *linker) metadataSettings(g *group, file string, line int, call callText) {
	for _, k := range call.keywords {
		if k == "naming_convention" {
			g.namesUnknown = true
			g.convention, g.conventionFile = call.values[k], file
			continue
		}
		g.refuse("SA-K1", file, line, "MetaData() keyword "+k+" is not read")
	}
	if call.positional > 0 || call.splat {
		g.refuse("SA-K1", file, line, "MetaData() arguments the rows do not read")
	}
}

// mroEntry is one class of a method resolution order: a repository class
// (key) or an external one (ext; "?" for an external class whose members
// are not read).
type mroEntry struct {
	key    *classKey
	ext    string
	opaque bool // external, members unread
	// names are the names an audited external mixin defines (SA-K4).
	names []string
	// why says why an external class is not read, when known.
	why string
}

func (e mroEntry) id() string {
	if e.key != nil {
		return "c:" + e.key.file + "#" + fmt.Sprint(e.key.scope) + "#" + e.key.name
	}
	return "x:" + e.ext
}

// mro computes a repository class's C3 linearisation over repository
// classes and external leaves; object is left out.
func (l *linker) mro(k classKey, depth int) ([]mroEntry, string) {
	if depth > 30 {
		return nil, "base chain deeper than 30"
	}
	self := mroEntry{key: &k}
	cr := l.classes[k]
	if cr == nil {
		return []mroEntry{self}, ""
	}
	var seqs [][]mroEntry
	var direct []mroEntry
	for _, b := range cr.rec.Bases {
		br := l.baseOf(cr, b)
		var e mroEntry
		var sub []mroEntry
		switch br.kind {
		case bkRepo:
			key := br.key
			e = mroEntry{key: &key}
			s, why := l.mro(key, depth+1)
			if why != "" {
				return nil, why
			}
			sub = s
		case bkExtNone:
			if br.ext == "builtins.object" {
				continue
			}
			e = mroEntry{ext: br.ext, names: br.names}
			sub = []mroEntry{e}
		case bkExtUnknown:
			e = mroEntry{ext: br.ext, opaque: true, why: br.why}
			sub = []mroEntry{e}
		case bkRootSA, bkDataclass, bkGroup:
			e = mroEntry{ext: "sa:" + br.ext}
			if br.kind == bkGroup && br.g != nil {
				e = mroEntry{ext: "group:" + br.g.key}
			}
			sub = []mroEntry{e}
		default:
			return nil, "a base that does not resolve"
		}
		seqs = append(seqs, sub)
		direct = append(direct, e)
	}
	seqs = append(seqs, direct)
	out := []mroEntry{self}
	for {
		var nonEmpty [][]mroEntry
		for _, s := range seqs {
			if len(s) > 0 {
				nonEmpty = append(nonEmpty, s)
			}
		}
		if len(nonEmpty) == 0 {
			return out, ""
		}
		var pick *mroEntry
		for _, s := range nonEmpty {
			cand := s[0]
			inTail := false
			for _, t := range nonEmpty {
				for _, x := range t[1:] {
					if x.id() == cand.id() {
						inTail = true
					}
				}
			}
			if !inTail {
				pick = &cand
				break
			}
		}
		if pick == nil {
			return nil, "no consistent method resolution order"
		}
		out = append(out, *pick)
		for i, s := range nonEmpty {
			if len(s) > 0 && s[0].id() == pick.id() {
				nonEmpty[i] = s[1:]
			}
		}
		seqs = nonEmpty
	}
}

// decision is a mapped class's table decision.
type decision struct {
	cls *classRec
	g   *group
	// table is the class's own table (nil when it has none).
	table *table
	// parent is the mapped class a single-table subclass joins.
	parent *classKey
	// contrib are a single-table subclass's columns for its parent's table.
	contrib []*column
	// contribPartial holds the reasons its contribution is not complete.
	contribPartial []models.Reason
	// tableArgs is set when a single-table subclass states __table_args__.
	tableArgsLine int
	// unknown is set when the decision is not known: the class may still
	// add columns to a mapped parent's table.
	unknown string
	// failed is set for a proven import failure (SA-P1).
	failed bool
	// computing guards recursion.
	computing bool
}

// class discovers one class record and, for a mapped class, decides it.
func (l *linker) class(cr *classRec) {
	ci := l.classify(cr.key)
	switch ci.state {
	case stMapped, stRefused, stAbstract, stRoot:
		l.read[ReadKey(cr.file, cr.rec.Line)] = true
	}
	if ci.state == stMapped || ci.state == stRefused {
		l.decide(cr.key)
	}
}

// decide computes (once) a mapped class's decision.
func (l *linker) decide(k classKey) *decision {
	if d, ok := l.built[k]; ok {
		if d.computing {
			return &decision{unknown: "cyclic inheritance"}
		}
		return d
	}
	cr := l.classes[k]
	d := &decision{cls: cr, computing: true}
	l.built[k] = d
	defer func() { d.computing = false }()
	ci := l.classify(k)
	d.g = ci.g
	subject := "model class " + k.name
	line := 0
	if cr != nil {
		line = cr.rec.Line
	}
	refuse := func(row, why string) *decision {
		d.unknown = why
		l.notClaimed(k.file, line, subject, row, why)
		return d
	}
	switch {
	case cr == nil:
		d.unknown = "no class record"
		return d
	case ci.state == stRefused:
		return refuse(ci.row, ci.why)
	case ci.state != stMapped:
		d.unknown = "not a mapped class"
		return d
	case ci.g.refusedWhy != "":
		return refuse(ci.g.refusedRow, fmt.Sprintf("%s (%s:%d)", ci.g.refusedWhy, ci.g.refusedFile, ci.g.refusedLine))
	case cr.rec.Conditional:
		return refuse("D", "conditional definition")
	}
	if b, ok := l.classBinding(cr); !ok || b.Count != 1 || !b.Stable {
		return refuse("D", "the class name is bound more than once")
	}
	for _, kw := range cr.rec.Keywords {
		if !dataclassKeywords[kw.Name] || !ci.dataclass {
			return refuse("D", "class keyword "+kw.Name)
		}
	}
	mro, why := l.mro(k, 0)
	if why != "" {
		return refuse("D", why)
	}
	if why := l.forwardInOrder(mro); why != "" {
		tag("SA-P1")
		d.failed = true
		l.diag(k.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (%s); no table claimed (SA-P1)", k.file, line, k.name, why))
		return d
	}
	prev := l.scanning
	l.scanning = ci.g
	s := l.scan(cr, mro)
	l.scanning = prev
	if s.refuse != "" {
		return refuse("SA-K1", s.refuse)
	}
	if s.failure == "" {
		s.failure = l.decoratorFailure(cr, ci.g)
	}
	if s.failure != "" {
		tag("SA-P1")
		d.failed = true
		l.diag(k.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (%s); no table claimed (SA-P1)", k.file, line, k.name, s.failure))
		return d
	}
	var parent *classKey
	if s.firstMapped > 0 {
		parent = mro[s.firstMapped].key
	}
	if s.hasTable != "" {
		tag("SA-M4")
		return refuse("SA-M4", s.hasTable)
	}
	name, nameRow, nameWhy := s.tablename, s.tablenameRow, s.tablenameWhy
	flask := ci.g.kind == groupFlask
	if flask {
		name, nameRow, nameWhy = l.flaskName(cr, ci.g, s)
	}
	if nameWhy != "" {
		tag(nameRow)
		d.unknown = nameWhy
		l.diag(k.file, "info", "schema_model_name_unknown", fmt.Sprintf("%s:%d: model class %s: table name unknown (%s: %s); no table node", k.file, line, k.name, nameRow, nameWhy))
		return d
	}
	pkKnown, hasPK := s.primaryKey()
	if name != "" && flask {
		// Flask-SQLAlchemy's __table_cls__ (model.py): a primary key among
		// the table's items gives a table; none, with a base that has a
		// table, is single-table inheritance (the name is dropped).
		tag("SA-N3")
		has, known := false, true
		if !hasPK {
			has, known = l.ancestorHasTable(mro[1:])
		}
		switch {
		case hasPK || known && !has:
		case !known || !pkKnown || ci.g.flask != "3":
			d.unknown = "whether the class has a primary key of its own is not known"
			if !known {
				d.unknown = "whether a base has a table is not known"
			}
			l.diag(k.file, "info", "schema_model_name_unknown", fmt.Sprintf("%s:%d: model class %s: table or single-table inheritance not known (SA-N3: %s)", k.file, line, k.name, d.unknown))
			return d
		default:
			name = ""
		}
	}
	if name == "" {
		if parent == nil {
			tag("SA-P1")
			d.failed = true
			l.diag(k.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (no __tablename__ or __table__ and no mapped base with a table); no table claimed (SA-P1)", k.file, line, k.name))
			return d
		}
		tag("SA-N2")
		if s.tableArgs != nil {
			tag("SA-P1")
			d.failed = true
			l.diag(k.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (__table_args__ on a single-table subclass, line %d); no table claimed (SA-P1)", k.file, line, k.name, s.tableArgsLine))
			return d
		}
		if s.tableArgsUnknown != "" {
			s.partialf("SA-X1", k.file, line, s.tableArgsUnknown)
		}
		d.parent = parent
		d.contrib = s.columns
		if decs := l.unreadDecorators(cr); len(decs) > 0 {
			s.partialf("D", k.file, line, decoratedWhy(decs))
			for _, c := range s.columns {
				c.fkUnknown = true
			}
		}
		d.contribPartial = s.partial
		d.tableArgsLine = s.tableArgsLine
		return d
	}
	if parent != nil && !hasPK && !flask {
		return refuse("D", "a joined-inheritance table without a primary key column of its own")
	}
	tag(nameRow)
	d.table = l.newClassTable(cr, ci.g, name, s)
	d.table.parent = parent
	if decs := l.unreadDecorators(cr); len(decs) > 0 {
		// A class decorator runs after the table is made: whatever it
		// changes is not read (D), unless SA-K4's audit lists it.
		t := d.table
		t.partial("D", k.file, line, decoratedWhy(decs), true, true)
		t.pkOpen = true
		for _, c := range t.columns {
			c.fkUnknown = true
		}
	}
	return d
}

func decoratedWhy(decs []facts.PythonModelExpr) string {
	var names []string
	for _, d := range decs {
		names = append(names, exprText(d))
	}
	return "class decorator " + strings.Join(names, ", ") + " runs after the table is made and is not read"
}

var dataclassKeywords = map[string]bool{"init": true, "repr": true, "eq": true, "order": true, "unsafe_hash": true, "match_args": true, "kw_only": true, "dataclass_callable": true}

func (l *linker) classBinding(cr *classRec) (facts.PythonBinding, bool) {
	p := l.in.Python[cr.file].Python
	if p == nil || cr.rec.Scope >= len(p.Scopes) {
		return facts.PythonBinding{}, false
	}
	b, ok := p.Scopes[cr.rec.Scope].Bindings[cr.rec.Name]
	return b, ok
}

// ancestorHasTable reports whether a repository class of the order has a
// table of its own (`"__table__" in base.__dict__`), and whether that is
// known.
func (l *linker) ancestorHasTable(order []mroEntry) (has, known bool) {
	known = true
	for _, e := range order {
		if e.key == nil {
			continue
		}
		if l.classify(*e.key).state != stMapped {
			continue
		}
		d := l.decide(*e.key)
		switch {
		case d.table != nil:
			return true, true
		case d.parent != nil || d.failed:
		default:
			known = false
		}
	}
	return false, known
}

// flaskName is SA-N3: Flask-SQLAlchemy 3.1's should_set_tablename
// (model.py:267-310) and camel_to_snake_case (model.py:315-318).
func (l *linker) flaskName(cr *classRec, g *group, s *scanResult) (string, string, string) {
	if s.tablenameUnknownBefore {
		return "", "SA-N3", s.tablenameWhy
	}
	if s.firstDefiner >= 0 && !s.firstDefinerMapped {
		// The nearest __tablename__ is on the class, an abstract base or a
		// mixin: used as SQLAlchemy reads it (SA-N1).
		return s.tablename, s.tablenameRow, s.tablenameWhy
	}
	if g.flask != "3" {
		return "", "SA-N3", "the Flask-SQLAlchemy version is not pinned to 3.x; generated names are not read"
	}
	for _, r := range cr.rec.Name {
		if r > 127 {
			return "", "SA-N3", "non-ASCII class name"
		}
	}
	return camelToSnake(cr.rec.Name), "SA-N3", ""
}

// newClassTable starts a declarative class's own table.
func (l *linker) newClassTable(cr *classRec, g *group, name string, s *scanResult) *table {
	t := l.newTable(g, cr.file, cr.rec.Name, cr.rec.Line)
	t.name = name
	t.cls = cr
	t.modelIdentity = cr.rec.Identity
	t.span.StartLine, t.span.EndLine = cr.rec.Line, cr.rec.EndLine
	t.test = testscope.Classify(cr.file, l.in.Tests) == testscope.Test
	for _, c := range s.columns {
		t.addColumn(c)
	}
	for _, r := range s.partial {
		t.partialReason(r, true)
	}
	for _, r := range s.consPartial {
		t.partialReason(r, false)
	}
	t.refuseSharedNames()
	if s.tableArgs != nil {
		l.tableArgs(t, s.tableArgsFile, s.tableArgsScope, s.tableArgs)
	} else if s.tableArgsUnknown != "" {
		t.partial("SA-X1", cr.file, cr.rec.Line, s.tableArgsUnknown, false, true)
	} else {
		t.schemaKnown = true
	}
	if s.pkOpen != "" {
		t.openPrimaryKey(s.pkOpen)
	}
	return t
}
