"""Compares the tables of the SQL SQLAlchemy sends with graphvein's links.

Usage: tables.py ROOT MODULE EMITTED_GRAPH

ROOT holds a package app with the models in app/m.py. Every function of
MODULE named s_, l_ or x_ something runs on in-memory SQLite. A link to a
table that is not in the SQL is WRONG; a table that is in the SQL, has no link
and whose function has no "not known" record is INCOMPLETE. Exit status 1 on
either. A function named in EXCEPT is only shown, with the reason.
"""

import collections
import importlib
import inspect
import json
import re
import sys

EXCEPT = {
    "l_lazy": "reading i.owner runs a second statement when the attribute is read",
    "x_dynamic": "u.items is a query of a relationship, not of a class",
    "x_dynamic2": "u.items is a query of a relationship, not of a class",
    "l_held_if": "the claims name what either branch reads",
}

NAME = r'"?([A-Za-z_][A-Za-z0-9_]*)"?'
SOURCE = re.compile(r"(?:\bFROM|\bJOIN|,)\s+\(*" + NAME + r"(?!\s*[.(])", re.I)
TARGET = re.compile(r"^\s*(?:INSERT INTO|UPDATE|DELETE FROM)\s+" + NAME)


def tables_of(sql, known):
    writes = set(TARGET.findall(sql)) & known
    body = re.sub(r"^\s*DELETE FROM", "DELETE", sql)
    return set(SOURCE.findall(body)) & known, writes


def claims_of(path, file):
    with open(path) as f:
        nodes = [json.loads(line) for line in f]
    names = {n["identity"]: n["attributes"].get("name") or n["name"] for n in nodes if n.get("kind") == "table"}
    out = {}
    for n in nodes:
        a = n.get("attributes") or {}
        if n.get("file") != file or "table_access" not in a and "table_access_unknown" not in a:
            continue
        reads, writes, unknown = out.setdefault(n["qualified_name"].split(".")[-1], (set(), set(), []))
        for x in a.get("table_access", []):
            (reads if x["kind"] == "reads_table" else writes).add(names.get(x["target"], x["target"]))
        unknown += [x["reason"] for x in a.get("table_access_unknown", [])]
    return out


def main():
    root, module, graph = sys.argv[1:4]
    sys.path.insert(0, root)
    import sqlalchemy as sa
    from sqlalchemy.orm import Session
    from sqlalchemy.pool import StaticPool

    models = importlib.import_module("app.m")
    db = getattr(models, "db", None)
    if db is not None:
        import flask

        app = flask.Flask("oracle")
        app.config["SQLALCHEMY_DATABASE_URI"] = "sqlite://"
        db.init_app(app)
        app.app_context().push()
        engine = db.engine
        models.engine_session.configure(bind=engine)
        catalogs = [db.metadata, models.Plain.metadata]
    else:
        engine = sa.create_engine("sqlite://", poolclass=StaticPool, connect_args={"check_same_thread": False})
        catalogs = [models.Base.metadata]
    known = set()
    for md in catalogs:
        md.create_all(engine)
        known |= set(md.tables)
        with engine.begin() as c:
            for t in md.sorted_tables:
                c.execute(t.insert().values({x.name: 1 if isinstance(x.type, sa.Integer) else "d" if x.name == "kind" else "x" for x in t.columns}))
    m = importlib.import_module(module)
    claims = claims_of(graph, module.replace(".", "/") + ".py")
    sent = []
    sa.event.listen(engine, "before_cursor_execute", lambda conn, cur, sql, p, ctx, many: sent.append(sql))
    count, failed = collections.Counter(), False
    for name, fn in list(vars(m).items()):
        if not inspect.isfunction(fn) or fn.__module__ != m.__name__ or not re.match("[slx]_", name):
            continue
        del sent[:]
        error = ""
        with Session(engine) as session:
            try:
                fn(session)
            except Exception as e:
                error = type(e).__name__
        if db is not None:
            db.session.rollback()
        reads, writes = set(), set()
        for sql in sent:
            r, w = tables_of(sql, known)
            reads |= r
            writes |= w
        if name not in claims:
            state = "not claimed"
        elif not sent:
            state = "not run (%s)" % (error or "no SQL")
        else:
            got_reads, got_writes, unknown = claims[name]
            extra, missing = (got_reads - reads) | (got_writes - writes), (reads - got_reads) | (writes - got_writes)
            state = "WRONG" if extra else "complete" if not missing and not unknown else "partial" if unknown else "INCOMPLETE"
        if state in ("WRONG", "INCOMPLETE"):
            if name in EXCEPT:
                state = "expected: " + EXCEPT[name]
            else:
                failed = True
            print("%s %s: SQL reads %s writes %s, links read %s write %s, not known %s %s" % (state, name, sorted(reads), sorted(writes), *map(sorted, claims[name]), error))
        count[state.split(":")[0]] += 1
    print("sqlalchemy %s %s: %s" % (sa.__version__, module, ", ".join("%d %s" % (n, s) for s, n in sorted(count.items()))))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
