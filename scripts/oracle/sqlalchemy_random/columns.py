"""Compares graphvein's column facts with SQLAlchemy's metadata.

Usage: columns.py ROOT EMITTED_GRAPH

ROOT holds a package app with the models in app/a.py. Every fact stated of a
column, and every table called complete, has to match the metadata; a fact
that is not known, and a column in the inferred tier, is not compared (a name
that rests on SA-V7 may be wrong by design). Exit status 1 on any mismatch.
"""

import importlib
import json
import sys
import warnings


def main():
    root, graph = sys.argv[1:3]
    warnings.simplefilter("ignore")
    sys.path.insert(0, root)
    import sqlalchemy as sa
    from sqlalchemy import orm
    from sqlalchemy.dialects import postgresql, sqlite

    dialects = {"postgresql": postgresql.dialect(), "sqlite": sqlite.dialect()}
    m = importlib.import_module("app.a")
    try:
        orm.configure_mappers()
    except Exception as e:
        print("configure_mappers: %s" % str(e)[:200])
    metadata = {}
    for v in list(vars(m).values()):
        md = v if isinstance(v, sa.MetaData) else getattr(v, "metadata", None)
        if isinstance(md, sa.MetaData):
            metadata[id(md)] = md
    real = {t.name: t for md in metadata.values() for t in md.tables.values()}
    columns, tables = {}, {}
    with open(graph) as f:
        for line in f:
            n = json.loads(line)
            if n.get("file") != "app/a.py":
                continue
            if n.get("kind") == "column":
                columns.setdefault(n["identity"].split(":", 1)[1].rsplit(".", 1)[0], []).append(n["attributes"])
            elif n.get("kind") == "table":
                tables[n["identity"].split(":", 1)[1]] = n["attributes"]
    facts, inferred, wrong = 0, 0, 0

    def compare(what, got, want):
        nonlocal facts, wrong
        facts += 1
        if got != want:
            wrong += 1
            print("WRONG %s: graphvein %r, SQLAlchemy %r" % (what, got, want))

    for identity, a in sorted(tables.items()):
        t = real.get(a["name"])
        if t is None:
            print("not in the metadata: %s" % identity)
            continue
        stated = columns.get(identity, [])
        if a["column_set"] == "complete":
            compare(t.name + " columns", sorted(c["name"] for c in stated), sorted(c.name for c in t.columns))
        if a["constraint_set"] == "complete":
            indexes = {(tuple(i["columns"]), i["unique"]) for i in a["indexes"]} | {((c["name"],), bool(c["unique"])) for c in stated if c["index"]}
            compare(t.name + " indexes", sorted(indexes), sorted((tuple(c.name for c in i.columns), bool(i.unique)) for i in t.indexes))
            uniques = {tuple(u["columns"]) for u in a["unique_constraints"]} | {(c["name"],) for c in stated if c["unique"] and not c["index"]}
            compare(t.name + " unique constraints", sorted(uniques), sorted({tuple(c.name for c in k.columns) for k in t.constraints if isinstance(k, sa.UniqueConstraint)}))
        if a.get("primary_key") is not None:
            compare(t.name + " primary key", sorted(a["primary_key"]), sorted(c.name for c in t.primary_key))
        for x in stated:
            if x.get("tier") == "inferred":
                inferred += 1
                continue
            if x.get("state") == "unknown":
                continue
            name = "%s.%s" % (t.name, x["name"])
            r = next((k for k in t.columns if k.name == x["name"]), None)
            compare(name, x["name"], r is not None and r.name)
            if r is None:
                continue
            for fact, want in (("nullable", r.nullable), ("primary_key", r.primary_key), ("index", bool(r.index)), ("unique", bool(r.unique))):
                if x.get(fact) is not None:
                    compare(name + " " + fact, x[fact], want)
            if x.get("default") is not None:
                got = x["default"] if isinstance(x["default"], str) else json.dumps(x["default"])
                kind = "absent" if r.default is None else "scalar" if r.default.is_scalar else "callable" if r.default.is_callable else "other"
                compare(name + " default", kind if kind in got else got, kind)
            for d, facts_of in (x.get("by_dialect") or {}).items():
                if facts_of.get("type"):
                    compare("%s type on %s" % (name, d), facts_of["type"].upper(), r.type.compile(dialect=dialects[d]).upper())
                if facts_of.get("server_default") is not None:
                    compare("%s server default on %s" % (name, d), facts_of["server_default"], r.server_default is not None and not isinstance(r.server_default, (sa.Identity, sa.Computed)))
            keys = x.get("foreign_keys")
            if keys is not None:
                got = sorted((k["table"] + "." + k["column"], k.get("on_delete") or "") for k in keys)
                want = sorted((k.target_fullname, k.ondelete or "") for k in r.foreign_keys)
                if any(q["fact"] == "foreign_keys" for q in x["reasons"]):
                    # Another key may exist: the stated ones have to.
                    want = [k for k in want if k in got]
                compare(name + " foreign keys", got, want)
    print("sqlalchemy %s: %d tables, %d facts compared, %d inferred columns not compared, %d wrong" % (sa.__version__, len(tables), facts, inferred, wrong))
    return 1 if wrong else 0


if __name__ == "__main__":
    sys.exit(main())
