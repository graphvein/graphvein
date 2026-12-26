"""Alembic oracle harness (T101, ADR 0111; docs/extract/schema-alembic.md "Oracle").

Runs `alembic upgrade heads` online over the revision files of every Alembic
set under a fixture root, on a scratch SQLite file and, when a Postgres URL is
given, on a fresh database of a scratch Postgres cluster. It never runs a
fixture's own env.py or alembic.ini: it copies the versions directory into a
scratch script directory with its own env.py, reads the fixture env.py only as
text for a literal version_table= (open point Q9) and for a line
`from <module> import <name> as target_metadata`, whose metadata it passes to
context.configure (the naming conventions of docs/extract/schema-alembic.md,
"Constraint names"), and records, per dialect,
the order Alembic applied the revisions and the catalog after each one
(without the version table, probe F10).

A file oracle.sql next to a set's alembic.ini runs on its Postgres database
before the first revision (functions a database image brings).

Fixtures only: never point it at a corpus or any third-party repository.

The directory of each set's alembic.ini is put on sys.path while its set
runs (the fixture's guard helper modules, as alembic run from that
directory finds them). alembic_utils, when installed, registers its entity
operations as the revisions import it.

Usage (pinned wheels installed into a scratch venv, see the T101 summary):
    python -I run.py <fixture root> <out.json> [postgres admin URL]
"""
import importlib
import json
import os
import re
import shutil
import sys
import tempfile

# The fixture's helper modules are imported from the fixture tree: write no
# bytecode cache there.
sys.dont_write_bytecode = True

import sqlalchemy as sa  # noqa: E402
from alembic import command  # noqa: E402
from alembic.config import Config  # noqa: E402

ENV_PY = '''
from alembic import context
import sqlalchemy as sa

config = context.config
record = config.attributes["record"]
dump = config.attributes["dump"]


def on_apply(ctx, step, heads, run_args):
    record.append({"revision": step.up_revision_id, "catalog": dump(ctx.connection)})


context.configure(
    connection=config.attributes["connection"],
    target_metadata=config.attributes["target_metadata"],
    version_table=config.attributes["version_table"],
    transaction_per_migration=True,
    on_version_apply=on_apply,
)
with context.begin_transaction():
    context.run_migrations()
'''

MAKO = '"""${message}"""\nrevision = ${repr(up_revision)}\ndown_revision = ${repr(down_revision)}\n'


def ini_section(path):
    out, inside, found = {}, False, False
    for line in open(path, encoding="utf-8").read().splitlines():
        s = line.strip()
        if not s or s[0] in "#;":
            continue
        if s.startswith("[") and s.endswith("]"):
            inside = s[1:-1] == "alembic"
            found = found or inside
            continue
        if inside and not line[0].isspace():
            m = re.match(r"([^=:]+)[=:](.*)", s)
            if m:
                out[m.group(1).strip().lower()] = m.group(2).strip()
    return out, found


def find_sets(root):
    sets = []
    for dp, dns, fns in os.walk(root):
        dns.sort()
        if "alembic.ini" not in fns:
            continue
        ini = os.path.join(dp, "alembic.ini")
        opts, ok = ini_section(ini)
        if not ok:
            continue
        loc = opts.get("script_location")
        if loc is None:
            if os.path.basename(dp) != "migrations":
                continue
            script = dp
        else:
            script = os.path.normpath(os.path.join(dp, loc.replace("%(here)s", dp)))
        sets.append((os.path.relpath(ini, root).replace(os.sep, "/"), script))
    return sets


def version_table(script):
    env = os.path.join(script, "env.py")
    if os.path.exists(env):
        m = re.search(r"version_table\s*=\s*[\"']([^\"']+)[\"']", open(env, encoding="utf-8").read())
        if m:
            return m.group(1)
    return "alembic_version"


def target_metadata(script):
    """The metadata a fixture env.py imports as target_metadata, or None."""
    env = os.path.join(script, "env.py")
    if os.path.exists(env):
        m = re.search(r"^from (\w+) import (\w+) as target_metadata$", open(env, encoding="utf-8").read(), re.M)
        if m:
            return getattr(importlib.import_module(m.group(1)), m.group(2))
    return None


def dumper(skip):
    def dump(conn):
        insp = sa.inspect(conn)
        out = {}
        for t in sorted(insp.get_table_names()):
            if t == skip:
                continue
            cols = []
            for c in insp.get_columns(t):
                cols.append({"name": c["name"], "type": str(c["type"]), "nullable": bool(c["nullable"]),
                             "default": None if c.get("default") is None else str(c["default"])})
            fks = [{"name": f.get("name"), "columns": f["constrained_columns"], "referred_table": f["referred_table"],
                    "referred_columns": f["referred_columns"], "options": f.get("options") or {}} for f in insp.get_foreign_keys(t)]
            out[t] = {
                "columns": cols,
                "primary_key": insp.get_pk_constraint(t).get("constrained_columns") or [],
                "primary_key_name": insp.get_pk_constraint(t).get("name"),
                "foreign_keys": sorted(fks, key=lambda f: (f["columns"], f["referred_table"])),
                "indexes": sorted(({"name": i["name"], "columns": i["column_names"], "unique": bool(i["unique"])} for i in insp.get_indexes(t)), key=lambda i: i["name"] or ""),
                "unique_constraints": sorted(({"name": u["name"], "columns": u["column_names"]} for u in insp.get_unique_constraints(t)), key=lambda u: u["name"] or ""),
            }
        return out
    return dump


def run_set(script, url, vt, home):
    scratch = tempfile.mkdtemp(prefix="alembic-oracle-")
    # The fixture's own modules (guard helpers a revision imports) resolve
    # from the directory of its alembic.ini, as when alembic runs there.
    sys.path.insert(0, home)
    try:
        shutil.copytree(os.path.join(script, "versions"), os.path.join(scratch, "versions"),
                        ignore=shutil.ignore_patterns("__pycache__"))
        with open(os.path.join(scratch, "env.py"), "w", encoding="utf-8") as f:
            f.write(ENV_PY)
        with open(os.path.join(scratch, "script.py.mako"), "w", encoding="utf-8") as f:
            f.write(MAKO)
        cfg = Config()
        cfg.set_main_option("script_location", scratch)
        record = []
        engine = sa.create_engine(url)
        error = None
        try:
            setup = os.path.join(home, "oracle.sql")
            if engine.dialect.name == "postgresql" and os.path.exists(setup):
                with engine.begin() as conn:
                    conn.connection.driver_connection.execute(open(setup, encoding="utf-8").read())
            with engine.connect() as conn:
                cfg.attributes.update(connection=conn, record=record, dump=dumper(vt), version_table=vt, target_metadata=target_metadata(script))
                command.upgrade(cfg, "heads")
                conn.commit()
        except Exception as exc:  # noqa: BLE001 - the error is the oracle's answer
            error = "%s: %s" % (type(exc).__name__, str(exc).splitlines()[0])
        finally:
            engine.dispose()
        return {"applied": record, "error": error}
    finally:
        sys.path.remove(home)
        for name in list(sys.modules):
            mod = sys.modules[name]
            if getattr(mod, "__file__", None) and os.path.abspath(mod.__file__).startswith(os.path.abspath(home) + os.sep):
                del sys.modules[name]
        shutil.rmtree(scratch, ignore_errors=True)


def main():
    root, out_path = sys.argv[1], sys.argv[2]
    pg = sys.argv[3] if len(sys.argv) > 3 else None
    import alembic
    result = {"alembic": alembic.__version__, "sqlalchemy": sa.__version__, "sets": {}}
    for n, (ini, script) in enumerate(find_sets(root)):
        vt = version_table(script)
        entry = {"version_table": vt}
        db = tempfile.mkdtemp(prefix="alembic-oracle-db-")
        home = os.path.join(root, os.path.dirname(ini))
        entry["sqlite"] = run_set(script, "sqlite:///" + os.path.join(db, "o.db"), vt, home)
        shutil.rmtree(db, ignore_errors=True)
        if pg:
            name = "alembic_oracle_%d" % n
            admin = sa.create_engine(pg, isolation_level="AUTOCOMMIT")
            with admin.connect() as c:
                c.execute(sa.text("DROP DATABASE IF EXISTS " + name))
                c.execute(sa.text("CREATE DATABASE " + name))
            entry["postgresql"] = run_set(script, pg.rsplit("/", 1)[0] + "/" + name, vt, home)
            with admin.connect() as c:
                c.execute(sa.text("DROP DATABASE IF EXISTS " + name))
            admin.dispose()
        result["sets"][ini] = entry
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(result, f, indent=1, sort_keys=True)


main()
