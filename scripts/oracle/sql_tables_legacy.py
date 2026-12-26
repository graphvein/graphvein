"""The legacy query oracle (row CT-P6, docs/extract/table-access.md).

Run it in a scratch virtual environment with the pinned SQLAlchemy and
Flask-SQLAlchemy, never inside the repository, with -I -B:

    python -I -B sql_tables_legacy.py --root ROOT --requests FILE --out FILE

--requests is the JSON TestLegacyQueryClaims wrote: per function of the
fixture's app/legacy.py and app/statements.py (and classmethod of app/library.py) the tables the
row claims to read and write, and the candidates of a partial site. Each
function runs against in-memory sqlite databases with one row per table; the
SQL it sends (a returned Query is run too) gives the tables it reads (after
FROM and JOIN) and writes (the target of INSERT, UPDATE and DELETE).

A complete claim must equal the SQL's tables; a partial one must be among
them, with the other tables among its candidates when it names them. A
function without a claim is listed as not claimed. The exit status is 1 when
any claim disagrees.
"""

import argparse
import importlib
import inspect
import json
import re
import sys

NAME = r'"?([A-Za-z_][A-Za-z0-9_]*)"?'
SOURCE = re.compile(r"(?:\bFROM|\bJOIN|,)\s+\(*" + NAME + r"(?!\s*[.(])", re.I)
TARGET = re.compile(r"^\s*(?:INSERT INTO|UPDATE|DELETE FROM)\s+" + NAME)


def tables_of(sql, known):
    writes = set(TARGET.findall(sql)) & known
    body = re.sub(r"^\s*DELETE FROM", "DELETE", sql)
    return set(SOURCE.findall(body)) & known, writes


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", required=True)
    parser.add_argument("--requests", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()
    sys.path.insert(0, args.root)

    import flask
    import sqlalchemy as sa
    from sqlalchemy.orm import Query, Session
    from sqlalchemy.pool import StaticPool

    legacy = importlib.import_module("app.legacy")
    library = importlib.import_module("app.library")
    models = importlib.import_module("app.models")
    loads = importlib.import_module("app.loads")
    statements = importlib.import_module("app.statements")
    app = flask.Flask("oracle")
    app.config["SQLALCHEMY_DATABASE_URI"] = "sqlite://"
    library.lib.init_app(app)
    engine = sa.create_engine("sqlite://", poolclass=StaticPool, connect_args={"check_same_thread": False})
    models.Base.metadata.create_all(engine)
    legacy.Factory.configure(bind=engine)
    legacy.module_session.bind = engine
    loads.Plain.metadata.create_all(engine)
    loads.Modern.metadata.create_all(engine)
    loads.plain_session.configure(bind=engine)
    known = set(loads.Plain.metadata.tables) | set(loads.Modern.metadata.tables) | set(models.Base.metadata.tables) | set(library.lib.metadata.tables)
    sent = []

    def values(name, session, model):
        return {"session": session, "db_session": session, "shop": model, "sid": 1, "name": "x",
                "extra": models.User.id == models.Item.owner_id}[name]

    with open(args.requests) as f:
        requests = {r["function"]: r for r in json.load(f)}
    cases = {n: fn for m in (legacy, statements) for n, fn in vars(m).items() if inspect.isfunction(fn) and fn.__module__ == m.__name__}
    # These take a query or a client, not a session.
    for n in ("not_a_session", "with_pens"):
        del cases[n]
    for cls in (library.Shop, library.Animal):
        for n, member in vars(cls).items():
            if isinstance(member, classmethod):
                cases[cls.__name__ + "." + n] = getattr(cls, n)
    results, disagreements = [], 0
    with app.app_context():
        library.lib.create_all()
        for md, eng in ((library.lib.metadata, library.lib.engine), (models.Base.metadata, engine), (loads.Plain.metadata, engine), (loads.Modern.metadata, engine)):
            with eng.begin() as c:
                for t in md.sorted_tables:
                    c.execute(t.insert().values({col.name: (1 if isinstance(col.type, sa.Integer) else "x") for col in t.columns}))
        shop = library.lib.session.get(library.Shop, 1)
        shop.id, shop.name
        library.lib.session.expunge(shop)
        sa.event.listen(sa.Engine, "before_cursor_execute", lambda conn, cur, sql, p, ctx, many: sent.append(sql))
        for name, fn in sorted(cases.items()):
            entry = {"function": name, "errors": []}
            del sent[:]
            params = list(inspect.signature(fn).parameters)
            for flag in ((True, False) if "flag" in params else (None,)):
                with Session(engine) as session:
                    try:
                        out = fn(*[flag if p == "flag" else values(p, session, shop) for p in params])
                        if isinstance(out, Query):
                            out.all()
                    except (sa.exc.NoResultFound, sa.exc.MultipleResultsFound) as e:
                        entry["errors"].append(type(e).__name__)
                    except Exception as e:
                        # get_or_404 aborts after its SQL ran.
                        entry["errors"].append("%s: %s" % (type(e).__name__, str(e)[:120]))
                library.lib.session.rollback()
                loads.plain_session.rollback()
            reads, writes = set(), set()
            for sql in sent:
                r, w = tables_of(sql, known)
                reads, writes = reads | r, writes | w
            entry.update(sql=list(sent), reads=sorted(reads), writes=sorted(writes))
            claim = requests.get(name)
            if claim is None:
                entry["agree"] = None
            else:
                cr, cw = {x.split(":")[0] for x in claim["reads"]}, {x.split(":")[0] for x in claim["writes"]}
                if claim["partial"]:
                    entry["agree"] = cr <= reads and cw <= writes
                    if claim["candidates"] is not None:
                        entry["agree"] = entry["agree"] and (reads | writes) - cr - cw <= set(claim["candidates"])
                else:
                    entry["agree"] = cr == reads and cw == writes and bool(sent)
                if not entry["agree"]:
                    disagreements += 1
                    print("DISAGREEMENT %s: claimed %s/%s, sent %s/%s %s" % (name, sorted(cr), sorted(cw), sorted(reads), sorted(writes), entry["errors"]))
            results.append(entry)
    missing = sorted(set(requests) - {r["function"] for r in results})
    disagreements += len(missing)
    if missing:
        print("DISAGREEMENT claimed functions that did not run: %s" % missing)
    with open(args.out, "w") as f:
        json.dump({"sqlalchemy": sa.__version__, "disagreements": disagreements, "results": results}, f, indent=1)
        f.write("\n")
    print("oracle: SQLAlchemy %s, %d functions, %d claimed, %d disagreements, not claimed: %s" % (
        sa.__version__, len(results), len(requests), disagreements, [r["function"] for r in results if r["agree"] is None]))
    return 1 if disagreements else 0


if __name__ == "__main__":
    sys.exit(main())
