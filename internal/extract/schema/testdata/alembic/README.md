# Alembic fixtures (T101, ADR 0111)

Fixture sets for the Alembic discovery and revision order (row AL-K1 of
docs/extract/schema-alembic.md) and for the oracle harness
(scripts/oracle/alembic/run.py), which runs `alembic upgrade` online on a
scratch SQLite file and a scratch Postgres 17 cluster with its own env.py and
compares the order Alembic applies the revisions with the order the pass
claims. No fixture's own env.py is ever run.

- `linear/`: `alembic.ini` with `script_location = %(here)s/migrations`, three
  revisions in a chain; probe F8 (a SQLite batch that adds a column and
  renames another), probe F9 (an inline foreign key to a table a later
  operation creates) and probe F10 (an env.py `version_table`).
- `branches/`: `script_location = db` (relative), a root, two parallel
  revisions, a merge revision without an alembic import and a revision after
  the merge.
- `flask/`: Flask-Migrate's layout: `migrations/alembic.ini` without
  `script_location`.
- `loops/` (T101 unit ALD, Revision 3): fixed `for` loops over an inline
  list and tuple constants with tuple targets (AL-C5), helpers of the
  revision module called with literal arguments, inside a loop too
  (AL-C6), column, unique-constraint and index guards read through an
  inspector local and through `sa.inspect(conn)` inline, and a column guard
  on a table partial only for an expression index (AL-C4). Both dialects.
- `sql/` (Revision 3): the literal SQL of AL-O11 (a sequence, a PL/pgSQL
  trigger function and its trigger, storage parameters set and reset, a
  comment, a grant and a revoke, a procedure) followed by data statements
  and `bulk_insert`. Postgres only: SQLite refuses `CREATE SEQUENCE`.
- `scope/` (T101 unit ALE, Revision 4): the scope of statements the pass
  does not read (AL-C7): an undecided guard over a bind's `scalar` whose
  block adds a column, a helper with a keyword-only parameter, the
  module's imported logger in a `try` handler (`scope_log.py`), warnings
  and clocks, f-strings of constants and loop targets (AL-K4), a block
  that may end `upgrade()` followed by an operation, a `try` whose handler
  adds a column after its body fails, a helper called with `op.f` and
  module constants, a loop over a tuple constant in an undecided block, SQL
  bound to a local, a literal `DROP INDEX`, a condition calling the
  application's own code (`scopeapp/`, `pyproject.toml`; AL-A3) and an
  index on a computed table name, last. Both dialects.
- `session/` (Revision 4): `SET search_path TO pg_temp, public`, after
  which unqualified creates land in the session's temporary schema, also
  in the next revision. Postgres only: SQLite refuses `SET`.
- `pgscope/` (Revision 4): literal SQL scoped to the table it names:
  `CREATE STATISTICS`, `ALTER INDEX ... RENAME`, `ALTER COLUMN ... SET NOT
  NULL` through an f-string constant, a foreign key with `ON DELETE
  CASCADE`, `RENAME CONSTRAINT`. Postgres only.
- `unknown/` (Revision 4): a call of another module's function
  (`unknown_ops.py`) that adds a column: the set partial, and the held
  tables' facts no longer claimed. Both dialects.
