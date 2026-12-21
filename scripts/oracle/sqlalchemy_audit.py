"""Audit the SQLAlchemy and Flask-SQLAlchemy surface that T101 reads.

Run it in a scratch virtual environment with the pinned libraries (one per
SQLAlchemy major: 2.0.59 and 2.1.10, Flask-SQLAlchemy 3.1.1), never inside
the repository, with -I -B:

    python -I -B sqlalchemy_audit.py > audit-<version>.json

It reads the installed packages' public API only (signatures, the
annotation type map, module namespaces) and runs no project code. The
output lists, per constructor, every keyword parameter; the default
annotation type map; the generic type classes; the module each
Flask-SQLAlchemy `db.<Name>` resolves to (extension.py `__getattr__`
order: `relation`, `event`, then sqlalchemy, then sqlalchemy.orm); and
camel_to_snake_case on a fixed list of class names (the vectors the Go port
of the naming rule is checked against). TestSQLAlchemyAudit
(internal/lang/python) checks that the capture classifies every audited
keyword. The script is never run by CI.
"""

import importlib.metadata
import inspect
import json
import re
import sys

import sqlalchemy as sa
import sqlalchemy.orm as sa_orm
from flask_sqlalchemy.model import camel_to_snake_case
from sqlalchemy.sql import sqltypes

NAMES = [
    "User", "HTTPRequestLog", "UserProfile", "APIKey", "OAuth2Token", "Post2",
    "ABC", "Ab", "aB", "_Private", "Q", "XMLHttpRequest", "IPv6Address",
    "DataSourceGroup", "Query", "QueryResult", "NotificationDestination",
    "AlertSubscription", "SimpleTEST", "Version2Data", "lower", "Mixed_Case",
]


def keywords(fn):
    out = []
    for p in inspect.signature(fn).parameters.values():
        if p.name in ("self", "cls"):
            continue
        kind = {
            p.POSITIONAL_ONLY: "positional",
            p.POSITIONAL_OR_KEYWORD: "positional_or_keyword",
            p.VAR_POSITIONAL: "var_positional",
            p.KEYWORD_ONLY: "keyword",
            p.VAR_KEYWORD: "var_keyword",
        }[p.kind]
        out.append({"name": p.name, "kind": kind})
    return out


def public(mod):
    return sorted(n for n in dir(mod) if not n.startswith("_"))


def main():
    ctors = {
        "mapped_column": sa_orm.mapped_column,
        "Column": sa.Column.__init__,
        "relationship": sa_orm.relationship,
        "ForeignKey": sa.ForeignKey.__init__,
        "Table": sa.Table._init if hasattr(sa.Table, "_init") else sa.Table.__init__,
        "Index": sa.Index.__init__,
        "UniqueConstraint": sa.UniqueConstraint.__init__,
        "CheckConstraint": sa.CheckConstraint.__init__,
        "ForeignKeyConstraint": sa.ForeignKeyConstraint.__init__,
        "PrimaryKeyConstraint": sa.PrimaryKeyConstraint.__init__,
        "Enum": sa.Enum.__init__,
        "String": sa.String.__init__,
        "Numeric": sa.Numeric.__init__,
        "DateTime": sa.DateTime.__init__,
        "MetaData": sa.MetaData.__init__,
    }
    # Enum takes **kw; the keywords it reads are the kw.pop/kw.get keys of
    # Enum._enum_init plus SchemaType's signature.
    enum_kw = sorted(set(re.findall(r"kw\.(?:pop|get)\(\s*\"(\w+)\"", inspect.getsource(sa.Enum._enum_init))))
    enum_kw = [{"name": n, "kind": "keyword"} for n in enum_kw if not n.startswith("_")]
    schema_kw = [p for p in keywords(sa.types.SchemaType.__init__) if not p["name"].startswith("_") and p["kind"] in ("positional_or_keyword", "keyword")]
    type_map = {}
    for k, v in sqltypes._type_map.items():
        key = getattr(k, "__module__", "") + "." + getattr(k, "__qualname__", repr(k))
        type_map[key] = type(v).__name__ if not isinstance(v, type) else v.__name__
    generic = sorted(
        n for n in public(sa.types)
        if isinstance(getattr(sa.types, n), type) and issubclass(getattr(sa.types, n), sa.types.TypeEngine)
    )
    db_names = {}
    for name in sorted(set(public(sa)) | set(public(sa_orm)) | {"relation", "event"}):
        if name == "relation":
            db_names[name] = "flask_sqlalchemy:relationship"
        elif name == "event":
            db_names[name] = "sqlalchemy.event"
        elif hasattr(sa, name):
            db_names[name] = "sqlalchemy"
        else:
            db_names[name] = "sqlalchemy.orm"
    out = {
        "sqlalchemy": sa.__version__,
        "flask_sqlalchemy": importlib.metadata.version("flask-sqlalchemy"),
        "python": sys.version.split()[0],
        "constructors": dict({k: keywords(v) for k, v in ctors.items()}, Enum=keywords(ctors["Enum"]) + enum_kw + schema_kw),
        "type_map": dict(sorted(type_map.items())),
        "generic_types": generic,
        "db_names": db_names,
        "camel_to_snake_case": {n: camel_to_snake_case(n) for n in NAMES},
    }
    json.dump(out, sys.stdout, indent=1, sort_keys=True)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
