package python

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// renderAlembic prints reduced upgrade() statements one per line, nested
// blocks indented.
func renderAlembic(list []facts.PythonAlembicStmt, indent string, out *[]string) {
	for _, s := range list {
		line := fmt.Sprintf("%s%d %s", indent, s.Line, s.Kind)
		if s.Target != "" {
			line += " " + s.Target + " ="
		}
		if s.Call != nil {
			line += " " + renderQuery(*s.Call)
		} else if s.Value != nil {
			line += " " + renderQuery(*s.Value)
		}
		if s.Test != "" {
			line += " [" + s.Test + "]"
		}
		if s.Detail != "" {
			line += " (" + s.Detail + ")"
		}
		if s.Truncated {
			line += " truncated"
		}
		*out = append(*out, line)
		renderAlembic(s.Body, indent+"  ", out)
		if len(s.Else) > 0 {
			*out = append(*out, indent+"else:")
			renderAlembic(s.Else, indent+"  ", out)
		}
	}
}

func alembicPayload(t *testing.T, file, source string) *facts.PythonAlembic {
	t.Helper()
	files, _ := syntaxFiles(t, map[string]string{file: source})
	f := files[file]
	if !f.Python.AlembicValid() {
		t.Fatalf("invalid payload: %+v", f.Python.Alembic)
	}
	return f.Python.Alembic
}

const alembicRevision = `"""add things

Revision ID: b2
"""
from alembic import op
import sqlalchemy as sa

revision = "b2"
down_revision: str | None = ("a1", "a2")
branch_labels = None
depends_on = None


def upgrade() -> None:
    """Docstring."""
    conn = op.get_bind()
    op.create_table(
        "owner",
        sa.Column("id", sa.Integer(), nullable=False),
        sa.Column("name", sa.String(64), sa.ForeignKey("org.id", ondelete="CASCADE")),
        sa.PrimaryKeyConstraint("id"),
    )
    with op.batch_alter_table("item", schema=None) as batch_op:
        batch_op.add_column(sa.Column("x", sa.Text()))
    if not migration.table_exists("tag", conn):
        op.create_index(op.f("ix_tag_name"), "tag", ["name"], unique=False)
    elif x:
        pass
    else:
        op.drop_table("tag")
    for t in TABLES:
        op.drop_table(t)
    try:
        op.execute("ALTER TABLE a ADD b int")
    except Exception:
        raise
    finally:
        log()
    del conn


def downgrade() -> None:
    op.drop_table("owner")
`

func TestAlembicPayload(t *testing.T) {
	a := alembicPayload(t, "migrations/versions/b2_add.py", alembicRevision)
	if a == nil {
		t.Fatal("no payload for a file importing alembic")
	}
	var bindings []string
	for _, b := range a.Bindings {
		bindings = append(bindings, fmt.Sprintf("%d %s %s annotated=%v", b.Line, b.Name, renderQuery(b.Value), b.Annotated))
	}
	wantBindings := []string{
		`8 revision str:"b2" annotated=false`,
		`9 down_revision tuple[str:"a1", str:"a2"] annotated=true`,
		`10 branch_labels none:"None" annotated=false`,
		`11 depends_on none:"None" annotated=false`,
	}
	if !reflect.DeepEqual(bindings, wantBindings) {
		t.Errorf("bindings:\n%s\nwant:\n%s", strings.Join(bindings, "\n"), strings.Join(wantBindings, "\n"))
	}
	if len(a.Upgrades) != 1 || a.Upgrades[0].Line != 14 || a.Upgrades[0].Parameters != 0 {
		t.Fatalf("upgrades: %+v", a.Upgrades)
	}
	var got []string
	renderAlembic(a.Upgrades[0].Body, "", &got)
	want := []string{
		"15 docstring",
		"16 assign conn = op.get_bind() [op.get_bind()]",
		`17 call op.create_table(str:"owner", sa.Column(str:"id", sa.Integer(), nullable=bool:"False"), sa.Column(str:"name", sa.String(int:"64"), sa.ForeignKey(str:"org.id", ondelete=str:"CASCADE")), sa.PrimaryKeyConstraint(str:"id"))`,
		`23 with batch_op = op.batch_alter_table(str:"item", schema=none:"None") [op.batch_alter_table("item", schema=None)]`,
		`  24 call batch_op.add_column(sa.Column(str:"x", sa.Text()))`,
		`25 if operator[migration.table_exists(str:"tag", conn)] [not migration.table_exists("tag", conn)]`,
		`  26 call op.create_index(op.f(str:"ix_tag_name"), str:"tag", list[str:"name"], unique=bool:"False")`,
		"else:",
		"  27 if x [x]",
		"    28 pass",
		"  else:",
		`    30 call op.drop_table(str:"tag")`,
		"31 for t = TABLES",
		"  32 call op.drop_table(t)",
		"33 try",
		`  34 call op.execute(str:"ALTER TABLE a ADD b int")`,
		"else:",
		"  36 other (raise_statement)",
		"  38 call log()",
		"39 other (delete_statement)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("upgrade body:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAlembicGate(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		gated        bool
	}{
		{"op import", "from alembic import op\nrevision = 'a'\n", true},
		{"module import", "import alembic.op as op\n", true},
		{"context import", "from alembic import context\n", true},
		{"merge revision without import", "revision = 'a'\ndown_revision = ('b', 'c')\ndef upgrade():\n    pass\n", true},
		{"no import, no down_revision", "revision = 'a'\ndef upgrade():\n    op.drop_table('t')\n", false},
		{"relative import", "from .alembic import op\n", false},
		{"other package", "from alembic_utils.pg_function import PGFunction\n", false},
	} {
		a := alembicPayload(t, "versions/x.py", tc.source)
		if (a != nil) != tc.gated {
			t.Errorf("%s: payload %v, want gated %v", tc.name, a != nil, tc.gated)
		}
	}
}

func TestAlembicConditionalAndConfigure(t *testing.T) {
	src := `from alembic import context
import os
if os.environ.get("X"):
    revision = "a"
    def upgrade():
        pass

def run_migrations_online():
    with connectable.connect() as connection:
        context.configure(connection=connection, target_metadata=None, version_table="my_versions", render_as_batch=True)
`
	a := alembicPayload(t, "alembic/env.py", src)
	if len(a.Bindings) != 1 || !a.Bindings[0].Conditional || len(a.Upgrades) != 1 || !a.Upgrades[0].Conditional {
		t.Fatalf("conditional bindings/upgrades: %+v %+v", a.Bindings, a.Upgrades)
	}
	if len(a.Configures) != 1 || renderQuery(a.Configures[0].Call) != `context.configure(connection=connection, target_metadata=none:"None", version_table=str:"my_versions", render_as_batch=bool:"True")` {
		t.Fatalf("configures: %+v", a.Configures)
	}
}

func TestAlembicPayloadValid(t *testing.T) {
	bad := []*facts.PythonAlembic{
		{Version: 0},
		{Version: facts.PythonAlembicVersion, Bindings: []facts.PythonAlembicBinding{{Name: "", Line: 1, Value: facts.PythonModelExpr{Kind: "other"}}}},
		{Version: facts.PythonAlembicVersion, Upgrades: []facts.PythonAlembicFunc{{Line: 2, EndLine: 1}}},
		{Version: facts.PythonAlembicVersion, Upgrades: []facts.PythonAlembicFunc{{Line: 1, EndLine: 2, Body: []facts.PythonAlembicStmt{{Kind: "bogus", Line: 1, EndLine: 1}}}}},
		{Version: facts.PythonAlembicVersion, Configures: []facts.PythonAlembicCall{{Line: 1, Call: facts.PythonModelExpr{Kind: "name"}}}},
		{Version: facts.PythonAlembicVersion, Helpers: []facts.PythonAlembicHelper{{Name: "", Line: 1, EndLine: 1}}},
		{Version: facts.PythonAlembicVersion, Upgrades: []facts.PythonAlembicFunc{{Line: 1, EndLine: 2, Body: []facts.PythonAlembicStmt{{Kind: "try", Line: 1, EndLine: 2, Clauses: []facts.PythonAlembicClause{{Kind: "catch"}}}}}}},
	}
	for i, a := range bad {
		if a.Valid() {
			t.Errorf("case %d: damaged payload accepted", i)
		}
	}
	if !(*facts.PythonAlembic)(nil).Valid() {
		t.Error("an absent payload must be valid")
	}
}

// TestAlembicHelpersAndClauses checks payload version 3: gate AH helpers
// (also in a file outside gate AG), try clauses kept apart and return
// statements.
func TestAlembicHelpersAndClauses(t *testing.T) {
	helpers := `import sqlalchemy as sa


def table_exists(name, conn):
    """Check if a table exists."""
    inspector = sa.inspect(conn)
    return name in inspector.get_table_names()


def with_default(name, conn=None):
    return sa.inspect(conn).has_table(name)


def unrelated(x):
    return x + 1


def too_long(conn):
    a = 1
    b = 2
    c = 3
    return sa.inspect(conn).get_table_names()


if True:
    def conditional(conn):
        return sa.inspect(conn).get_table_names()
`
	a := alembicPayload(t, "pkg/migration.py", helpers)
	if a == nil || len(a.Bindings) != 0 || len(a.Upgrades) != 0 {
		t.Fatalf("gate AH payload: %+v", a)
	}
	var names []string
	for _, h := range a.Helpers {
		names = append(names, h.Name+"("+strings.Join(h.Params, ",")+")")
	}
	if got := strings.Join(names, " "); got != "table_exists(name,conn) with_default(name,?)" {
		t.Fatalf("helpers: %s", got)
	}
	h := a.Helpers[0]
	if len(h.Body) != 2 || h.Body[0].Kind != "assign" || h.Body[1].Kind != "return" || h.Body[1].Test != "name in inspector.get_table_names()" {
		t.Fatalf("helper body: %+v", h.Body)
	}
	if alembicPayload(t, "pkg/plain.py", "def table_exists(name, conn):\n    return name in conn.get_table_names()\n") != nil {
		t.Errorf("a file without a sqlalchemy or alembic import has no payload")
	}
	rev := `from alembic import op
revision = "a"
down_revision = None


def upgrade():
    try:
        op.drop_table("t")
    except (ValueError, KeyError) as e:
        print(e)
        raise
    else:
        pass
    finally:
        op.execute("SELECT 1")
`
	a = alembicPayload(t, "versions/a.py", rev)
	st := a.Upgrades[0].Body[0]
	if st.Kind != "try" || len(st.Body) != 1 || len(st.Clauses) != 3 {
		t.Fatalf("try: %+v", st)
	}
	kinds := []string{st.Clauses[0].Kind, st.Clauses[1].Kind, st.Clauses[2].Kind}
	if strings.Join(kinds, ",") != "except,else,finally" || st.Clauses[0].Test != "(ValueError, KeyError) as e" || len(st.Clauses[0].Body) != 2 || st.Clauses[0].Body[1].Detail != "raise_statement" {
		t.Fatalf("clauses: %+v", st.Clauses)
	}
	if len(st.Else) != 4 {
		t.Fatalf("the flattened else keeps every clause statement: %+v", st.Else)
	}
}

// TestAlembicPayloadVersion4 checks the version 4 additions: list and tuple
// constants (row AL-C5), the loop target and iterable of a for statement,
// and the gate AI functions of a revision module (row AL-C6).
func TestAlembicPayloadVersion4(t *testing.T) {
	a := alembicPayload(t, "migrations/versions/c3.py", `from alembic import op

revision = "c3"
down_revision = None
NAMES = ("a", "b")
PAIRS: tuple[tuple[str, str], ...] = (("ix_a", "a"), ("ix_b", "b"))
TABLE = "t"
if True:
    LATER = ["x"]


def _drop(name, table):
    op.drop_index(name, table_name=table)


@decorated
def _skip(name, *, flag):
    pass


def upgrade():
    for name, table in PAIRS:
        _drop(name, table)


def downgrade():
    pass
`)
	var consts []string
	for _, c := range a.Constants {
		consts = append(consts, fmt.Sprintf("%d %s %s conditional=%v annotated=%v", c.Line, c.Name, renderQuery(c.Value), c.Conditional, c.Annotated))
	}
	wantConsts := []string{
		`5 NAMES tuple[str:"a", str:"b"] conditional=false annotated=false`,
		`6 PAIRS tuple[tuple[str:"ix_a", str:"a"], tuple[str:"ix_b", str:"b"]] conditional=false annotated=true`,
		`9 LATER list[str:"x"] conditional=true annotated=false`,
	}
	if !reflect.DeepEqual(consts, wantConsts) {
		t.Errorf("constants:\n%s\nwant:\n%s", strings.Join(consts, "\n"), strings.Join(wantConsts, "\n"))
	}
	var funcs []string
	for _, f := range a.Functions {
		var body []string
		renderAlembic(f.Body, "", &body)
		funcs = append(funcs, fmt.Sprintf("%d-%d %s(%s) decorated=%v: %s", f.Line, f.EndLine, f.Name, strings.Join(f.Params, ", "), f.Decorated, strings.Join(body, "; ")))
	}
	wantFuncs := []string{
		`12-13 _drop(name, table) decorated=false: 13 call op.drop_index(name, table_name=table)`,
		`16-18 _skip(name, ?, flag) decorated=true: 18 pass`,
	}
	if !reflect.DeepEqual(funcs, wantFuncs) {
		t.Errorf("functions:\n%s\nwant:\n%s", strings.Join(funcs, "\n"), strings.Join(wantFuncs, "\n"))
	}
	var body []string
	renderAlembic(a.Upgrades[0].Body, "", &body)
	wantBody := []string{"22 for name, table = PAIRS", "  23 call _drop(name, table)"}
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("upgrade body:\n%s\nwant:\n%s", strings.Join(body, "\n"), strings.Join(wantBody, "\n"))
	}
}

// TestAlembicPayloadVersion5 checks payload version 5 (T101 unit ALE):
// f-strings with their parts (a field with a format specification kept as
// kind format), methods of a call's result with the receiver in Object,
// operator expressions with their operands, reduced if and while
// conditions, annotated, tuple-target and augmented assignments.
func TestAlembicPayloadVersion5(t *testing.T) {
	src := `from alembic import op
import sqlalchemy as sa

T = "products"


def upgrade() -> None:
    validated: bool | None = None
    op.execute(f"ALTER TABLE {T} VALIDATE CONSTRAINT {T}_check")
    op.execute(f"SELECT {n:>3} " "x" f"{n!r}")
    validated = op.get_bind().scalar(sa.text("SELECT 1"), {"name": T})
    if validated is None or not op.get_context().as_sql:
        pass
    new, old = (T, "b") if validated else ("b", T)
    count += len(T)
    while time.time() - start < 1:
        pass
`
	a := alembicPayload(t, "migrations/versions/c3_v5.py", src)
	if a == nil || a.Version != facts.PythonAlembicVersion || len(a.Upgrades) != 1 {
		t.Fatalf("payload: %+v", a)
	}
	var got []string
	renderAlembic(a.Upgrades[0].Body, "", &got)
	want := []string{
		"8 assign validated = none:\"None\"",
		"9 call op.execute(fstring[str:\"ALTER TABLE \", T, str:\" VALIDATE CONSTRAINT \", T, str:\"_check\"])",
		"10 call op.execute(fstring[str:\"SELECT \", format[n], str:\" x\", format[n]])",
		"11 assign validated = op.get_bind().scalar(sa.text(str:\"SELECT 1\"), ?) [op.get_bind().scalar(sa.text(\"SELECT 1\"), {\"name\": T})]",
		"12 if operator[operator[validated, none:\"None\"], operator[operator[op.get_context()]]] [validated is None or not op.get_context().as_sql]",
		"13   pass",
	}
	for i, w := range want {
		if i >= len(got) || got[i] != strings.Replace(w, "13   pass", "  13 pass", 1) {
			t.Errorf("line %d:\n got %q\nwant %q", i, at(got, i), w)
		}
	}
	rest := a.Upgrades[0].Body[5:]
	if st := rest[0]; st.Kind != "other" || st.Detail != "tuple_assignment" || st.Target != "new, old" || st.Value == nil || st.Value.Kind != "operator" {
		t.Errorf("tuple assignment: %+v", st)
	}
	if st := rest[1]; st.Kind != "other" || st.Detail != "augmented_assignment" || st.Target != "count" || st.Value == nil || st.Value.Kind != "call" {
		t.Errorf("augmented assignment: %+v", st)
	}
	if st := rest[2]; st.Kind != "while" || st.Value == nil || st.Value.Kind != "operator" || st.Test != "time.time() - start < 1" {
		t.Errorf("while: %+v", st)
	}
	if !a.Valid() {
		t.Error("a version 5 payload must be valid")
	}
}

func at(list []string, i int) string {
	if i < len(list) {
		return list[i]
	}
	return "(none)"
}

// TestAlembicPayloadVersion6 checks the names a statement binds, the
// attribute and subscript targets it writes, the module statements that may
// act and the dynamic ways of rebinding a module name.
func TestAlembicPayloadVersion6(t *testing.T) {
	p := alembicPayload(t, "versions/v6.py", `from alembic import op
from helpers import *
import a.b as ab, c.d

revision = "r1"
down_revision = None
PLAIN = "x"
TABLE = sa.table("t")
down_revision.x = 1
del PLAIN
match PLAIN:
    case {"k": captured}:
        pass

@deco
def helper(a=make()):
    global PLAIN, OTHER
    globals()["PLAIN"] = "y"

class C(Base):
    v = compute()

def quiet():
    return 1

def upgrade():
    a = b = 1
    (c, *d), e.f = value
    x["k"] = 1
    while (n := step()):
        pass
    for i, j in rows:
        k = 1
    with ctx() as (l, m):
        pass
    try:
        pass
    except ValueError as err:
        o = 1
    if y:
        pass
    elif (z := 1):
        q = 1
    import os.path, json as js
    from t import u as w
    def inner():
        hidden = 1
    [r for r in rows]
    del s, t.v
    global g
`)
	type got struct{ binds, writes string }
	var all []got
	for _, st := range p.Upgrades[0].Body {
		all = append(all, got{strings.Join(st.Binds, " "), strings.Join(st.Writes, " ")})
	}
	want := []got{{"b", ""}, {"c d", "e.f"}, {"", `x["k"]`}, {"n", ""}, {"i j", ""}, {"l m", ""}, {"err", ""}, {"", ""}, {"os js", ""}, {"w", ""}, {"inner", ""}, {"", ""}, {"s", "t.v"}, {"g", ""}}
	if fmt.Sprint(all) != fmt.Sprint(want) {
		t.Errorf("binds and writes:\n got %q\nwant %q", all, want)
	}
	if elif := p.Upgrades[0].Body[7].Else; len(elif) != 1 || strings.Join(elif[0].Binds, " ") != "z" || elif[0].Value == nil {
		t.Errorf("elif: %+v", elif)
	}
	var module []string
	for _, st := range p.Module {
		module = append(module, fmt.Sprintf("%s/%s %v %v", st.Kind, st.Detail, st.Binds, st.Writes))
	}
	if g, w := strings.Join(module, "\n"), strings.Join([]string{
		"assign/ [] []", "other/tuple_assignment [] [down_revision.x]", "other/delete_statement [PLAIN] []", "other/match_statement [captured] []",
		"other/decorated_definition [] []", "other/class_definition [] []"}, "\n"); g != w {
		t.Errorf("module:\n%s\nwant\n%s", g, w)
	}
	var calls []string
	for _, a := range p.Module[4].Value.Args {
		calls = append(calls, a.Name)
	}
	if strings.Join(calls, " ") != "deco make" {
		t.Errorf("the decorated def runs %v", calls)
	}
	var dynamic []string
	for _, d := range p.Dynamic {
		dynamic = append(dynamic, d.Function+":"+d.What+":"+d.Name)
	}
	if g := strings.Join(dynamic, " "); g != "helper:global:PLAIN helper:global:OTHER helper:globals: upgrade:global:g" {
		t.Errorf("dynamic: %s", g)
	}
}

// TestAlembicConfigureRefs records every use of alembic.context's configure
// that is not a call the payload keeps (version 7), and none for the calls
// and the other attributes of the module.
func TestAlembicConfigureRefs(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		calls, refs  int
	}{
		{"plain", "from alembic import context\nconfig = context.config\ncontext.configure(url=1)\nwith context.begin_transaction():\n    context.run_migrations()\n", 1, 0},
		{"aliased module", "from alembic import context as ctx\nctx.configure(url=1)\n", 1, 0},
		{"imported package", "import alembic.context\nalembic.context.configure(url=1)\n", 1, 0},
		{"imported name", "from alembic import context\nfrom alembic.context import configure as conf\ncontext.configure(url=1)\nconf(url=2)\n", 1, 1},
		{"reference", "from alembic import context\nsetup = partial(context.configure, url=1)\n", 0, 1},
		{"module as a value", "from alembic import context\ngetattr(context, 'configure')(url=1)\n", 0, 1},
		{"a parameter hides it", "from alembic import context\ndef process(context, revision):\n    print(context, context.configure)\ncontext.configure(url=1)\n", 1, 0},
	} {
		a := alembicPayload(t, "migrations/env.py", tc.source)
		if a == nil || len(a.Configures) != tc.calls || len(a.ConfigureRefs) != tc.refs {
			t.Errorf("%s: %+v, want %d calls and %d other uses", tc.name, a, tc.calls, tc.refs)
		}
	}
}

// TestAlembicReturnedCall keeps the call a return statement runs (version 7).
func TestAlembicReturnedCall(t *testing.T) {
	a := alembicPayload(t, "versions/x.py", "from alembic import op\nrevision = 'a'\ndown_revision = None\ndef upgrade():\n    return op.drop_table('t')\n")
	st := a.Upgrades[0].Body[0]
	if st.Kind != "return" || st.Call == nil || st.Call.Name != "op.drop_table" || st.Value == nil {
		t.Errorf("return: %+v", st)
	}
}
