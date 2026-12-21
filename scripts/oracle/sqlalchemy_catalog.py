"""The SQLAlchemy model fixture oracle of T101 (ADR 0110).

Run it in a scratch virtual environment with the pinned libraries
(SQLAlchemy 2.0.59 or 2.1.10, Flask-SQLAlchemy 3.1.1 with Flask 3.1.3,
psycopg 3.3.9), never inside the repository, with -I -B so nothing is
written next to the sources:

    python -I -B sqlalchemy_catalog.py --root FIXTURE --sqlite DIR \
        [--postgres URL] [--expect FILE] MODULE [MODULE...] > dump.json

Each module is imported in its own interpreter (fixture modules share table
names). Every MetaData the module binds at top level (a MetaData instance, a
declarative base's metadata, a Flask-SQLAlchemy instance's metadata) is
created with metadata.create_all() on a fresh SQLite file and, with
--postgres, on a fresh Postgres database (created and dropped by the
script), then read back with sqlalchemy.inspect: columns (compiled type,
nullability, server default), primary key, foreign keys with ON DELETE,
indexes, unique constraints and Postgres enum types. The metadata view
(Column.nullable, type class) is dumped beside the catalog: metadata-only
disagreements with a catalog (F1) are recorded, never compared.

--expect names the claims the contract rows predict for the fixture
(oracle.expect.json); each predicted fact is compared with the catalog of
each dialect it names, and any difference is a disagreement: the exit
status is 1. A module's "_dialects" list limits the comparison to those
dialects (a module whose types have no rendering on the others, where
create_all fails). Fixtures only: the script never imports corpus code. Never
run by CI.
"""

import argparse
import importlib
import json
import os
import re
import subprocess
import sys


def dump_module(root, module, sqlite_dir, pg_url):
    sys.path.insert(0, root)
    out = {"module": module}
    try:
        mod = importlib.import_module(module)
    except Exception as e:  # the import failure is the fact under test
        out["import_error"] = type(e).__name__ + ": " + str(e).splitlines()[0]
        return out
    import sqlalchemy as sa
    from sqlalchemy.orm import DeclarativeBase

    metas = []
    for value in list(vars(mod).values()):
        md = None
        if isinstance(value, sa.MetaData):
            md = value
        elif isinstance(value, type) and issubclass(value, DeclarativeBase) and value is not DeclarativeBase:
            md = value.metadata
        elif type(value).__name__ == "SQLAlchemy" and type(value).__module__.startswith("flask_sqlalchemy"):
            md = value.metadata
        if md is not None and all(md is not m for m in metas):
            metas.append(md)
    out["metadata"] = {}
    for md in metas:
        for t in md.sorted_tables:
            out["metadata"][t.name] = {
                c.name: {
                    "type": type(c.type).__name__,
                    "nullable": bool(c.nullable),
                    "primary_key": bool(c.primary_key),
                    "foreign_keys": sorted(fk.target_fullname for fk in c.foreign_keys),
                }
                for c in t.columns
            }
    out["catalog"] = {}
    engines = [("sqlite", "sqlite:///" + os.path.join(sqlite_dir, module + ".db"))]
    if pg_url:
        engines.append(("postgresql", pg_url))
    for dialect, url in engines:
        engine = sa.create_engine(url)
        try:
            for md in metas:
                md.create_all(engine)
            out["catalog"][dialect] = read_catalog(sa, engine, dialect)
        except Exception as e:
            # Object addresses are dropped so the dump is reproducible.
            first = re.sub(r" object at 0x[0-9a-f]+", "", str(e).splitlines()[0])
            out["catalog"][dialect] = {"create_error": type(e).__name__ + ": " + first}
        finally:
            for md in reversed(metas):
                try:
                    md.drop_all(engine)
                except Exception:
                    pass
            engine.dispose()
    return out


def partial_indexes(sa, engine, dialect, table):
    """Names of the table's partial indexes (a WHERE predicate), read from
    the database's own catalog: such an index holds only for the rows the
    predicate selects, so no plain index or unique fact may match it."""
    with engine.connect() as c:
        if dialect == "postgresql":
            rows = c.execute(sa.text(
                "SELECT ic.relname FROM pg_index i JOIN pg_class ic ON ic.oid = i.indexrelid "
                "JOIN pg_class tc ON tc.oid = i.indrelid WHERE tc.relname = :t AND i.indpred IS NOT NULL"), {"t": table})
            return {r[0] for r in rows}
        rows = c.exec_driver_sql("PRAGMA index_list(%s)" % engine.dialect.identifier_preparer.quote(table))
        return {r[1] for r in rows if r[4]}


def read_catalog(sa, engine, dialect):
    insp = sa.inspect(engine)
    tables = {}
    for name in sorted(insp.get_table_names()):
        cols = {}
        for c in insp.get_columns(name):
            cols[c["name"]] = {
                "type": str(c["type"].compile(dialect=engine.dialect)),
                "nullable": bool(c["nullable"]),
                "default": c.get("default"),
            }
        pk = insp.get_pk_constraint(name)
        fks = []
        for fk in insp.get_foreign_keys(name):
            fks.append({
                "columns": fk["constrained_columns"],
                "table": fk["referred_table"],
                "referred": fk["referred_columns"],
                "ondelete": (fk.get("options") or {}).get("ondelete"),
            })
        partial = partial_indexes(sa, engine, dialect, name)
        idx = [{"name": i["name"], "columns": i["column_names"], "unique": bool(i["unique"]), "partial": i["name"] in partial}
               for i in insp.get_indexes(name)]
        uq = [{"name": u["name"], "columns": u["column_names"]} for u in insp.get_unique_constraints(name)]
        tables[name] = {
            "columns": cols,
            "primary_key": sorted(pk.get("constrained_columns") or []),
            "foreign_keys": sorted(fks, key=lambda f: (f["columns"], f["table"])),
            "indexes": sorted(idx, key=lambda i: i["name"] or ""),
            "unique_constraints": sorted(uq, key=lambda u: u["name"] or ""),
        }
    out = {"tables": tables}
    if dialect == "postgresql":
        out["enums"] = sorted(({"name": e["name"], "labels": e["labels"]} for e in insp.get_enums()), key=lambda e: e["name"])
    return out


def compare(expect, dumps):
    """Compares predicted facts with each named dialect's catalog."""
    problems = []
    for module, tables in expect.items():
        if module.startswith("_"):
            continue
        d = dumps.get(module)
        if d is None or "import_error" in d:
            problems.append(f"{module}: no catalog ({d and d.get('import_error')})")
            continue
        only = tables.get("_dialects")
        for table, spec in tables.items():
            if table.startswith("_"):
                continue
            for dialect, cat in d["catalog"].items():
                if only and dialect not in only:
                    continue
                if "create_error" in cat:
                    problems.append(f"{module}: {dialect}: {cat['create_error']}")
                    continue
                t = cat["tables"].get(table)
                if t is None:
                    problems.append(f"{module}: {dialect}: table {table} missing")
                    continue
                if "columns" in spec and sorted(spec["columns"]) != sorted(t["columns"]):
                    problems.append(f"{module}: {dialect}: {table} columns {sorted(t['columns'])} != {sorted(spec['columns'])}")
                for col, facts in spec.get("columns", {}).items():
                    got = t["columns"].get(col)
                    if got is None:
                        continue
                    for key in ("type", "nullable"):
                        want = facts.get(key)
                        if isinstance(want, dict):
                            want = want.get(dialect, "unclaimed")
                        if want in (None, "unclaimed"):
                            continue
                        if str(got[key]).upper() != str(want).upper():
                            problems.append(f"{module}: {dialect}: {table}.{col} {key} {got[key]!r} != {want!r}")
                if "primary_key" in spec and sorted(spec["primary_key"]) != t["primary_key"]:
                    problems.append(f"{module}: {dialect}: {table} primary key {t['primary_key']} != {spec['primary_key']}")
                for fk in spec.get("foreign_keys", []):
                    match = [f for f in t["foreign_keys"] if f["columns"] == fk["columns"] and f["table"] == fk["table"] and f["referred"] == fk["referred"]]
                    if not match:
                        problems.append(f"{module}: {dialect}: {table} foreign key {fk} missing")
                    elif "ondelete" in fk and (match[0]["ondelete"] or None) != fk["ondelete"]:
                        problems.append(f"{module}: {dialect}: {table} foreign key {fk['columns']} ondelete {match[0]['ondelete']!r} != {fk['ondelete']!r}")
                for ix in spec.get("indexes", []):
                    have = {(i["name"], tuple(i["columns"]), i["unique"]) for i in t["indexes"] if not i["partial"]}
                    if (ix["name"], tuple(ix["columns"]), ix["unique"]) not in have:
                        problems.append(f"{module}: {dialect}: {table} index {ix} missing")
                for uq in spec.get("unique", []):
                    cols = [tuple(u["columns"]) for u in t["unique_constraints"]] + [tuple(i["columns"]) for i in t["indexes"] if i["unique"] and not i["partial"]]
                    if tuple(uq) not in cols:
                        problems.append(f"{module}: {dialect}: {table} unique {uq} missing")
        for enum in tables.get("_enums", []):
            pg = d["catalog"].get("postgresql")
            if pg and enum not in pg.get("enums", []):
                problems.append(f"{module}: postgresql: enum {enum} missing")
    return problems


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", required=True)
    ap.add_argument("--sqlite", required=True)
    ap.add_argument("--postgres")
    ap.add_argument("--expect")
    ap.add_argument("--one", action="store_true", help=argparse.SUPPRESS)
    ap.add_argument("modules", nargs="+")
    a = ap.parse_args()
    if a.one:
        json.dump(dump_module(os.path.abspath(a.root), a.modules[0], a.sqlite, a.postgres), sys.stdout)
        return 0
    dumps = {}
    for m in a.modules:
        cmd = [sys.executable, "-I", "-B", os.path.abspath(__file__), "--one", "--root", a.root, "--sqlite", a.sqlite]
        if a.postgres:
            cmd += ["--postgres", a.postgres]
        r = subprocess.run(cmd + [m], capture_output=True, text=True, cwd=a.sqlite)
        if r.returncode != 0:
            dumps[m] = {"module": m, "harness_error": r.stderr.strip().splitlines()[-1:]}
            continue
        dumps[m] = json.loads(r.stdout)
    import sqlalchemy
    result = {"sqlalchemy": sqlalchemy.__version__, "modules": dumps}
    status = 0
    if a.expect:
        with open(a.expect) as f:
            expect = json.load(f)
        major = ".".join(sqlalchemy.__version__.split(".")[:2])
        problems = compare(merge(expect, major), dumps)
        result["disagreements"] = problems
        status = 1 if problems else 0
    json.dump(result, sys.stdout, indent=1, sort_keys=True)
    sys.stdout.write("\n")
    return status


def merge(expect, major):
    """The predicted facts for one SQLAlchemy major: the shared ("all")
    predictions with the per-major cells (keys "2.0", "2.1") applied."""
    out = json.loads(json.dumps(expect["all"]))
    for module, tables in expect.get(major, {}).items():
        for table, spec in tables.items():
            dst = out.setdefault(module, {}).setdefault(table, {})
            for col, facts in spec.get("columns", {}).items():
                dst.setdefault("columns", {}).setdefault(col, {}).update(facts)
    return out


if __name__ == "__main__":
    sys.exit(main())
