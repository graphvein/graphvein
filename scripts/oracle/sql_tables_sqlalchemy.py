"""The SQLAlchemy fixture oracle of T018h (rows CT-P1, CT-P2; ADR 0060).

Run it in a scratch virtual environment with the pinned libraries
(SQLModel 0.0.39, SQLAlchemy 2.0.51, Pydantic 2.13.4), never inside the
repository, with -I -B so nothing is written next to the sources:

    python -I -B sql_tables_sqlalchemy.py --root ROOT --requests FILE \
        --ddl FILE --out FILE

--requests is the JSON TestSQLAlchemyOracle (phase requests) wrote: one
entry per claimed CT-P1/CT-P2 site with its module, the statement's source
text and the claimed (reads, writes) table names. For each site the script
imports the module (fastapi and alembic are stubbed: the fixture only
imports Depends and op), evaluates the statement text in the module's
namespace, compiles it with the Postgres dialect and reads its tables:

  - a Select: every Table under its final FROM list (joins and aliases
    unwrapped), and every table the statement compiled with the Postgres
    dialect names after FROM or JOIN (an ORM select joins the tables of
    joined eager relationships and polymorphic_load="inline" subclasses
    only when compiled; T101 review F11), read;
  - an Insert, Update or Delete: its target table, written (the select of
    insert().from_select() is a site of its own).

--ddl receives CREATE TABLE statements for SQLModel.metadata compiled with
the Postgres dialect (the schema the SQL oracle applies for CT-P5).
A site with a partial unknown record agrees when its claims are a subset
of the statement's tables and, when the records name candidates, the
statement's other tables are among them. Tables an ORM select reads in a
second statement (selectin loads) are not seen by compiling. --out receives the per-site comparison. The exit status is 1 when any site
disagrees. The script is never run by CI.
"""

import argparse
import importlib
import json
import re
import sys
import types


def stub_modules():
    fastapi = types.ModuleType("fastapi")
    fastapi.Depends = lambda dependency=None: dependency
    sys.modules.setdefault("fastapi", fastapi)
    alembic = types.ModuleType("alembic")
    alembic.op = types.SimpleNamespace()
    sys.modules.setdefault("alembic", alembic)


def base_tables(from_clause):
    from sqlalchemy import Table
    from sqlalchemy.sql import util as sql_util

    out = set()
    for t in sql_util.find_tables(from_clause, include_joins=True, include_aliases=True):
        while not isinstance(t, Table) and hasattr(t, "element"):
            t = t.element
        if isinstance(t, Table):
            out.add(t.name if t.schema is None else t.schema + "." + t.name)
    return out


FROM_OR_JOIN = re.compile(r'\b(?:FROM|JOIN)\s+((?:"[^"]+"|[A-Za-z_][A-Za-z0-9_$]*)(?:\.(?:"[^"]+"|[A-Za-z_][A-Za-z0-9_$]*))?)')


def compiled_tables(stmt, known):
    """The known tables the compiled SQL names after FROM or JOIN."""
    from sqlalchemy.dialects import postgresql

    sql = str(stmt.compile(dialect=postgresql.dialect()))
    out = set()
    for m in FROM_OR_JOIN.finditer(sql):
        name = m.group(1).replace('"', "")
        if name in known:
            out.add(name)
    return out


def statement_tables(stmt, known):
    from sqlalchemy.sql.dml import Delete, Insert, Update
    from sqlalchemy.sql.selectable import Select

    if isinstance(stmt, (Insert, Update, Delete)):
        t = stmt.table
        return set(), {t.name if t.schema is None else t.schema + "." + t.name}
    if isinstance(stmt, Select):
        reads = set()
        for f in stmt.get_final_froms():
            reads |= base_tables(f)
        return reads | compiled_tables(stmt, known), set()
    raise TypeError("not a statement: %s" % type(stmt).__name__)


def known_tables(modules):
    """Every table name of the MetaData objects the fixture modules reach."""
    import sqlalchemy as sa

    names = set()
    seen = []
    for mod in modules:
        for value in list(vars(mod).values()):
            md = getattr(value, "metadata", None) if not isinstance(value, sa.MetaData) else value
            if isinstance(md, sa.MetaData) and all(md is not m for m in seen):
                seen.append(md)
    for md in seen:
        for t in md.tables.values():
            names.add(t.name if t.schema is None else t.schema + "." + t.name)
    return names


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", required=True)
    parser.add_argument("--requests", required=True)
    parser.add_argument("--ddl", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()
    sys.path.insert(0, args.root)
    stub_modules()
    from sqlalchemy.dialects import postgresql
    from sqlalchemy.schema import CreateTable
    from sqlmodel import SQLModel

    with open(args.requests) as f:
        requests = json.load(f)
    results = []
    disagreements = 0
    from sqlalchemy.orm import configure_mappers

    modules = [importlib.import_module(m) for m in sorted({r["module"] for r in requests})]
    configure_mappers()
    known = known_tables(modules)
    for r in requests:
        entry = {"key": r["key"], "row": r["row"], "text": r["text"]}
        try:
            module = importlib.import_module(r["module"])
            stmt = eval(r["text"], dict(vars(module)))
            # A .scalar_subquery() wraps its select.
            stmt = getattr(stmt, "element", stmt)
            str(stmt.compile(dialect=postgresql.dialect()))
            reads, writes = statement_tables(stmt, known)
            entry["reads"], entry["writes"] = sorted(reads), sorted(writes)
            if r.get("partial"):
                # A partial site claims a lower bound: every claim must be
                # one of the statement's tables, and the statement's other
                # tables must be among the candidates the records name.
                entry["agree"] = set(r["reads"]) <= reads and set(r["writes"]) <= writes
                if r.get("candidates") is not None:
                    other = (reads | writes) - set(r["reads"]) - set(r["writes"])
                    entry["agree"] = entry["agree"] and other <= set(r["candidates"])
            else:
                entry["agree"] = entry["reads"] == sorted(r["reads"]) and entry["writes"] == sorted(r["writes"])
        except Exception as e:  # a site the oracle cannot evaluate disagrees
            entry["error"] = "%s: %s" % (type(e).__name__, e)
            entry["agree"] = False
        if not entry["agree"]:
            disagreements += 1
            print("DISAGREEMENT %s %s: claimed %s/%s, sqlalchemy %s" % (r["key"], r["text"], r["reads"], r["writes"], entry.get("error") or (entry["reads"], entry["writes"])))
        results.append(entry)
    with open(args.ddl, "w") as f:
        for t in SQLModel.metadata.sorted_tables:
            f.write(str(CreateTable(t).compile(dialect=postgresql.dialect())).strip() + ";\n")
    with open(args.out, "w") as f:
        json.dump({"sites": len(results), "disagreements": disagreements, "results": results}, f, indent=2)
        f.write("\n")
    print("oracle: %d sites compared, %d disagreements" % (len(results), disagreements))
    return 1 if disagreements else 0


if __name__ == "__main__":
    sys.exit(main())
