package sqlalchemy

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// This file holds row SA-M8: annotation aliases (X = Annotated[...], a
// plain assignment, X: TypeAlias = ..., PEP 695's type X = ...) and
// Annotated[T, mapped_column(...)] inside Mapped[...], and the type a
// foreign key takes from its target.

// alias resolves a name that is no class and no library name to the
// annotation it is bound to once, unconditionally, at module level.
// statement marks PEP 695's form.
func (l *linker) alias(name at, dotted string) (e facts.PythonModelExpr, where at, statement, ok bool) {
	r := l.resolveName(name.file, name.scope, dotted)
	b := r.binding
	if r.canonical != "" || r.class != nil {
		return e, where, false, false
	}
	if b.File == "" && b.Module == nil {
		// The resolver follows a name assigned to a name, and a builtin
		// (UserId = int) has no binding to end at.
		if own, file, ok := l.nameBinding(name.file, name.scope, dotted); ok && own.Count == 1 && own.Stable && own.Value.Kind == "identifier" && builtinNames[own.Value.Name] && !l.bound(file, 0, own.Value.Name) {
			return facts.PythonModelExpr{Kind: "name", Name: own.Value.Name}, at{file, 0}, false, true
		}
		return e, where, false, false
	}
	if b.File == "" || b.External || b.Scope != 0 || b.Syntax.Import != nil || b.Syntax.Count != 1 || !b.Syntax.Stable {
		return e, where, false, false
	}
	where = at{b.File, 0}
	if p := l.in.Python[b.File].Python; p != nil && p.Models != nil {
		for _, a := range p.Models.Aliases {
			if a.Name == b.Name {
				return a.Value, where, a.Statement, true
			}
		}
	}
	e, ok = l.plainAlias(b)
	return e, where, false, ok
}

var subscriptHead = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.]*)\s*\[`)

// plainAlias reads a name bound to an annotation the payload does not hold
// that carries no mapped_column and no None: a subscript of a library type
// other than Annotated, Optional and Union (Literal[...], dict[...]), of
// which only the head is given, or typing.NewType("X", <name>).
func (l *linker) plainAlias(b python.Binding) (facts.PythonModelExpr, bool) {
	switch b.Syntax.Value.Kind {
	case "subscript":
		src, off := l.in.Sources[b.File], b.Syntax.Value.Offset
		if off < 0 || off >= len(src) {
			break
		}
		m := subscriptHead.FindSubmatch(src[off:])
		if m == nil {
			break
		}
		switch c := l.resolveName(b.File, 0, string(m[1])).canonical; c {
		case "", "typing.Annotated", "typing.Optional", "typing.Union":
		default:
			return facts.PythonModelExpr{Kind: "subscript", Name: string(m[1])}, libraryName(c)
		}
	case "call":
		callee, call, _, ok := l.callBinding(b)
		if ok && callee == "typing.NewType" && len(call.args) == 2 && dottedName.MatchString(call.args[1]) {
			if own, _, bound := l.nameBinding(b.File, 0, call.args[1]); !bound || own.Value.Kind == "class_definition" || own.Import != nil {
				return facts.PythonModelExpr{Kind: "call", Name: "NewType"}, true
			}
		}
	}
	return facts.PythonModelExpr{}, false
}

// annotationScope is where a class member's annotation resolves: the class
// body when it names a class nested in it (class Order: class Status(Enum);
// status: Mapped[Status]) and nothing else the body binds, else the class's
// own scope. bound says why neither: the body binds a name of the annotation
// to something else, which the annotation then means.
func (l *linker) annotationScope(bc *classRec, ann *facts.PythonModelExpr) (where at, bound string) {
	outer := at{bc.file, bc.rec.Scope}
	p := l.in.Python[bc.file].Python
	b, ok := l.classBinding(bc)
	if ann == nil || p == nil || !ok || b.ClassScope <= 0 || b.ClassScope >= len(p.Scopes) {
		return outer, ""
	}
	bare := map[string]bool{} // members with an annotation only bind nothing
	for _, m := range bc.rec.Members {
		if m.Kind == "annotated" && m.Value == nil {
			bare[m.Name] = true
		}
	}
	body := p.Scopes[b.ClassScope].Bindings
	nested, other := false, false
	var walk func(e facts.PythonModelExpr)
	walk = func(e facts.PythonModelExpr) {
		if first := strings.SplitN(e.Name, ".", 2)[0]; first != "" && !(bare[first] && body[first].Count == 1) {
			own, bound := body[first]
			if !bound {
				own.Count = 0
			} else if own.Value.Kind == "class_definition" && own.Count == 1 && own.Stable {
				nested = true
			} else {
				other = true
			}
		}
		for _, a := range e.Args {
			walk(a)
		}
	}
	walk(*ann)
	switch {
	case other:
		return outer, "the class body gives a name of the annotation another meaning"
	case nested:
		return at{bc.file, b.ClassScope}, ""
	}
	return outer, ""
}

// nameBinding is the module-level binding of a bare name as written: in
// this module, or one from-import away.
func (l *linker) nameBinding(file string, scope int, name string) (facts.PythonBinding, string, bool) {
	p := l.in.Python[file].Python
	if p == nil || strings.Contains(name, ".") {
		return facts.PythonBinding{}, "", false
	}
	for scope > 0 && scope < len(p.Scopes) {
		if _, ok := p.Scopes[scope].Bindings[name]; ok {
			return facts.PythonBinding{}, "", false
		}
		scope = p.Scopes[scope].Parent
	}
	if len(p.Scopes) == 0 {
		return facts.PythonBinding{}, "", false
	}
	b, ok := p.Scopes[0].Bindings[name]
	if !ok || b.Import == nil {
		return b, file, ok
	}
	if !b.Import.From || b.Count != 1 || !b.Stable {
		return facts.PythonBinding{}, "", false
	}
	m := l.in.Resolver.Resolve(file, b.Import.Module)
	mp := l.in.Python[m.File].Python
	if m.File == "" || m.External || len(m.Ambiguous) > 0 || mp == nil || len(mp.Scopes) == 0 {
		return facts.PythonBinding{}, "", false
	}
	b, ok = mp.Scopes[0].Bindings[b.Imported]
	return b, m.File, ok && b.Import == nil
}

// peeled is a Mapped argument with its optional layers and aliases taken
// off, as SQLAlchemy's de_optionalize_union_types and includes_none read
// it.
type peeled struct {
	inner     facts.PythonModelExpr
	where     at
	optional  *bool
	aliased   bool
	statement bool // a PEP 695 alias was read
	why       string
}

func (l *linker) peel(file string, scope int, e facts.PythonModelExpr) peeled {
	p := peeled{inner: e, where: at{file, scope}, optional: boolp(false)}
	for depth := 0; ; depth++ {
		if depth > 8 {
			return peeled{why: "an annotation alias nested too deep"}
		}
		e := p.inner
		switch e.Kind {
		case "union":
			rest, none := withoutNone(e.Args)
			if len(rest) != 1 {
				return peeled{why: "a union of several types"}
			}
			if none {
				p.optional = boolp(true)
			}
			p.inner = rest[0]
			continue
		case "subscript":
			switch l.canon(p.where.file, p.where.scope, &e) {
			case "typing.Optional":
				if len(e.Args) != 1 {
					return peeled{why: "Optional with several arguments"}
				}
				p.optional = boolp(true)
				p.inner = e.Args[0]
				continue
			case "typing.Union":
				rest, none := withoutNone(e.Args)
				if len(rest) != 1 {
					return peeled{why: "a union of several types"}
				}
				if none {
					p.optional = boolp(true)
				}
				p.inner = rest[0]
				continue
			}
		case "name":
			v, where, statement, ok := l.alias(p.where, e.Name)
			if !ok {
				return p
			}
			if statement && p.statement {
				return peeled{why: "a type alias of a type alias"}
			}
			p.aliased = true
			p.statement = p.statement || statement
			p.inner, p.where = v, where
			continue
		}
		return p
	}
}

func withoutNone(args []facts.PythonModelExpr) (rest []facts.PythonModelExpr, none bool) {
	for _, x := range args {
		if isNone(x) {
			none = true
		} else {
			rest = append(rest, x)
		}
	}
	return rest, none
}

// annotatedArgs reads Annotated[T, ...]: its type and its first
// mapped_column(...). why says why it is not read: SQLAlchemy evaluates a
// string among the metadata as an annotation (a NameError), and a name or a
// call the rows cannot place may be a mapped_column.
func (l *linker) annotatedArgs(where at, e facts.PythonModelExpr) (inner peeled, merged *facts.PythonModelExpr, why string) {
	if len(e.Args) < 2 {
		return peeled{}, nil, "Annotated without metadata"
	}
	for i := range e.Args[1:] {
		m := &e.Args[1+i]
		switch {
		case m.Kind == "literal" && m.LitKind == "str":
			return peeled{}, nil, "a string in Annotated[...], which SQLAlchemy evaluates"
		case merged != nil || m.Kind == "literal":
		case m.Kind == "call" && l.canon(where.file, where.scope, m) == "sqlalchemy.orm.mapped_column":
			merged = m
		case m.Kind == "call" || m.Kind == "name":
			c := l.canon(where.file, where.scope, m)
			root := strings.SplitN(c, ".", 2)[0]
			if c == "" || root == "sqlalchemy" || root == "sqlmodel" {
				return peeled{}, nil, "Annotated metadata " + exprText(*m) + " is not read"
			}
		default:
			return peeled{}, nil, "Annotated metadata is not read"
		}
	}
	inner = l.peel(where.file, where.scope, e.Args[0])
	if inner.why == "" && inner.inner.Kind == "subscript" && l.canon(inner.where.file, inner.where.scope, &inner.inner) == "typing.Annotated" {
		// Python flattens a directly nested Annotated, with the inner
		// metadata first; one under Optional is not flattened.
		return peeled{}, nil, "Annotated inside Annotated is not read"
	}
	return inner, merged, ""
}

// patchRead reports whether PEP 695 aliases are read under the group's
// SQLAlchemy release: from 2.0.44 on (the oldest release the fixtures were
// compared on), and 2.1. Earlier 2.0 releases resolve them only through
// type_annotation_map.
func patchRead(g *group) bool {
	if g == nil {
		return false
	}
	if g.major == "2.1" {
		return true
	}
	v, _ := g.pins["sqlalchemy"].(string)
	parts := strings.Split(v, ".")
	if g.major != "2.0" || len(parts) != 3 {
		return false
	}
	n, err := strconv.Atoi(parts[2])
	return err == nil && n >= 44
}

// mergeAnnotated applies the mapped_column of an Annotated alias to the
// column, as Column._merge does: a fact the class's own call writes wins,
// a primary key flag of either holds, and the alias's name= and key= are
// ignored.
func (l *linker) mergeAnnotated(c *column, g *group, where at, call *facts.PythonModelExpr, alias string) string {
	tag("SA-M8")
	m := newColumn(c.attr, c.file, c.line)
	if f := l.readColumnCall(m, g, where, call, nil, at{}, false); f != "" {
		return f
	}
	for _, fk := range m.fks {
		if fk.Columns != nil {
			// The alias's own name= is ignored.
			fk.Columns = []string{c.name}
		}
	}
	if m.unknown {
		// A keyword the rows refuse: the column stays, its facts unknown.
		inside := "the annotation"
		if alias != "" {
			inside = "the type `" + alias + "`"
		}
		c.aliasOpen("Graphvein couldn't read the mapped_column() inside " + inside)
		c.reasons = append(c.reasons, m.reasons...)
		c.fkUnknown = true
		return ""
	}
	for _, r := range m.reasons {
		if r.Row != "SA-M2" && !(r.Fact != nil && *r.Fact == "type" && c.typeGiven) {
			c.reasons = append(c.reasons, r)
		}
	}
	if !c.typeGiven && m.typeGiven {
		c.types, c.typeRow, c.intLike, c.typeGiven = m.types, m.typeRow, m.intLike, true
	}
	switch {
	case c.pk != nil && *c.pk:
	case m.pk == nil || *m.pk:
		c.pk = m.pk
	}
	if !c.nullableKw && m.nullableKw {
		c.nullableKw, c.nullable = true, m.nullable
	}
	if !c.given["index"] {
		c.index = m.index
	}
	if !c.given["unique"] {
		c.unique = m.unique
	}
	mDefault := m.defaultKind != "absent"
	switch given := c.given["default"] || c.given["insert_default"]; {
	case given && mDefault:
		// 2.0 keeps the alias's default, 2.1 the call's.
		c.defaultKind, c.defaultValue = nil, ""
	case !given:
		c.defaultKind, c.defaultValue = m.defaultKind, m.defaultValue
	}
	if !c.serverDefault {
		c.serverDefault, c.serverDefaultText = m.serverDefault, m.serverDefaultText
	}
	c.autoincrement = c.autoincrement || m.autoincrement
	c.useExisting = c.useExisting || m.useExisting
	if m.fkUnknown || len(c.fks)+len(c.objFKs) > 0 && len(m.fks)+len(m.objFKs) > 0 {
		c.fkUnknown = true
	}
	c.fks, c.objFKs = append(c.fks, m.fks...), append(c.objFKs, m.objFKs...)
	c.typeOpen = firstNonEmpty(c.typeOpen, m.typeOpen)
	if !c.nullableKw {
		c.nullableOpen = firstNonEmpty(c.nullableOpen, m.nullableOpen)
	}
	c.unreadArg = firstNonEmpty(c.unreadArg, m.unreadArg)
	c.consUnknown = firstNonEmpty(c.consUnknown, m.consUnknown)
	c.unreadServer = c.unreadServer || m.unreadServer
	return ""
}

// foreignKeyTypes gives an annotated column without a type of its own the
// type of its foreign key's target: SQLAlchemy takes it from there, not
// from the annotation (SA-C6; oracle case sa_c6_annotated_fk). A target
// that is not read leaves the type unknown.
func (l *linker) foreignKeyTypes(g *group) {
	byName := map[string][]*table{}
	for _, t := range g.tables {
		byName[t.name] = append(byName[t.name], t)
	}
	var resolve func(c *column, depth int)
	resolve = func(c *column, depth int) {
		if !c.typeFromTarget {
			return
		}
		c.typeFromTarget = false
		var target *column
		if len(c.fks) == 1 && !c.fkUnknown && depth < 20 {
			fk := c.fks[0]
			if ts := byName[fk.Table]; len(ts) == 1 && ts[0].refused == "" && sameSchema(ts[0].schema, fk.Schema) {
				target = ts[0].column(fk.Column)
			}
		}
		if target != nil {
			resolve(target, depth+1)
		}
		if target == nil || len(target.types) == 0 || target.nameAssumed != "" {
			c.intLike = true
			c.reason("SA-C6", "type", "the column takes its type from the foreign key's target, whose type Graphvein couldn't read")
			return
		}
		tag("SA-C6")
		c.types, c.typeRow, c.intLike = map[string]map[string]any{}, "SA-C6", target.intLike
		for d, f := range target.types {
			c.types[d] = f
		}
		for _, r := range target.reasons {
			if r.Fact != nil && *r.Fact == "type" {
				c.reasons = append(c.reasons, models.Reason{Row: "SA-C6", Fact: r.Fact, File: c.file, Line: c.line, Reason: "the foreign key's target: " + r.Reason})
			}
		}
	}
	for _, t := range g.tables {
		for _, c := range t.columns {
			resolve(c, 0)
		}
	}
}
