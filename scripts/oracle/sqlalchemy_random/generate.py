"""Writes the random modules of the SQLAlchemy comparison (sqlalchemy_random.sh).

columns.py: 700 declarative classes whose columns come from Annotated aliases
merged under mapped_column(...) and from one-return helper functions.
legacy.py: 1,500 legacy queries, a quarter of them held by a local name.
statements.py: 3,000 select, delete, update and legacy statements, two thirds
of them held by local names, extended through them and run later.
Fixed seeds: the same files on every run.
"""

import random
import sys
from pathlib import Path

COLUMNS = {"User": ["id", "name"], "Item": ["id", "owner_id", "title"], "Note": ["id", "item_id"], "Tag": ["id", "label"]}
TYPES = ["String(5)", "String", "Integer", "BigInteger", "Text", "Numeric(8, 2)", "DateTime(timezone=True)", "Boolean"]


def columns(seed=7):
    r = random.Random(seed)

    def keywords():
        out = []
        if r.random() < .15:
            out.append(("primary_key", r.choice(["True", "False"])))
        if r.random() < .35:
            out.append(("nullable", r.choice(["True", "False"])))
        if r.random() < .3:
            out.append(("index", r.choice(["True", "False"])))
        if r.random() < .25:
            out.append(("unique", r.choice(["True", "False"])))
        if r.random() < .25:
            out.append((r.choice(["default", "insert_default"]), r.choice(["3", '"x"', "list", "lambda: 1", "None"])))
        if r.random() < .25:
            out.append(("server_default", r.choice(['"1"', 'text("2")', "func.now()", "None"])))
        return out

    def call(callee):
        args = []
        if r.random() < .2:
            args.append('"n%d"' % r.randrange(10**6))
        if r.random() < .5:
            args.append(r.choice(TYPES))
        if r.random() < .2:
            args.append('ForeignKey("tgt.%s"%s)' % (r.choice(["id", "big"]), r.choice(["", ', ondelete="CASCADE"'])))
        return "%s(%s)" % (callee, ", ".join(args + ["%s=%s" % k for k in keywords()]))

    out = ["import datetime", "from decimal import Decimal", "from typing import Annotated, Optional, Union",
           "from sqlalchemy import BigInteger, Boolean, Column, DateTime, ForeignKey, Integer, Numeric, String, Text, func, text",
           "from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column", "", "", "class Base(DeclarativeBase):", "    pass", "", "",
           "class Tgt(Base):", '    __tablename__ = "tgt"', "    id: Mapped[int] = mapped_column(primary_key=True)",
           "    big: Mapped[int] = mapped_column(BigInteger, unique=True)", "", ""]
    plain = ["int", "str", "bool", "Decimal", "datetime.datetime", "Optional[int]", "str | None", "Union[str, None]"]
    aliases = []
    for i in range(120):
        base, form = r.choice(plain), r.random()
        if form < .75:
            out.append("Al%d = Annotated[%s, %s]" % (i, base, call("mapped_column")))
        elif form < .85:
            out.append("Al%d = %s" % (i, base))
        elif form < .95 and aliases:
            out.append("Al%d = Optional[%s]" % (i, r.choice(aliases)))
        else:
            out.append("Al%d = Annotated[%s, 5]" % (i, base))
        aliases.append("Al%d" % i)
    helpers = []
    for i in range(60):
        params = r.sample(["nullable", "index", "unique", "length", "name", "server_default"], r.randrange(0, 4))
        params.sort(key=lambda p: p not in ("name", "length"))
        signature, args, default = [], [], False
        for p in params:
            value = {"nullable": "True", "index": "False", "unique": "False", "length": "9", "name": '"dn%d"' % i, "server_default": "None"}[p]
            default = default or r.random() < .6
            signature.append(p + ("=" + value if default else ""))
        if "name" in params:
            args.append("name")
        args.append("String(length)" if "length" in params else r.choice(TYPES))
        if r.random() < .2:
            args.append('ForeignKey("tgt.id")')
        for p in ("nullable", "index", "unique", "server_default"):
            if p in params:
                args.append("%s=%s" % (p, p))
            elif p != "server_default" and r.random() < .2:
                args.append("%s=%s" % (p, r.choice(["True", "False"])))
        out.append("\n\ndef hp%d(%s):\n    return %s(%s)" % (i, ", ".join(signature), r.choice(["Column", "mapped_column"]), ", ".join(args)))
        helpers.append((i, signature))
    for i in range(700):
        out += ["", "", "class M%d(Base):" % i, '    __tablename__ = "m%d"' % i, "    id0: Mapped[int] = mapped_column(primary_key=True)"]
        for j in range(3):
            if r.random() < .65:
                a, w = r.choice(aliases + plain), r.random()
                a = "Optional[%s]" % a if w < .2 else a + " | None" if w < .3 else a
                out.append("    c%d: Mapped[%s]%s" % (j, a, "" if r.random() < .4 else " = " + call("mapped_column")))
                continue
            k, signature = r.choice(helpers)
            args, named = [], False
            for s in signature:
                p, _, value = s.partition("=")
                if value and r.random() < .4:
                    named = True
                    continue
                value = {"nullable": r.choice(["True", "False"]), "index": r.choice(["True", "False"]), "unique": r.choice(["True", "False"]),
                         "length": str(r.randrange(1, 50)), "name": '"hn%d"' % r.randrange(10**6), "server_default": r.choice(["None", '"7"'])}[p]
                named = named or r.random() < .4
                args.append(p + "=" + value if named else value)
            out.append("    c%d = hp%d(%s)" % (j, k, ", ".join(args)))
    return "\n".join(out) + "\n"


JOINS = {("User", "Item"): "Item.owner_id == User.id", ("Item", "User"): "Item.owner_id == User.id",
         ("Item", "Note"): "Note.item_id == Item.id", ("Note", "Item"): "Note.item_id == Item.id"}
RELATIONS = {"User": [("items", "Item"), ("tags", "Tag")], "Item": [("owner", "User"), ("notes", "Note")], "Note": [("item", "Item")], "Tag": []}


class Statements:
    def __init__(self, seed):
        self.r = random.Random(seed)

    def column(self, m=None):
        m = m or self.r.choice(list(COLUMNS))
        return m + "." + self.r.choice(COLUMNS[m])

    def entity(self, m):
        p, c = self.r.random(), self.column(m)
        out = (m if p < .5 else c if p < .72 else "func.max(%s)" % c if p < .82 else "distinct(%s)" % c if p < .87
               else "cast(%s, String)" % c if p < .92 else "aliased(%s)" % m)
        if out not in COLUMNS and not out.startswith("aliased") and self.r.random() < .3:
            out += '.label("x%d")' % self.r.randrange(9)
        return out

    def relation(self, m, kind):
        """A condition on one of m's relationships."""
        if not RELATIONS[m]:
            return self.column(m) + " > 0"
        name, _ = self.r.choice(RELATIONS[m])
        one = (m, name) in (("Item", "owner"), ("Note", "item"))
        if one and kind < .6:
            return "%s.%s %s None" % (m, name, self.r.choice(["==", "!="]))
        return "%s.%s.%s()" % (m, name, "has" if one else "any")

    def condition(self, models, sub):
        r = self.r
        m = r.choice(models) if r.random() < .85 else r.choice(list(COLUMNS))
        p, c = r.random(), self.column(m)
        if p < .35:
            return "%s == 1" % c
        if p < .45:
            return "%s.in_([1, 2])" % c
        if p < .55:
            return "or_(%s == 1, %s.is_(None))" % (c, self.column(r.choice(models)))
        if p < .63:
            return "%s == %s" % (c, self.column(r.choice(models)))
        if p < .69:
            return "func.length(%s) > 0" % c
        if p < .75:
            return "~(%s == 1)" % c
        if p < .82:
            return "%s.in_(%s)" % (c, sub % self.column())
        if p < .87:
            return "and_(%s != 1, not_(%s == 4))" % (c, self.column(m))
        if p < .95:
            return self.relation(m, r.random())
        return "%s.between(0, 9)" % c

    def statement(self, i):
        """One function: a chain, cut at random into held names."""
        r = self.r
        legacy = r.random() < .5
        base = r.choice(["User", "Item", "Note", "Item", "User", "Tag"])
        write = r.random() < .15
        models, entities = [base], [base if write else self.entity(base)]
        if not write and r.random() < .12:
            other = r.choice(list(COLUMNS))
            entities.append(self.entity(other))
            models.append(other)
        simple = entities == [base]
        aliased = any("aliased" in e for e in entities)
        sub = "session.query(%s)" if legacy else "select(%s)"
        first = "session.query(%s)" % ", ".join(entities) if legacy else "select(%s)" % ", ".join(entities)
        if write and not legacy:
            first = r.choice(["delete(%s)" % base, "update(%s).values(id=1000)" % base])
        links = []
        for _ in range(r.randrange(0, 6)):
            p = r.random()
            if p < .3 or write:
                links.append(".%s(%s)" % (r.choice(["filter", "where"]) if legacy else "where", ", ".join(self.condition(models, sub) for _ in range(r.choice([1, 1, 2])))))
            elif p < .45:
                pairs = [k for k in JOINS if k[0] == models[-1] and k[1] not in models]
                if pairs and len(entities) == 1 and not aliased:
                    a, b = r.choice(pairs)
                    links.append(".%s(%s, %s)" % (r.choice(["join", "outerjoin"]), b, JOINS[(a, b)]))
                    models.append(b)
                    simple = False
            elif p < .57:
                pairs = [x for x in RELATIONS[models[-1]] if x[1] not in models]
                if pairs and len(entities) == 1 and not aliased:
                    name, b = r.choice(pairs)
                    links.append(".%s(%s.%s)" % (r.choice(["join", "outerjoin"]), models[-1], name))
                    models.append(b)
                    simple = False
            elif p < .64:
                c = self.column(r.choice(models))
                links.append(".order_by(%s)" % r.choice([c, "desc(%s)" % c, c + ".desc()"]))
            elif p < .68:
                links.append(".group_by(%s)" % self.column(r.choice(models)))
            elif p < .76:
                entities = [self.entity(r.choice(models)) if r.random() < .7 else "func.count()"]
                aliased = aliased or "aliased" in entities[0]
                links.append(".%s(%s)" % ("with_entities" if legacy else "with_only_columns", entities[0]))
                simple = False
            elif p < .80:
                links.append(".distinct()")
            elif p < .84:
                m = r.choice(list(COLUMNS))
                links.append(".add_columns(%s)" % self.column(m))
                models.append(m)
                simple = False
            elif p < .90 and simple:
                loaders = ["load_only(%s.id)" % base, "defer(%s.id)" % base]
                if RELATIONS[base]:
                    path = base + "." + RELATIONS[base][0][0]
                    loaders += ["joinedload(%s)" % path, "selectinload(%s)" % path, "lazyload(%s)" % path]
                links.append(".options(%s)" % r.choice(loaders))
            elif p < .95 and simple:
                links.append(".filter_by(%s)" % r.choice(["id=3"] + (["owner=None"] if base == "Item" else [])))
        if write:
            end = r.choice([".delete(synchronize_session=False)", '.update({"id": 1000}, synchronize_session=False)']) if legacy else ""
        else:
            end = r.choice([".all()", ".first()", ".count()", ".limit(2).all()", ".one_or_none()"]) if legacy else ""
        if not write and r.random() < .15:
            links.append(".limit(5)")
        # Cut the chain into names. A run of a statement counts as its end.
        name, code, text = "q", [], first
        for link in links:
            p = r.random()
            if p < .30:
                code.append("%s = %s" % (name, text))
                text = name
            elif p < .38:
                code.append("%s = %s" % (name, text))
                text, name = name, name + "x"
            elif p < .42:
                code.append("%s = %s" % (name, text))
                code.append("%s = keep(%s)" % (name, name))
                text = name
            text += link
        if r.random() < .5:
            code.append("%s = %s" % (name, text))
            text = name
            if legacy and not write and r.random() < .3:
                code.append("%s.count()" % name)
        code.append("return " + (text + end if legacy else ("session.execute(%s)" % text if write else r.choice(["session.execute(%s).all()", "session.scalars(%s).all()"]) % text)))
        return "def l_%d(session: Session):\n%s" % (i, "\n".join("    " + c for c in code))


HEAD = """from sqlalchemy import String, and_, cast, delete, desc, distinct, func, not_, or_, select, update
from sqlalchemy.orm import Session, aliased, defer, joinedload, lazyload, load_only, selectinload

from app.m import Item, Note, Tag, User


def keep(q):
    return q


"""


def legacy(seed=11):
    """Legacy queries written in one expression or cut once."""
    s = Statements(seed)
    out, i = [], 0
    while len(out) < 1500:
        text = s.statement(i)
        i += 1
        if "session.query(" in text.split("\n")[1] and text.count("\n") <= 2:
            out.append(text)
    return HEAD + "\n\n\n".join(out) + "\n"


def statements(seed=23):
    s = Statements(seed)
    return HEAD + "\n\n\n".join(s.statement(i) for i in range(3000)) + "\n"


def main():
    out = Path(sys.argv[1])
    for name, module, text in (("random_columns", "a.py", columns()), ("random_legacy", "g.py", legacy()), ("random_statements", "g.py", statements())):
        app = out / name / "app"
        app.mkdir(parents=True, exist_ok=True)
        (app / "__init__.py").write_text("")
        (app / module).write_text(text)


if __name__ == "__main__":
    main()
