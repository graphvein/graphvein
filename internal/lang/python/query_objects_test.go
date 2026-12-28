package python

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// renderSource prints one source of an object.
func renderSource(e facts.PythonModelExpr) string {
	list := func(args []facts.PythonModelExpr) string {
		var parts []string
		for _, a := range args {
			parts = append(parts, renderSource(a))
		}
		return strings.Join(parts, " | ")
	}
	switch e.Kind {
	case "held":
		return e.Name + "{" + list(e.Args) + "}"
	case "await", "either", "each":
		return e.Kind + "(" + list(e.Args) + ")"
	case "call":
		out := e.Name + "(" + list(e.Args) + ")"
		if e.Object != nil {
			out = renderSource(*e.Object) + "." + out
		}
		return out
	case "literal":
		return e.LitKind
	case "name":
		return e.Name
	}
	return "?"
}

func renderObject(o facts.PythonModelObject) string {
	var parts []string
	for _, s := range o.Sources {
		parts = append(parts, renderSource(s))
	}
	out := strings.Join(parts, " | ")
	for _, c := range o.Changed {
		out += " ." + c.Attribute
	}
	if o.Given != "" {
		out += " given " + o.Given
	}
	return out
}

// TestObjectSources checks the values a name may hold at the last session
// call on it, the changes before the call and who was given the object.
func TestObjectSources(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"plain", "x = session.get(M, 1)\nsession.delete(x)", "session.get(M)"},
		{"check between", "x = session.get(M, 1)\nif not x:\n    raise E()\nx.a = 1\nsession.add(x)", "session.get(M) .a"},
		{"annotated", "x: M | None = session.get(M, 1)\nsession.delete(x)", "session.get(M)"},
		{"two branches", "if a:\n    x = M()\nelse:\n    x = N()\nsession.add(x)", "M() | N()"},
		{"other branch", "if a:\n    x = M()\nelse:\n    x = N()\n    session.add(x)", "N()"},
		{"change in other branch", "x = f()\nif a:\n    x.a = 1\nelse:\n    session.add(x)", "f()"},
		{"branch that returns", "x = session.get(M, 1)\nif x is None:\n    x = N()\n    return x\nsession.add(x)", "session.get(M)"},
		{"branch that goes on", "x = session.get(M, 1)\nif x is None:\n    x = N()\nsession.add(x)", "session.get(M) | N()"},
		{"raise that is caught", "x = session.get(M, 1)\ntry:\n    if a:\n        x = N()\n        raise E()\nexcept E:\n    pass\nsession.add(x)", "session.get(M) | N()"},
		{"round a loop", "x = M()\nwhile a:\n    session.add(x)\n    x = N()", "M() | N()"},
		{"set in each round", "x = M()\nfor i in a:\n    x = N()\n    session.add(x)", "N()"},
		{"loop variable", "rows = session.exec(select(M)).all()\nfor x in rows:\n    session.delete(x)", "each(rows{session.exec(select(M)).all()})"},
		{"statement from itself", "s = select(M)\ns = s.where(M.a == 1)\nx = session.exec(s).first()\nsession.delete(x)", "session.exec(s{s{select(M)}.where()}).first()"},
		{"awaited", "x = (await session.execute(select(M))).scalars().first()\nsession.delete(x)", "await(session.execute(select(M))).scalars().first()"},
		{"conditional expression", "x = session.get(M, 1) if a else None\nsession.delete(x)", "either(session.get(M) | none)"},
		{"walrus", "if (x := session.get(M, 1)) is not None:\n    session.delete(x)", "session.get(M)"},
		{"walrus after or", "x = N()\nif a or (x := session.get(M, 1)):\n    session.delete(x)", "N() | session.get(M)"},
		{"unpacked", "x, y = f()\nsession.delete(x)", "?"},
		{"with", "x = M()\nwith f() as x:\n    session.delete(x)", "?"},
		{"import", "x = M()\nif a:\n    from m import x\nsession.delete(x)", "?"},
		{"parameter", "session.delete(p)", "p"},
		{"parameter set again", "p = session.get(M, 1)\nsession.delete(p)", "session.get(M)"},
		{"given", "x = session.get(M, 1)\nf(1, x)\nsession.delete(x)", "session.get(M) given f()"},
		{"given before it was set again", "x = f()\ng(x)\nx = session.get(M, 1)\nsession.delete(x)", "session.get(M)"},
		{"kept", "x = session.get(M, 1)\nrows = [x]\nsession.delete(x)", "session.get(M) given a collection"},
		{"only read", "x = session.get(M, 1)\nprint(x)\nlog.info(\"%s\", x)\nsession.delete(x)", "session.get(M)"},
		{"rolled back", "x = session.get(M, 1)\nx.a = 1\nsession.rollback()\nsession.add(x)", "session.get(M)"},
		{"computed attribute", "x = session.get(M, 1)\nfor k in a:\n    setattr(x, k, 1)\nsession.add(x)", "session.get(M) .*"},
		{"comprehension", "x = session.get(M, 1)\ny = [x for x in a]\nsession.delete(x)", "session.get(M)"},
	} {
		source := "def fn(session, a, p):\n    " + strings.ReplaceAll(c.body, "\n", "\n    ") + "\n"
		_, m := querySites(t, "app.py", source)
		got := "no object"
		for _, q := range m.Queries {
			if q.Object != nil {
				got = renderObject(*q.Object)
			}
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestObjectUpdates checks which changed objects the payload lists as saved
// without a session call on them.
func TestObjectUpdates(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"commit", "x = session.get(M, 1)\nx.a = 1\nx.b += 1\nsession.commit()", "x session: session.get(M) .a .b"},
		{"added", "x = session.get(M, 1)\nx.a = 1\nsession.add(x)\nsession.commit()", ""},
		{"no commit", "x = session.get(M, 1)\nx.a = 1", ""},
		{"commit before", "x = session.get(M, 1)\nsession.commit()\nx.a = 1", ""},
		{"rolled back", "x = session.get(M, 1)\nx.a = 1\nsession.rollback()\nsession.commit()", ""},
		{"rolled back after an error", "try:\n    x = session.get(M, 1)\n    x.a = 1\n    session.commit()\nexcept E:\n    session.rollback()", "x session: session.get(M) .a"},
		{"begin", "with session.begin():\n    x = session.get(M, 1)\n    x.a = 1", "x session: session.get(M) .a"},
		{"not read by a session", "x = M()\nx.a = 1\nsession.commit()", ""},
	} {
		source := "def fn(session, a):\n    " + strings.ReplaceAll(c.body, "\n", "\n    ") + "\n    session.get(M, 1)\n"
		_, m := querySites(t, "app.py", source)
		var got []string
		for _, u := range m.Updates {
			got = append(got, u.Name+" "+strings.Join(u.Saved, ",")+": "+renderObject(u.Object))
		}
		if s := strings.Join(got, "; "); s != c.want {
			t.Errorf("%s: %q, want %q", c.name, s, c.want)
		}
	}
}

// TestReturnAnnotations checks which functions keep their annotation: sorted
// by scope, a nested function included, so the payload is valid.
func TestReturnAnnotations(t *testing.T) {
	_, m := querySites(t, "app.py", `
def outer(session) -> Item:
    def inner() -> Item | None:
        return None
    return session.get(Item, 1)

async def later() -> Optional[Item]: ...

@cached
def decorated() -> Item: ...

def generator() -> Item:
    yield 1

def number() -> int: ...
`)
	var got []string
	for _, r := range m.Returns {
		s := r.Type.Kind + " " + r.Type.Name
		if r.Async {
			s += " async"
		}
		got = append(got, s)
	}
	if s := strings.Join(got, "; "); s != "name Item; union ; subscript Optional async" {
		t.Errorf("%s", s)
	}
}
