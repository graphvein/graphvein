# sqlalchemy-models fixture

SQLAlchemy 2.x declarative classes, Flask-SQLAlchemy 3.1 models and Core
`Table(...)` calls, one module per contract row group of
`docs/extract/schema-sqlalchemy.md` (T101, ADR 0110). Module names start
with the row or probe they exercise (`f1_` ... `f6_` the design probes
F1-F6, `sa_*`/`sc1_` the rows).

The SA-K4 modules import Flask-Login and SQLAlchemy-Utils (the audited
external mixin and decorator); `sa_k4_generic_repr` does not import under
SQLAlchemy 2.1, which is the fact its 2.1 run records.

The `sa_p1_*` modules hold one provable import failure each (T101 review
fixes: a constraint string that names no column key, a misplaced options
dict, a rejected table option, a name used before its binding): the oracle
records the import error, and the front end must state SA-P1 and claim no
table for exactly these modules.

Every module is self-contained (its own declarative base or `SQLAlchemy()`
instance), so the oracle imports each in its own interpreter.

The oracle (`scripts/oracle/sqlalchemy_catalog.sh`) applies each module's
metadata with `metadata.create_all()` on SQLite and Postgres 17 under
SQLAlchemy 2.0.59 and 2.1.10 and compares the catalog with the facts the
contract rows predict (`../sqlalchemy-models.oracle/expect.json`); the
catalogs it read are kept beside it (`catalog-<version>.json`). The
expectations and catalogs live outside this directory so that indexing the
fixture does not see them.

No file here is an ignore file or matches the repository's ignore rules.
