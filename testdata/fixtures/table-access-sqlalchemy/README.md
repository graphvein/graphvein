# table-access-sqlalchemy fixture

Code-to-table linking (rows CT-P1..CT-P5, docs/extract/table-access.md)
over tables the SQLAlchemy front end claims (T101, ADR 0110): declarative
classes (`app/models.py`), a Flask-SQLAlchemy model (`app/flaskdb.py`) and
the statements and session calls of `app/crud.py`. `Manager` is a
joined-inheritance class (its sites are partial, the parent table a
candidate); `Engineer` is a single-table subclass (no table of its own, so
its sites are unresolved). `app/eager.py` holds classes that load other
tables with them (joined and selectin relationships, a `secondary=` table,
an eager `backref(...)`, `polymorphic_load` subclasses, a mixin's
`declared_attr` relationship resolved in the mapped class's registry) and
`app/crud_eager.py` the selects and `Session.get` of them: those sites are
partial with the loaded tables as candidates (T101 review fixes).

`app/loaded.py` holds rows CT-P7 and CT-P8 (T203) over these classes and legacy
queries; `scripts/oracle/sql_tables_loaded.sh` runs its functions.

`pyproject.toml` pins SQLAlchemy 2.0.59 and Flask-SQLAlchemy 3.1.1 for the
front end (SA-V1). The SQLAlchemy fixture oracle
(`scripts/oracle/sql_tables_sqlalchemy.sh`) evaluates the claimed CT-P1 and
CT-P2 statements against these modules. No file here is an ignore file or
matches the repository's ignore rules.
