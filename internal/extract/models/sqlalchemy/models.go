// Package sqlalchemy is the SQLAlchemy front end of the model kit (T101,
// ADR 0110; docs/extract/schema-sqlalchemy.md). It reads SQLAlchemy 2.0.x
// and 2.1.x declarative classes, Flask-SQLAlchemy 3.1 `db.Model` classes
// and Core `Table("name", metadata, ...)` calls from the cached Python
// model payload (version 3), resolves names through the Python module
// resolver and hands one group of tables per metadata to the tool-neutral
// kit (internal/extract/models), which resolves foreign keys within the
// group, compares the tables with migration sets and emits the records.
//
// Every fact comes from one row of the claim contract; whatever no row
// reads stays unknown, with the row that refused it as the reason. Facts
// that differ by dialect are stated for sqlite and postgresql only, as the
// fixture oracle (TestSQLAlchemyOracle) compares them.
package sqlalchemy

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Tool is the model group's tool: group keys are
// "models/sqlalchemy/<file of the declarative base, SQLAlchemy() instance
// or MetaData binding>".
const Tool = "sqlalchemy"

// Dialects are the dialects the rows state per-dialect facts for (SA-V6).
var Dialects = []string{"postgresql", "sqlite"}

// Input carries the current Python facts, the shared resolver, the
// link-time sources (pins and binding values are read from them), the
// test-scope rules and the migration pass's records for the overlap
// comparison.
type Input struct {
	Python     map[string]facts.Facts
	Resolver   *python.ModuleResolver
	Sources    map[string][]byte
	Tests      testscope.Rules
	Migrations []contract.Node
	Edges      []contract.Edge
}

// Result is what Link returns: the records, the diagnostics and the
// source lines the front end read (Read), so the SQLModel front end's
// "found, not read" markers (rows U1, U3 of python-models.md) leave them
// out.
type Result struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
	Read        map[string]bool
}

// ReadKey names a class or Core table call the front end decided:
// "<file>:<line>".
func ReadKey(file string, line int) string { return fmt.Sprintf("%s:%d", file, line) }

// claimTag is a test-only hook: every claim branch reports its row.
var claimTag func(row string)

// debugPanics lets a test see the stack of a step failure.
var debugPanics = false

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

type classRec struct {
	key  classKey
	file string
	rec  *facts.PythonModelClass
}

type linker struct {
	// strict makes a column with an unread argument unknown as a whole
	// (ColumnReader), instead of SA-M10.
	strict  bool
	in      Input
	steps   *models.Steps
	classes map[classKey]*classRec
	info    map[classKey]*cinfo
	groups  map[string]*group
	notDB   map[string]bool
	order   []*group
	read    map[string]bool
	// built holds each mapped class's decision, for single-table
	// inheritance and object foreign keys.
	built map[classKey]*decision
	// coreBindings maps "<file>#<name>" of a Core table binding to its table.
	coreBindings map[string]*table
	// scanning is the group of the mapped class being scanned (its type
	// map and pins decide the types of copied mixin columns too).
	scanning *group
	// dirFiles lists the retained sources by directory, for the pins.
	dirFiles map[string][]string
	// queryAssigned is assignedQuery's index (loads.go), noColumnLibs
	// what the lock files say of a library (locks.go).
	queryAssigned map[string]string
	noColumnLibs  map[string]bool
	// lineStarts caches each source's line start offsets (forwardRef).
	lineStarts map[string][]int
	// conventionKeys are the MetaData bindings ("md:<file>#<name>") a
	// naming-convention write reaches; conventionAll is set when a write
	// reaches every group (naming.go).
	conventionKeys map[string]bool
	conventionAll  bool
	// eager holds each class's eager-load closure, backrefs the classes
	// whose eager backref(...) gives a class a relationship, and
	// eagerOpenAll is set when such a backref's target is not known
	// (eager.go).
	eager        map[classKey]*eagerInfo
	backrefs     map[classKey][]classKey
	eagerOpenAll bool
}

// addClasses records the model classes of a file's payload.
func (l *linker) addClasses(f string) {
	p := l.in.Python[f].Python
	if p == nil || p.Models == nil || !p.ModelsValid() {
		return
	}
	for i := range p.Models.Classes {
		c := &p.Models.Classes[i]
		k := classKey{f, c.Scope, c.Name}
		l.classes[k] = &classRec{key: k, file: f, rec: c}
	}
}

// Link reads every SQLAlchemy model source of the repository. A failure in
// one class, table or site never stops the others.
func Link(in Input) Result {
	l := &linker{in: in, steps: &models.Steps{Panics: debugPanics}, classes: map[classKey]*classRec{}, info: map[classKey]*cinfo{},
		groups: map[string]*group{}, notDB: map[string]bool{}, read: map[string]bool{}, built: map[classKey]*decision{}, coreBindings: map[string]*table{},
		conventionKeys: map[string]bool{}}
	files := make([]string, 0, len(in.Python))
	for f := range in.Python {
		p := in.Python[f].Python
		if p == nil || p.Models == nil || !p.ModelsValid() {
			continue
		}
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		l.addClasses(f)
	}
	// Naming conventions set after MetaData() (naming.go), before any
	// constraint name is read.
	conventionsRead := false
	l.steps.Guard("", "naming conventions", "naming_convention writes", func() { l.namingConventions(); conventionsRead = true })
	if !conventionsRead {
		l.conventionAll = true
		for _, g := range l.order {
			g.namesUnknown = true
		}
	}
	// Classes: discovery and the table decision of every mapped class.
	for _, f := range files {
		p := in.Python[f].Python
		for i := range p.Models.Classes {
			c := &p.Models.Classes[i]
			k := classKey{f, c.Scope, c.Name}
			l.steps.Guard(f, "class", fmt.Sprintf("%s:%d: model class %s", f, c.Line, c.Name), func() { l.class(l.classes[k]) })
		}
	}
	// Core tables and imperative mappings.
	for _, f := range files {
		p := in.Python[f].Python
		tableLines := map[int]bool{}
		for i := range p.Models.Tables {
			t := &p.Models.Tables[i]
			tableLines[t.Line] = true
			l.steps.Guard(f, "core table", fmt.Sprintf("%s:%d: Table call", f, t.Line), func() { l.coreTable(f, t) })
		}
		for _, line := range p.Models.CoreTables {
			if !tableLines[line] {
				l.steps.Guard(f, "imperative mapping", fmt.Sprintf("%s:%d: map_imperatively call", f, line), func() { l.imperative(f, line) })
			}
		}
	}
	l.finishClasses()
	l.withdrawFailedModules()
	for _, f := range files {
		p := in.Python[f].Python
		for _, s := range p.Models.Sites {
			l.steps.Guard(f, "site", fmt.Sprintf("%s:%d: %s site", f, s.Line, s.Kind), func() { l.site(f, s) })
		}
	}
	out := Result{Read: l.read}
	l.assignRoots()
	for _, g := range l.order {
		var records []*models.Table
		for _, t := range g.tables {
			if t.refused != "" {
				continue
			}
			l.steps.Guard(t.file, "record", "model table "+t.identity, func() { records = append(records, t.record(l)) })
		}
		if len(records) == 0 {
			continue
		}
		nodes, edges := models.Link(records, models.LinkInput{Group: g.kitGroup(), Rows: kitRows, Tag: claimTag, Steps: l.steps, Sources: in.Sources, Migrations: in.Migrations, Edges: in.Edges})
		out.Nodes = append(out.Nodes, nodes...)
		out.Edges = append(out.Edges, edges...)
	}
	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].Identity < out.Nodes[j].Identity })
	for i := range l.steps.Diagnostics {
		l.steps.Diagnostics[i].Message += DiagnosticMarker
	}
	out.Diagnostics = l.steps.Diagnostics
	return out
}

// withdrawFailedModules is SA-P1 for the rest of a module: a class or
// table the module cannot create raises when the module is imported, so
// no other table of that module exists either (the import fails).
func (l *linker) withdrawFailedModules() {
	failed := map[string]string{}
	for _, d := range l.steps.Diagnostics {
		if d.Code == "schema_model_import_failure" {
			if _, ok := failed[d.File]; !ok {
				failed[d.File] = d.Message
			}
		}
	}
	for _, g := range l.order {
		for _, t := range g.tables {
			why, ok := failed[t.file]
			if !ok || t.refused != "" {
				continue
			}
			if i := strings.Index(why, ": "); i > 0 {
				why = why[:i]
			}
			t.refused = "module " + t.file + " fails to import (" + why + ")"
			l.notClaimed(t.file, t.modelLine, "model table "+t.model, "SA-P1", t.refused)
		}
	}
}

// DiagnosticMarker ends every diagnostic of this front end (its own and
// the kit's for its groups): the schema views give a Python file's
// schema_model_ diagnostics to the SQLModel group except those that carry
// it (internal/server sqlalchemyMarker), since a SQLAlchemy class may sit
// in a file without a claimed table of any group.
const DiagnosticMarker = " [SQLAlchemy front end]"

// kitRows names this contract's rows for the kit's shared steps.
var kitRows = models.Rows{Emit: "SA-L1", ForeignKeys: "SA-L2", Overlap: "SA-L3"}

func (l *linker) diag(file, severity, code, message string) {
	l.steps.Diag(file, severity, code, message)
}

// notClaimed records a class or table call that claims no table, with the
// row that decided it.
func (l *linker) notClaimed(file string, line int, subject, row, why string) {
	tag(row)
	l.diag(file, "info", "schema_model_not_claimed", fmt.Sprintf("%s:%d: %s: no table claimed (%s: %s)", file, line, subject, row, why))
}

// groupKind says what owns a group's metadata.
type groupKind int

const (
	groupBase     groupKind = iota // a declarative base class
	groupFlask                     // a Flask-SQLAlchemy SQLAlchemy() instance
	groupMetadata                  // a module-level MetaData() binding
)

// group is one metadata: its tables, pins and the settings its owner
// states.
type group struct {
	// queryClass is set when the SQLAlchemy() instance is given its own
	// query class.
	queryClass bool
	key        string
	file, name string
	kind       groupKind
	// root is "<file>" or, when one file owns several groups, "<file>#<name>".
	root string
	pins map[string]any
	// major is the SQLAlchemy major the pins name ("2.0", "2.1"), empty
	// when unpinned; flask the Flask-SQLAlchemy major ("3"), empty when
	// unpinned.
	major, flask string
	// refusedWhy is set when SA-K1 refuses the whole group (D).
	refusedWhy     string
	refusedRow     string
	refusedFile    string
	refusedLine    int
	typeMap        map[string]facts.PythonModelExpr
	typeMapFile    string
	typeMapScope   int
	typeMapUnknown string
	// namesUnknown is set when the metadata may generate or rewrite
	// constraint names (a naming_convention, an unread MetaData).
	namesUnknown bool
	// metadata is the MetaData binding the group's base uses ("" for the
	// one its base makes), convention its naming_convention= text and the
	// file that writes it (Conventions reads them).
	metadata                   string
	convention, conventionFile string
	tables                     []*table
}

func (l *linker) newGroup(key, file, name string, kind groupKind) *group {
	g := &group{key: key, file: file, name: name, kind: kind}
	g.pins, g.major, g.flask = l.pins(file)
	switch {
	case g.major != "" && g.major != "2.0" && g.major != "2.1":
		g.refuse("SA-K1", file, 1, "SQLAlchemy "+g.pins["sqlalchemy"].(string)+" is outside the 2.0 and 2.1 majors")
	case kind == groupFlask && g.flask != "" && g.flask != "3":
		g.refuse("SA-K1", file, 1, "Flask-SQLAlchemy "+g.pins["flask-sqlalchemy"].(string)+" is not 3.x")
	}
	g.namesUnknown = l.conventionAll || l.conventionKeys[key]
	l.groups[key] = g
	l.order = append(l.order, g)
	return g
}

func (g *group) refuse(row, file string, line int, why string) {
	tag(row)
	if g.refusedWhy == "" {
		g.refusedWhy, g.refusedRow, g.refusedFile, g.refusedLine = why, row, file, line
	}
}

// assignRoots sets each group's root: its owner's file, with the owner's
// name appended when one file owns several groups.
func (l *linker) assignRoots() {
	perFile := map[string]int{}
	for _, g := range l.order {
		perFile[g.file]++
	}
	for _, g := range l.order {
		g.root = g.file
		if perFile[g.file] > 1 {
			g.root = g.file + "#" + g.name
		}
	}
}

// kitGroup is the kit's group: run-time dialects sqlite and postgresql
// (SA-V6), verification oracle (the fixture oracle compares every claimed
// form), the assumptions every table states.
func (g *group) kitGroup() models.Group {
	var pins map[string]any
	if len(g.pins) > 0 {
		pins = g.pins
	}
	return models.Group{Tool: Tool, Root: g.root, Pins: pins, Assumptions: TableAssumptions(), Dialects: append([]string(nil), Dialects...), Verification: models.VerificationOracle}
}

// imperative is SA-U1 for a map_imperatively call: a marker, no claims.
func (l *linker) imperative(file string, line int) {
	tag("SA-U1")
	l.read[ReadKey(file, line)] = true
	l.diag(file, "info", "schema_model_not_claimed", fmt.Sprintf("%s:%d: imperative mapping: tables defined at run time, not read (SA-U1)", file, line))
}

// isDunder reports a `__name__` attribute.
func isDunder(name string) bool {
	return len(name) > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__")
}
