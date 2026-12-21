package sqlalchemy

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// column is one column a class or Core table states, before the table's
// settings (a PrimaryKeyConstraint, a mutation site) are applied.
type column struct {
	name, attr, file string
	line             int
	nameRow          string
	unknown          bool
	reasons          []models.Reason
	// types holds the rendered type facts per dialect (T1, SA-C1..C4);
	// typeRow is their row.
	types   map[string]map[string]any
	typeRow string
	// intLike marks an integer type or an unknown one (a primary key that
	// may be SERIAL on postgresql).
	intLike bool
	pk      *bool
	// nullableKw is set when nullable= is written; nullable its literal
	// value (nil: not a literal).
	nullableKw bool
	nullable   *bool
	// annotated marks a column from a Mapped[...] annotation; optional is
	// the annotation's optionality (nil: not read).
	annotated bool
	optional  *bool
	// inPKC marks a column a PrimaryKeyConstraint names.
	inPKC         bool
	index, unique *bool
	defaultKind   any
	defaultValue  string
	// serverDefault: written; serverDefaultText: its literal text.
	serverDefault     bool
	serverDefaultText *string
	autoincrement     bool
	fks               []*models.ForeignKey
	fkUnknown         bool
	objFKs            []objFK
	useExisting       bool
	// key is the column's key= literal (keySet); keyUnknown marks a key=
	// that is not a str literal. SQLAlchemy finds a constraint's or
	// index's string columns, and a ForeignKey string's target column, by
	// key in table.c (the column name unless key= is given).
	key                string
	keySet, keyUnknown bool
	// owner is the class that declares the column (its table may be a
	// parent's, for a single-table subclass).
	owner classKey
}

// objFK is a ForeignKey naming a column object: Class.attr,
// Class.__table__.c.col or table.c.col (SA-C6), resolved once every table
// is built.
type objFK struct {
	file     string
	scope    int
	head     string
	attr     string
	viaTable bool
	onDelete any
	line     int
}

// colKey is the column's key in table.c: key= when given, else its name.
func (c *column) colKey() string {
	if c.keySet {
		return c.key
	}
	return c.name
}

func newColumn(attr, file string, line int) *column {
	return &column{name: attr, attr: attr, file: file, line: line, types: map[string]map[string]any{}}
}

func (c *column) reason(row, fact, why string) {
	var f *string
	if fact != "" {
		f = models.Fact(fact)
	}
	c.reasons = append(c.reasons, models.Reason{Row: row, Fact: f, File: c.file, Line: c.line, Reason: why})
}

// makeUnknown makes every fact of the column unknown (D).
func (c *column) makeUnknown(row, why string) {
	tag(row)
	c.unknown = true
	c.reason(row, "", why)
}

func boolp(b bool) *bool { return &b }

func litBool(e facts.PythonModelExpr) (bool, bool) {
	if e.Kind == "literal" && e.LitKind == "bool" {
		return e.Literal == "True", true
	}
	return false, false
}

func litInt(e facts.PythonModelExpr) (int, bool) {
	if e.Kind != "literal" || e.LitKind != "int" {
		return 0, false
	}
	n, err := strconv.Atoi(e.Literal)
	return n, err == nil
}

func litStr(e facts.PythonModelExpr) (string, bool) {
	if e.Kind == "literal" && e.LitKind == "str" {
		return e.Literal, true
	}
	return "", false
}

func kw(e *facts.PythonModelExpr, name string) (facts.PythonModelExpr, bool) {
	for _, k := range e.Keywords {
		if k.Name == name {
			return k.Value, true
		}
	}
	return facts.PythonModelExpr{}, false
}

// noColumnCallees are the values SA-M3 reads as adding no column.
var noColumnCallees = map[string]bool{
	"sqlalchemy.orm.relationship": true, "sqlalchemy.orm.backref": true, "sqlalchemy.orm.synonym": true,
	"sqlalchemy.orm.query_expression": true, "sqlalchemy.orm.dynamic_loader": true,
	"sqlalchemy.ext.associationproxy.association_proxy": true, "sqlalchemy.ext.hybrid.hybrid_property": true,
}

// wrappingCallees add no column unless an argument is a Column or
// mapped_column (SA-M3's refusal: deferred/column_property wrapping a
// Column).
var wrappingCallees = map[string]bool{"sqlalchemy.orm.column_property": true, "sqlalchemy.orm.composite": true, "sqlalchemy.orm.deferred": true}

// allowedDecorators are the method decorators SA-M3 reads as adding no
// column.
var allowedDecorators = map[string]bool{"builtins.classmethod": true, "builtins.staticmethod": true, "builtins.property": true,
	"sqlalchemy.orm.validates": true, "sqlalchemy.orm.reconstructor": true, "sqlalchemy.ext.hybrid.hybrid_property": true,
	"sqlalchemy.ext.hybrid.hybrid_method": true, "typing.overload": true, "typing.override": true, "functools.cached_property": true,
	"abc.abstractmethod": true}

// member reads one class-body member of a class the scan copies columns
// from: a column, nothing (nil, ""), a partial reason ("<row>: <why>") or
// a proven import failure.
func (l *linker) member(bc *classRec, mixin, dataclass bool, m *facts.PythonModelMember) (*column, string, string) {
	file, scope := bc.file, bc.rec.Scope
	switch m.Kind {
	case "class":
		tag("SA-M3")
		return nil, "", ""
	case "method":
		return nil, l.method(bc, m), ""
	case "annotated":
		return l.annotated(bc, mixin, dataclass, m)
	case "assign":
		v := m.Value
		if v == nil {
			return nil, "D: attribute " + m.Name + " is not read", ""
		}
		switch v.Kind {
		case "call":
			callee, call, aliasWhy := l.columnCallee(file, scope, v)
			switch {
			case aliasWhy != "":
				return nil, aliasWhy, ""
			case columnCallees[callee] && call != nil:
				tag("SA-M2")
				c := l.columnCall(bc, m, call, nil, mixin)
				if c.failure != "" {
					return nil, "", c.failure
				}
				return c.col, "", ""
			case noColumnCallees[callee]:
				tag("SA-M3")
				return nil, "", ""
			case wrappingCallees[callee]:
				if l.wrapsColumn(file, scope, v) {
					return nil, "SA-M3: " + m.Name + " wraps a column", ""
				}
				tag("SA-M3")
				return nil, "", ""
			}
			return nil, "SA-M3: " + m.Name + " is a call that may return a column", ""
		case "lambda":
			tag("SA-M3")
			return nil, "", ""
		}
		if literalValue(*v) {
			tag("SA-M3")
			return nil, "", ""
		}
		return nil, "SA-M3: " + m.Name + " may be a column", ""
	}
	return nil, "D: member " + m.Name + " is not read", ""
}

func (l *linker) wrapsColumn(file string, scope int, v *facts.PythonModelExpr) bool {
	for i := range v.Args {
		a := &v.Args[i]
		if a.Kind != "call" {
			if a.Kind != "literal" {
				return true
			}
			continue
		}
		if callee, _, why := l.columnCallee(file, scope, a); columnCallees[callee] || why != "" {
			return true
		}
	}
	return false
}

// method is SA-M3 for methods and SA-M4/SA-M4a for declared_attr.
func (l *linker) method(bc *classRec, m *facts.PythonModelMember) string {
	declared := false
	for i := range m.Decorators {
		d := &m.Decorators[i]
		name := d.Name
		if c := l.canon(bc.file, bc.rec.Scope, &facts.PythonModelExpr{Kind: "name", Name: name}); c == "sqlalchemy.orm.declared_attr" {
			declared = true
			continue
		}
		if i := strings.Index(name, "."); i > 0 {
			if l.canon(bc.file, bc.rec.Scope, &facts.PythonModelExpr{Kind: "name", Name: name[:i]}) == "sqlalchemy.orm.declared_attr" {
				return "SA-M4: declared_attr variant " + name + " of " + m.Name + " is not read"
			}
			if hasMember(bc, name[:i]) {
				continue
			}
		}
		if !allowedDecorators[l.canon(bc.file, bc.rec.Scope, &facts.PythonModelExpr{Kind: "name", Name: name})] {
			return "D: method " + m.Name + " has decorator " + name + ", which is not read"
		}
	}
	if !declared {
		tag("SA-M3")
		return ""
	}
	if v := m.Value; v != nil && v.Kind == "call" {
		switch l.canon(bc.file, bc.rec.Scope, v) {
		case "sqlalchemy.orm.relationship", "sqlalchemy.ext.associationproxy.association_proxy":
			tag("SA-M4a")
			return ""
		}
	}
	return "SA-M4: declared_attr " + m.Name + " is not read"
}

func hasMember(bc *classRec, name string) bool {
	for _, m := range bc.rec.Members {
		if m.Name == name && m.Kind == "method" {
			return true
		}
	}
	return false
}

// annotated reads an annotated member: Mapped[...] with or without a
// value (SA-M1), ClassVar and plain annotations (SA-M3).
func (l *linker) annotated(bc *classRec, mixin, dataclass bool, m *facts.PythonModelMember) (*column, string, string) {
	file, scope := bc.file, bc.rec.Scope
	ann := m.Annotation
	if ann == nil {
		return nil, "D: annotation of " + m.Name + " is not read", ""
	}
	head := l.canon(file, scope, ann)
	if ann.Kind == "subscript" && head == "typing.ClassVar" {
		tag("SA-M3")
		return nil, "", ""
	}
	mapped := ann.Kind == "subscript" && head == "sqlalchemy.orm.Mapped" && len(ann.Args) == 1
	v := m.Value
	if !mapped {
		switch {
		case (strings.HasPrefix(head, "sqlalchemy.orm.") || head == "sqlalchemy.ext.associationproxy.AssociationProxy") && v != nil && v.Kind == "call" && noColumnCallees[l.canon(file, scope, v)]:
			tag("SA-M3")
			return nil, "", ""
		case strings.HasPrefix(head, "sqlalchemy."):
			return nil, "SA-M1: annotation " + ann.Text + " of " + m.Name + " is not read", ""
		case v == nil && !dataclass:
			tag("SA-M3")
			return nil, "", ""
		case v != nil && v.Kind == "literal" && !dataclass:
			tag("SA-M3")
			return nil, "", ""
		}
		return nil, "SA-M1: " + m.Name + " is annotated without Mapped[...]", ""
	}
	tag("SA-M1")
	if v == nil {
		return l.annotationOnly(bc, mixin, m)
	}
	if v.Kind != "call" {
		return nil, "SA-M1: value of " + m.Name + " is not read", ""
	}
	callee, call, aliasWhy := l.columnCallee(file, scope, v)
	switch {
	case aliasWhy != "":
		return nil, aliasWhy, ""
	case callee == "sqlalchemy.orm.mapped_column":
		c := l.columnCall(bc, m, call, ann, mixin)
		if c.failure != "" {
			return nil, "", c.failure
		}
		return c.col, "", ""
	case noColumnCallees[callee]:
		tag("SA-M3")
		return nil, "", ""
	case wrappingCallees[callee]:
		if l.wrapsColumn(file, scope, v) {
			return nil, "SA-M3: " + m.Name + " wraps a column", ""
		}
		tag("SA-M3")
		return nil, "", ""
	case callee == "sqlalchemy.Column":
		return nil, "SA-M1: a Column with a Mapped annotation is not read", ""
	}
	return nil, "SA-M1: value of " + m.Name + " is not read", ""
}

// annotationOnly reads `name: Mapped[T]` without a value: a column when T
// maps to a type (SA-C1, SA-K2, SA-C4), no column when T is a mapped class
// or a collection of one (a relationship), else D.
func (l *linker) annotationOnly(bc *classRec, mixin bool, m *facts.PythonModelMember) (*column, string, string) {
	file, scope := bc.file, bc.rec.Scope
	a := l.readAnnotation(file, scope, m.Annotation.Args[0])
	if a.why != "" {
		return nil, "SA-M1: " + m.Name + ": " + a.why, ""
	}
	if a.relationship {
		tag("SA-M3")
		return nil, "", ""
	}
	if !a.column {
		return nil, "SA-M1: " + m.Name + ": " + a.inner.Text + " is neither a mapped type nor a mapped class", ""
	}
	g := l.scanning
	c := newColumn(m.Name, file, m.Line)
	c.owner = bc.key
	c.nameRow = "SA-M1"
	c.annotated = true
	c.optional = a.optional
	c.pk = boolp(false)
	c.index, c.unique = boolp(false), boolp(false)
	c.defaultKind = "absent"
	l.annotationType(c, g, file, scope, a)
	return c, "", ""
}

// annInfo is a Mapped[...] argument read by SA-C1/SA-C3.
type annInfo struct {
	inner        facts.PythonModelExpr
	optional     *bool
	canonical    string
	enum         string // a repository enum.Enum class name
	column       bool   // maps to a column type (possibly unknown)
	typeUnknown  string // why the column's type is unknown
	relationship bool
	why          string // the member is not read (D)
}

func isNone(e facts.PythonModelExpr) bool { return e.Kind == "literal" && e.LitKind == "none" }

// readAnnotation reads the argument of Mapped[...].
func (l *linker) readAnnotation(file string, scope int, e facts.PythonModelExpr) annInfo {
	a := annInfo{optional: boolp(false)}
	switch {
	case e.Kind == "union":
		var rest []facts.PythonModelExpr
		for _, x := range e.Args {
			if !isNone(x) {
				rest = append(rest, x)
			}
		}
		if len(rest) != 1 {
			return annInfo{why: "a union of several types"}
		}
		a.optional = boolp(len(rest) < len(e.Args))
		e = rest[0]
	case e.Kind == "subscript":
		switch l.canon(file, scope, &e) {
		case "typing.Optional":
			if len(e.Args) != 1 {
				return annInfo{why: "Optional with several arguments"}
			}
			a.optional = boolp(true)
			e = e.Args[0]
		case "typing.Union":
			var rest []facts.PythonModelExpr
			for _, x := range e.Args {
				if !isNone(x) {
					rest = append(rest, x)
				}
			}
			if len(rest) != 1 {
				return annInfo{why: "a union of several types"}
			}
			a.optional = boolp(len(rest) < len(e.Args))
			e = rest[0]
		}
	}
	a.inner = e
	switch e.Kind {
	case "literal":
		if e.LitKind == "str" {
			// A forward reference: a mapped class (relationship) or a type
			// the resolver does not read.
			a.why = "string annotation " + strconv.Quote(e.Literal)
		} else {
			a.why = "annotation literal"
		}
		return a
	case "name":
		r := l.resolveName(file, scope, e.Name)
		switch {
		case r.canonical != "":
			a.canonical = r.canonical
			a.column = true
			if _, ok := annotationTypes[r.canonical]; !ok {
				a.typeUnknown = "annotation type " + r.canonical + " is not in the type map"
				if r.canonical == "typing.Any" || strings.HasPrefix(r.canonical, "builtins.") && !annotationScalar[r.canonical] {
					a.column = false
					a.why = "annotation " + r.canonical + " does not map to a type"
				}
			}
		case r.class != nil:
			switch st := l.classify(*r.class).state; {
			case st == stMapped || st == stRefused || st == stAbstract:
				a.relationship = true
			case l.isEnum(*r.class):
				a.column = true
				a.enum = r.class.name
			default:
				a.why = "annotation class " + e.Name + " is not read"
			}
		default:
			a.why = "annotation " + e.Name + " does not resolve"
		}
		return a
	case "subscript":
		head := l.canon(file, scope, &e)
		switch head {
		case "builtins.list", "builtins.set", "typing.List", "typing.Set", "typing.Sequence", "typing.Collection":
			if len(e.Args) == 1 {
				x := e.Args[0]
				if x.Kind == "literal" && x.LitKind == "str" {
					a.relationship = true
					return a
				}
				if x.Kind == "name" {
					if r := l.resolveName(file, scope, x.Name); r.class != nil {
						if st := l.classify(*r.class).state; st == stMapped || st == stRefused || st == stAbstract {
							a.relationship = true
							return a
						}
					}
				}
			}
			a.why = "collection annotation " + e.Name + " is not read"
		case "typing.Literal":
			a.column = true
			a.typeUnknown = "Literal[...] annotation (SA-C1 refusal)"
		default:
			a.why = "annotation " + e.Name + "[...] is not read"
		}
		return a
	}
	a.why = "annotation is not read"
	return a
}

// annotationScalar are builtins in the annotation type map.
var annotationScalar = map[string]bool{"builtins.int": true, "builtins.str": true, "builtins.bool": true, "builtins.float": true, "builtins.bytes": true}

// annotationTypes is SA-C1: sqltypes._type_map of 2.0.59 and 2.1.10
// (TestSQLAlchemyAudit checks it against the audit); builtins.float maps
// per major (Float in 2.0, Double in 2.1).
var annotationTypes = map[string]string{
	"builtins.int": "Integer", "builtins.str": "String", "builtins.bool": "Boolean", "builtins.float": "float",
	"builtins.bytes": "LargeBinary", "decimal.Decimal": "Numeric", "datetime.date": "Date", "datetime.datetime": "DateTime",
	"datetime.time": "Time", "datetime.timedelta": "Interval", "uuid.UUID": "Uuid",
}

// isEnum reports a repository class whose one base resolves to enum.Enum.
func (l *linker) isEnum(k classKey) bool {
	p := l.in.Python[k.file].Python
	if p == nil || k.scope >= len(p.Scopes) {
		return false
	}
	b := p.Scopes[k.scope].Bindings[k.name]
	if len(b.Bases) != 1 {
		return false
	}
	base := b.Bases[0]
	if base.Kind != "identifier" && base.Kind != "attribute" {
		return false
	}
	return l.resolveName(k.file, k.scope, base.Text).canonical == "enum.Enum"
}

// annotationType sets a column's type from its annotation: the group's
// type_annotation_map (SA-K2) before the default map (SA-C1), an enum class
// (SA-C4).
func (l *linker) annotationType(c *column, g *group, file string, scope int, a annInfo) {
	c.intLike = true
	switch {
	case a.typeUnknown != "":
		c.reason("SA-C1", "type", a.typeUnknown)
		return
	case g != nil && g.typeMapUnknown != "":
		c.reason("SA-K2", "type", g.typeMapUnknown)
		return
	}
	if g != nil && g.typeMap != nil {
		key := a.canonical
		if a.enum != "" {
			for k := range g.typeMap {
				if k == "enum.Enum" || k == "builtins.str" || k == "builtins.int" {
					c.reason("SA-K2", "type", "type_annotation_map may map the enum class")
					return
				}
			}
		}
		if e, ok := g.typeMap[key]; ok && key != "" {
			tag("SA-K2")
			l.explicitType(c, g, g.typeMapFile, g.typeMapScope, e, "SA-K2")
			return
		}
	}
	if a.enum != "" {
		tag("SA-C4")
		c.intLike = false
		c.setType("postgresql", "SA-C4", map[string]any{"type": strings.ToLower(a.enum)})
		c.reason("SA-C4", "type", "sqlite: VARCHAR sized by the enum's longest member name, which is not read")
		return
	}
	cls := annotationTypes[a.canonical]
	if cls == "float" {
		switch major(g) {
		case "2.0":
			cls = "Float"
		case "2.1":
			cls = "Double"
		default:
			c.reason("SA-C1", "type", "Mapped[float] is Float in 2.0 and Double in 2.1; the SQLAlchemy version is not pinned")
			return
		}
	}
	tag("SA-C1")
	l.renderClass(c, cls, nil, "SA-C1", file, scope)
}

func major(g *group) string {
	if g == nil {
		return ""
	}
	return g.major
}

func (c *column) setType(dialect, row string, f map[string]any) {
	c.types[dialect] = f
	c.typeRow = row
}

// t1Classes are the T1 type classes by canonical name.
var t1Classes = map[string]string{
	"sqlalchemy.Integer": "Integer", "sqlalchemy.BigInteger": "BigInteger", "sqlalchemy.SmallInteger": "SmallInteger",
	"sqlalchemy.String": "String", "sqlalchemy.Text": "Text", "sqlalchemy.Boolean": "Boolean", "sqlalchemy.Numeric": "Numeric",
	"sqlalchemy.Float": "Float", "sqlalchemy.Double": "Double", "sqlalchemy.Date": "Date", "sqlalchemy.DateTime": "DateTime",
	"sqlalchemy.Time": "Time", "sqlalchemy.Interval": "Interval", "sqlalchemy.Uuid": "Uuid", "sqlalchemy.LargeBinary": "LargeBinary",
	"sqlalchemy.JSON": "JSON", "sqlalchemy.Enum": "Enum", "sqlalchemy.Unicode": "Unicode", "sqlalchemy.UnicodeText": "UnicodeText",
	// T1b: the uppercase generic types and postgresql dialect types the
	// oracle compares (t1b_types, t1b_postgresql).
	"sqlalchemy.INTEGER": "INTEGER", "sqlalchemy.BIGINT": "BIGINT", "sqlalchemy.BOOLEAN": "BOOLEAN", "sqlalchemy.CHAR": "CHAR",
	"sqlalchemy.VARCHAR": "VARCHAR", "sqlalchemy.TEXT": "TEXT", "sqlalchemy.TIMESTAMP": "TIMESTAMP",
	"sqlalchemy.ARRAY": "ARRAY", "sqlalchemy.dialects.postgresql.ARRAY": "ARRAY",
	"sqlalchemy.dialects.postgresql.JSONB": "JSONB", "sqlalchemy.dialects.postgresql.TSVECTOR": "TSVECTOR",
}

// otherTypes are SQLAlchemy type classes outside T1 (the audited generic
// types and the postgresql dialect types the census found): a column with
// one is read with its type unknown (SA-C2's refusal).
var otherTypes = map[string]bool{
	"sqlalchemy.BINARY": true, "sqlalchemy.BLOB": true,
	"sqlalchemy.CLOB": true, "sqlalchemy.DATE": true, "sqlalchemy.DATETIME": true, "sqlalchemy.DECIMAL": true,
	"sqlalchemy.DOUBLE": true, "sqlalchemy.DOUBLE_PRECISION": true, "sqlalchemy.FLOAT": true, "sqlalchemy.INT": true,
	"sqlalchemy.NCHAR": true, "sqlalchemy.NUMERIC": true, "sqlalchemy.NVARCHAR": true, "sqlalchemy.PickleType": true,
	"sqlalchemy.REAL": true, "sqlalchemy.SMALLINT": true, "sqlalchemy.TIME": true,
	"sqlalchemy.UUID": true, "sqlalchemy.VARBINARY": true, "sqlalchemy.TupleType": true,
	"sqlalchemy.dialects.postgresql.JSON":   true,
	"sqlalchemy.dialects.postgresql.CITEXT": true, "sqlalchemy.dialects.postgresql.UUID": true,
	"sqlalchemy.dialects.postgresql.ENUM": true, "sqlalchemy.dialects.postgresql.INET": true, "sqlalchemy.dialects.postgresql.CIDR": true,
	"sqlalchemy.dialects.postgresql.BYTEA": true, "sqlalchemy.dialects.postgresql.TIMESTAMP": true, "sqlalchemy.dialects.postgresql.INTERVAL": true,
	"sqlalchemy.dialects.postgresql.DOUBLE_PRECISION": true, "sqlalchemy.dialects.postgresql.HSTORE": true, "sqlalchemy.dialects.postgresql.MONEY": true,
}

// typeKind decides whether an expression in a column's type position is
// a type: a T1 class (t1 set), another SQLAlchemy type or a repository
// TypeDecorator (known, type unknown), or not a type.
func (l *linker) typeKind(file string, scope int, e facts.PythonModelExpr) (t1 string, isType bool) {
	if e.Kind != "name" && e.Kind != "call" {
		return "", false
	}
	r := l.resolveName(file, scope, e.Name)
	if c := t1Classes[r.canonical]; c != "" {
		return c, true
	}
	if otherTypes[r.canonical] {
		return "", true
	}
	if r.class != nil && l.typeDecorator(*r.class, 0) {
		return "", true
	}
	return "", false
}

// typeDecorator reports a repository class deriving from TypeDecorator,
// UserDefinedType or a type class.
func (l *linker) typeDecorator(k classKey, depth int) bool {
	if depth > 10 {
		return false
	}
	p := l.in.Python[k.file].Python
	if p == nil || k.scope >= len(p.Scopes) {
		return false
	}
	b := p.Scopes[k.scope].Bindings[k.name]
	for _, base := range b.Bases {
		if base.Kind != "identifier" && base.Kind != "attribute" {
			continue
		}
		r := l.resolveName(k.file, k.scope, base.Text)
		switch {
		case r.canonical == "sqlalchemy.TypeDecorator" || r.canonical == "sqlalchemy.UserDefinedType" || r.canonical == "sqlalchemy.types.UserDefinedType" || t1Classes[r.canonical] != "" || otherTypes[r.canonical]:
			return true
		case r.class != nil && l.typeDecorator(*r.class, depth+1):
			return true
		}
	}
	return false
}

// explicitType reads a type expression (SA-C2, SA-K2's map values).
func (l *linker) explicitType(c *column, g *group, file string, scope int, e facts.PythonModelExpr, row string) {
	tag(row)
	t1, isType := l.typeKind(file, scope, e)
	if !isType {
		c.intLike = true
		c.reason(row, "type", "type expression "+e.Name+" is not read")
		return
	}
	if t1 == "" {
		tag("SA-C2")
		c.intLike = true
		c.reason("SA-C2", "type", "type "+e.Name+" is outside T1")
		return
	}
	var call *facts.PythonModelExpr
	if e.Kind == "call" {
		call = &e
	}
	if t1 == "Enum" {
		l.enumType(c, file, scope, call)
		return
	}
	l.renderClass(c, t1, call, row, file, scope)
}

// renderClass is T1: the rendered type of a T1 class per dialect.
func (l *linker) renderClass(c *column, cls string, call *facts.PythonModelExpr, row, file string, scope int) {
	tag("T1")
	args := func() int {
		if call == nil {
			return 0
		}
		return len(call.Args) + len(call.Keywords)
	}
	both := func(t string, extra map[string]any) {
		for _, d := range Dialects {
			f := map[string]any{"type": t}
			for k, v := range extra {
				f[k] = v
			}
			c.setType(d, row, f)
		}
	}
	unknown := func() {
		c.reason("T1", "type", cls+" with arguments the T1 table does not list")
	}
	c.intLike = false
	switch cls {
	case "Integer", "BigInteger", "SmallInteger":
		c.intLike = true
		if args() > 0 {
			unknown()
			return
		}
		both(map[string]string{"Integer": "INTEGER", "BigInteger": "BIGINT", "SmallInteger": "SMALLINT"}[cls], nil)
	case "Text", "Boolean", "Date", "JSON":
		if args() > 0 {
			unknown()
			return
		}
		both(strings.ToUpper(cls), nil)
	case "INTEGER", "BIGINT", "BOOLEAN", "TEXT", "VARCHAR", "CHAR", "TIMESTAMP", "JSONB", "TSVECTOR", "ARRAY":
		tag("T1b")
		l.renderT1b(c, cls, call, row, file, scope)
	case "String":
		n, ok := stringLength(call)
		switch {
		case !ok:
			unknown()
		case n < 0:
			both("VARCHAR", map[string]any{"length": "none"})
		default:
			both("VARCHAR("+strconv.Itoa(n)+")", map[string]any{"length": n})
		}
	case "Numeric":
		switch p, s, ok := numericArgs(call); {
		case !ok:
			unknown()
		case p < 0:
			both("NUMERIC", map[string]any{"precision": "none", "scale": "none"})
		default:
			both("NUMERIC("+strconv.Itoa(p)+", "+strconv.Itoa(s)+")", map[string]any{"precision": p, "scale": s})
		}
	case "Float", "Double":
		if args() > 0 {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": strings.ToUpper(cls)})
		c.setType("postgresql", row, map[string]any{"type": "DOUBLE PRECISION"})
	case "DateTime":
		tz, ok := dateTimeZone(call)
		if !ok {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": "DATETIME"})
		if tz {
			c.setType("postgresql", row, map[string]any{"type": "TIMESTAMP WITH TIME ZONE", "timezone": true})
		} else {
			c.setType("postgresql", row, map[string]any{"type": "TIMESTAMP WITHOUT TIME ZONE", "timezone": false})
		}
	case "Time":
		if args() > 0 {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": "TIME"})
		c.setType("postgresql", row, map[string]any{"type": "TIME WITHOUT TIME ZONE", "timezone": false})
	case "Interval":
		if args() > 0 {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": "DATETIME"})
		c.setType("postgresql", row, map[string]any{"type": "INTERVAL"})
	case "Uuid":
		if args() > 0 {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": "CHAR(32)"})
		c.setType("postgresql", row, map[string]any{"type": "UUID"})
	case "LargeBinary":
		if args() > 0 {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": "BLOB"})
		c.setType("postgresql", row, map[string]any{"type": "BYTEA"})
	default:
		c.reason("T1", "type", cls+" is claimed only once a fixture compares it")
	}
}

// renderT1b is T1b: the uppercase generic types and the postgresql dialect
// types the oracle compares (t1b_types, t1b_postgresql).
func (l *linker) renderT1b(c *column, cls string, call *facts.PythonModelExpr, row, file string, scope int) {
	args := 0
	if call != nil {
		args = len(call.Args) + len(call.Keywords)
	}
	both := func(t string, extra map[string]any) {
		for _, d := range Dialects {
			f := map[string]any{"type": t}
			for k, v := range extra {
				f[k] = v
			}
			c.setType(d, row, f)
		}
	}
	unknown := func() {
		c.reason("T1b", "type", cls+" with arguments the T1b rows do not list")
	}
	switch cls {
	case "INTEGER", "BIGINT", "BOOLEAN", "TEXT":
		// The uppercase generic types render as named.
		c.intLike = cls == "INTEGER" || cls == "BIGINT"
		if args > 0 {
			unknown()
			return
		}
		both(cls, nil)
	case "VARCHAR":
		n, ok := stringLength(call)
		switch {
		case !ok:
			unknown()
		case n < 0:
			both("VARCHAR", map[string]any{"length": "none"})
		default:
			both("VARCHAR("+strconv.Itoa(n)+")", map[string]any{"length": n})
		}
	case "CHAR":
		n, ok := stringLength(call)
		if !ok || n < 0 {
			unknown()
			return
		}
		both("CHAR("+strconv.Itoa(n)+")", map[string]any{"length": n})
	case "TIMESTAMP":
		tz, ok := dateTimeZone(call)
		if !ok {
			unknown()
			return
		}
		c.setType("sqlite", row, map[string]any{"type": "TIMESTAMP"})
		if tz {
			c.setType("postgresql", row, map[string]any{"type": "TIMESTAMP WITH TIME ZONE", "timezone": true})
		} else {
			c.setType("postgresql", row, map[string]any{"type": "TIMESTAMP WITHOUT TIME ZONE", "timezone": false})
		}
	case "JSONB", "TSVECTOR":
		if args > 0 {
			unknown()
			return
		}
		c.setType("postgresql", row, map[string]any{"type": cls})
		c.reason("T1b", "type", "sqlite: "+cls+" has no sqlite rendering (create_all fails there)")
	case "ARRAY":
		inner := ""
		if call != nil && len(call.Args) == 1 && len(call.Keywords) == 0 && call.Args[0].Kind == "name" {
			inner = map[string]string{"sqlalchemy.Integer": "INTEGER", "sqlalchemy.String": "VARCHAR"}[l.canon(file, scope, &call.Args[0])]
		}
		if inner == "" {
			unknown()
			return
		}
		c.setType("postgresql", row, map[string]any{"type": inner + "[]"})
		c.reason("T1b", "type", "sqlite: ARRAY has no sqlite rendering (create_all fails there)")
	}
}

// stringLength reads String's length: -1 for none; ok false for arguments
// the T1 table does not list.
func stringLength(call *facts.PythonModelExpr) (int, bool) {
	if call == nil {
		return -1, true
	}
	n := -1
	switch {
	case len(call.Args) == 1:
		v, ok := litInt(call.Args[0])
		if !ok {
			return 0, false
		}
		n = v
	case len(call.Args) > 1:
		return 0, false
	}
	for _, k := range call.Keywords {
		if k.Name != "length" || n >= 0 {
			return 0, false
		}
		v, ok := litInt(k.Value)
		if !ok {
			return 0, false
		}
		n = v
	}
	return n, true
}

func numericArgs(call *facts.PythonModelExpr) (int, int, bool) {
	if call == nil || len(call.Args) == 0 && len(call.Keywords) == 0 {
		return -1, -1, true
	}
	vals := map[string]facts.PythonModelExpr{}
	names := []string{"precision", "scale"}
	if len(call.Args) > 2 {
		return 0, 0, false
	}
	for i, a := range call.Args {
		vals[names[i]] = a
	}
	for _, k := range call.Keywords {
		if k.Name != "precision" && k.Name != "scale" {
			return 0, 0, false
		}
		if _, dup := vals[k.Name]; dup {
			return 0, 0, false
		}
		vals[k.Name] = k.Value
	}
	p, ok1 := litInt(vals["precision"])
	s, ok2 := litInt(vals["scale"])
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return p, s, true
}

func dateTimeZone(call *facts.PythonModelExpr) (bool, bool) {
	if call == nil {
		return false, true
	}
	tz := false
	switch len(call.Args) {
	case 0:
	case 1:
		b, ok := litBool(call.Args[0])
		if !ok {
			return false, false
		}
		tz = b
	default:
		return false, false
	}
	for _, k := range call.Keywords {
		if k.Name != "timezone" || len(call.Args) > 0 {
			return false, false
		}
		b, ok := litBool(k.Value)
		if !ok {
			return false, false
		}
		tz = b
	}
	return tz, true
}

// enumType is SA-C4 for an explicit Enum(...).
func (l *linker) enumType(c *column, file string, scope int, call *facts.PythonModelExpr) {
	tag("SA-C4")
	c.intLike = false
	if call == nil || len(call.Args) == 0 {
		c.reason("SA-C4", "type", "Enum without members")
		return
	}
	if len(call.Args) == 1 && call.Args[0].Kind == "name" {
		r := l.resolveName(file, scope, call.Args[0].Name)
		if r.class == nil || !l.isEnum(*r.class) || len(call.Keywords) > 0 {
			c.reason("SA-C4", "type", "Enum of a class or with keywords the rows do not read")
			return
		}
		c.setType("postgresql", "SA-C4", map[string]any{"type": strings.ToLower(r.class.name)})
		c.reason("SA-C4", "type", "sqlite: VARCHAR sized by the enum's longest member name, which is not read")
		return
	}
	longest := 0
	for _, a := range call.Args {
		s, ok := litStr(a)
		if !ok {
			c.reason("SA-C4", "type", "Enum member that is not a literal")
			return
		}
		if len([]rune(s)) > longest {
			longest = len([]rune(s))
		}
	}
	name := ""
	for _, k := range call.Keywords {
		s, ok := litStr(k.Value)
		if k.Name != "name" || !ok {
			c.reason("SA-C4", "type", "Enum keyword "+k.Name+" is not read")
			return
		}
		name = s
	}
	c.setType("sqlite", "SA-C4", map[string]any{"type": "VARCHAR(" + strconv.Itoa(longest) + ")", "length": longest})
	if name != "" {
		c.setType("postgresql", "SA-C4", map[string]any{"type": name})
	} else {
		c.reason("SA-C4", "type", "postgresql: an Enum without name= has no type name")
	}
}

// colResult is a column call's outcome.
type colResult struct {
	col     *column
	failure string
}

// columnKeywords classifies every keyword of mapped_column and Column
// (the audited signatures of 2.0.59 and 2.1.10; TestSQLAlchemyAudit):
// read (a fact), none (no table fact) or refuse (the column is D).
var columnKeywords = map[string]string{
	"name": "read", "type_": "read", "primary_key": "read", "nullable": "read", "index": "read", "unique": "read",
	"default": "read", "insert_default": "read", "server_default": "read", "autoincrement": "read", "use_existing_column": "read",
	"default_factory": "read",
	"onupdate":        "none", "server_onupdate": "none", "comment": "none", "doc": "none", "info": "none", "key": "read",
	"sort_order": "none", "deferred": "none", "deferred_group": "none", "deferred_raiseload": "none", "active_history": "none",
	"init": "none", "repr": "none", "kw_only": "none", "compare": "none", "hash": "none", "dataclass_metadata": "none",
	"quote": "refuse", "system": "refuse", "insert_sentinel": "refuse", "_proxies": "refuse", "_omit_from_statements": "refuse",
	"_copy_type": "refuse", "_creation_order": "refuse",
}

// columnCall reads a mapped_column(...) or Column(...) call (SA-M1, SA-M2,
// SA-C2..C6); ann is the Mapped annotation, nil without one.
func (l *linker) columnCall(bc *classRec, m *facts.PythonModelMember, call *facts.PythonModelExpr, ann *facts.PythonModelExpr, mixin bool) colResult {
	file, scope := bc.file, bc.rec.Scope
	c := newColumn(m.Name, file, m.Line)
	c.owner = bc.key
	c.nameRow = "SA-M2"
	if ann != nil {
		c.nameRow = "SA-M1"
	}
	g := l.scanning
	failure := l.readColumnCall(c, g, file, scope, call, ann, mixin)
	return colResult{col: c, failure: failure}
}

// readColumnCall fills c from a mapped_column or Column call; it returns a
// proven failure (a mixin column with an object foreign key).
func (l *linker) readColumnCall(c *column, g *group, file string, scope int, call *facts.PythonModelExpr, ann *facts.PythonModelExpr, mixin bool) string {
	c.pk = boolp(false)
	c.index, c.unique = boolp(false), boolp(false)
	c.defaultKind = "absent"
	args := call.Args
	if len(args) > 0 {
		if s, ok := litStr(args[0]); ok {
			c.name = s
			args = args[1:]
		}
	}
	var typeExpr *facts.PythonModelExpr
	for i := range args {
		a := args[i]
		if a.Kind == "call" && l.canon(file, scope, &a) == "sqlalchemy.ForeignKey" {
			if f := l.foreignKey(c, file, scope, a, mixin); f != "" {
				return f
			}
			continue
		}
		if _, isType := l.typeKind(file, scope, a); isType && typeExpr == nil {
			typeExpr = &args[i]
			continue
		}
		c.makeUnknown("D", "positional argument "+exprText(a)+" is not read")
		return ""
	}
	for _, k := range call.Keywords {
		class, ok := columnKeywords[k.Name]
		if k.Name == "" || !ok || class == "refuse" {
			c.makeUnknown("SA-C5", "keyword "+k.Name+" is not read")
			return ""
		}
		if class == "none" {
			tag("SA-C5")
			continue
		}
		v := k.Value
		switch k.Name {
		case "name":
			s, ok := litStr(v)
			if !ok || c.name != c.attr {
				c.makeUnknown("SA-C5", "column name keyword is not read")
				return ""
			}
			c.name = s
		case "type_":
			if typeExpr != nil {
				c.makeUnknown("SA-C5", "two types")
				return ""
			}
			typeExpr = &k.Value
		case "primary_key":
			c.pk = optBool(v)
		case "nullable":
			c.nullableKw = true
			c.nullable = optBool(v)
		case "index":
			c.index = optBool(v)
		case "unique":
			c.unique = optBool(v)
		case "default", "insert_default":
			tag("SA-C5")
			switch {
			case v.Kind == "literal" && v.LitKind == "none":
			case v.Kind == "literal" && v.LitKind != "bytes" && v.LitKind != "ellipsis":
				c.defaultKind, c.defaultValue = "scalar", v.Literal
			case v.Kind == "lambda":
				c.defaultKind = "callable"
			default:
				c.defaultKind = nil
			}
		case "default_factory":
			c.defaultKind = nil
		case "server_default":
			tag("SA-C5")
			c.serverDefault = true
			if s, ok := litStr(v); ok {
				c.serverDefaultText = &s
			} else if v.Kind == "call" && l.canon(file, scope, &v) == "sqlalchemy.text" && len(v.Args) == 1 {
				if s, ok := litStr(v.Args[0]); ok {
					c.serverDefaultText = &s
				}
			}
		case "autoincrement":
			c.autoincrement = true
		case "key":
			tag("SA-C5")
			if s, ok := litStr(v); ok {
				c.key, c.keySet = s, true
			} else {
				c.keyUnknown = true
			}
		case "use_existing_column":
			c.useExisting = true
		}
	}
	tag("SA-C5")
	switch {
	case typeExpr != nil:
		l.explicitType(c, g, file, scope, *typeExpr, "SA-C2")
	case ann != nil:
		a := l.readAnnotation(file, scope, ann.Args[0])
		switch {
		case a.why != "" || a.relationship:
			why := a.why
			if why == "" {
				why = "the annotation names a mapped class"
			}
			c.intLike = true
			c.reason("SA-C1", "type", why)
		default:
			l.annotationType(c, g, file, scope, a)
		}
	default:
		c.intLike = true
		c.reason("SA-M2", "type", "no type argument (a foreign key's type comes from its target)")
	}
	if ann != nil {
		c.annotated = true
		c.optional = l.readAnnotation(file, scope, ann.Args[0]).optional
	}
	return ""
}

func optBool(v facts.PythonModelExpr) *bool {
	if b, ok := litBool(v); ok {
		return &b
	}
	return nil
}

func exprText(e facts.PythonModelExpr) string {
	if e.Name != "" {
		return e.Name
	}
	if e.Text != "" {
		return e.Text
	}
	return e.Kind
}

// foreignKey reads a ForeignKey(...) item (SA-C6).
func (l *linker) foreignKey(c *column, file string, scope int, a facts.PythonModelExpr, mixin bool) string {
	tag("SA-C6")
	if len(a.Args) != 1 {
		c.fkUnknown = true
		c.reason("SA-C6", "foreign_keys", "ForeignKey arguments are not read")
		return ""
	}
	var onDelete, onUpdate any
	hasUpdate := false
	for _, k := range a.Keywords {
		s, ok := litStr(k.Value)
		switch {
		case k.Name == "ondelete" && ok:
			onDelete = s
		case k.Name == "onupdate" && ok:
			onUpdate, hasUpdate = s, true
		default:
			c.fkUnknown = true
			c.reason("SA-C6", "foreign_keys", "ForeignKey keyword "+k.Name+" is not read")
			return ""
		}
	}
	target := a.Args[0]
	if s, ok := litStr(target); ok {
		fk := splitTarget(s)
		if fk == nil {
			c.fkUnknown = true
			c.reason("SA-C6", "foreign_keys", "ForeignKey target "+strconv.Quote(s)+" is not read")
			return ""
		}
		fk.OnDelete = onDelete
		fk.File, fk.Line = c.file, c.line
		if hasUpdate {
			fk.Columns, fk.RefColumns, fk.OnUpdate = []string{c.name}, []string{fk.Column}, onUpdate
		}
		c.fks = append(c.fks, fk)
		return ""
	}
	if target.Kind != "name" || hasUpdate {
		c.fkUnknown = true
		c.reason("SA-C6", "foreign_keys", "ForeignKey target is not read")
		return ""
	}
	if mixin {
		return "a mixin column's ForeignKey names a column object (SQLAlchemy needs declared_attr)"
	}
	parts := strings.Split(target.Name, ".")
	o := objFK{file: file, scope: scope, onDelete: onDelete, line: c.line}
	switch {
	case len(parts) == 2:
		o.head, o.attr = parts[0], parts[1]
	case len(parts) == 4 && parts[1] == "__table__" && (parts[2] == "c" || parts[2] == "columns"):
		o.head, o.attr, o.viaTable = parts[0], parts[3], true
	case len(parts) == 3 && (parts[1] == "c" || parts[1] == "columns"):
		o.head, o.attr, o.viaTable = parts[0], parts[2], true
	default:
		c.fkUnknown = true
		c.reason("SA-C6", "foreign_keys", "ForeignKey target "+target.Name+" is not read")
		return ""
	}
	c.objFKs = append(c.objFKs, o)
	return ""
}

// splitTarget applies K3's last-dot split to "<table>.<column>" or
// "<schema>.<table>.<column>".
func splitTarget(v string) *models.ForeignKey {
	if strings.ContainsAny(v, "\"'`") {
		return nil
	}
	i := strings.LastIndex(v, ".")
	if i <= 0 || i == len(v)-1 {
		return nil
	}
	fk := &models.ForeignKey{Column: v[i+1:], Table: v[:i]}
	if j := strings.LastIndex(fk.Table, "."); j >= 0 {
		s := fk.Table[:j]
		fk.Schema, fk.Table = &s, fk.Table[j+1:]
	}
	return fk
}

// camelToSnake is Flask-SQLAlchemy 3.1's camel_to_snake_case
// (model.py:315-318): re.sub(r"((?<=[a-z0-9])[A-Z]|(?!^)[A-Z](?=[a-z]))",
// r"_\1", name).lower().lstrip("_").
func camelToSnake(name string) string {
	var b strings.Builder
	rs := []rune(name)
	for i, r := range rs {
		upper := r >= 'A' && r <= 'Z'
		if upper && i > 0 {
			prev := rs[i-1]
			afterLowerDigit := prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9'
			beforeLower := i+1 < len(rs) && rs[i+1] >= 'a' && rs[i+1] <= 'z'
			if afterLowerDigit || beforeLower {
				b.WriteByte('_')
			}
		}
		b.WriteRune(r)
	}
	return strings.TrimLeft(strings.ToLower(b.String()), "_")
}
