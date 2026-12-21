"""Audit the external mixins and class decorators of T101's row SA-K4.

Run it in the oracle's scratch virtual environment (one per SQLAlchemy
major: 2.0.59 and 2.1.10, with Flask-Login 0.6.3 and SQLAlchemy-Utils
0.42.1 installed with --no-deps), never inside the repository, with -I -B:

    python -I -B sqlalchemy_extras_audit.py > extras-<sqlalchemy version>.json

For each audited mixin it lists the names its class body defines, whether
any of them is a SQLAlchemy column, relationship, declared_attr or one of
the attributes declarative mapping reads (__tablename__, __table__,
__table_args__, __mapper_args__, __abstract__, __table_cls__ ...), its
metaclass and its bases. For each audited class decorator it applies the
decorator (bare and with literal field names) to a fresh plain class and
lists the attributes it changed and whether it returned the class itself.
A package that does not import under the installed SQLAlchemy is recorded
with its error. TestSQLAlchemyExtrasAudit (internal/extract/models/
sqlalchemy) checks the front end's allowlists against this output. The
script runs no project code and is never run by CI.
"""

import importlib
import importlib.metadata
import json
import sys

import sqlalchemy as sa

MIXINS = [("flask-login", "flask_login", "UserMixin")]
DECORATORS = [("sqlalchemy-utils", "sqlalchemy_utils", "generic_repr"), ("sqlalchemy-utils", "sqlalchemy_utils.models", "generic_repr")]
MAPPING_DUNDERS = {"__tablename__", "__table__", "__table_args__", "__mapper_args__", "__abstract__", "__table_cls__",
                   "__bind_key__", "__mapper__", "__init_subclass__", "__class_getitem__", "metadata", "registry",
                   "__sa_dataclass_metadata_key__", "__allow_unmapped__", "__fsa__", "__init__", "__new__"}
BODY_NOISE = {"__module__", "__qualname__", "__doc__", "__dict__", "__weakref__", "__firstlineno__", "__static_attributes__"}


def sqlalchemy_like(value):
    from sqlalchemy.orm import MapperProperty, declared_attr
    from sqlalchemy.orm.interfaces import _MappedAttribute
    return isinstance(value, (sa.Column, MapperProperty, declared_attr, _MappedAttribute)) or type(value).__module__.startswith("sqlalchemy")


def main():
    out = {"sqlalchemy": sa.__version__, "mixins": {}, "decorators": {}}
    for pkg, module, name in MIXINS:
        entry = {"package": pkg, "version": importlib.metadata.version(pkg)}
        try:
            cls = getattr(importlib.import_module(module), name)
        except Exception as e:  # the import failure is the fact under test
            entry["import_error"] = type(e).__name__ + ": " + str(e).splitlines()[0]
        else:
            body = {k: v for k, v in vars(cls).items() if k not in BODY_NOISE}
            entry["names"] = sorted(body)
            entry["sqlalchemy_members"] = sorted(k for k, v in body.items() if sqlalchemy_like(v))
            entry["mapping_dunders"] = sorted(k for k in body if k in MAPPING_DUNDERS)
            entry["metaclass"] = type(cls).__module__ + "." + type(cls).__name__
            entry["bases"] = [b.__module__ + "." + b.__qualname__ for b in cls.__bases__]
        out["mixins"][module + "." + name] = entry
    for pkg, module, name in DECORATORS:
        entry = {"package": pkg, "version": importlib.metadata.version(pkg)}
        try:
            deco = getattr(importlib.import_module(module), name)
        except Exception as e:  # the import failure is the fact under test
            entry["import_error"] = type(e).__name__ + ": " + str(e).splitlines()[0]
        else:
            results = {}
            for form, apply in (("bare", lambda c: deco(c)), ("fields", lambda c: deco("id", "name")(c))):
                plain = type("Plain", (), {"id": 1, "name": "x"})
                before = dict(vars(plain))
                got = apply(plain)
                after = dict(vars(plain))
                changed = sorted(k for k in set(before) | set(after) if before.get(k) is not after.get(k))
                results[form] = {"returns_class": got is plain, "changed": changed}
            entry["applied"] = results
        out["decorators"][module + "." + name] = entry
    json.dump(out, sys.stdout, indent=1, sort_keys=True)
    sys.stdout.write("\n")


main()
