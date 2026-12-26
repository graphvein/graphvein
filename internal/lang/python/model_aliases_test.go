package python

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestLegacyQuerySites: chains on <r>.query(...) and on a class's query
// attribute are captured with the names their unread arguments hold (row
// CT-P6); a bare attribute is one site, an assignment target none.
func TestLegacyQuerySites(t *testing.T) {
	got, m := querySites(t, "app/h.py", `from app.db import User, db, client
import queries

def h(session, q):
    session.query(User).filter(User.id == q.id, active=q.on).first()
    User.query.filter(User.id.in_(db.session.query(Other.id))).all()
    rows = User.query
    for u in models.User.query:
        pass
    User.query = q
    client.query("select 1")
    queries.query.run(q)

class C:
    @classmethod
    def all(cls):
        return cls.query.all()
`)
	want := []string{
		"5 function:app/h.py#h session.query(User).filter(?, active=q.on).first()",
		"6 function:app/h.py#h User.query.filter(User.id.in_(db.session.query(Other.id))).all()",
		"6 function:app/h.py#h db.session.query(Other.id)",
		"7 function:app/h.py#h User.query",
		"8 function:app/h.py#h models.User.query",
		"17 method:app/h.py#C.all cls.query.all()",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sites\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	filter := m.Queries[0].Expression.Object
	var held []string
	for _, a := range filter.Args[0].Args {
		held = append(held, a.Name)
	}
	if !reflect.DeepEqual(held, []string{"User.id", "q.id"}) || filter.Keywords[0].Value.Name != "q.on" {
		t.Errorf("held names %v, keyword %+v", held, filter.Keywords[0])
	}
}

// TestQueryUses: every use of a name that holds a query is recorded with the
// chain on it and where its value goes; values that are compared or written
// keep no text.
func TestQueryUses(t *testing.T) {
	_, m := querySites(t, "app/u.py", `from sqlalchemy import select, update
from app.db import User, Item

def f(session, flag):
    q = select(User).where(User.id == Item.owner_id, User.name != "secret")
    q = q.join(Item)
    again = (q if flag else q)
    keep(q.limit(3))
    for row in again:
        pass
    session.scalars(q)
    session.execute(update(User).values(name="secret"))
    other = 1
    other.use()
    return again.where(User.id > 1).all()

def g(User):
    return (lambda Item, n=1: select(Item))(User)

def q():
    return q
`)
	var got []string
	for _, u := range m.Uses {
		got = append(got, fmt.Sprintf("%d %s %s %s%s %s", u.Line, u.Name, u.Use, u.Binding, u.Callee, u.Expression.Name))
	}
	want := []string{
		"6 q assign q q.join",
		"7 q assign again q",
		"7 q assign again q",
		"8 q argument keep q.limit",
		"9 again iterate  again",
		"11 q argument session.scalars q",
		"15 again return  all",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("uses\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	where := m.Queries[0].Expression.Args
	if m.Queries[0].Use != "assign" || m.Queries[0].Binding != "q" || where[0].Kind != "compare" || where[0].Args[1].Name != "Item.owner_id" || where[1].Name != "!=" {
		t.Errorf("held statement %+v", m.Queries[0])
	}
	for _, q := range m.Queries {
		if strings.Contains(fmt.Sprintf("%+v", q), "secret") {
			t.Errorf("a value's text is kept: %+v", q)
		}
	}
	if last := m.Queries[len(m.Queries)-1]; !reflect.DeepEqual(last.Shadowed, []string{"Item", "n"}) {
		t.Errorf("shadowed %v", last.Shadowed)
	}
}

// TestModelAliasesAndHelpers: what the payload keeps of module-level
// annotation aliases (SA-M8) and one-return functions (SA-M9).
func TestModelAliasesAndHelpers(t *testing.T) {
	_, m := querySites(t, "app/m.py", `from typing import Annotated, Optional
from sqlalchemy import Column

Name = Annotated[str, 5]
Maybe = Optional[str]
Either = int | None
Plain = int
type Word = str
type Box[T] = list[T]
if DEBUG:
    Name2 = Annotated[str, 5]

def column(name, length=3, *, null: bool = True):
    """Doc."""
    return Column(name, length, nullable=null)

def rest(first, *args, last, **kwargs):
    kind = first
    return Column(kind, *args, **kwargs)

@wrap
def decorated():
    return Column()

async def later():
    return Column()

def twice(x):
    if x:
        return Column()
    return Column(x)

def generator():
    yield 1
    return Column()

def value():
    return 3

def outer():
    def inner():
        return 1
    return Column(inner())
`)
	var aliases, helpers []string
	for _, a := range m.Aliases {
		s := a.Name + ":" + a.Value.Kind
		if a.Statement {
			s += ":type"
		}
		aliases = append(aliases, s)
	}
	for _, h := range m.Helpers {
		s := h.Name + "("
		for i, p := range h.Parameters {
			if i == h.Positional {
				s += "*,"
			}
			s += p.Name
			if p.Default != nil {
				s += "=" + p.Default.Literal
			}
			s += ","
		}
		if h.Open {
			s += "open"
		}
		helpers = append(helpers, s+")")
	}
	if want := []string{"Name:subscript", "Maybe:subscript", "Either:union", "Word:name:type"}; !reflect.DeepEqual(aliases, want) {
		t.Errorf("aliases %v, want %v", aliases, want)
	}
	if want := []string{"column(name,length=3,*,null=True,)", "rest(first,*,last,open)", "outer()"}; !reflect.DeepEqual(helpers, want) {
		t.Errorf("helpers %v, want %v", helpers, want)
	}
}

// TestModelAliasesValid: damaged alias and helper records are a cache miss.
func TestModelAliasesValid(t *testing.T) {
	valid := func() *facts.PythonFacts {
		return &facts.PythonFacts{Scopes: []facts.PythonScope{{}, {}}, Models: &facts.PythonModels{Version: facts.PythonModelsVersion,
			Aliases: []facts.PythonModelAlias{{Name: "A", Line: 1, Value: facts.PythonModelExpr{Kind: "name", Name: "int"}}},
			Helpers: []facts.PythonModelHelper{{Name: "f", Line: 2, Scope: 1, Parameters: []facts.PythonModelParameter{{Name: "x"}}, Positional: 1, Return: facts.PythonModelExpr{Kind: "call", Name: "Column"}}}}}
	}
	if !valid().ModelsValid() {
		t.Fatal("valid payload rejected")
	}
	for name, damage := range map[string]func(*facts.PythonModels){
		"alias name":     func(m *facts.PythonModels) { m.Aliases[0].Name = "" },
		"alias line":     func(m *facts.PythonModels) { m.Aliases[0].Line = 0 },
		"alias value":    func(m *facts.PythonModels) { m.Aliases[0].Value.Kind = "" },
		"helper scope":   func(m *facts.PythonModels) { m.Helpers[0].Scope = 2 },
		"helper module":  func(m *facts.PythonModels) { m.Helpers[0].Scope = 0 },
		"helper return":  func(m *facts.PythonModels) { m.Helpers[0].Return.Kind = "name" },
		"helper param":   func(m *facts.PythonModels) { m.Helpers[0].Parameters[0].Name = "" },
		"helper default": func(m *facts.PythonModels) { m.Helpers[0].Parameters[0].Default = &facts.PythonModelExpr{} },
		"helper count":   func(m *facts.PythonModels) { m.Helpers[0].Positional = 2 },
	} {
		p := valid()
		damage(p.Models)
		if p.ModelsValid() {
			t.Errorf("%s: damaged payload accepted", name)
		}
	}
}
