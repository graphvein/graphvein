package tableaccess

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the chain of an ORM statement for rows CT-P1 (select),
// CT-P2 (insert, update, delete) and CT-P6 (legacy queries), and what later
// code does with a name that holds one. One rule decides whether a site is
// complete: every link, every argument and every later use has to be on a
// closed list of forms that add no table; anything else makes the site
// partial (docs/extract/table-access.md, "Python rows").

// How a builder method's arguments are read.
type argumentKind int

const (
	argConditions argumentKind = iota // an argument is a condition or an SQL expression
	argValues                         // an argument is a value, which may hold SQL expressions
	argPlain                          // plain values only
)

// statementBuilders are the methods that keep a statement's entities.
var statementBuilders = map[string]argumentKind{
	"filter": argConditions, "where": argConditions, "filter_by": argConditions, "order_by": argConditions, "group_by": argConditions,
	"having": argConditions, "distinct": argConditions, "returning": argConditions,
	"correlate": argPlain, "correlate_except": argPlain,
	"values": argValues, "ordered_values": argValues, "on_conflict_do_update": argValues, "on_conflict_do_nothing": argValues, "from_select": argValues,
	"limit": argPlain, "offset": argPlain, "slice": argPlain, "fetch": argPlain, "with_for_update": argPlain, "populate_existing": argPlain,
	"execution_options": argPlain, "params": argPlain, "yield_per": argPlain, "autoflush": argPlain, "enable_eagerloads": argPlain,
	"tuples": argPlain, "set_label_style": argPlain, "inline": argPlain, "return_defaults": argPlain,
}

// queryReads are the Query methods that run it and read, with their
// operation (the last four are Flask-SQLAlchemy's).
var queryReads = map[string]string{
	"all": "select", "first": "select", "one": "select", "one_or_none": "select", "scalar": "select", "count": "count", "get": "get",
	"get_or_404": "get", "first_or_404": "select", "one_or_404": "select", "paginate": "select",
}

// queryWrites are the Query methods that run an UPDATE or DELETE.
var queryWrites = map[string]bool{"update": true, "delete": true}

// statementEnds turn a statement into a subquery or a value of another one:
// the links after them are not its methods.
var statementEnds = map[string]bool{"subquery": true, "cte": true, "scalar_subquery": true, "as_scalar": true, "exists": true, "label": true, "lateral": true}

// setOperations combine a statement with the ones in their arguments.
var setOperations = map[string]bool{"union": true, "union_all": true, "intersect": true, "intersect_all": true, "except_": true, "except_all": true}

// queryNoLoad are loader options that load no other table.
var queryNoLoad = map[string]bool{
	"sqlalchemy.orm.load_only": true, "sqlalchemy.orm.defer": true, "sqlalchemy.orm.undefer": true,
	"sqlalchemy.orm.lazyload": true, "sqlalchemy.orm.noload": true, "sqlalchemy.orm.raiseload": true,
}

// sqlExpressions are the SQLAlchemy functions whose tables are those of
// their arguments.
var sqlExpressions = map[string]bool{}

func init() {
	for _, n := range []string{"distinct", "cast", "try_cast", "type_coerce", "case", "extract", "literal", "null", "true", "false", "desc", "asc",
		"nullsfirst", "nullslast", "nulls_first", "nulls_last", "and_", "or_", "not_", "between", "tuple_", "any_", "all_", "collate", "over", "within_group", "bindparam", "exists"} {
		sqlExpressions["sqlalchemy."+n] = true
		sqlExpressions["sqlalchemy.sql."+n] = true
		sqlExpressions["sqlalchemy.sql.expression."+n] = true
		sqlExpressions["sqlmodel."+n] = true
	}
	sqlExpressions["sqlmodel.col"] = true
}

func sqlExpression(canonical string) bool {
	return sqlExpressions[canonical] || strings.HasPrefix(canonical, "sqlalchemy.func.") || strings.HasPrefix(canonical, "sqlmodel.func.") || strings.HasPrefix(canonical, "sqlalchemy.sql.func.")
}

func sqlLibrary(canonical string) bool {
	return strings.HasPrefix(canonical, "sqlalchemy.") || strings.HasPrefix(canonical, "sqlmodel.")
}

// entity is one table a statement selects from.
type entity struct {
	t     modelTable
	class bool // selected as the class, not by columns
}

// statement is the state of one chain.
type statement struct {
	l     pythonFile
	row   string
	scope int
	// query is set for a legacy query, whose methods also run it.
	query    bool
	entities []entity
	// joined are the tables of joins and select_from, joins that a join was
	// made and from that the FROM list was set.
	joined      map[string]modelTable
	joins, from bool
	// replaced is set once with_entities or with_only_columns took the
	// place of the entities.
	replaced bool
	// named are the tables conditions and orderings use.
	named map[string]bool
	// compared are the tables of columns compared in a condition, which
	// are in the FROM list whatever the entities are.
	compared map[string]bool
	// open says why the statement may use tables that are not known;
	// unresolved counts entities and join targets that are no model.
	open       string
	unresolved int
}

func (l pythonFile) newStatement(row string, scope int) *statement {
	return &statement{l: l, row: row, scope: scope, joined: map[string]modelTable{}, named: map[string]bool{}, compared: map[string]bool{}}
}

func (c *statement) clone() *statement {
	d := *c
	d.entities = slices.Clone(c.entities)
	d.joined, d.named, d.compared = maps.Clone(c.joined), maps.Clone(c.named), maps.Clone(c.compared)
	return &d
}

func (c *statement) opened(why string) {
	if c.open == "" {
		c.open = why
	}
}

// tables are the tables the statement reads by its entities and joins.
func (c *statement) tables() map[string]modelTable {
	out := maps.Clone(c.joined)
	for _, e := range c.entities {
		out[e.t.identity] = e.t
	}
	return out
}

func (c *statement) tag(form string) { c.l.in.tag(c.row + "/" + form) }

// selectEntity adds one selected entity: a class, a column, or an SQL
// expression over columns. An attribute that is no column read is no entity:
// its SQL may name other tables only.
func (c *statement) selectEntity(e facts.PythonModelExpr) {
	e = c.unlabelled(e)
	t, form, ok := c.l.entity(c.scope, e)
	switch {
	case ok && (form == "model class" || form == "aliased(M)"):
		c.tag(form)
		c.entities = append(c.entities, entity{t, true})
		return
	case ok:
		name := e.Name
		if e.Kind == "call" {
			name = e.Args[0].Name
		}
		if !t.attributes[lastSegment(name)] {
			c.unresolved++
			return
		}
		c.tag(form)
		c.entities = append(c.entities, entity{t, false})
		return
	case c.nested(e):
		// A statement of its own.
		return
	}
	d := c.clone()
	d.entities, d.named, d.open = nil, map[string]bool{}, ""
	if e.Kind != "call" && e.Kind != "compare" && e.Kind != "operator" || !d.expression(e) {
		c.unresolved++
		return
	}
	if d.open != "" {
		c.unresolved++
		return
	}
	for _, id := range sortedSet(d.named) {
		c.tag("func(M.c)")
		c.entities = append(c.entities, entity{c.l.byIdentity(id), false})
	}
}

// unlabelled takes .label("x") off an entity: it names the entity only.
func (c *statement) unlabelled(e facts.PythonModelExpr) facts.PythonModelExpr {
	for e.Kind == "call" {
		if e.Object != nil && e.Name == "label" {
			c.tag(".label")
			e = *e.Object
			continue
		}
		if inner, ok := strings.CutSuffix(e.Name, ".label"); ok && e.Object == nil {
			c.tag(".label")
			return facts.PythonModelExpr{Kind: "name", Name: inner}
		}
		break
	}
	return e
}

func (l pythonFile) byIdentity(id string) modelTable {
	var out modelTable
	for _, t := range l.models {
		if t.identity == id && !t.single {
			out = t
		}
	}
	return out
}

// nested reports a chain that is a statement or query site of its own.
func (c *statement) nested(e facts.PythonModelExpr) bool {
	if e.Kind == "name" {
		m, ok := strings.CutSuffix(e.Name, ".query")
		if !ok {
			return false
		}
		_, ok = c.l.modelOf(c.scope, m)
		return ok
	}
	links := chain(e)
	if len(links) == 0 {
		return false
	}
	if links[0].Object == nil && pythonStatements[c.l.canonical(c.scope, links[0].Name)] != "" {
		return true
	}
	start, ok := findLegacy(e, links)
	if !ok {
		return false
	}
	if start.model != "" {
		_, ok = c.l.modelOf(c.scope, start.model)
		return ok
	}
	proven, named, _ := c.l.querySession(c.scope, start, links)
	return proven || named
}

// expression reads an SQL expression and reports whether it is one: it
// holds a column, or is made by a listed SQLAlchemy function. The tables it
// names go to named; what is not known opens the statement.
func (c *statement) expression(e facts.PythonModelExpr) bool {
	switch e.Kind {
	case "literal":
		return false
	case "name":
		return c.name(e.Name, 0)
	case "compare":
		if len(e.Args) == 2 {
			for i, side := range e.Args {
				if c.keyComparison(side) {
					c.expression(e.Args[1-i])
					return true
				}
			}
		}
		fallthrough
	case "operator", "list", "tuple":
		found := false
		for _, a := range e.Args {
			found = c.expression(a) || found
		}
		return found
	case "call":
		return c.call(e)
	}
	// Another expression keeps the names it holds.
	found := false
	for _, a := range e.Args {
		found = c.expression(a) || found
	}
	return found
}

// keyComparison reports M.rel compared with == or !=, for a many-to-one
// relationship over one foreign key of M's own table: SQLAlchemy compares
// that key column and reads no other table.
func (c *statement) keyComparison(e facts.PythonModelExpr) bool {
	if e.Kind != "name" {
		return false
	}
	i := strings.LastIndex(e.Name, ".")
	if i <= 0 {
		return false
	}
	t, ok := c.l.modelOf(c.scope, e.Name[:i])
	if !ok || !t.relations[e.Name[i+1:]].localKey {
		return false
	}
	c.named[t.identity] = true
	return true
}

func (c *statement) call(e facts.PythonModelExpr) bool {
	if c.nested(e) {
		return true
	}
	rest := func() {
		for _, a := range e.Args {
			c.expression(a)
		}
		for _, k := range e.Keywords {
			c.expression(k.Value)
		}
	}
	if e.Object != nil {
		found := c.expression(*e.Object)
		rest()
		return found
	}
	if canonical := c.l.canonical(c.scope, e.Name); canonical != "" {
		rest()
		switch {
		case sqlExpression(canonical):
			return true
		case sqlLibrary(canonical):
			c.opened("Graphvein does not read " + lastSegment(e.Name) + "(), which may add tables")
			return true
		}
		return false
	}
	found := c.name(e.Name, 0)
	rest()
	return found
}

// name reads a dotted name in an SQL expression: a model or its attribute,
// a column of a Core table or subquery, or a local that stands for one. It
// reports whether the name is part of the SQL.
func (c *statement) name(dotted string, depth int) bool {
	parts := strings.Split(dotted, ".")
	for i := 1; i <= len(parts); i++ {
		t, ok := c.l.modelOf(c.scope, strings.Join(parts[:i], "."))
		if !ok {
			continue
		}
		if i == len(parts) || t.attributes[parts[i]] || strings.HasPrefix(parts[i], "__") {
			c.named[t.identity] = true
			return true
		}
		if r, ok := t.relations[parts[i]]; ok && r.target != "" {
			for _, id := range []string{t.identity, r.target, r.secondary} {
				if id != "" {
					c.named[id] = true
				}
			}
			return true
		}
		c.named[t.identity] = true
		c.opened(strings.Join(parts[:i+1], ".") + " is not a column Graphvein could read and may use other tables")
		return true
	}
	if len(parts) > 2 && (parts[1] == "c" || parts[1] == "columns") {
		c.opened(parts[0] + " is a table or subquery that Graphvein couldn't read")
		return true
	}
	b, ok := c.l.binding(c.scope, parts[0])
	if !ok || b.Count != 1 || b.Import != nil || hasString(c.l.shadowed, parts[0]) {
		return false
	}
	switch b.Value.Kind {
	case "identifier", "attribute":
		if of := routeDotted(b.Value); of != "" && depth < 8 && of != dotted {
			return c.name(strings.Join(append([]string{of}, parts[1:]...), "."), depth+1)
		}
	case "call":
		if b.Value.Object == nil {
			return false
		}
		callee := c.l.canonical(c.scope, routeDotted(*b.Value.Object))
		if sqlLibrary(callee) && pythonStatements[callee] == "" && !strings.HasPrefix(callee, "sqlalchemy.create_") && callee != "sqlalchemy.orm.Session" {
			c.opened(parts[0] + " is an SQL expression that Graphvein couldn't read")
			return true
		}
	}
	return false
}

// conditions reads a builder's arguments.
func (c *statement) conditions(m facts.PythonModelExpr, kind argumentKind) {
	for _, a := range m.Args {
		if kind == argConditions && (m.Name == "where" || m.Name == "filter") {
			c.comparison(a)
		}
		found := c.expression(a)
		if !found && kind == argConditions && a.Kind != "literal" {
			why := "Graphvein couldn't read an argument of " + m.Name + "(), which may use other tables"
			if s := shown(a, ""); s != "" {
				why = "Graphvein couldn't read `" + s + "`, which is passed to " + m.Name + "() and may use other tables"
			}
			c.opened(why)
		}
	}
	for _, k := range m.Keywords {
		if m.Name == "filter_by" {
			c.filterBy(k.Name)
		}
		c.expression(k.Value)
	}
}

// comparison notes the table of a column that a condition compares: M.c ==
// value or M.c.in_(...), where M.c is a column read.
func (c *statement) comparison(e facts.PythonModelExpr) {
	column := func(dotted string) {
		if i := strings.LastIndex(dotted, "."); i > 0 {
			if t, ok := c.l.modelOf(c.scope, dotted[:i]); ok && t.attributes[dotted[i+1:]] {
				c.compared[t.identity] = true
			}
		}
	}
	switch {
	case e.Kind == "compare":
		for _, side := range e.Args {
			if side.Kind == "name" {
				column(side.Name)
			}
		}
	case e.Kind == "call" && e.Object == nil:
		if i := strings.LastIndex(e.Name, "."); i > 0 {
			column(e.Name[:i])
		}
	}
}

func shown(e facts.PythonModelExpr, other string) string {
	switch {
	case e.Name != "" && e.Kind == "call":
		return e.Name + "()"
	case e.Name != "" && e.Kind == "name":
		return e.Name
	}
	return other
}

// filterBy checks a filter_by keyword: a column of the statement's classes,
// or a relationship compared by their own key.
func (c *statement) filterBy(name string) {
	if name != "" {
		for _, t := range c.tables() {
			if t.attributes[name] || t.relations[name].localKey {
				return
			}
		}
		c.opened("filter_by(" + name + "=...) names no column Graphvein could read and may use other tables")
		return
	}
	c.opened("Graphvein couldn't read the arguments of filter_by(), which may use other tables")
}

// join reads .join(target[, on]) and .outerjoin: a class, or a relationship
// of a class of the statement whose target is known.
func (c *statement) join(m facts.PythonModelExpr) {
	c.tag("." + m.Name)
	c.joins = true
	if len(m.Args) == 0 {
		c.unresolved++
		return
	}
	on := m.Args[1:]
	if t, r, ok := c.relationship(m.Args[0]); ok {
		if _, in := c.tables()[t.identity]; !in || r.target == "" {
			c.unresolved++
			return
		}
		c.tag("M.rel")
		c.addJoined(r)
	} else {
		t, form, ok := c.l.entity(c.scope, m.Args[0])
		if !ok || form != "model class" && form != "aliased(M)" {
			c.unresolved++
		} else {
			c.joined[t.identity] = t
			if len(on) == 1 {
				if _, r, ok := c.relationship(on[0]); ok && r.target == t.identity {
					c.addJoined(r)
					on = nil
				}
			}
		}
	}
	c.conditions(facts.PythonModelExpr{Name: m.Name, Args: on, Keywords: m.Keywords}, argValues)
}

func (c *statement) addJoined(r relation) {
	c.joined[r.target] = c.l.byIdentity(r.target)
	if r.secondary != "" {
		c.joined[r.secondary] = modelTable{identity: r.secondary, tool: "sqlalchemy"}
	}
}

func (c *statement) relationship(e facts.PythonModelExpr) (modelTable, relation, bool) {
	i := strings.LastIndex(e.Name, ".")
	if e.Kind != "name" || i <= 0 {
		return modelTable{}, relation{}, false
	}
	t, ok := c.l.modelOf(c.scope, e.Name[:i])
	if !ok {
		return modelTable{}, relation{}, false
	}
	r, ok := t.relations[e.Name[i+1:]]
	return t, r, ok
}

func (c *statement) selectFrom(args []facts.PythonModelExpr) {
	for _, a := range args {
		t, form, ok := c.l.entity(c.scope, a)
		if !ok || form != "model class" && form != "aliased(M)" {
			c.unresolved++
			continue
		}
		c.joined[t.identity] = t
	}
}

// replace is with_entities and with_only_columns. Of the entities before
// only the left side of a join stays in the FROM list, unless select_from
// set it; with several, which one is not known.
func (c *statement) replace(m facts.PythonModelExpr) {
	c.tag("." + m.Name)
	before := map[string]modelTable{}
	for _, e := range c.entities {
		before[e.t.identity] = e.t
	}
	if c.joins && !c.from {
		if len(before) == 1 && c.unresolved == 0 {
			maps.Copy(c.joined, before)
		} else {
			for id := range before {
				c.named[id] = true
			}
		}
	}
	for id, t := range before {
		if c.compared[id] {
			c.joined[id] = t
		}
	}
	if len(m.Keywords) > 0 {
		c.opened("Graphvein does not read the options of " + m.Name + "(), which may keep other tables")
	}
	c.entities, c.replaced = nil, true
	for _, a := range m.Args {
		c.selectEntity(a)
	}
}

// How a chain ends.
type ending struct {
	op    string // the operation that ran it, or ""
	write bool
	value bool // the chain became a subquery or another value
	lost  bool // nothing of the statement is known any more
}

// links reads the methods of a chain in order.
func (c *statement) links(methods []facts.PythonModelExpr) ending {
	for i, m := range methods {
		switch {
		case c.query && queryReads[m.Name] != "":
			c.tag("." + m.Name)
			return ending{op: queryReads[m.Name]}
		case c.query && queryWrites[m.Name]:
			c.tag("." + m.Name)
			for _, a := range m.Args {
				c.expression(a)
			}
			return ending{op: m.Name, write: true}
		case m.Name == "join" || m.Name == "outerjoin":
			c.join(m)
		case m.Name == "select_from":
			c.tag(".select_from")
			c.from = true
			c.selectFrom(m.Args)
		case m.Name == "join_from" || m.Name == "outerjoin_from":
			c.tag(".join_from")
			c.selectFrom(m.Args[:min(2, len(m.Args))])
			if len(m.Args) > 2 {
				c.conditions(facts.PythonModelExpr{Name: m.Name, Args: m.Args[2:]}, argValues)
			}
		case m.Name == "with_entities" || m.Name == "with_only_columns":
			c.replace(m)
		case m.Name == "add_columns" || m.Name == "add_entity":
			c.tag(".add_columns")
			for _, a := range m.Args {
				c.selectEntity(a)
			}
		case m.Name == "options":
			c.tag(".options")
			for _, a := range m.Args {
				root := a
				for root.Object != nil {
					root = *root.Object
				}
				if root.Kind != "call" || !queryNoLoad[c.l.canonical(c.scope, root.Name)] {
					c.opened("the loader option " + shown(root, "in options()") + " may load other tables")
				}
			}
		case setOperations[m.Name]:
			for _, a := range m.Args {
				if !c.nested(a) {
					c.opened("Graphvein couldn't read a query given to " + m.Name + "()")
				}
			}
		case statementEnds[m.Name]:
			return ending{value: true}
		default:
			if kind, ok := statementBuilders[m.Name]; ok {
				if kind != argPlain {
					c.conditions(m, kind)
				}
				continue
			}
			// from_statement replaces the statement; any other method (one
			// of the repository's own query class) may do anything.
			c.opened("Graphvein does not read the method ." + m.Name + "(), which may add tables")
			lost := m.Name == "from_statement"
			for _, r := range methods[i+1:] {
				lost = lost || queryWrites[r.Name] || r.Name == "with_entities" || r.Name == "with_only_columns"
			}
			if lost {
				return ending{lost: true}
			}
			for _, r := range methods[i+1:] {
				if op := queryReads[r.Name]; c.query && op != "" {
					return ending{op: op}
				}
			}
			return ending{value: true}
		}
	}
	return ending{}
}

// uses is what later code does with a held statement.
type uses struct {
	reads map[string]bool
	write string
	// original is set when some use runs or passes on the statement with
	// its first entities; replacedSelf when the name is set to a version
	// with other entities, after which no use tells.
	original, replacedSelf bool
	// passed is set when a function is given the statement, replaced when
	// some use has other entities: with both, the function's result may be
	// what was replaced, and only another use keeps the first entities.
	passed, replaced bool
	impure           bool // the name is also bound to something else
	executed         bool
	named            map[string]bool
	open             string
}

func (u *uses) opened(why string) {
	if u.open == "" {
		u.open = why
	}
}

// follow reads every use of the name that holds statement c, and of the
// names its versions are assigned to.
func (l pythonFile) follow(c *statement, scope int, name string, u *uses, seen map[string]bool) {
	p := l.facts.Python
	at := l.scopeOf(scope, name)
	key := name + "@" + strconv.Itoa(at)
	if at < 0 || seen[key] {
		u.opened("later code may add to this query through " + name)
		u.original = true
		return
	}
	seen[key] = true
	if at == 0 || p.Scopes[at].Class {
		u.opened("other code may add to this query through " + name)
		u.original = true
	}
	own := 1
	for _, use := range p.Models.Uses {
		if use.Name != name || l.scopeOf(use.Scope, name) != at {
			continue
		}
		d := c.clone()
		var end ending
		if use.Expression.Kind == "call" {
			links := chain(use.Expression)
			links[0].Name = strings.TrimPrefix(links[0].Name, name+".")
			d.scope = use.Scope
			end = d.links(links)
		}
		base := c.tables()
		if d.replaced && covers(d.tables(), base) {
			// Other columns of the same tables: nothing is taken back.
			d.replaced = c.replaced
		}
		u.replaced = u.replaced || d.replaced
		for id := range d.tables() {
			if _, in := base[id]; !in {
				u.named[id] = true
			}
		}
		maps.Copy(u.named, d.named)
		if d.open != "" && d.open != c.open {
			u.opened(d.open)
		}
		if d.unresolved > c.unresolved {
			u.opened("later code adds a table to this query through " + name + " that Graphvein couldn't read")
		}
		switch {
		case end.lost:
			u.opened(d.open)
			continue
		case end.write:
			u.write, u.executed = end.op, true
			if d.replaced {
				u.replacedSelf = true
			}
			continue
		case end.op != "":
			u.executed = true
			if !d.replaced {
				u.original = true
				u.reads[end.op] = true
			}
			continue
		}
		if !end.value && use.Use == "assign" {
			if use.Binding == name && l.scopeOf(use.Scope, use.Binding) == at {
				own++
				u.replacedSelf = u.replacedSelf || d.replaced
				continue
			}
			l.follow(d, use.Scope, use.Binding, u, seen)
			continue
		}
		why, executed := "", false
		if !end.value {
			why, executed = l.escapes(use.Scope, use.PythonModelContext)
			u.executed = u.executed || executed
			if why != "" {
				u.opened(why)
			}
		}
		if why != "" && use.Use == "argument" {
			u.passed = u.passed || !d.replaced
		} else {
			u.original = u.original || !d.replaced
		}
	}
	u.impure = u.impure || p.Scopes[at].Bindings[name].Count != own
}

func covers(all, some map[string]modelTable) bool {
	for id := range some {
		if _, ok := all[id]; !ok {
			return false
		}
	}
	return true
}

// scopeOf is the scope whose binding a name means, or -1.
func (l pythonFile) scopeOf(scope int, name string) int {
	p := l.facts.Python
	for s := scope; s >= 0 && s < len(p.Scopes); s = p.Scopes[s].Parent {
		if _, ok := p.Scopes[s].Bindings[name]; ok && (s == scope || !p.Scopes[s].Class) {
			return s
		}
		if s == 0 {
			break
		}
	}
	return -1
}

// plainCallees are the functions that only run, count or list what they
// are given.
var plainCallees = map[string]bool{"list": true, "len": true, "set": true, "tuple": true, "iter": true, "next": true, "sorted": true, "enumerate": true,
	"bool": true, "str": true, "repr": true, "print": true, "any": true, "all": true, "sum": true, "min": true, "max": true, "dict": true, "zip": true, "map": true}

// flaskRuns are the Flask-SQLAlchemy extension's methods that run the
// select they are given.
var flaskRuns = map[string]bool{"paginate": true, "first_or_404": true, "one_or_404": true}

// valueMethods take a statement as a value of another one.
var valueMethods = map[string]bool{"in_": true, "not_in": true, "notin_": true, "is_": true, "is_not": true, "any_": true, "all_": true, "query": true, "select": true, "add_columns": true}

// escapes says why code that is given a statement may add tables to it;
// "" for a use on the closed list. executed is set for a call that runs it.
func (l pythonFile) escapes(scope int, c facts.PythonModelContext) (why string, executed bool) {
	switch c.Use {
	case "return", "iterate", "statement":
		return "", c.Use == "iterate"
	case "attribute":
		if c.Callee == "statement" || c.Callee == "selectable" {
			return "", false
		}
		return "later code uses this query's `" + c.Callee + "`, which may add tables", false
	case "argument":
		last := lastSegment(c.Callee)
		_, builder := statementBuilders[last]
		switch {
		case strings.Contains(c.Callee, ".") && pythonExecutions[last]:
			return "", true
		case strings.Contains(c.Callee, ".") && (valueMethods[last] || builder || setOperations[last] || last == "join" || last == "outerjoin" || last == "where"):
			return "", false
		case !strings.Contains(c.Callee, ".") && plainCallees[c.Callee]:
			return "", true
		case flaskRuns[last]:
			// db.paginate(select(M)) of a flask_sqlalchemy.SQLAlchemy(...).
			if callee, _, _, ok := l.callOf(scope, strings.TrimSuffix(c.Callee, "."+last)); ok && callee == "flask_sqlalchemy.SQLAlchemy" {
				return "", true
			}
		case sqlLibrary(l.canonical(scope, c.Callee)):
			return "", false
		}
		name := strings.TrimPrefix(c.Callee, ".")
		if name == "" {
			name = "another function"
		} else {
			name += "()"
		}
		return "the query is passed to " + name + ", which may add tables", false
	}
	return "the query is kept in a place Graphvein does not follow, where code may add tables", false
}

// finish turns a read chain into the site's claims. fixed is the operation
// a CT-P1 statement claims ("select").
func (c *statement) finish(s *site, q facts.PythonModelQuery, end ending) {
	u := uses{reads: map[string]bool{}, named: map[string]bool{}, original: true}
	switch {
	case end.op != "":
		s.role = RoleExecutes
		if end.write {
			u.write = end.op
			u.original = false
		} else {
			u.reads[end.op] = true
		}
	case end.value || end.lost:
	case q.Use == "assign":
		u.original = false
		// Only what later code replaces counts here.
		held := c.clone()
		held.replaced = false
		c.l.follow(held, q.Scope, q.Binding, &u, map[string]bool{})
		if len(c.l.usesOf(q.Scope, q.Binding)) == 0 || u.passed && !u.replaced {
			u.original = true
		}
	default:
		why, executed := c.l.escapes(q.Scope, q.PythonModelContext)
		if why != "" {
			u.opened(why)
		}
		u.executed = executed && !c.query
	}
	if u.executed {
		s.role = RoleExecutes
	}
	tables := c.tables()
	switch {
	case end.lost || len(tables) == 0:
		s.refuse(ReasonEntityUnresolved, false, nil)
		return
	case u.write != "" && (u.impure || u.replacedSelf):
		s.refuse(ReasonStatementNotTraced+": "+q.Binding+" is also set to another query before "+u.write+"()", false, nil)
		return
	case u.write != "" && (len(c.entities) != 1 || !c.entities[0].class || c.joins || c.from || c.unresolved > 0 || c.replaced):
		s.refuse(ReasonEntityUnresolved+": "+u.write+"() runs on more than one class", false, nil)
		return
	case u.write == "" && (!u.original || u.replacedSelf):
		s.refuse(ReasonEntityUnresolved+": later code replaces what this query reads", false, nil)
		return
	}
	if u.write != "" {
		addOp(s.writes, c.entities[0].t.identity, u.write)
	}
	if u.write == "" || len(u.reads) > 0 {
		if len(u.reads) == 0 {
			u.reads["select"] = true
		}
		for id, t := range tables {
			for op := range u.reads {
				addOp(s.reads, id, op)
			}
			s.selected = append(s.selected, t)
		}
		for _, e := range c.entities {
			if !e.class {
				continue
			}
			if u.reads["count"] {
				s.counted = append(s.counted, e.t)
			}
			if len(u.reads) > 1 || !u.reads["count"] {
				s.loaded = append(s.loaded, e.t)
			}
		}
	}
	c.partial(s, u)
}

// partial records what may be read beside the claims.
func (c *statement) partial(s *site, u uses) {
	maps.Copy(u.named, c.named)
	var extra []string
	for _, id := range sortedSet(u.named) {
		if s.reads[id] == nil && s.writes[id] == nil {
			extra = append(extra, id)
		}
	}
	open := c.open
	if open == "" {
		open = u.open
	}
	switch {
	case c.unresolved > 0:
		s.refuse(ReasonEntityUnresolved, true, nil)
	case open != "":
		s.refuse(ReasonSitePartial+": "+open, true, nil)
	case len(extra) > 0:
		s.refuse(ReasonSitePartial+": a condition or later code uses another table of this repository", true, extra)
	}
}

// usesOf lists the uses of the name a scope means.
func (l pythonFile) usesOf(scope int, name string) []facts.PythonModelUse {
	var out []facts.PythonModelUse
	at := l.scopeOf(scope, name)
	for _, u := range l.facts.Python.Models.Uses {
		if u.Name == name && l.scopeOf(u.Scope, name) == at {
			out = append(out, u)
		}
	}
	return out
}

// claimPythonSelect is row CT-P1's branch: the tables of every entity and
// join target are read.
func (l pythonFile) claimPythonSelect(q facts.PythonModelQuery, links []facts.PythonModelExpr) site {
	s := l.newSite(q, "CT-P1", "sqlmodel")
	s.fact = true
	l.in.tag("CT-P1")
	c := l.newStatement("CT-P1", q.Scope)
	for _, a := range links[0].Args {
		c.selectEntity(a)
	}
	c.finish(&s, q, c.links(links[1:]))
	return s
}

// claimPythonWrite is row CT-P2's branch: the statement's target model is
// written.
func (l pythonFile) claimPythonWrite(q facts.PythonModelQuery, links []facts.PythonModelExpr, kind string) site {
	s := l.newSite(q, "CT-P2", "sqlmodel")
	s.fact = true
	l.in.tag("CT-P2/" + kind)
	op := kind
	for _, link := range links[1:] {
		if link.Name == "on_conflict_do_update" {
			l.in.tag("CT-P2/on_conflict_do_update")
			op = "upsert"
		}
	}
	var t modelTable
	ok := false
	if len(links[0].Args) > 0 && links[0].Args[0].Kind == "name" {
		t, ok = l.modelOf(q.Scope, links[0].Args[0].Name)
	}
	if !ok {
		s.refuse(ReasonEntityUnresolved, false, nil)
		return s
	}
	addOp(s.writes, t.identity, op)
	c := l.newStatement("CT-P2", q.Scope)
	c.entities = []entity{{t, true}}
	u := uses{reads: map[string]bool{}, named: map[string]bool{}}
	if end := c.links(links[1:]); end == (ending{}) {
		if q.Use == "assign" {
			l.follow(c, q.Scope, q.Binding, &u, map[string]bool{})
		} else if why, executed := l.escapes(q.Scope, q.PythonModelContext); why != "" {
			u.opened(why)
		} else if executed {
			s.role = RoleExecutes
		}
	}
	if u.executed {
		s.role = RoleExecutes
	}
	c.partial(&s, u)
	return s
}

// claimPythonQuery is row CT-P6's branch; ok is false for a chain that is
// no legacy query of a proven or session-named receiver.
func (l pythonFile) claimPythonQuery(q facts.PythonModelQuery, links []facts.PythonModelExpr) (site, bool) {
	start, ok := findLegacy(q.Expression, links)
	if !ok {
		return site{}, false
	}
	l.legacy = true
	c := l.newStatement("CT-P6", q.Scope)
	c.query = true
	fact := true
	var methods []facts.PythonModelExpr
	if start.model != "" {
		t, ok := l.modelOf(q.Scope, start.model)
		if !ok || t.queryAttribute == "" {
			return site{}, false
		}
		c.tag("M.query")
		if t.queryAttribute == "unread" {
			s := l.newSite(q, "CT-P6", "sqlalchemy")
			s.refuse(ReasonEntityUnresolved+": "+start.model+".query is set in a way Graphvein couldn't read", false, nil)
			return s, true
		}
		if t.queryAttribute != "default" {
			c.opened(start.model + " has its own query class, which may add tables")
		}
		c.entities = []entity{{t, true}}
		if start.at >= 0 {
			first := links[start.at]
			first.Name = start.method
			methods = append([]facts.PythonModelExpr{first}, links[start.at+1:]...)
		}
	} else {
		proven, named, custom := l.querySession(q.Scope, start, links)
		if !proven && !named {
			return site{}, false
		}
		c.tag("<r>.query")
		fact = proven
		if custom {
			c.opened("the session has its own query class, which may add tables")
		}
		for _, a := range links[start.at].Args {
			c.selectEntity(a)
		}
		methods = links[start.at+1:]
	}
	s := l.newSite(q, "CT-P6", "sqlalchemy")
	s.role = RoleBuilds
	s.receiverProof(fact)
	c.finish(&s, q, c.links(methods))
	return s, true
}
