"""The oracle of objects that were read (rows CT-P7 and CT-P8,
docs/extract/table-access.md).

Run it in a scratch virtual environment with the pinned SQLModel, SQLAlchemy
and Flask-SQLAlchemy, never inside the repository, with -I -B:

    python -I -B sql_tables_loaded.py --root DIR --fixture NAME --requests FILE --out FILE

--requests is the JSON TestLoadedObjectClaims wrote: per function of the
fixture's app/loaded.py the tables the rows say it writes. Each function runs
on a fresh in-memory sqlite database with one row per table, with every value
of its bool parameters; the INSERT, UPDATE and DELETE statements the session
sends give the tables it writes and how.

Every claimed table and operation must be sent in some run (update: UPDATE,
delete: DELETE, add and merge: INSERT or UPDATE), and every table sent must be
claimed or be a candidate of a partial claim. A function without a claim is
listed with what it sent. The exit status is 1 when any claim disagrees.
"""

import argparse
import importlib
import inspect
import itertools
import json
import re
import sys

TARGET = re.compile(r'^\s*(INSERT INTO|UPDATE|DELETE FROM)\s+"?([A-Za-z_][A-Za-z0-9_]*)"?')
SENT = {"INSERT INTO": "insert", "UPDATE": "update", "DELETE FROM": "delete"}
MEANS = {"update": {"update"}, "delete": {"delete"}, "add": {"insert", "update"}, "merge": {"insert", "update"}}


def fill(connection, metadata, sa):
    for table in metadata.sorted_tables:
        row = {}
        for column in table.columns:
            if isinstance(column.type, sa.Integer):
                row[column.name] = 1
            elif isinstance(column.type, sa.DateTime):
                row[column.name] = None
            else:
                row[column.name] = "x"
        if table.name == "manager":
            row["id"] = 2
        if table.name == "employee":
            row["kind"] = "employee"
            connection.execute(table.insert().values(id=2, kind="manager"))
        connection.execute(table.insert().values(row))


def main():
    parser = argparse.ArgumentParser()
    for name in ("--root", "--fixture", "--requests", "--out"):
        parser.add_argument(name, required=True)
    args = parser.parse_args()
    sys.path.insert(0, args.root)

    import sqlalchemy as sa
    from sqlalchemy.pool import StaticPool

    loaded = importlib.import_module("app.loaded")
    models = importlib.import_module("app.models")
    flask_db = None
    if args.fixture == "table-access-sqlmodel":
        import sqlmodel
        from sqlmodel import Session

        library = "SQLModel " + sqlmodel.__version__
        metadata = sqlmodel.SQLModel.metadata
    else:
        import flask
        from sqlalchemy.orm import Session

        library = "SQLAlchemy only"
        metadata = models.Base.metadata
        flask_db = importlib.import_module("app.library").lib
        app = flask.Flask("oracle")
        app.config["SQLALCHEMY_DATABASE_URI"] = "sqlite://"
        flask_db.init_app(app)
        app.app_context().push()

    with open(args.requests) as f:
        requests = {r["function"]: r for r in json.load(f) if r["fixture"] == args.fixture}
    cases = {n: fn for n, fn in vars(loaded).items() if inspect.isfunction(fn) and fn.__module__ == loaded.__name__ and "session" in inspect.signature(fn).parameters}
    for cls in [c for c in vars(loaded).values() if inspect.isclass(c) and c.__module__ == loaded.__name__]:
        for n, member in vars(cls).items():
            if inspect.isfunction(member):
                cases[cls.__name__ + "." + n] = getattr(cls(), n)
    results, disagreements, claimed = [], 0, 0
    for name, fn in sorted(cases.items()):
        params = list(inspect.signature(fn).parameters)
        sent, errors = {}, []
        for flags in itertools.product((True, False), repeat=params.count("flag")):
            engine = sa.create_engine("sqlite://", poolclass=StaticPool, connect_args={"check_same_thread": False})
            metadata.create_all(engine)
            with engine.begin() as c:
                fill(c, metadata, sa)
            engines = [engine]
            if flask_db is not None:
                flask_db.drop_all()
                flask_db.create_all()
                with flask_db.engine.begin() as c:
                    fill(c, flask_db.metadata, sa)
                engines.append(flask_db.engine)

            def note(conn, cursor, sql, parameters, context, many):
                m = TARGET.match(sql)
                if m:
                    sent.setdefault(m.group(2), set()).add(SENT[m.group(1)])

            for e in engines:
                sa.event.listen(e, "before_cursor_execute", note)
            with Session(engine) as session, Session(engine) as other:
                values = {"session": session, "other": other, "item_id": 1, "flag": flags[0] if flags else None}
                if "item" in params:
                    values["item"] = models.Item(title="new")
                if "data" in params:
                    values["data"] = models.ItemCreate(title="other")
                try:
                    fn(**{p: values[p] for p in params})
                except Exception as e:
                    errors.append("%s: %s" % (type(e).__name__, str(e)[:120]))
            for e in engines:
                sa.event.remove(e, "before_cursor_execute", note)
            if flask_db is not None:
                flask_db.session.remove()
        entry = {"function": name, "sent": {t: sorted(ops) for t, ops in sorted(sent.items())}, "errors": errors, "agree": None}
        claim = requests.get(name)
        if claim is None:
            disagreements += 1
            print("DISAGREEMENT %s: no request" % name)
        elif claim["writes"]:
            claimed += 1
            tables = {w.split(":")[0]: w.split(":")[1].split("+") for w in claim["writes"]}
            ok = all(any(MEANS[op] & sent.get(t, set()) for _ in (0,)) for t, ops in tables.items() for op in ops)
            rest = set(sent) - set(tables)
            entry["agree"] = ok and rest <= (set(claim["candidates"]) if claim["partial"] else set())
            entry["claimed"] = claim["writes"]
            if not entry["agree"]:
                disagreements += 1
                print("DISAGREEMENT %s: claimed %s, sent %s %s" % (name, claim["writes"], entry["sent"], errors))
        else:
            print("not claimed: %s sent %s %s" % (name, entry["sent"], errors))
        results.append(entry)
    with open(args.out, "w") as f:
        json.dump({"sqlalchemy": sa.__version__, "library": library, "disagreements": disagreements, "results": results}, f, indent=1)
        f.write("\n")
    print("oracle: %s, SQLAlchemy %s, %d functions, %d with a claim, %d disagreements" % (library, sa.__version__, len(results), claimed, disagreements))
    return 1 if disagreements else 0


if __name__ == "__main__":
    sys.exit(main())
