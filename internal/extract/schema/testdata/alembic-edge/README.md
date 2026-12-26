# Alembic edge fixtures (ADR 0111 Revision 5)

One set per rule that keeps a claim from resting on something the revision
files do not prove (docs/extract/schema-alembic.md). `alembic-edge.golden.txt`
next to this directory lists what the pass claims for each; the oracle
(scripts/oracle/alembic/run.py) runs every set on SQLite and Postgres.

- `convention/`, `convention_assigned/`, `convention_open/`: names written
  in a revision under a naming convention (AL-O5). An env.py line
  `from <module> import <name> as target_metadata` is the one line of a
  fixture's env.py the harness follows.
- `globals_write/`, `globals_module/`, `globals_call/`, `globals_argument/`:
  a module constant rebound through its module's globals (AL-K4).
- `parallel/`, `parallel_guard/`, `parallel_column/`: parallel revisions
  whose operations or guards depend on each other's order (AL-K1).
- `batch_rename/`, `batch_never/`, `batch_order/`, `batch_key/`: what a
  SQLite batch does differently (AL-O10, AL-O6).
- `target_lost/`: foreign keys whose target may have been renamed (AL-C7).
- `alter_keeps/`: literal `ALTER TABLE` that leaves the columns (AL-O8).
- `maybe_dropped/`, `drop_absent/`: a table an unread block may have
  dropped, and drops with `if_exists` (AL-C7, AL-O2, AL-O3).
- `upgrade_rebound/` (AL-K2), `revision_rebound/` (AL-K1; Alembic refuses it).
- `outside_function/`, `outside_function_open/`, `select_into/`: SQL
  functions the set does not define (AL-O8). `oracle.sql` holds the
  functions the harness creates before the first revision (Postgres only).
- `extension_function/`: a function of an extension the set creates (AL-O8).
- `batch_renamed_*/`, `batch_readded/`, `batch_separate/`, `twin_keys/`:
  a batch block that names a column by a name the block gave or took
  (AL-O10).
- `not_null_kept/`: NOT NULL that a dialect's ALTER drops (AL-O4).
- `unique_index/`, `held_if_not_exists/`: keys and indexes a create_table
  makes once, or although it is skipped (AL-O1).
- `value_*/`: operations inside another expression (AL-K2, AL-C7).
- `parallel_*/`: parallel revisions that touch one table by an older name, a
  foreign key, an index name or a column (AL-K1).
- `drop_untyped/`, `configure_alias/`, `configure_partial/`: the naming
  convention of a drop without `type_` and of other uses of `configure`.
- `outside_history/`: a function that may create a table (AL-O8).
- `list_changed/` (AL-C1), `fails_in_try/` (AL-C3, AL-P1).
- `pin_*/`: the forms of a requirement read (AL-K1).
- `rebound_names/`, `rebound_literal/`: names bound again inside a function
  (AL-K4, AL-C6).
