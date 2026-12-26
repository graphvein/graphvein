package sqlalchemy

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// classKey names a repository class binding: file, enclosing scope, name.
type classKey struct {
	file  string
	scope int
	name  string
}

// ref is the outcome of resolving one dotted name in a scope: exactly one
// of canonical (an external or builtin name such as "sqlalchemy.Integer" or
// "builtins.int") or class (a repository class binding) is set, or neither
// when the name does not resolve; binding keeps the resolver's answer.
type ref struct {
	canonical string
	class     *classKey
	binding   python.Binding
}

// builtinNames are the builtins the rows read. Python resolves such a name
// to the builtin only when no binding in the module or an enclosing scope
// shadows it.
var builtinNames = map[string]bool{"str": true, "int": true, "float": true, "bool": true, "bytes": true, "object": true, "dict": true, "list": true,
	"set": true, "tuple": true, "type": true, "frozenset": true, "classmethod": true, "staticmethod": true, "property": true}

// canonicalPrefixes fold SQLAlchemy's and the standard library's private
// module paths into the public names the rows use
// (`sqlalchemy.sql.sqltypes.String` is `sqlalchemy.String`).
var canonicalPrefixes = []struct{ from, to string }{
	{"sqlalchemy.sql.sqltypes.", "sqlalchemy."},
	{"sqlalchemy.sql.schema.", "sqlalchemy."},
	{"sqlalchemy.sql.expression.", "sqlalchemy."},
	{"sqlalchemy.types.", "sqlalchemy."},
	{"sqlalchemy.schema.", "sqlalchemy."},
	{"sqlalchemy.sql.", "sqlalchemy."},
	{"sqlalchemy.orm.decl_api.", "sqlalchemy.orm."},
	{"sqlalchemy.orm.base.", "sqlalchemy.orm."},
	{"sqlalchemy.orm._orm_constructors.", "sqlalchemy.orm."},
	{"sqlalchemy.orm.properties.", "sqlalchemy.orm."},
	{"sqlalchemy.orm.relationships.", "sqlalchemy.orm."},
	{"sqlalchemy.ext.hybrid.", "sqlalchemy.ext.hybrid."},
	{"flask_sqlalchemy.extension.", "flask_sqlalchemy."},
	{"typing_extensions.", "typing."},
}

func canonicalExternal(module, name string) string {
	full := module
	if name != "" {
		full += "." + name
	}
	for _, p := range canonicalPrefixes {
		if strings.HasPrefix(full, p.from) {
			rest := strings.TrimPrefix(full, p.from)
			if !strings.Contains(rest, ".") {
				return p.to + rest
			}
		}
	}
	if strings.HasPrefix(full, "sqlalchemy.dialects.postgresql.") {
		return "sqlalchemy.dialects.postgresql." + full[strings.LastIndex(full, ".")+1:]
	}
	return full
}

// resolveName resolves a dotted name used in file at scope (the Python
// module resolver, ADR 0015, ADR 0017), with SA-K3's Flask-SQLAlchemy
// attribute rule for `db.<Name>`.
func (l *linker) resolveName(file string, scope int, dotted string) ref {
	if dotted == "" {
		return ref{}
	}
	tag("SA-K1")
	if i := strings.LastIndex(dotted, "."); i > 0 {
		if db := l.dbInstance(file, scope, dotted[:i]); db != nil {
			tag("SA-K3")
			return ref{canonical: dbAttribute(dotted[i+1:])}
		}
	}
	b := l.in.Resolver.Callable(file, scope, dotted)
	if b.External {
		if b.Name == "" {
			return ref{binding: b}
		}
		c := canonicalExternal(b.File, b.Name)
		if strings.HasPrefix(c, "builtins.") {
			return ref{binding: b}
		}
		return ref{canonical: c, binding: b}
	}
	if b.File != "" && b.Syntax.Value.Kind == "class_definition" {
		if b.Syntax.Count == 1 && b.Syntax.Stable {
			return ref{class: &classKey{b.File, b.Scope, b.Name}, binding: b}
		}
		return ref{binding: b}
	}
	if b.File == "" && b.Module == nil && !strings.Contains(dotted, ".") && builtinNames[dotted] && !l.bound(file, scope, dotted) {
		return ref{canonical: "builtins." + dotted}
	}
	return ref{binding: b}
}

// bound reports whether name has any binding in the scope chain.
func (l *linker) bound(file string, scope int, name string) bool {
	p := l.in.Python[file].Python
	if p == nil {
		return true
	}
	for scope >= 0 && scope < len(p.Scopes) {
		if _, ok := p.Scopes[scope].Bindings[name]; ok {
			return true
		}
		if scope == 0 {
			break
		}
		scope = p.Scopes[scope].Parent
	}
	return false
}

// canon resolves an expression's dotted name (a name, a call's callee or a
// subscript's base) to its canonical external name, or "".
func (l *linker) canon(file string, scope int, e *facts.PythonModelExpr) string {
	if e == nil || e.Kind != "name" && e.Kind != "call" && e.Kind != "subscript" {
		return ""
	}
	return l.resolveName(file, scope, e.Name).canonical
}

// dbAttribute is SA-K3: Flask-SQLAlchemy 3.1's SQLAlchemy.__getattr__
// (extension.py:994-1008): `relation` is relationship, `event` the
// sqlalchemy.event module, else the first of sqlalchemy and sqlalchemy.orm
// that has the name. Only the names the rows read are listed
// (dbNames; TestSQLAlchemyAudit checks each against the audited
// resolution of both majors); any other name resolves to nothing (D).
func dbAttribute(name string) string {
	switch name {
	case "relation":
		return "sqlalchemy.orm.relationship"
	case "event":
		return "sqlalchemy.event"
	}
	if m, ok := dbNames[name]; ok {
		return m + "." + name
	}
	return ""
}

// dbNames are the `db.<Name>` attributes SA-K3 resolves, with the module
// that provides each in SQLAlchemy 2.0.59 and 2.1.10.
var dbNames = map[string]string{
	"Column": "sqlalchemy", "ForeignKey": "sqlalchemy", "Table": "sqlalchemy", "MetaData": "sqlalchemy",
	"Index": "sqlalchemy", "UniqueConstraint": "sqlalchemy", "CheckConstraint": "sqlalchemy",
	"ForeignKeyConstraint": "sqlalchemy", "PrimaryKeyConstraint": "sqlalchemy", "text": "sqlalchemy",
	"Integer": "sqlalchemy", "BigInteger": "sqlalchemy", "SmallInteger": "sqlalchemy", "String": "sqlalchemy",
	"Text": "sqlalchemy", "Unicode": "sqlalchemy", "UnicodeText": "sqlalchemy", "Boolean": "sqlalchemy",
	"Numeric": "sqlalchemy", "Float": "sqlalchemy", "Double": "sqlalchemy", "Date": "sqlalchemy",
	"DateTime": "sqlalchemy", "Time": "sqlalchemy", "Interval": "sqlalchemy", "Uuid": "sqlalchemy",
	"LargeBinary": "sqlalchemy", "JSON": "sqlalchemy", "Enum": "sqlalchemy", "ARRAY": "sqlalchemy",
	"TIMESTAMP": "sqlalchemy", "VARCHAR": "sqlalchemy", "CHAR": "sqlalchemy", "TEXT": "sqlalchemy",
	"INTEGER": "sqlalchemy", "BIGINT": "sqlalchemy", "BOOLEAN": "sqlalchemy", "PickleType": "sqlalchemy",
	"TypeDecorator": "sqlalchemy", "func": "sqlalchemy",
	"relationship": "sqlalchemy.orm", "backref": "sqlalchemy.orm", "column_property": "sqlalchemy.orm",
	"synonym": "sqlalchemy.orm", "deferred": "sqlalchemy.orm", "composite": "sqlalchemy.orm",
	"dynamic_loader": "sqlalchemy.orm", "mapped_column": "sqlalchemy.orm", "Mapped": "sqlalchemy.orm",
	"declared_attr": "sqlalchemy.orm", "validates": "sqlalchemy.orm", "reconstructor": "sqlalchemy.orm",
	"query_expression": "sqlalchemy.orm",
}

// binding reads a module-level name bound once, unconditionally, to a call:
// the call's callee resolved in the binding's file, its top-level argument
// texts and the binding's file. ok is false for anything else.
func (l *linker) callBinding(b python.Binding) (callee string, call callText, file string, ok bool) {
	if b.File == "" || b.External || b.Syntax.Import != nil || b.Syntax.Count != 1 || !b.Syntax.Stable || b.Scope != 0 || b.Syntax.Value.Kind != "call" {
		return "", callText{}, "", false
	}
	src := l.in.Sources[b.File]
	off := b.Syntax.Value.Offset
	if off <= 0 || off >= len(src) {
		return "", callText{}, "", false
	}
	call, ok = readCall(string(src[off:]))
	if !ok {
		return "", callText{}, "", false
	}
	return l.resolveName(b.File, 0, call.callee).canonical, call, b.File, true
}

// dbInstance answers SA-K3's guard: the dotted name is a module-level
// binding of `flask_sqlalchemy.SQLAlchemy(...)`, assigned once and
// unconditionally (in this module or imported from a read one). It returns
// the instance's group, or nil.
func (l *linker) dbInstance(file string, scope int, dotted string) *group {
	b := l.in.Resolver.Callable(file, scope, dotted)
	if b.File == "" || b.External {
		return nil
	}
	key := "db:" + b.File + "#" + b.Name
	if g, ok := l.groups[key]; ok {
		return g
	}
	if l.notDB[key] {
		return nil
	}
	callee, call, bfile, ok := l.callBinding(b)
	if !ok || callee != "flask_sqlalchemy.SQLAlchemy" {
		l.notDB[key] = true
		return nil
	}
	g := l.newGroup(key, bfile, b.Name, groupFlask)
	// Flask-SQLAlchemy 3.1's constructor: app (positional), metadata,
	// session_options, query_class, model_class, engine_options,
	// add_models_to_shell, disable_autonaming. metadata, model_class and
	// disable_autonaming change the tables or their names: the group is D.
	for _, k := range call.keywords {
		g.queryClass = g.queryClass || k == "query_class"
		switch k {
		case "session_options", "engine_options", "query_class", "add_models_to_shell", "app":
		default:
			g.refuse("SA-K1", bfile, l.bindingLine(b), "SQLAlchemy() keyword "+k+" changes the models' metadata or names")
		}
	}
	if call.positional > 1 || call.splat {
		g.refuse("SA-K1", bfile, l.bindingLine(b), "SQLAlchemy() arguments the rows do not read")
	}
	return g
}

// bindingLine is the 1-based line of a binding's value.
func (l *linker) bindingLine(b python.Binding) int {
	return lineOf(l.in.Sources[b.File], b.Syntax.Value.Offset)
}

func lineOf(src []byte, off int) int {
	line := 1
	for i := 0; i < off && i < len(src); i++ {
		if src[i] == '\n' {
			line++
		}
	}
	return line
}

// callText is a call read from source text: the dotted callee, the names
// of its top-level keyword arguments with their value texts, the number of
// positional arguments and whether it unpacks (`*x`, `**x`).
type callText struct {
	callee     string
	keywords   []string
	values     map[string]string
	args       []string
	positional int
	splat      bool
}

// readCall reads `callee(args)` at the start of text: a dotted callee and
// the top-level arguments split at commas outside brackets and strings.
func readCall(text string) (callText, bool) {
	i := 0
	for i < len(text) && (isIdent(text[i], i == 0) || text[i] == '.' && i > 0) {
		i++
	}
	if i == 0 || i >= len(text) || text[i] != '(' {
		return callText{}, false
	}
	out := callText{callee: text[:i], values: map[string]string{}}
	depth, start := 0, i+1
	var parts []string
	for j := i; j < len(text); j++ {
		c := text[j]
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				parts = append(parts, text[start:j])
				for _, p := range parts {
					p = strings.TrimSpace(p)
					if p == "" {
						continue
					}
					if strings.HasPrefix(p, "*") {
						out.splat = true
						continue
					}
					if k, v, ok := keywordArg(p); ok {
						out.keywords = append(out.keywords, k)
						out.values[k] = v
						continue
					}
					out.positional++
					out.args = append(out.args, p)
				}
				return out, true
			}
		case ',':
			if depth == 1 {
				parts = append(parts, text[start:j])
				start = j + 1
			}
		case '"', '\'':
			end := strings.IndexByte(text[j+1:], c)
			if end < 0 {
				return callText{}, false
			}
			j += end + 1
		case '#':
			end := strings.IndexByte(text[j:], '\n')
			if end < 0 {
				return callText{}, false
			}
			j += end
		}
	}
	return callText{}, false
}

// keywordArg splits `name=value` (not `==`).
func keywordArg(p string) (string, string, bool) {
	i := 0
	for i < len(p) && isIdent(p[i], i == 0) {
		i++
	}
	rest := strings.TrimLeft(p[i:], " \t\r\n")
	if i == 0 || !strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, "==") {
		return "", "", false
	}
	return p[:i], strings.TrimSpace(rest[1:]), true
}

func isIdent(c byte, first bool) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || !first && c >= '0' && c <= '9'
}
