# alembic-ops fixture (T101, ADR 0111)

An Alembic set (`alembic.ini` with the relative `script_location = alembic`,
assumption AL-V5) whose three revisions exercise the operation front end of
docs/extract/schema-alembic.md: create_table with column and table
constraints, create_index with `op.f`, add_column, a batch block
(alter_column, create_unique_constraint, drop_constraint, drop_index,
drop_column, create_foreign_key), literal data SQL through `op.execute`
(AL-O8), a guard on the inspector's table names and one on `has_table`
(AL-C1, inferred under AL-A1), `if not op.get_context().as_sql` (AL-V6), an
autocommit block, and rename_table. The same set is the oracle fixture
`internal/extract/schema/testdata/alembic/ops`; the oracle's catalog after
each revision agrees with the claims on SQLite and Postgres 17.
