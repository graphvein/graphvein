package sqlalchemy

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

const unreadHead = `from typing import Annotated
from sqlalchemy import Column, ForeignKey, Integer, String, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

KINDS = {}
def kind(k): return KINDS[k]
def text_column(length=5, unique=False, **more): return Column(String(length), unique=unique)
def plain(length=5, unique=False): return Column(String(length), unique=unique)
def served(value="x"): return Column(String(4), server_default=value)
def twice(): return Column(Integer)
def twice(): return Column(String(3))

class Base(DeclarativeBase):
    pass

class Parent(Base):
    __tablename__ = "p"
    id = Column(Integer, primary_key=True)
    other = Column(Integer, unique=True)

ToParent = Annotated[int, mapped_column(ForeignKey("p.id"))]
Wide = Annotated[str, mapped_column(String(44))]

`

func unreadLink(t *testing.T, body string, extra map[string]string) (map[string]contract.Node, map[string]contract.Node, Result) {
	t.Helper()
	src := map[string]string{"requirements.txt": "SQLAlchemy==2.0.59\n", "m.py": unreadHead + body}
	for f, s := range extra {
		src[f] = s
	}
	r := linkSources(t, src)
	columns, tables := map[string]contract.Node{}, map[string]contract.Node{}
	for _, n := range r.Nodes {
		switch n.Kind {
		case "column":
			columns[n.QualifiedName] = n
		case "table":
			tables[n.Name] = n
		}
	}
	return columns, tables, r
}

// TestUnreadColumnParts holds the guards of rows SA-M8, SA-M9 and SA-M10
// that the fixtures do not reach: each case is one column of table t and the
// facts it has to state (nil: not known).
func TestUnreadColumnParts(t *testing.T) {
	const absent = "no column"
	for _, c := range []struct {
		name, body string
		want       any
	}{
		{"server_default=None is none", `c = Column(Integer, server_default=None)`, map[string]any{"server_default": false}},
		{"a helper's None server default", `c = served(None)`, map[string]any{"server_default": false}},
		{"a helper's own server default", `c = served()`, map[string]any{"server_default": true}},
		{"unpacked arguments of a helper", `c = plain(**{"unique": True})`, map[string]any{"unique": nil, "length": nil, "index": false}},
		{"keywords a helper drops", `c = text_column(size=3)`, map[string]any{"unique": false, "length": 5}},
		{"a helper defined twice", `c = twice()`, absent},
		{"an unpacked index", `c = Column(Integer, **{"index": True})`, map[string]any{"index": nil, "unique": nil, "nullable": nil}},
		{"key= beside an unread first argument", "c = Column(kind(1), key=\"k\")\n    __table_args__ = (UniqueConstraint(\"k\"),)", map[string]any{"tier": "inferred"}},
		{"foreign keys of the alias and the call", `c: Mapped[ToParent] = mapped_column(ForeignKey("p.other"))`, map[string]any{"foreign_keys": nil}},
		{"a class that binds the alias's name", "Wide = Annotated[int, mapped_column(Integer)]\n    c: Mapped[Wide]", absent},
		{"a class that binds the name beside a call", "Wide = Annotated[int, mapped_column(Integer)]\n    c: Mapped[Wide] = mapped_column(nullable=False)", map[string]any{"nullable": false, "primary_key": nil, "type": nil}},
		{"a column of the alias's name only annotated", "Wide: Mapped[int]\n    c: Mapped[Wide]", map[string]any{"length": 44}},
	} {
		t.Run(c.name, func(t *testing.T) {
			columns, tables, _ := unreadLink(t, "class T(Base):\n    __tablename__ = \"t\"\n    id = Column(Integer, primary_key=True)\n    "+c.body+"\n", nil)
			got, ok := columns["T.c"]
			if c.want == absent {
				if ok || tables["t"].Attributes["column_set"] == "complete" {
					t.Fatalf("column %v, table %v", got.Attributes, tables["t"].Attributes["column_set"])
				}
				return
			}
			if !ok {
				t.Fatalf("no column c")
			}
			for fact, want := range c.want.(map[string]any) {
				have := got.Attributes[fact]
				if d, ok := got.Attributes["by_dialect"].(map[string]any); have == nil && ok {
					if s, ok := d["sqlite"].(map[string]any); ok {
						have = s[fact]
					}
				}
				if fmt.Sprint(have) != fmt.Sprint(want) {
					t.Errorf("%s = %v, want %v (%v)", fact, have, want, got.Attributes)
				}
			}
		})
	}
}

// TestAssumedNames: what proves a name that rests on SA-V7, and what
// refuses it.
func TestAssumedNames(t *testing.T) {
	for _, c := range []struct {
		name, body, tier string
	}{
		{"nothing", "", "inferred"},
		{"a constraint string", "    __table_args__ = (UniqueConstraint(\"c\"),)\n", ""},
		{"a foreign key string", "class U(Base):\n    __tablename__ = \"u\"\n    id = Column(Integer, primary_key=True)\n    t_c = Column(Integer, ForeignKey(\"t.c\"))\n", ""},
		{"a foreign key string to another column", "class U(Base):\n    __tablename__ = \"u\"\n    id = Column(Integer, primary_key=True)\n    t_c = Column(Integer, ForeignKey(\"t.id\"))\n", "inferred"},
	} {
		columns, _, _ := unreadLink(t, "class T(Base):\n    __tablename__ = \"t\"\n    id = Column(Integer, primary_key=True)\n    c = Column(kind(1))\n"+c.body, nil)
		if tier, _ := columns["T.c"].Attributes["tier"].(string); columns["T.c"].Kind == "" || tier != c.tier {
			t.Errorf("%s: tier %q, want %q", c.name, tier, c.tier)
		}
	}
	// Unpacked keywords can hold both name= and key=: the string proves the
	// key only.
	columns, _, r := unreadLink(t, "class T(Base):\n    __tablename__ = \"t\"\n    c = Column(Integer, primary_key=True, **KINDS)\nclass U(Base):\n    __tablename__ = \"u\"\n    id = Column(Integer, ForeignKey(\"t.c\"), primary_key=True)\n", nil)
	if got := columns["T.c"].Attributes; got["tier"] != "inferred" || !reflect.DeepEqual(got["assumption_texts"], []string{"the call at m.py:26, which Graphvein could not fully read, does not give the column another name"}) {
		t.Errorf("unpacked keywords: %v", got)
	}
	inferred := columns["U.id"].Attributes["inferred_facts"]
	if !strings.Contains(fmt.Sprint(inferred), "the call at m.py:26") {
		t.Errorf("the key's own assumption: %v", inferred)
	}
	for _, e := range r.Edges {
		if e.Kind == "foreign_key" && e.Provenance != "inferred" {
			t.Errorf("edge %+v", e)
		}
	}
	// Another column is written with the assumed name.
	columns, tables, _ := unreadLink(t, "class T(Base):\n    __tablename__ = \"t\"\n    id = Column(Integer, primary_key=True)\n    c = Column(kind(1), ForeignKey(\"p.id\"))\n    d = Column(\"c\", Integer)\n    __table_args__ = (UniqueConstraint(\"c\"),)\n", nil)
	if columns["T.c"].Attributes["attribute"] != "d" || columns["T.c"].Attributes["tier"] != nil || tables["t"].Attributes["column_set"] == "complete" {
		t.Errorf("shared name: %v %v", columns["T.c"].Attributes, tables["t"].Attributes["column_set"])
	}
}

// TestLibraryTypeFacts: a column typed by a library keeps its facts only
// when the lock file shows that the library cannot use SQLAlchemy.
func TestLibraryTypeFacts(t *testing.T) {
	const body = "from auth_kit.tokens import Digest\nclass T(Base):\n    __tablename__ = \"t\"\n    id = Column(Integer, primary_key=True)\n    c: Mapped[Digest] = mapped_column(String(9), index=True, nullable=False)\n"
	pkg := func(name string, deps ...string) string {
		out := "[[package]]\nname = \"" + name + "\"\nversion = \"1.0.0\"\n"
		if len(deps) > 0 {
			out += "dependencies = [\n"
			for _, d := range deps {
				out += "    { name = \"" + d + "\" },\n"
			}
			out += "]\n"
		}
		return out + "\n"
	}
	sa := "[[package]]\nname = \"sqlalchemy\"\nversion = \"2.0.59\"\n\n"
	poetry := func(part string) string {
		return sa + "[[package]]\nname = \"auth-kit\"\nversion = \"1.0.0\"\n\n" + part + "\n[[package]]\nname = \"httpx\"\nversion = \"1.0.0\"\n"
	}
	for _, c := range []struct {
		name, file, lock string
		known            bool
	}{
		{"dependencies without SQLAlchemy", "uv.lock", sa + pkg("auth-kit", "httpx") + pkg("httpx", "anyio") + pkg("anyio"), true},
		{"SQLAlchemy through a dependency", "uv.lock", sa + pkg("auth-kit", "httpx") + pkg("httpx", "sqlalchemy"), false},
		{"SQLModel", "uv.lock", sa + pkg("auth-kit", "sqlmodel") + pkg("sqlmodel"), false},
		{"SQLAlchemy in an extra", "uv.lock", sa + pkg("auth-kit") + "[package.optional-dependencies]\ndb = [\n    { name = \"sqlalchemy\" },\n]\n", false},
		{"a dependency the lock file lacks", "uv.lock", sa + pkg("auth-kit", "httpx"), false},
		{"a package of another name", "uv.lock", sa + pkg("authkit"), false},
		{"no lock file", "", "", false},
		{"poetry", "poetry.lock", poetry("[package.dependencies]\nhttpx = \">=1\"\n"), true},
		{"poetry with SQLAlchemy", "poetry.lock", poetry("[package.dependencies]\nSQLAlchemy = \">=2\"\n"), false},
		{"poetry with an extra", "poetry.lock", poetry("[package.extras]\ndb = [\"SQLAlchemy (>=2)\"]\n"), false},
	} {
		extra := map[string]string{}
		if c.file != "" {
			extra[c.file] = c.lock
		}
		columns, tables, _ := unreadLink(t, body, extra)
		got := columns["T.c"].Attributes
		if got == nil {
			t.Errorf("%s: no column", c.name)
			continue
		}
		if known := got["primary_key"] != nil && got["unique"] != nil && tables["t"].Attributes["primary_key"] != nil; known != c.known {
			t.Errorf("%s: primary_key %v unique %v, table key %v, want known %v", c.name, got["primary_key"], got["unique"], tables["t"].Attributes["primary_key"], c.known)
		}
		if got["index"] != true || got["nullable"] != false {
			t.Errorf("%s: written facts %v %v", c.name, got["index"], got["nullable"])
		}
	}
}

// TestUnreadTypeTexts: a reason names the type as the code writes it.
func TestUnreadTypeTexts(t *testing.T) {
	for annotation, want := range map[string]string{
		"Odd":           "Graphvein couldn't read the mapped_column() inside the type `Odd`",
		"Optional[Odd]": "Graphvein couldn't read the mapped_column() inside the type `Odd`",
		"Annotated[int, mapped_column(Integer, wrong=1)]": "Graphvein couldn't read the mapped_column() inside the annotation",
		"Missing": "Graphvein couldn't find what the type `Missing` stands for",
	} {
		columns, _, _ := unreadLink(t, "from typing import Optional\nOdd = Annotated[int, mapped_column(Integer, wrong=1)]\nclass T(Base):\n    __tablename__ = \"t\"\n    id = Column(Integer, primary_key=True)\n    c: Mapped["+annotation+"] = mapped_column()\n", nil)
		if got := fmt.Sprint(columns["T.c"].Attributes["reasons"]); !strings.Contains(got, want) {
			t.Errorf("%s: %s, want %q", annotation, got, want)
		}
	}
}
