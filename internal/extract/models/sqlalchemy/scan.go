package sqlalchemy

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// role is a class's part in another class's method resolution order.
type role int

const (
	roleSelf   role = iota
	roleMixin       // a plain repository class or an __abstract__ declarative class: its columns are copied (SA-M5)
	roleRoot        // the declarative base class: copied like a mixin, its settings aside
	roleUnread      // a repository class whose body is not captured
	roleMapped      // a mapped ancestor: inherited, never copied
	roleNone        // an external class without SQLAlchemy members
	roleOpaque      // an external or unresolved class whose members are not read
)

func (l *linker) roleOf(e mroEntry, i int) role {
	if i == 0 {
		return roleSelf
	}
	if e.key == nil {
		if e.opaque {
			return roleOpaque
		}
		return roleNone
	}
	switch l.classify(*e.key).state {
	case stMapped, stRefused:
		return roleMapped
	case stAbstract:
		return roleMixin
	case stRoot:
		return roleRoot
	case stPlain:
		cr := l.classes[*e.key]
		if cr == nil || !cr.rec.MembersCaptured {
			return roleUnread
		}
		return roleMixin
	}
	return roleOpaque
}

// scanResult is what a mapped class's method resolution order states.
type scanResult struct {
	firstMapped int
	failure     string
	// refuse is set when SA-K1 refuses the class (__bind_key__).
	refuse string
	// hasTable is set when a non-mapped class of the order assigns
	// __table__ (SA-M4).
	hasTable string
	// tablename: the name, its row, or why it is unknown.
	tablename, tablenameRow, tablenameWhy string
	tablenameUnknownBefore                bool
	firstDefiner                          int
	firstDefinerMapped                    bool
	firstDefinerDeclared                  bool
	columns                               []*column
	partial, consPartial                  []models.Reason
	tableArgs                             *facts.PythonModelMember
	tableArgsFile                         string
	tableArgsScope                        int
	tableArgsUnknown                      string
	tableArgsLine                         int
	pkcInArgs                             bool
	pkOpen                                string
}

// primaryKey says whether the table's primary key is known from the
// columns read and, if so, whether there is one.
func (s *scanResult) primaryKey() (known, has bool) {
	known = len(s.partial) == 0 && s.tableArgsUnknown == "" && s.pkOpen == ""
	has = s.pkcInArgs
	for _, c := range s.columns {
		switch {
		case c.unknown || c.pk == nil:
			known = false
		case *c.pk:
			has = true
		}
	}
	return known || has, has
}

// lookup finds the nearest class of the order whose own body defines name
// (SQLAlchemy reads __tablename__, __table_args__ and __mapper_args__ by
// attribute lookup, but only when a class that is not mapped defines it:
// decl_base.py _scan_attributes). It returns the definer's index and
// member, whether some non-mapped class defines it, and why the lookup is
// unknown (an external class or an unread statement before the definer).
func (l *linker) lookup(mro []mroEntry, roles []role, name string) (int, *facts.PythonModelMember, *classRec, bool, string) {
	first, nonMapped := -1, false
	var member *facts.PythonModelMember
	var owner *classRec
	unknown := ""
	for i, e := range mro {
		switch roles[i] {
		case roleNone, roleUnread:
			continue
		case roleOpaque:
			if first < 0 && unknown == "" {
				unknown = "base " + e.ext + " is not read"
			}
			continue
		}
		cr := l.classes[*e.key]
		if cr == nil {
			continue
		}
		for j := range cr.rec.Members {
			m := &cr.rec.Members[j]
			// An unread statement in a class up to and including the
			// definer's may bind the name too.
			if m.Kind == "other" && !l.typeChecking(cr, m) && (first < 0 || first == i) && unknown == "" {
				unknown = "an unread statement in class " + cr.rec.Name + " (line " + itoa(m.Line) + ")"
			}
			if m.Name != name || m.Kind == "class" {
				continue
			}
			if roles[i] != roleMapped {
				nonMapped = true
			}
			if first < 0 {
				first, member, owner = i, m, cr
			}
		}
	}
	return first, member, owner, nonMapped, unknown
}

// typeChecking is SA-M6: `if TYPE_CHECKING:` (no else) adds no member.
func (l *linker) typeChecking(cr *classRec, m *facts.PythonModelMember) bool {
	if m.Detail != "if_statement" || m.Value == nil || m.Value.Kind != "name" {
		return false
	}
	return l.canon(cr.file, cr.rec.Scope, m.Value) == "typing.TYPE_CHECKING"
}

// scan reads a mapped class's order: the dunder settings and the columns
// of the class and the classes it copies columns from (SA-M1..M6).
func (l *linker) scan(cr *classRec, mro []mroEntry) *scanResult {
	s := &scanResult{firstMapped: -1, firstDefiner: -1}
	roles := make([]role, len(mro))
	for i, e := range mro {
		roles[i] = l.roleOf(e, i)
		if i > 0 && roles[i] == roleMapped && s.firstMapped < 0 {
			s.firstMapped = i
		}
	}
	dataclass := l.classify(cr.key).dataclass
	// __tablename__ (SA-N1).
	first, m, owner, nonMapped, unknown := l.lookup(mro, roles, "__tablename__")
	s.firstDefiner = first
	if first >= 0 {
		s.firstDefinerMapped = roles[first] == roleMapped
	}
	switch {
	case unknown != "":
		s.tablenameUnknownBefore = true
		s.tablenameRow, s.tablenameWhy = "SA-N1", unknown
	case first < 0 || !nonMapped:
	default:
		switch {
		case m.Kind == "method":
			s.firstDefinerDeclared = true
			s.tablenameRow, s.tablenameWhy = "SA-N1", "__tablename__ is a declared_attr of "+owner.rec.Name
		case m.Kind == "assign" && m.Value != nil && m.Value.Kind == "literal" && m.Value.LitKind == "str":
			s.tablename, s.tablenameRow = m.Value.Literal, "SA-N1"
		default:
			s.tablenameRow, s.tablenameWhy = "SA-N1", "__tablename__ of "+owner.rec.Name+" is not a literal"
		}
	}
	if first >= 0 && m.Kind == "method" {
		s.firstDefinerDeclared = true
	}
	// __table_args__ (SA-X1).
	first, m, owner, nonMapped, unknown = l.lookup(mro, roles, "__table_args__")
	switch {
	case unknown != "":
		s.tableArgsUnknown = "__table_args__ may be set by " + unknown
	case first < 0 || !nonMapped:
	case m.Kind == "assign" && m.Value != nil:
		s.tableArgs, s.tableArgsFile, s.tableArgsScope, s.tableArgsLine = m, owner.file, owner.rec.Scope, m.Line
		s.pkcInArgs = l.argsHavePKC(owner, m)
	default:
		s.tableArgsUnknown = "__table_args__ of " + owner.rec.Name + " is not read"
		s.tableArgsLine = m.Line
	}
	// __mapper_args__ (SA-M4).
	first, m, owner, nonMapped, unknown = l.lookup(mro, roles, "__mapper_args__")
	switch {
	case unknown != "":
		s.partialf("SA-M4", cr.file, cr.rec.Line, "__mapper_args__ may be set by "+unknown)
	case first < 0 || !nonMapped:
	case !l.mapperArgsRead(m):
		s.partialf("SA-M4", owner.file, m.Line, "__mapper_args__ of "+owner.rec.Name+" has keys the rows do not read")
	}
	// Members: the class and what it copies, nearest first (SA-M5).
	end := len(mro)
	if s.firstMapped > 0 {
		end = s.firstMapped
		inParent := map[string]bool{}
		if pm, why := l.mro(*mro[s.firstMapped].key, 0); why == "" {
			for _, e := range pm {
				inParent[e.id()] = true
			}
		}
		for i := s.firstMapped + 1; i < len(mro); i++ {
			if !inParent[mro[i].id()] && roles[i] != roleNone {
				s.partialf("SA-M5", cr.file, cr.rec.Line, "a base after the mapped base is not in its order: "+entryName(mro[i]))
			}
		}
	}
	seen := map[string]bool{}
	for i := 0; i < end; i++ {
		e := mro[i]
		switch roles[i] {
		case roleNone:
			// An audited mixin's names shadow a column a later class of
			// the order defines (SA-K4).
			for _, n := range e.names {
				seen[n] = true
			}
			continue
		case roleOpaque:
			why := "base " + entryName(e) + " is not read: it may add columns"
			if e.why != "" {
				why += " (" + e.why + ")"
			}
			s.partialf("D", cr.file, cr.rec.Line, why)
			continue
		case roleUnread:
			s.partialf("SA-M5", cr.file, cr.rec.Line, "the body of base "+entryName(e)+" is not captured (it may add columns)")
			continue
		case roleMapped:
			continue
		}
		bc := l.classes[*e.key]
		if bc == nil {
			continue
		}
		if !bc.rec.MembersCaptured {
			s.partialf("SA-M5", bc.file, bc.rec.Line, "the body of "+bc.rec.Name+" is not captured (it may add columns)")
			continue
		}
		for j := range bc.rec.Members {
			mem := &bc.rec.Members[j]
			if mem.Kind == "other" {
				if l.typeChecking(bc, mem) {
					tag("SA-M6")
					continue
				}
				s.partialf("D", bc.file, mem.Line, "statement "+mem.Detail+" in "+bc.rec.Name+" is not read")
				continue
			}
			if mem.Name == "" {
				continue
			}
			if isDunder(mem.Name) {
				l.dunderMember(s, bc, roles[i], mem)
				continue
			}
			if roles[i] == roleRoot && (mem.Name == "metadata" || mem.Name == "type_annotation_map") {
				continue
			}
			if seen[mem.Name] {
				continue
			}
			seen[mem.Name] = true
			c, why, failure := l.member(bc, roles[i] != roleSelf, dataclass, mem)
			switch {
			case failure != "":
				if s.failure == "" {
					s.failure = failure
				}
			case why != "":
				s.partialf(whyRow(why), bc.file, mem.Line, whyText(why))
			case c != nil:
				if roles[i] == roleMixin || roles[i] == roleRoot {
					tag("SA-M5")
				}
				s.columns = append(s.columns, c)
			}
		}
	}
	return s
}

// dunderMember applies the dunder rows of one member of a class the scan
// copies from: __table__ (SA-M4), __bind_key__ (SA-K1); the other dunders
// SQLAlchemy reads are found by lookup.
func (l *linker) dunderMember(s *scanResult, bc *classRec, r role, m *facts.PythonModelMember) {
	switch m.Name {
	case "__tablename__", "__table_args__", "__mapper_args__", "__abstract__", "__allow_unmapped__":
	case "__table__":
		if s.hasTable == "" {
			s.hasTable = "__table__ is assigned in " + bc.rec.Name
		}
	case "__bind_key__":
		if s.refuse == "" {
			s.refuse = "__bind_key__ in " + bc.rec.Name + " (another metadata)"
		}
	default:
		if m.Kind == "method" {
			if len(m.Decorators) > 0 {
				s.partialf("SA-M4", bc.file, m.Line, "decorated method "+m.Name+" is not read")
			}
			return
		}
		if m.Value == nil || !literalValue(*m.Value) {
			s.partialf("D", bc.file, m.Line, "class attribute "+m.Name+" is not read")
		}
	}
}

func (s *scanResult) partialf(row, file string, line int, why string) {
	tag(row)
	s.partial = append(s.partial, models.Reason{Row: row, Fact: models.Fact("column_set"), File: file, Line: line, Reason: why})
}

// mapperArgsRead is SA-M4's read set: a literal dict whose keys are
// polymorphic_on, polymorphic_identity and eager_defaults.
func (l *linker) mapperArgsRead(m *facts.PythonModelMember) bool {
	if m.Kind != "assign" || m.Value == nil || m.Value.Kind != "dict" {
		return false
	}
	for _, k := range m.Value.Keys {
		if k.Kind != "literal" || k.LitKind != "str" || !mapperKeys[k.Literal] {
			return false
		}
		if k.Literal == "polymorphic_load" {
			tag("SA-M4b")
		}
	}
	return true
}

// mapperKeys are SA-M4's read keys; polymorphic_load (SA-M4b) is in the
// set because the oracle shows the facts unchanged by it
// (sa_m4b_polymorphic_load).
var mapperKeys = map[string]bool{"polymorphic_on": true, "polymorphic_identity": true, "eager_defaults": true, "polymorphic_load": true}

func entryName(e mroEntry) string {
	if e.key != nil {
		return e.key.name
	}
	return strings.TrimPrefix(e.ext, "sa:")
}

// whyRow and whyText split a "<row>: <reason>" partial reason.
func whyRow(why string) string {
	if i := strings.Index(why, ": "); i > 0 {
		return why[:i]
	}
	return "D"
}

func whyText(why string) string {
	if i := strings.Index(why, ": "); i > 0 {
		return why[i+2:]
	}
	return why
}

func itoa(n int) string { return strconv.Itoa(n) }

func literalValue(e facts.PythonModelExpr) bool {
	switch e.Kind {
	case "literal":
		return true
	case "tuple", "list":
		for _, a := range e.Args {
			if !literalValue(a) {
				return false
			}
		}
		return true
	case "dict":
		for i, k := range e.Keys {
			if !literalValue(k) || i >= len(e.Args) || !literalValue(e.Args[i]) {
				return false
			}
		}
		return true
	}
	return false
}
