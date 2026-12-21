package sqlalchemy

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds row SA-M7 (column constructor aliases) and the audited
// allowlists of SA-K4 (external mixins and class decorators that do not
// change the mapping).

// columnCallees are the constructors a column call or an alias wraps.
var columnCallees = map[string]bool{"sqlalchemy.Column": true, "sqlalchemy.orm.mapped_column": true}

// columnCallee resolves the callee of a call in a column position. A
// direct Column or mapped_column call is itself; a call of a module-level
// alias `<name> = functools.partial(<Column or mapped_column>, <literal
// keywords>)` (SA-M7) is read as the wrapped constructor with the alias's
// keywords merged under functools.partial's semantics (a keyword of the
// call overrides the alias's). It returns the canonical constructor and
// the call to read, or the canonical callee of anything else (merged nil)
// and, for a partial alias the row does not read, why.
func (l *linker) columnCallee(file string, scope int, call *facts.PythonModelExpr) (callee string, merged *facts.PythonModelExpr, why string) {
	if call == nil || call.Kind != "call" {
		return "", nil, ""
	}
	r := l.resolveName(file, scope, call.Name)
	if r.canonical != "" {
		if columnCallees[r.canonical] {
			return r.canonical, call, ""
		}
		return r.canonical, nil, ""
	}
	if r.class != nil {
		return "", nil, ""
	}
	partial, ct, bfile, ok := l.callBinding(r.binding)
	if !ok || partial != "functools.partial" {
		return "", nil, ""
	}
	alias := call.Name
	if ct.splat || ct.positional != 1 || !dottedName.MatchString(strings.TrimSpace(ct.args[0])) {
		return "", nil, "SA-M7: alias " + alias + " is a functools.partial whose arguments the row does not read (only the constructor and literal keywords)"
	}
	wrapped := l.resolveName(bfile, 0, strings.TrimSpace(ct.args[0])).canonical
	if !columnCallees[wrapped] {
		return "", nil, ""
	}
	out := *call
	out.Keywords = nil
	given := map[string]bool{}
	for _, k := range call.Keywords {
		given[k.Name] = true
	}
	for _, k := range ct.keywords {
		v, ok := literalText(ct.values[k])
		if !ok {
			return "", nil, "SA-M7: keyword " + k + " of alias " + alias + " is not a literal"
		}
		if !given[k] {
			out.Keywords = append(out.Keywords, facts.PythonModelKeyword{Name: k, Value: v})
		}
	}
	out.Keywords = append(out.Keywords, call.Keywords...)
	tag("SA-M7")
	return wrapped, &out, ""
}

var dottedName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// literalText reads the literal values SA-M7 accepts in an alias's
// keywords: True, False, None, a decimal integer and a plain one-line
// string without escapes. Anything else (a name, which would resolve in
// the alias's module rather than the call's) is not read.
func literalText(s string) (facts.PythonModelExpr, bool) {
	s = strings.TrimSpace(s)
	switch s {
	case "True", "False":
		return facts.PythonModelExpr{Kind: "literal", LitKind: "bool", Literal: s}, true
	case "None":
		return facts.PythonModelExpr{Kind: "literal", LitKind: "none", Literal: s}, true
	}
	if n, err := strconv.Atoi(s); err == nil && strconv.Itoa(n) == s {
		return facts.PythonModelExpr{Kind: "literal", LitKind: "int", Literal: s}, true
	}
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		body := s[1 : len(s)-1]
		if !strings.ContainsAny(body, "\\\n\"'") {
			return facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: body}, true
		}
	}
	return facts.PythonModelExpr{}, false
}

// auditedMixins are SA-K4's external mixins: classes whose source, read at
// the audited release (internal/lang/python/testdata/sqlalchemy-audit,
// scripts/oracle/sqlalchemy_extras_audit.py), defines no column, no
// table setting and no metaclass, with the names it defines (each shadows
// a column a later mixin of the order defines, as SQLAlchemy's
// attribute_is_overridden does). A class is on the list only for the
// package versions audited.
var auditedMixins = map[string]auditedExternal{
	"flask_login.UserMixin": {pkg: "flask-login", versions: []string{"0.6.3"}, names: []string{"__eq__", "__hash__", "__ne__", "get_id", "is_active", "is_anonymous", "is_authenticated"}},
}

// auditedDecorators are SA-K4's class decorators that set only __repr__
// and return the class itself, called with literal str field names (or
// used bare).
var auditedDecorators = map[string]auditedExternal{
	"sqlalchemy_utils.generic_repr":        {pkg: "sqlalchemy-utils", versions: []string{"0.42.1"}, failsOn: sqlalchemyUtilsFails},
	"sqlalchemy_utils.models.generic_repr": {pkg: "sqlalchemy-utils", versions: []string{"0.42.1"}, failsOn: sqlalchemyUtilsFails},
}

// sqlalchemyUtilsFails is the audit's import result: SQLAlchemy-Utils
// 0.42.1 does not import under SQLAlchemy 2.1 (it reads
// sqlalchemy.orm.attributes.ScalarAttributeImpl, which 2.1 removed; oracle
// module sa_k4_generic_repr).
var sqlalchemyUtilsFails = map[string]string{"2.1": "SQLAlchemy-Utils 0.42.1 does not import under SQLAlchemy 2.1 (AttributeError: sqlalchemy.orm.attributes has no ScalarAttributeImpl)"}

type auditedExternal struct {
	pkg      string
	versions []string
	names    []string
	// failsOn maps a SQLAlchemy major to the import failure the audit
	// found for the package under it (SA-P1).
	failsOn map[string]string
}

// audited reports whether the package that provides an audited class or
// decorator is pinned, for file, to a version the audit read; why says
// otherwise.
func (l *linker) audited(file string, a auditedExternal) (bool, string) {
	v := l.pin(file, a.pkg)
	if v == "" {
		return false, a.pkg + " is not pinned to an audited version"
	}
	for _, w := range a.versions {
		if v == w {
			return true, ""
		}
	}
	return false, a.pkg + " " + v + " is not an audited version (" + strings.Join(a.versions, ", ") + ")"
}

// decoratorFailure is SA-P1 for an audited decorator whose package, at
// its pinned version, does not import under the group's SQLAlchemy major.
func (l *linker) decoratorFailure(cr *classRec, g *group) string {
	for _, d := range cr.rec.Decorators {
		if d.Kind != "name" && d.Kind != "call" {
			continue
		}
		a, ok := auditedDecorators[l.resolveName(cr.file, cr.rec.Scope, d.Name).canonical]
		if !ok {
			continue
		}
		if why := a.failsOn[g.major]; why != "" {
			if ok, _ := l.audited(cr.file, a); ok {
				return why
			}
		}
	}
	return ""
}

// unreadDecorators lists a class's decorators other than those SA-K4
// reads as leaving the mapping unchanged.
func (l *linker) unreadDecorators(cr *classRec) []facts.PythonModelExpr {
	var out []facts.PythonModelExpr
	for _, d := range cr.rec.Decorators {
		if l.auditedDecorator(cr, d) {
			tag("SA-K4")
			continue
		}
		out = append(out, d)
	}
	return out
}

func (l *linker) auditedDecorator(cr *classRec, d facts.PythonModelExpr) bool {
	if d.Kind != "name" && d.Kind != "call" {
		return false
	}
	a, ok := auditedDecorators[l.resolveName(cr.file, cr.rec.Scope, d.Name).canonical]
	if !ok {
		return false
	}
	if d.Kind == "call" {
		if len(d.Keywords) > 0 {
			return false
		}
		for _, arg := range d.Args {
			if _, ok := litStr(arg); !ok {
				return false
			}
		}
	}
	ok, _ = l.audited(cr.file, a)
	return ok
}
