# Schema from Alembic migrations

T101 (Alembic), ADR 0111 (Proposed); the shared unreleased extractors-71
(the Alembic revision payload is a parse-time cache change); contract v1
unchanged. This page is the claim contract for Alembic revision sets:
discovery, the revision order, the operations of `upgrade()` and the
control flow around them. It extends the SQL migration front end
([schema.md](schema.md)): an Alembic set feeds the same migration state and
emits the same migration, table, column and db_index records.

**State of this release slice.** Every row is implemented: gate AG and the
revision payload (version 7), set discovery and the revision order, and the
operation front end. Revision 2 (ADR 0111) adds module constants (AL-K4), a
base schema made outside the revisions (AL-K5), the repository's guard
helpers (AL-C2), try statements (AL-C3) and alembic_utils entities (AL-U2).
Revision 3 adds literal SQL without effect on claimed records (AL-O11),
reflection guards (AL-C4), fixed `for` loops (AL-C5), the revision module's
own helpers (AL-C6), and reads `Column(...)` through the shared SQLAlchemy
Column reader. Revision 4 scopes the reason of every statement the pass
does not read to what its forms can change (AL-C7, "Scope audit"), reads
session statements that change where later names land (AL-O8), the SQL a
bind runs, f-strings of constants and loop targets (AL-K4) and the
module's imported logger in `try` handlers (AL-C3). Revision 5 keeps
claims from resting on what the revision files do not prove: names a naming
convention may rewrite ("Constraint names"), constants and definitions
bound again (AL-K1, AL-K2, AL-K4), steps that depend on the order of
parallel revisions (AL-K1), what a SQLite batch does differently (AL-O6,
AL-O10), foreign keys to a table or column that may be gone (AL-C7), SQL
functions the set does not define (AL-O8) and the pinned Alembic release
(AL-V1). Revision 6 publishes what rests on the inferred tier as inferred
("Tiers"), and reads four things as Alembic does them: an operation of a
batch block on a column the block renamed or dropped (AL-O10), NOT NULL
through an ALTER of another dialect (AL-O4), an operation inside another
expression (AL-K2, AL-C7), and everything two parallel revisions both touch
(AL-K1). An ordered set emits migration records (`tool:
alembic`, one per revision, with the set's assumptions) and table, column
and db_index records through the shared emitter; a set discovery refuses
keeps the Schema view's "found, not read" marker and gets a
`schema_alembic_unread` diagnostic with the row.

## Sources read

- Alembic 1.18.5, 1.19.2 and 1.20.1 (the latest release of each line at
  least 14 days old when read): `alembic/operations/base.py` (the public
  methods of `Operations` and `BatchOperations`), `alembic/operations/ops.py`
  (the registered operations), `alembic/script/base.py`
  (`_only_source_rev_file`, `Script._from_path`, `_load_revisions`),
  `alembic/script/revision.py` (the revision map and its errors),
  `alembic/runtime/migration.py` (`on_version_apply`, the version table).
  The three releases have the same public operations and the same
  parameters (see "Operations audit").
- `alembic/runtime/migration.py` `MigrationContext.autocommit_block` at the
  three releases (the same behaviour; the texts differ only in a type
  annotation and a comment): it commits the open transaction, runs the
  block's body once with an autocommit connection, and begins again.
- SQLAlchemy 2.0.51 for the oracle runs; `Inspector.has_table` reports
  views too and `sqlalchemy.inspect(<connection>)` builds a new inspector
  on each call (no cache shared between calls).
- PostgreSQL 17 `gram.y` for the literal SQL forms of AL-O11 (CreateSeqStmt,
  CreateFunctionStmt, CreateTrigStmt, AlterTableStmt's reloption actions,
  CommentStmt, GrantStmt, RevokeStmt): see "Literal SQL audit".
- SQLAlchemy 2.0.51 `Inspector.get_columns`, `get_unique_constraints` and
  `get_indexes` (each cached per inspector by `reflection.cache`) and the
  Postgres, SQLite and MySQL dialects' versions of the last two (Postgres
  lists the index behind a unique constraint among the indexes; MySQL a
  unique index among the unique constraints): row AL-C4.
- `alembic/runtime/migration.py` `MigrationContext.run_migrations` and
  `begin_transaction` at the three releases (the same behaviour): every
  revision of one invocation runs on the one connection `env.py` passes;
  without `transaction_per_migration` one transaction spans every revision
  on a dialect with transactional DDL, with it one transaction per
  revision. A session setting (`SET`, not `SET LOCAL`) therefore lasts for
  the rest of the invocation, `SET LOCAL` to the end of the transaction:
  in both cases possibly past the revision that ran it (AL-O8).
- PostgreSQL 17 `gram.y` VariableSetStmt, VariableResetStmt and
  DiscardStmt (read through the SQL front end's U3 forms: `SET`/`RESET`
  of `search_path`, `role` or `session_authorization`, `SET SCHEMA`,
  `RESET ALL`, `DISCARD ALL`, `set_config('search_path', ...)`) and
  CreateStatsStmt (AL-C7).
- alembic_utils 0.8.8 (MIT; the release polar's lockfile pins, published
  2025-04-10), read in full: `reversible_op.py` (the operations it
  registers: `create_entity`, `replace_entity`, `drop_entity`, each running
  the SQL its entity renders through `op.execute`), `replaceable_entity.py`
  and every entity class (`pg_extension.py`, `pg_function.py`,
  `pg_trigger.py`, `pg_view.py`, `pg_materialized_view.py`, `pg_policy.py`,
  `pg_grant_table.py`): see "alembic_utils audit".

## Environment assumptions

Every claim of an Alembic set holds under these assumptions, shown with the
records.

- **AL-V1 Pins.** The Alembic version the project locks is 1.18.x, 1.19.x or
  1.20.x; the rules were read at the three releases above. Revision 5: the
  pin is read (the files and forms of SA-V1, from the ini's directory up).
  A release of these lines proves the assumption, which the records then do
  not list; another release refuses the set with its version (AL-K1), and
  so does, without a pin, a requirement that admits none of the three lines
  (`alembic<1.18`, `~=1.12.1`, `==1.13.*`, Poetry's `~1.12`), with its text
  (Revision 6). Otherwise the assumption is shown.
- **AL-V2 Upgrade path.** The database is at the set's heads after running
  every revision in Alembic's order from an empty database; a database made
  by `create_all` and then `stamp`ed is outside what the set shows.
  Revision 5 adds "and nothing outside the revisions (such as an
  extension's functions or event triggers) changes the schema" (approved
  by the developer 2026-12-22); a function a revision calls that the set does not
  define is not assumed away: see "Functions in data statements".
- **AL-V3 Dialect.** The dialect is unknown: the URL is set at run time on
  every corpus set, and v1 reads no literal `sqlalchemy.url`. Only
  dialect-independent facts are claimed: table and column names, keys and
  indexes with their written names, written types as text
  (`type_written`), nullability as written. Generated names, server
  defaults, identity and generated columns and the type a dialect maps to
  are unknown: a column record leaves `type`, `default`, `identity` and
  `generated` null and lists them in `unknown_facts` (approved by the
  developer 2026-12-20).
- **AL-V4 Environment script.** `env.py` is never run or interpreted beyond
  the literal options of its `context.configure(...)` calls
  (`version_table`, and the `target_metadata` whose naming convention may
  rewrite written names, see "Constraint names"); it is assumed not to
  change what the `upgrade()` bodies do.
- **AL-V5 Working directory** (approved by the developer 2026-12-20).
  "Alembic runs from the directory that holds <ini>, so the relative
  script_location <x> names <folder>." Shown with sets whose
  `script_location` is relative (`%(here)s` needs no assumption).
- **AL-V6 Online** (approved by the developer 2026-12-20). "migrations run
  online, not as an offline SQL script." Shown with sets that have
  `if not op.get_context().as_sql:` (its body is taken) or
  `if op.get_context().as_sql:` (its else branch is taken).
- **AL-A1 Schema guards** (approved by the developer 2026-12-20; the
  inferred tier of rows AL-C1 and AL-C2). "the database holds the schema
  the earlier revisions of this set leave when this revision runs, so a
  guard that checks it takes the branch that schema implies."
- **AL-A2 Try blocks** (approved by the developer 2026-12-20; the
  inferred tier of row AL-C3). "the statements in the try block at
  `<file:line>` ran without error." Shown with sets that have a `try`
  whose `except` clauses only log or pass; its body, `else` and `finally`
  blocks are read as inferred records.

- **AL-A3 Application conditions** (approved by the developer 2026-12-21;
  the inferred tier of row AL-C7). "the application functions
  that the conditions at `<file:line (callee)>` call run no SQL and change
  no session setting." Shown with sets whose `if` or `while` condition
  calls the application's own code (`settings.is_production()`); every
  record of such a set is inferred under it.

The texts of AL-A2 and AL-A3 name at most three places, then "and N more";
the record's `places` then lists all of them.

A revision that a dialect refuses (an inline foreign key to a table created
later in the revision fails on Postgres, F9; ALTER of constraints outside a
batch fails on SQLite, F11) is reported with a `schema_migration_failure`
info diagnostic, and the facts are those of the dialects on which it
succeeds: under AL-V2 every revision ran, so the database is not one that
refuses it.

## Gate AG and the revision payload

A Python file carries the Alembic payload when it has an absolute import
whose first dotted segment is `alembic`, or a module-level assignment to
`down_revision` (a merge revision needs no import, and Alembic reads
`module.down_revision` from every revision). The payload is syntax only:

- the module-level assignments to `revision`, `down_revision`,
  `branch_labels` and `depends_on`, reduced, each marked when it sits inside
  a compound statement;
- each module-level `def upgrade(...)`, with its statements reduced to the
  kinds call, assign, with, if, for, while, try, pass, docstring and other
  (nested blocks kept to depth 8, deeper ones marked truncated); calls keep
  their dotted callee and reduced arguments, conditions their text;
- every call whose callee ends in `context.configure`.

**Gate AH** (payload version 3): in a file that passes gate AG, or that has
an absolute import whose first dotted segment is `sqlalchemy`, every
module-level, unconditional, undecorated, synchronous `def` other than
`upgrade` and `downgrade` whose body, after a docstring, is one to three
assignments and returns ending in a return, and whose text names
`inspect`, `get_table_names`, `get_columns` or `has_table`, is kept as a
helper: its name, parameter names (a default, a star or another form is
kept as unread) and reduced statements. A file outside gate AG with such
helpers carries a payload with the helpers only. Version 3 also keeps a
`try` statement's `except`, `else` and `finally` clauses apart (the
exception text of an `except`) and reduces `return` statements to their
expression text.

**Gate AI** (payload version 4): in a file that passes gate AG, every
module-level function definition other than `upgrade` and `downgrade`, with
its name, parameter names (a default, a star, a keyword-only marker or
another form is kept as unread), whether it is async, decorated or
conditional, and its reduced body. Version 4 also keeps, in a gate AG file,
the module-level assignments of one name (other than the revision names) to
a list or tuple, reduced; a `for` statement's target text and reduced
iterable; and the text of an assignment whose value is a call.

**Version 5** (Revision 4): in the reduced values of a gate AG file, an
f-string (or a concatenation holding one) is kind `fstring` with its parts
(str literals and each replacement field reduced; a field with a
conversion, a format specification or `=` is kind `format` and never
evaluated); a method of a call's result keeps the receiver
(`op.get_bind().scalar(...)`); boolean, comparison, arithmetic and
conditional expressions, an attribute of a call's result and a subscript of
an expression are kind `operator` with their operands; `if` and `while`
statements keep their reduced condition; an annotated assignment with a
value reduces as an assignment, a tuple-target or augmented assignment as
`other` with its target text and reduced value; a module-level assignment
of one name to an f-string joins the list and tuple constants; a function
keeps every parameter spelled (`name`, `name=` with a default, `*`, `/`,
`*name`, `**name`), so a keyword-only parameter has a name.

**Version 7** (Revision 6): a `return` statement keeps its value reduced, and
as a call when it is one; `ConfigureRefs` lists the lines that use
`alembic.context`'s `configure` in another way than a call `Configures`
holds (an import of the name, a reference such as an argument of
`functools.partial`, the module handed on as a value). A call through an
alias of the module is a `Configures` call.

**Version 6** (Revision 5): in a gate AG file, every statement lists the
names it binds besides a simple assignment target (`Binds`: tuple, starred
and walrus targets, `for` and `with` targets, imports, `match` captures,
`del`, nested definitions; `*` for a star import) and the attributes and
elements it writes (`Writes`); the module-level statements that hold a
call, a write, a `del` or a `match` are kept (`Module`; of a definition,
the calls its decorators, defaults, bases and class body run); and every
use of a form that can rebind a module name by its string is listed with
the function holding it (`Dynamic`: `globals`, `vars`, `locals`,
`setattr`, `delattr`, `exec`, `eval`, `sys.modules`, `__globals__`,
`__dict__`, `__code__`, `__setattr__`, and each name of a `global`
statement).

Files outside both gates carry no payload, so their cached facts do not
change.

## Discovery

- **A set** is declared by an `alembic.ini` whose `[alembic]` section has a
  `script_location`: `%(here)s` expands to the ini's directory, `%%` to `%`;
  a relative location is relative to the ini's directory (AL-V5). An
  `alembic.ini` directly in a directory named `migrations` without
  `script_location` is Flask-Migrate's layout: the script directory is that
  directory. An ini without an `[alembic]` section, or without
  `script_location` elsewhere, declares no set.
- **Revision files** are the retained `.py` files directly in
  `<script directory>/versions` whose names do not start with `.#` or
  `__init__` (Alembic's `_only_source_rev_file`). The versions directory is
  listed: a revision file on disk that the scanner did not retain makes the
  set's order unknown (as Revision 1 R5 does for SQL sets).

## Constraint names

Alembic builds the constraints and indexes of every operation on a
`MetaData` with the naming convention of the `target_metadata` that env.py
passes to `context.configure` (`alembic/operations/schemaobj.py`,
`metadata()`), and SQLAlchemy replaces a written name by the convention's
text when the template of its kind (`ix`, `uq`, `ck`, `fk`, `pk`) names
`constraint_name` (`sqlalchemy/sql/naming.py`), unless the name is
`op.f(...)` or `<batch>.f(...)`. So a written name is claimed as the
database's name when

- it is written with `op.f` or `<batch>.f`; or
- env.py uses `configure` only in calls the payload holds (Revision 6:
  `from alembic.context import configure as conf` or
  `functools.partial(context.configure, ...)` may pass another metadata), and
- for every `context.configure(...)` call of env.py, `target_metadata` is
  absent, a literal `None` or a list or tuple literal (no convention), or a
  name (directly, or as the `target_metadata` key of the one dict literal a
  `**<local>` argument unpacks) that resolves to one metadata whose every
  naming convention is read literally and has no `constraint_name` in the
  kind's template. The metadata is found by the SQLAlchemy front end's
  rules (SA-K1): `MetaData(naming_convention={...})`, the metadata of a
  declarative base, of a mapped class, of a Flask-SQLAlchemy instance or of
  `SQLModel`, and every `<metadata>.naming_convention = <dict>` of the
  repository's production files that may reach it, env.py included.

Otherwise the key or index is claimed and its name is unknown (`constraint`
or `name` null). A later drop that writes the same plain name drops it (one
env.py gives both the same convention); a `drop_constraint` without a literal
`type_` uses the name as it is (Alembic applies no convention to it, Revision
6); a drop that cannot be matched
leaves the constraints of its kind on that table unknown.

## Functions in data statements

A data statement can run any function the database holds, and a function
can run DDL (TimescaleDB's `create_hypertable` makes an index). A data
statement therefore makes no schema fact only when each function it calls
is a routine of the set proven to run no DDL (AL-O11) or a function of
PostgreSQL 17's `pg_catalog` other than trigger functions, `pg_upgrade`'s
`binary_upgrade_*` and those below, which run SQL, a cursor or a plug-in
they are given, read tables through views and policies that may call any
function, or change a setting (`TestAlembicCodeFunctions` keeps the list
1:1). Calls are read in literal SQL and, in a SQLAlchemy construct
(`op.execute(t.update()...)`, `op.bulk_insert`), from `func.<name>(...)`,
`text(...)` and `literal_column(...)`. Any other function makes the held
tables that its string arguments name partial, no fact of them claimed, and the
table list open (Revision 6: a history, partition or hypertable function
makes tables); one that names none makes the set partial from there. `SELECT ... INTO` is DDL.

A function of an extension that comes with PostgreSQL and only computes
values counts as audited once an earlier statement of the set created the
extension with literal SQL (`CREATE EXTENSION [IF NOT EXISTS] <name>`) and
the set defines no routine of that name; written unqualified only (compared
with the members a PostgreSQL 17 server lists, all compiled functions):

- `uuid-ossp`: `uuid_generate_v1`, `uuid_generate_v1mc`, `uuid_generate_v3`,
  `uuid_generate_v4`, `uuid_generate_v5`, `uuid_nil`, `uuid_ns_dns`,
  `uuid_ns_oid`, `uuid_ns_url`, `uuid_ns_x500`.
- `pgcrypto`: `armor`, `crypt`, `dearmor`, `decrypt`, `decrypt_iv`,
  `digest`, `encrypt`, `encrypt_iv`, `gen_random_bytes`, `gen_salt`, `hmac`,
  `pgp_armor_headers`, `pgp_key_id`, `pgp_pub_decrypt`,
  `pgp_pub_decrypt_bytea`, `pgp_pub_encrypt`, `pgp_pub_encrypt_bytea`,
  `pgp_sym_decrypt`, `pgp_sym_decrypt_bytea`, `pgp_sym_encrypt`,
  `pgp_sym_encrypt_bytea`.

Left out: `cursor_to_xml`, `cursor_to_xmlschema`, `database_to_xml`,
`database_to_xml_and_xmlschema`, `database_to_xmlschema`, `query_to_xml`,
`query_to_xml_and_xmlschema`, `query_to_xmlschema`, `schema_to_xml`,
`schema_to_xml_and_xmlschema`, `schema_to_xmlschema`, `table_to_xml`,
`table_to_xml_and_xmlschema`, `table_to_xmlschema`, `ts_rewrite`, `ts_stat`,
`set_config`, `pg_import_system_collations`, `brin_summarize_new_values`,
`brin_summarize_range`, `gin_clean_pending_list`,
`pg_logical_slot_get_binary_changes`, `pg_logical_slot_get_changes`,
`pg_logical_slot_peek_binary_changes`, `pg_logical_slot_peek_changes`.

## Claim contract

Tier: **fact** (forms the audit proves, confidence 1), **inferred** (holds
under a named assumption shown with the record), **-** (no claim).

| id | form | claim | refusal / unknown | tier | assumptions | status |
|---|---|---|---|---|---|---|
| AG | gate: an absolute `alembic` import or a module-level `down_revision` assignment | the revision payload of the file | - | - | - | implemented |
| AL-K1 | a set (Discovery) and its revision files; per file the value Python leaves bound to `revision` (a literal str), `down_revision` (None, a literal str, or a tuple or list of literal str) and `branch_labels` (None, str, tuple or list of str): the last unconditional module-level assignment | the set, its revisions and their order: parents before children; a revision whose every other revision is its ancestor or descendant has a fixed position; the others are marked parallel (Alembic's order between them follows load order); Revision 6: a revision touches every name its operations write, foreign key targets and index and constraint names included, the names a `rename_table` links are one table, and tables that share an index name are touched together; a table two revisions of unknown relative order touch (Revision 5: a create, drop or change, a step decided as a no-op by `if_exists` or `if_not_exists`, a guard that reads it, or any statement of the scope audit that names it) is partial, its column order and the attributes both change unknown; where one of the two creates, drops or renames the table or runs code the pass does not read, none of its columns, keys and indexes is claimed (a drop leaves the table list open); where one adds, drops or renames a column the other changes, keys or indexes, neither its columns nor its keys and indexes are; an index name both write is not claimed; a foreign key whose target table or columns the other creates, drops or renames is unknown; a guard or an `if_exists`/`if_not_exists` step on such a table is not decided, and an operation that fails there is not a provable failure | `script_location` with another interpolation, a package resource (`pkg:path`), empty, several lines or outside the repository; `version_locations`, `recursive_version_locations` or `sourceless` set; a versions directory declared twice; an unreadable revision file; a file whose `revision` or `down_revision` is not as above, is bound inside a compound statement after its last plain binding, or is missing; Revision 5: one of the four names bound by anything other than a plain assignment (a tuple, starred, chained or augmented target, a walrus, `for`, `with`, import, `match` or `del`, a `global` of a function other than `downgrade`, a write to an attribute or element, a method called on it, a later star import), or module code (or a function module code may call) that rebinds names by their string (`globals()`, `setattr`, ...); a member whose records failed the record validation; a repository that pins an Alembic release outside 1.18.x, 1.19.x and 1.20.x (AL-V1); `depends_on` other than None; a revision id bound by two files: the set's order unknown, no records | fact | AL-V1, AL-V5 | implemented |
| AL-K2 | `upgrade()` body: the last unconditional module-level `def upgrade()` without parameters or decorators; its statements: calls on the name bound by `from alembic import op` (a stable module-level import), AL-O10 blocks, `with op.get_context().autocommit_block():` (read as its body: Alembic commits around it and runs it once), docstrings, `pass`, literal assignments and calls of SQLAlchemy constructors that run no SQL (`sa.table`, `sa.column`, `sa.text`, ...), `import` statements (they bind names), `return` (Revision 6: its value is evaluated first, a call read as the call statement it is) | the operations in statement order; a `return` the reading reaches ends `upgrade()` (the statements after it are not applied) | another statement kind: AL-C1; no `upgrade`, `upgrade` bound by anything other than its `def` or a function other than `downgrade` that rebinds module names by their string (Revision 5), `async def`, a decorated, parameterised or conditional `upgrade`: the set partial from that revision on | fact | AL-V2, AL-V4 | implemented |
| AL-K3 | `context.configure(..., version_table="<str>")` literal in the set's `env.py` | a table of that name (or `alembic_version`) is Alembic's bookkeeping table and is never a schema record of the set | a non-literal `version_table`: only `alembic_version` excluded | fact | AL-V4 | implemented |
| AL-K4 | a module constant: a name the revision module binds once, unconditionally and outside a `try` body, to a str literal, which `upgrade()` neither assigns nor imports (Python reads the module's binding); for the iterable of AL-C5, also such a name bound to a tuple whose elements are literals or lists and tuples of literals | the name is read as that literal wherever a row reads a literal (table, column, index and constraint names, guard arguments, loop elements); Revision 4: an f-string whose replacement fields are all literals, such constants or names AL-C5 and AL-C6 bind to literals is read as its text (a str as it is, an int written in plain decimal as its digits) | Revision 5: any constant once a call the pass does not read ran earlier in the module or in the revision (it may rebind the module's names; calls of the standard library and of SQLAlchemy do not), or in a module with a star import; a name the function binds again (any form of `Binds`), from there on, except that a plain assignment of a literal to a parameter or loop target of AL-C5 and AL-C6 gives it that value; a name bound twice, conditionally, by an import or to anything else (a list constant: module code may change it), or bound inside the function read: not a literal (the row's refusal for a non-literal value); an f-string with any other field, a conversion or a format specification: not a literal | fact | - | implemented |
| AL-K5 | a base schema made outside the revisions: in a root revision, before the set holds any table, an operation other than `create_table` (applied, or inside a block AL-C1 refuses) names a table no revision created | none; the set's base is the application's models (`create_all`, then `stamp`), which `env.py`'s `target_metadata` names in the reason; the SQLAlchemy model front end reads those models | always: the set partial from here, no AL-P1 failure (AL-V2 does not hold) | - | - | implemented |
| AL-O1 | `op.create_table("<name>", Column(...)..., PrimaryKeyConstraint/UniqueConstraint/ForeignKeyConstraint/CheckConstraint(...)..., schema=?, if_not_exists=?)`; `Column("<n>", <type>, ForeignKey("<t>.<c>", ondelete=, onupdate=, name=)..., primary_key=, nullable=, unique=, index=, server_default=)` | the table, its columns in order with the written type as text; each `Column(...)` read by the shared SQLAlchemy Column reader (ADR 0110, rows SA-C2..SA-C6 of a Core table's column) without its type argument: nullability (`nullable=` as written, else not `primary_key`; a primary key written `nullable=True` unknown, per dialect), the primary key, unique keys and indexes (a name only when written and proven, "Constraint names"; a constraint's `name=op.f("<name>")` taken verbatim, as AL-O5), foreign keys (resolved at the end of the revision); `if_not_exists=True` on a table the state does not hold: created, inferred (AL-A1); Revision 6: `unique=True` with `index=True` is one unique index and no key; a unique key over the columns of another of the same call is one key, under the written name | two written names over the same columns, or a unique key over the primary key's columns: the keys unknown (a dialect may keep one); `if_not_exists=True` on a held table with an `index=True` column: the table partial (Alembic still creates the index); a column the PrimaryKeyConstraint names without `nullable=`: its nullability unknown (F1); a column the shared reader does not read, or whose primary key or foreign keys it leaves unknown: the table partial; a non-literal name: the set partial; another argument or keyword, a starred list, both column `primary_key` flags and a PrimaryKeyConstraint: the table partial; a table the state holds: AL-P1 | fact | AL-V3 | implemented |
| AL-O2 | `op.drop_table("<t>")`, `op.rename_table("<old>", "<new>")` | drop / rename (previous names kept); `if_exists=True` on a table the state does not hold: nothing, inferred (AL-A1) | a non-literal name: the set partial; a table another table's foreign key references: that table partial (the outcome depends on the dialect); a table the state proves absent, or a rename onto a held name: AL-P1 (none once an unread statement may have dropped or renamed the table, Revision 5) | fact | - | implemented |
| AL-O3 | `op.add_column("<t>", Column(...))`, `op.drop_column("<t>", "<c>")` | add (appended last) / drop, with the single-column keys, indexes and foreign keys of the dropped column; a literal `if_exists=True` on a held column drops it, on one the table provably lacks does nothing (AL-A1) | a column flagged `primary_key`, `unique`, `index` or with a ForeignKey, or another keyword (`if_not_exists`, `inline_references`, ...): the table partial; a key, index or foreign key over several columns (the references of its other columns unknown), or another table's foreign key to the column: the tables partial; a duplicate or absent column: AL-P1 | fact | - | implemented |
| AL-O4 | `op.alter_column("<t>", "<c>", nullable=, type_=, server_default=, new_column_name=, comment=, existing_*=, postgresql_using=)` | the literal nullability, the written type, a rename (index elements follow); `existing_*` arguments are never facts | Revision 6: a NOT NULL column altered with a written type (`type_` or `existing_type`) and a new type, name, comment or `autoincrement` (or a default of a time column), without `nullable=` or `existing_nullable=False`: its nullability unknown (MySQL's `MODIFY` and `CHANGE` and SQL Server's `ALTER COLUMN` then write NULL); a non-literal value: that fact unknown; another keyword: the table partial; an absent column or a rename onto a held name: AL-P1 | fact | - | implemented |
| AL-O5 | `op.create_index(<name>, "<t>", [<cols>], unique=, if_not_exists=)`, `op.drop_index(<name>, table_name=, if_exists=)`, `op.f("<name>")` and, in a batch block, `<batch>.f("<name>")` (the name taken verbatim) | index facts with the written name when it is proven the database's ("Constraint names"); `if_not_exists`/`if_exists`: the step the state implies, inferred (AL-A1) | an expression element, a predicate (`*_where`) or another keyword: the table partial; a drop of a name the state does not hold while an unnamed index or key exists: that table (or the set) partial; a drop of a name a convention may rewrite that matches no held index written the same: the indexes of that table (or the set) unknown; otherwise AL-P1 | fact | - | implemented |
| AL-O6 | `op.create_unique_constraint`, `op.create_foreign_key`, `op.create_check_constraint`, `op.create_primary_key` with literal arguments | the key with its written name when it is proven the database's ("Constraint names"); a column `create_primary_key` names is not nullable when it was known not to be before, else its nullability is unknown (Revision 5: SQLite's batch keeps it nullable); CHECK constraints are not claimed (their names are kept for AL-O7) | a `None` name: the key claimed, its name never; non-literal arguments: the table partial; a second primary key: AL-P1 | fact | - | implemented |
| AL-O7 | `op.drop_constraint("<name>", "<t>", type_=?)` | drop of the named key the state holds; without a literal `type_` the name is compared as it is ("Constraint names") | a name the state does not hold (a name the dialect generated): the table partial and its constraints of that kind (all kinds without `type_`) unknown | fact | AL-V3 | implemented |
| AL-O8 | `op.execute("<literal SQL>")`, `op.execute(sa.text("<literal>"))` (also `.bindparams(...)`), and (Revision 4) the same SQL run by `execute`, `scalar`, `scalars` or `exec_driver_sql` of `op.get_bind()` or a local bound to it, lexed by the SQL front end | with the dialect unknown, the SQL front end's Postgres semantics are not applied: a data statement (`INSERT`, `UPDATE`, `DELETE`, `SELECT`, `ANALYZE`) or a session setting other than those below makes no schema fact when every function it calls is audited ("Functions in data statements"); the forms of AL-O11 are read there; `CREATE EXTENSION` leaves the table list open; `CREATE INDEX ... ON <t>` makes that table's keys partial, `CREATE STATISTICS ... FROM <t>` its attributes, `ALTER INDEX` and `DROP INDEX` without `CASCADE` the keys of the tables that index name may be on (AL-C7), `ALTER TABLE <t>` without `RENAME TO`, `CASCADE` other than a foreign key's `ON DELETE`/`ON UPDATE CASCADE`, `ATTACH`, `DETACH`, `SET SCHEMA` or a call of a set routine that may run DDL makes that table partial, its column attributes, keys and indexes no longer claimed, nor its columns unless every action is `ADD`, `ALTER [COLUMN]`, `VALIDATE`, `DROP` or `RENAME CONSTRAINT`, `SET (...)` or `RESET (...)` with no `FIRST` or `AFTER` (Revision 5) | a session statement that may change where later unqualified names land (the SQL front end's U3 forms: `SET`/`RESET` of `search_path`, `role` or `session_authorization`, `SET SCHEMA`, `RESET ALL`, `DISCARD ALL`, `set_config` of `search_path`) or how later SQL is lexed: the set partial from here and the later operations of the set not applied (the setting lasts for the invocation, past the revision); a data statement or a DML construct (`t.update()`, `sa.insert(...)`) once the set defined code that may run DDL (AL-O11): the set partial from here; a data statement that calls any other function: the tables its string arguments name, and the table list open, else the set, partial (Revisions 5 and 6); `SELECT ... INTO`, any other statement, an f-string AL-K4 does not read or other non-literal text: the set partial from here; a DML construct otherwise: no schema fact | fact | AL-V3 | implemented |
| AL-O9 | `op.bulk_insert`, `op.get_context()` reads (also through a local bound to it, Revision 4: its `autocommit_block()` is read as AL-K2's), `op.inline_literal` | no schema fact | `op.bulk_insert` once the set defined code that may run DDL (AL-O11), or that calls a function outside the audited ones (AL-O8): as there | - | - | implemented |
| AL-O10 | `with op.batch_alter_table("<t>", schema=?, recreate=?) as b:` with `b.<op>(...)` | the operations as the plain operations on `<t>` (F8: the oracle compares the SQLite recreate); Revision 5: unless `recreate` is the literal `"never"`, a column rename leaves every foreign key to that column unknown (SQLite's recreated table does not carry them along: `references` unknown, the edge not linked, the referencing table partial), and a block that has an `add_column` beside another operation leaves the column positions of the table unset (`position` null and in `unknown_facts`); separate blocks are read one after the other | Revision 6: unless `recreate` is the literal `"never"`, an operation that names a column by its old or new name after the block renamed it is not applied (the recreate keys columns by the names before the block, so it is lost or lands on another column): a key or index leaves the table's keys partial, an `add_column`, `alter_column` or `drop_column` leaves the columns of those names unclaimed; an `add_column` of the name of a column the block dropped that a key, index or foreign key used: its keys unknown (they stay on the new column); another batch option (`copy_from`, `table_args`, `table_kwargs`, `reflect_args`, `reflect_kwargs`, `naming_convention`, `partial_reordering`): the table partial; a non-literal table: AL-C1 | fact | - | implemented |
| AL-O11 | literal SQL of AL-O8 that the SQL front end recognises exactly (class no effect, read without an error) as one of the forms of "Literal SQL audit": `CREATE SEQUENCE` without `OWNED BY`, `CREATE [OR REPLACE] FUNCTION / PROCEDURE`, `CREATE [OR REPLACE] [CONSTRAINT] TRIGGER`, `ALTER TABLE [IF EXISTS] [ONLY] <held t> [*]` with only `SET (<reloptions>)` / `RESET (<names>)` actions, `COMMENT ON`, `GRANT`, `REVOKE` | no claimed record changes (Postgres 17 grammar: none of these productions adds, drops, renames or alters a table, column, key or index); a sequence's name is a relation, not a table (a guard on it is not decided); a routine body is read as the SQL front end reads routine bodies (P12): a body that runs no DDL changes no schema when it runs; a trigger whose `EXECUTE FUNCTION` names such a routine of the set runs none | a sequence `OWNED BY` a column, a sequence named like a held table, `ALTER TABLE` with any other action (`SET DEFAULT`, `SET SCHEMA`, ...) or on a table the set does not hold, any other statement: AL-O8; a routine whose body may run DDL (unbounded, or a DDL statement), a trigger on any other function: from here a data statement (AL-O8), `op.bulk_insert` (AL-O9), an operation whose literal SQL text calls that routine on existing rows (a column default, a check, an index expression; not `create_table`), and a materialized view created by alembic_utils make the set partial | fact | AL-V3 | implemented |
| AL-C1 | control flow in `upgrade()`: `if`/`for`/`while`/`try`, a `with` other than AL-O10 and the autocommit block, `op.get_bind()`, `sa.inspect(...)`, helper calls, other assignments | inferred tier: `if "<t>" [not] in <names>` where `<names> = <insp>.get_table_names()`, `<insp> = sa.inspect(<op.get_bind()>)`, and `if [not] <insp>.has_table("<t>")`, decided from the state when the inspector read it (the state knows whether `<t>` exists then, and still agrees for `has_table`): the branch taken, its records inferred (a record of a table created there is inferred too); `if [not] op.get_context().as_sql`: decided under AL-V6 as facts; `and`, `or` and `not` over conditions the pass decides (AL-C1, AL-C2); an `import` inside `upgrade()` binds names only; an assignment of a comprehension, or of a call of a builtin that reads its arguments only (`next`, `isinstance`, `any`, `all`, `len`, `sorted`, ...) whose calls are inspector reads or such builtins: no schema effect | when the branch not taken holds a `return`, the statements after the `if` run only because of the decision: their records are inferred too; Revision 6: what the branch not taken would drop or change rests on the decision as well, and a list of names a call the pass does not read is made on or given is not read after it; a `raise` the reading reaches (excluded by AL-V2): the set partial from here, the rest not applied | a block this row refuses that holds a `return`: the set partial from here and the statements after it not applied (they may not run); any other condition, a loop, a `try` AL-C3 does not read, another `with`, a helper call AL-C2 does not read: what the statement can change is partial as AL-C7 scopes it; a block that may end `upgrade()` adds what the statements after it can change | inferred | AL-A1 | implemented |
| AL-C2 | a guard helper: `if [not] <helper>(<args>)` where `<helper>` resolves (one level, through the revision's module or upgrade() scope and the structural import rules) to a gate AH helper whose body is one of the closed forms `[v = sa.inspect(conn)] return name in v.get_table_names()`, `[v = sa.inspect(conn)] return v.has_table(name)` or `[v = sa.inspect(conn)] return col in [c["name"] for c in v.get_columns(table)]` (`v` may be written inline as `sa.inspect(conn)`), called with the bind (`op.get_bind()` or a local bound to it) and str literals or AL-K4 constants | the helper read as the inspector call it wraps: a fresh inspector reads the state now, so the guard is decided from the state when the set is still exact (no set-level reason, the table not one an unread block may have created, no view of that name); a column check needs the table held with its column list known (no reason that may have changed its columns: a key, index, foreign key or column attribute the pass does not read leaves it known); the branch taken, its records inferred | another helper body (an index or constraint check, a default parameter, an engine of its own, a second level of calls), another argument, a table or column the state cannot answer: AL-C1's refusal | inferred | AL-A1 | implemented |
| AL-C3 | `try` statements: a `try` with only a `finally` clause, or whose every `except` clause ends in an unconditional `raise` after statements that only log or pass (`print`, `logging.*`, a module-level `logging.getLogger(...)` logger, Revision 4: a logging method (`debug`, `info`, `warning`, `warn`, `error`, `exception`, `critical`, `log`) of the module's stable, unconditional import of a name `logger`, `pass`) | under AL-V2 the upgrade completed, so no error reached Alembic: the body ran to its end, then the `else` and `finally` blocks; all are read as plain statements | a `try` whose `except` clauses only log or pass (an error may have been swallowed part-way): inferred tier, the body, `else` and `finally` read as inferred records under AL-A2 (operations in them that other rows refuse stay refused); any other handler: AL-C1's refusal | fact; inferred | AL-V2; AL-A2 | implemented |
| AL-C4 | reflection guards: a local of the function bound to `[<v>["name"] for <v> in <insp>.get_columns(<t>)]` (or a set comprehension, or `get_unique_constraints` / `get_indexes`), or to `<insp>.get_unique_constraints(<t>)` / `<insp>.get_indexes(<t>)`, where `<insp>` is an AL-C1 inspector local or `sa.inspect(<bind>)` written inline and `<t>` a str literal or AL-K4 constant; conditions `<str> [not] in <local>` over a name list and `[not] any(<v>["column_names"] == [<str>, ...] for <v> in <local>)` over a constraint or index list, with `and`, `or`, `not` | decided from the state when the read happened (an inspector caches what it reads, so the table's catalog must be the same when the inspector was made as at the read; a fresh inspector reads the state now): the branch taken, its records inferred | a table not held, one an unread block may have created, a relation of that name, a set-level reason; for columns, a table whose column list may have changed; for constraints and indexes, a table whose columns, unique constraints or indexes may have changed; a name or column list the other list holds on some dialect (Postgres lists a unique constraint's index among the indexes, MySQL a unique index among the unique constraints), a name test on a table with a constraint or index named by the dialect: AL-C1's refusal | inferred | AL-A1 | implemented |
| AL-C5 | a `for` statement whose iterable is a list or tuple written inline, or an AL-K4 tuple constant, whose elements are literals or lists and tuples of literals (AL-K4 constants read as their value), whose target is a name or a tuple of names the elements unpack into, and whose body has no `break` or `continue` and does not assign the target | the body read once per element in order with the target bound to the element (its names read as literals, as AL-K4 constants are), then the `else` block; the target keeps the last element after the loop | any other `for`: AL-C1's refusal (an iterable that calls a function other than a pure method makes the set partial) | fact | - | implemented |
| AL-C6 | a call statement of a function the revision module defines once (gate AI), unconditionally, undecorated and synchronous, with plain parameters, called from `upgrade()` (one level) with literal arguments (literals, lists and tuples of literals, AL-K4 constants, AL-C5 targets) that match its parameters | the function's body read in place, with its parameters bound to the arguments as literals and its own locals (a parameter bound again: AL-K4); a `return` ends the function only | another definition (a default, a star or keyword-only parameter, async, decorated, conditional, defined twice), a non-literal argument, a body that calls a function other than an operation, a read-only call or a SQLAlchemy constructor (a second level), a call from inside such a function: what the call can change is partial as AL-C7 scopes it (the function's body) | fact | - | implemented |
| AL-C7 | the scope of a statement the pass does not read (Revision 4): an AL-C1 refusal, an AL-C6 refusal, a call no other row reads; its forms walked as "Scope audit" lists, through `if`, `while`, `for`, `try` and `with` blocks and the module's own functions (gate AI, three levels, no recursion); a block that may end `upgrade()` adds the statements after it (and the rest of an enclosing loop) | Revision 6: the arguments of `print` and of a logging call, the elements of a tuple or list and a returned value are walked too, so an operation inside one is never ignored; each table a literal name names partial at the level its forms can change: column attributes (`alter_column` without a rename, `CREATE STATISTICS`), keys and indexes (index and constraint operations, `CREATE INDEX`, `ALTER INDEX`, `DROP INDEX`), or anything; what a drop or rename may remove and what an attribute change may change is no longer claimed (a column it may drop or rename and an index it may drop are not emitted, the keys it may drop and the attributes it may change are unknown; Revision 5: a foreign key of any table whose target table or column may be gone is not linked, its columns list `references` in `unknown_facts` and its table is partial; the reason of a table that may have been dropped or renamed says so, a later guard on it is not decided, and a later create of its name replaces it); a name not held: the table list open; an index or constraint operation on a computed table name: every held table partial at that level; a form the audit proves changes nothing (no database access, a read, a data statement): no reason; inferred tier: a condition calling the application's own code read as calling nothing (AL-A3) | a form outside the audit, a computed name of another operation, literal SQL on an unknown target, code that may run DDL: the set partial from here, and no fact of a table held then is claimed any more (Revision 4: they may all have changed); a session statement of AL-O8: as AL-O8 | fact; inferred | -; AL-A3 | implemented |
| AL-P1 | provable failures: a missing parent revision or a revision cycle (Alembic refuses the set); an operation on a table or column the state proves absent, a duplicate create | a set diagnostic (`schema_migration_failure`); the later revisions are not applied (their `applied` null) and every table is partial an operation after a set-level reason, or on a table an unread statement or parallel revisions may have changed the existence of (Revision 5): partial, no failure; Revision 6: nor on a table that is partial already (the state may differ from the one the operation ran on), and inside a `try` whose handlers only log the error is caught: the set partial from there, the upgrade goes on | fact | AL-V2 | implemented |
| AL-U1 | `op.invoke`, `op.run_async`, `op.register_operation`, `op.implementation_for`, `op.create_module_class_proxy`, `op.context`, any method outside the audit (registered names; alembic_utils operations that AL-U2 does not read, and every alembic_utils operation of a set whose lockfile does not pin alembic-utils 0.8.x) | none | always: the set partial from here | - | - | implemented |
| AL-U2 | alembic_utils entity operations of a set whose governing `uv.lock` (the nearest in the ini's directory or above) pins exactly one alembic-utils version, 0.8.x, from PyPI: `op.create_entity(e)`, `op.replace_entity(e)`, `op.drop_entity(e[, cascade=False])` where `e` is an audited constructor ("alembic_utils audit") with literal arguments, written inline or bound to a local of `upgrade()` (the constructor runs no SQL) | per the audit: functions, triggers, policies and grants change no table, column, key or index; an extension leaves the table list open; a view or materialized view is no table, and a held table of its name becomes partial | another class, a non-literal argument, another keyword, `cascade=True` (a cascaded drop removes dependent defaults, constraints, indexes or columns), a `replace_entity` of an extension (not implemented by alembic_utils), entity text the SQL lexer does not read as one statement (a definition that holds a second statement would run it): the set partial from here | fact | - | implemented |
| AL-D | any other form, `create_table_comment`, `drop_table_comment`, `create_exclude_constraint`, a `**kwargs` call, an operation-only method on a batch | nothing; the set partial from that operation on | always | - | - | implemented |

## Records

- **Migration** (one per revision, in Alembic's order): `tool: alembic`,
  `set` (the script directory), `package` (the alembic.ini), `dialect:
  unknown`, `revision`, `down_revision`, `branch_labels`, `order`,
  `parallel`, `applied` (null after a provable failure), `statements`,
  `modeled` (operations applied), `opaque` (statements not read),
  `inferred_operations`, `set_opaque_statements`, `assumptions` (the list of
  `{id, text}` the set's facts rest on) and `table_list_open` (why the set
  may hold tables it does not list).
- **Table, column, db_index**: the shared records of the SQL front end
  ([schema.md](schema.md)), with `dialect: unknown`; a partial table's
  reasons carry the row. A column adds `type_written` and `unknown_facts`
  (the facts left null because the dialect decides them). A table lists in
  `assumptions` what every fact of it rests on. What rests on the inferred
  tier is marked as "Tiers" says.
- **Alters edges**: a migration alters a table when an operation or literal
  SQL on it is read as run. A statement whose execution is not decided adds
  a reason that names the migration, not an edge (Revision 6).
- **Facts a statement may have removed** (Revision 4): a column a
  statement the pass did not apply may have dropped or renamed, and an
  index it may have dropped, are not emitted; keys it may have dropped
  (`primary_key`, `unique_keys`, foreign keys) and attributes it may have
  changed (nullability, `type_written`) are unknown. A set-level reason
  does this for every table held then.
- **Unknown positions and targets** (Revision 5): a column whose place
  depends on a SQLite batch or on the order of parallel revisions has a
  null `position`, listed in `unknown_facts`; a foreign key whose target
  may have been renamed or dropped has an unknown `references` and no edge
  to the target.
- **Diagnostics**: `schema_model_migrations` "<ini>: Alembic script
  directory (read): <dir>" for every read set (the Schema view drops its
  "found, not read" marker for that directory), `schema_alembic_unread` for
  a refused set, `schema_migration_failure` for AL-P1 and for a revision a
  dialect refuses.

## Tiers

A fact is proven under AL-V1 to AL-V6 alone. What also rests on AL-A1, AL-A2
or AL-A3 is inferred, and the stored records say so (Revision 6;
`TestAlembicTiers` reads them after the set's records were merged and
ingested):

- **A whole record**: a table, column or index an operation under the
  assumption made or renamed, everything of a table so marked, every record
  of a set that rests on AL-A3, and what the branch a guard did not take
  would have dropped. It carries `tier: inferred`, `assumes` (the ids),
  `evidence` and `adjudicated`.
- **One fact of a proven record**: what an operation under the assumption
  changed on a table or column made without it. The record keeps its own tier
  and lists the fact in `inferred_facts`, a map from the fact to its
  `assumes`, `evidence` and `adjudicated`: of a table `columns` (which columns
  it has), `primary_key`, `unique_keys` and `indexes`; of a column `nullable`,
  `type_written`, `references`, `primary_key` and `unique`.
- **Edges**: a `contains` edge to a marked record, a `foreign_key` edge of a
  marked key or between marked records, and an `alters` edge of a marked table
  or of a migration whose every operation on the table rests on an assumption
  are `provenance: inferred`.

The confidence is the evidence band of the exact assumption set, by the rule
of the CLI and tool entry points ([ADR 0103](../adr/0103-cli-and-tool-table-entry-points.md)):
30 or more claims checked against real code, all correct, "checked" (the
Wilson lower bound capped at 0.9); 5 to 29 "limited" (capped at 0.6); fewer
"unchecked" (0.3).

| assumptions | claims checked, all correct | band | confidence |
|---|---|---|---|
| AL-A1 | 2 | unchecked | 0.3 |
| AL-A3 | 93 | checked | 0.9 |
| AL-A1 and AL-A3 | 2 | unchecked | 0.3 |
| AL-A2, any other combination | 0 | unchecked | 0.3 |

The claims come from one public repository, polar. Only claims the front end
still makes count: 45 more on AL-A1, of langflow and all correct, are of
records it no longer makes.

## alembic_utils audit

Every public entity class of alembic_utils 0.8.8 with the SQL its
operations run and its effect on the records the pass claims
(`TestAlembicUtilsAudit` keeps this table and the Go audit 1:1).
`drop_entity` with `cascade=True` is refused for every class.

| class | module | create_entity | replace_entity | drop_entity |
|---|---|---|---|---|
| PGExtension | alembic_utils.pg_extension | list (CREATE EXTENSION; the extension may create tables) | refuse (not implemented) | none (DROP EXTENSION) |
| PGFunction | alembic_utils.pg_function | none (CREATE FUNCTION) | none (CREATE OR REPLACE FUNCTION) | none (DROP FUNCTION) |
| PGTrigger | alembic_utils.pg_trigger | none (CREATE [CONSTRAINT] TRIGGER) | none (DROP TRIGGER IF EXISTS, CREATE TRIGGER) | none (DROP TRIGGER) |
| PGView | alembic_utils.pg_view | relation (CREATE VIEW) | relation (CREATE OR REPLACE VIEW, else DROP and CREATE VIEW in a DO block) | none (DROP VIEW) |
| PGMaterializedView | alembic_utils.pg_materialized_view | relation (CREATE MATERIALIZED VIEW) | relation (DROP MATERIALIZED VIEW IF EXISTS, CREATE MATERIALIZED VIEW) | none (DROP MATERIALIZED VIEW) |
| PGPolicy | alembic_utils.pg_policy | none (CREATE POLICY) | none (DROP POLICY IF EXISTS, CREATE POLICY) | none (DROP POLICY) |
| PGGrantTable | alembic_utils.pg_grant_table | none (GRANT) | none (REVOKE, GRANT) | none (REVOKE) |

## Literal SQL audit

The forms of row AL-O11, each with the PostgreSQL 17 `gram.y` production
it was read against and what that production can change
(`TestAlembicNoEffectAudit` keeps this table and the Go audit 1:1 and
checks each form, and the forms next to it that stay AL-O8, on example
statements). A sequence's `OWNED BY` (a dependency a later drop follows)
and `ALTER TABLE ... SET DEFAULT` are not in the list.

| form | production | changes |
|---|---|---|
| CREATE SEQUENCE | CreateSeqStmt | a sequence relation and its parameters |
| CREATE [OR REPLACE] FUNCTION | CreateFunctionStmt | a function (not run when created) |
| CREATE [OR REPLACE] PROCEDURE | CreateFunctionStmt | a procedure (not run when created) |
| CREATE [OR REPLACE] [CONSTRAINT] TRIGGER | CreateTrigStmt | a trigger (runs on later data statements) |
| ALTER TABLE SET (...) | AlterTableStmt: SET reloptions | storage parameters |
| ALTER TABLE RESET (...) | AlterTableStmt: RESET reloptions | storage parameters |
| COMMENT ON | CommentStmt | a comment |
| GRANT | GrantStmt, GrantRoleStmt | privileges |
| REVOKE | RevokeStmt, RevokeRoleStmt | privileges |

## Scope audit

The forms row AL-C7 reads in a statement the pass does not read, with what
each can change (`TestAlembicScopeAudit` keeps this table, the Go audit and
the level of each operation 1:1). Any other form may change any table.

| form | scope |
|---|---|
| `op.<operation>(...)` with a literal table name (AL-O1..AL-O7, AL-O10) | that table at the operation's level; a drop or rename also no longer claims what it may remove |
| `op.<operation>(...)` of the levels below with a computed table name | every held table at the operation's level; `create_table`, `drop_table`, `rename_table`, `add_column`, `drop_column` and an `alter_column` rename: any table |
| `op.execute`, and `execute`, `scalar`, `scalars` or `exec_driver_sql` of the bind, with literal SQL (a literal, an AL-K4 f-string, `sa.text(...)`, `.bindparams(...)`, or a local bound to `sa.text("<literal>")`) | per statement: a data statement or another session setting none (every table once the set defined code that may run DDL); `COMMENT`, `GRANT`, `REVOKE` none; `CREATE INDEX ... ON <t>` the keys of t; `CREATE STATISTICS ... FROM <t>` the attributes of t; `ALTER INDEX` and `DROP INDEX` without `CASCADE` the keys of the tables that index name may be on (every table when the set never named it); `ALTER TABLE <t>` as AL-O8 reads it t; a change of `search_path`, role or session authorization any table and the schema of later names; any other statement any table |
| `op.get_bind`, `op.get_context` (and its `autocommit_block`), `op.f`, `op.inline_literal`, `op.bulk_insert`, an inspector's `get_*` and `has_table`, `sqlalchemy.inspect`, an AL-C2 guard helper, the methods that read a result (`fetchall`, `scalar`, `all`, ...) | none (`op.bulk_insert`: any table once the set defined code that may run DDL) |
| `print`, `logging.*`, a module `logging.getLogger(...)` logger, the module's imported `logger` (AL-C3), a local bound to such a logger's method | none |
| SQLAlchemy and SQLModel constructors and their generative methods, the expression functions of `sqlalchemy`, `create(<bind>)` of a local bound to an `Enum` (CREATE TYPE), pure builtins, str, dict and list methods | none |
| `warnings.catch_warnings`, `warnings.filterwarnings`, `warnings.simplefilter`, `warnings.warn`, `time.time`, `time.perf_counter`, `time.monotonic`, `json.loads`, `json.dumps`, `re.compile`, `re.match`, `re.search`, `re.fullmatch`, `re.sub`, `re.findall`, `uuid.uuid4`, `uuid.UUID` | none |
| a call of a function the revision module defines (gate AI), up to three levels, no recursion | the scope of its body, its parameters bound to the call's literal and `op.f` arguments and to the bind, inspector, context, sql and enum locals it is passed; the others unknown |
| a call of the application's own code (a stable module-level import resolving to a module of the repository) with literal arguments, in an `if` or `while` condition | none under AL-A3: every record of the set rests on it; the module names it may rebind are no longer read (AL-K4) |
| literal, name, tuple, list, dict, f-string and operator values; `import`, `pass`, `break`, `continue`, `raise`, `return`; an assignment, a tuple or augmented assignment of such values | none (the calls they hold are scoped) |
| `if`, `while` and `for` over conditions and iterables of the forms above; `try`; `with` the autocommit block, a batch block or a call of the forms above | the scope of their blocks; a `for` over a list or tuple written inline or a module tuple constant once per element, the target bound to the element's literal parts |

Operation levels: `alter_column` without `new_column_name` and the block of
`batch_alter_table` (with only `schema` and `recreate`) change column
attributes; `create_index`, `drop_index`, `create_unique_constraint`,
`create_foreign_key`, `create_check_constraint`, `create_primary_key` and
`drop_constraint` keys and indexes; `add_column`, `drop_column`,
`create_table`, `drop_table`, `rename_table` (both names) and an
`alter_column` rename anything. The audited calls that cannot reach the
connection are `warnings.catch_warnings`, `warnings.filterwarnings`,
`warnings.simplefilter`, `warnings.warn`, `time.time`, `time.perf_counter`
and `time.monotonic`; SQLAlchemy constructors are the classes of the public
`sqlalchemy` and `sqlmodel` packages, `sqlalchemy.func.*` and the
constructors of AL-K2 (`sqlalchemy.event` excluded), with their generative
methods (`bindparams`, `where`, `values`, ...).

## Operations audit

Every public method of `alembic.operations.Operations` (O) and
`BatchOperations` (B) at 1.18.5, 1.19.2 and 1.20.1, with its row. The three
releases have the same names and parameters; `TestAlembicContract` keeps this
table, the Go table and the contract rows 1:1.

| method | on | row |
|---|---|---|
| add_column | O, B | AL-O3 |
| alter_column | O, B | AL-O4 |
| batch_alter_table | O, B | AL-O10 |
| bulk_insert | O | AL-O9 |
| context | O, B | AL-U1 |
| create_check_constraint | O, B | AL-O6 |
| create_exclude_constraint | O, B | AL-D |
| create_foreign_key | O, B | AL-O6 |
| create_index | O, B | AL-O5 |
| create_module_class_proxy | O, B | AL-U1 |
| create_primary_key | O, B | AL-O6 |
| create_table | O | AL-O1 |
| create_table_comment | O, B | AL-D |
| create_unique_constraint | O, B | AL-O6 |
| drop_column | O, B | AL-O3 |
| drop_constraint | O, B | AL-O7 |
| drop_index | O, B | AL-O5 |
| drop_table | O | AL-O2 |
| drop_table_comment | O, B | AL-D |
| execute | O, B | AL-O8 |
| f | O, B | AL-O5 |
| get_bind | O, B | AL-C1 |
| get_context | O, B | AL-O9 |
| implementation_for | O, B | AL-U1 |
| inline_literal | O, B | AL-O9 |
| invoke | O, B | AL-U1 |
| register_operation | O, B | AL-U1 |
| rename_table | O | AL-O2 |
| run_async | O, B | AL-U1 |

A method name outside this list on `op` is a registered plug-in (AL-U1).

## Oracle

`scripts/oracle/alembic/run.py` runs `alembic upgrade heads` online on
fixtures only (never on a corpus): a scratch SQLite file and a fresh database
on a scratch Postgres 17 cluster, with the harness's own `env.py` (the
fixture's is read as text for a literal `version_table` and an imported
`target_metadata` only) and
`transaction_per_migration`, recording through `on_version_apply` the order
Alembic applied the revisions and the catalog after each one, without the
version table. Offline `--sql` mode is not used: it refuses a SQLite batch
without `copy_from`. `TestAlembicOracle` (skipped unless
`GRAPHVEIN_ALEMBIC_ORACLE` names the dumps) checks that every applied order
is a linear extension of the claimed graph and that every revision with a
fixed position has it; `TestAlembicOracleCatalog` compares the tables the
pass claims after each revision with the catalog Alembic left (tables,
columns and their order, nullability, primary keys, named unique
constraints, indexes, foreign keys with their targets and `ON DELETE`; a
complete table also has no catalog index or foreign key it does not
claim). Any disagreement is a precision stop.

First run (Alembic 1.18.5, 1.19.2 and 1.20.1, SQLAlchemy 2.0.51, SQLite and
Postgres 17): 51 applied revisions over three fixture sets, no
disagreement. The runs also confirmed that Postgres refuses an inline
foreign key to a table created later in the same revision (SQLite accepts
it) and that the version table named by a literal `version_table` is the
only table the bookkeeping adds.

Second run (the same pins, a fourth fixture set exercising the
operations): 69 applied revisions in order and the catalog after 57 of
them (both dialects, three releases) compared, no disagreement.

Third run (Revision 2; the same pins plus alembic_utils 0.8.8 with flupy
1.2.4 and parse 1.22.1, the releases polar locks): two more fixture sets,
one with module constants, `op.f` constraint names, guard helpers in a
helper module and in the revision, an import inside `upgrade()` and `try`
statements (re-raising, `finally` only, and only logging under AL-A2), and early returns (both dialects), one with alembic_utils extensions, functions,
triggers, views, materialized views and policies created, replaced and
dropped (Postgres; SQLite refuses `CREATE EXTENSION`, the first
operation). The harness puts each set's ini directory on `sys.path`, as
alembic run there finds the helper modules, and the catalog now holds the
primary key's name. 105 applied revisions in order and the catalog after
93 of them compared, no disagreement; a flipped helper decision and an
unread `try` body each produced the expected disagreements.

Fourth run (Revision 3; the same pins): two more fixture sets, one with
fixed loops over inline lists and tuple constants, helpers of the revision
module called with literal arguments (inside a loop too), column, unique
constraint and index guards read through an inspector and inline
`sa.inspect(conn)`, and a column guard on a table partial for its index
(both dialects), one with the literal SQL of AL-O11 (a sequence, a
PL/pgSQL trigger function and its trigger, storage parameters set and
reset, a comment, a grant and a revoke, a procedure, then data statements
and `bulk_insert`; Postgres, SQLite refuses `CREATE SEQUENCE`). 129
applied revisions in order and the catalog after 117 of them compared, no
disagreement; an inverted name-list decision and a loop that skips its
last element each produced the expected disagreements.

Fifth run (Revision 4; the same pins): four more fixture sets, `scope`
(the scope forms of AL-C7, both dialects), `session` (`SET search_path TO
pg_temp, public`, Postgres), `pgscope` (literal SQL scoped to one table,
Postgres) and `unknown` (a call of another module's function, both
dialects). 210 applied revisions in order and the catalog after 198 of
them compared, no disagreement. Mutation checks, each producing the
expected disagreements: named scopes dropped (133 lines), the level of an
operation on a computed name dropped (7), the session statement's later
operations applied (10), the statements after a block that may end
`upgrade()` not scoped (13), `search_path` read as no effect (10), the
facts a statement may remove still claimed (25), an unknown method call
read as changing nothing (7). The `session` run also shows that a
session `SET` reaches the next revision of the same invocation.

Sixth run (Revision 5; the same pins): the fixture root
`testdata/alembic-edge`, one set per rule of the revision, added; the
harness follows a fixture env.py's `from <module> import <name> as
target_metadata` line, runs a set's `oracle.sql` on its Postgres database
before the first revision (a function a database image brings), and the
comparison now also takes the claims a set emits after its last revision,
whatever the order of its parallel revisions. 507 applied revisions
compared in order, the catalog after 459 of them and at the heads of 186
runs (one per set, dialect and release): no disagreement. Not compared:
three sets the pass refuses (`pin_old`, `globals_module`, `revision_rebound`) and the revisions
a dialect cannot run. Mutation checks: removing any of thirteen of
the revision's rules makes the oracle or the edge golden fail.

Seventh run (Revision 6; the same pins): 36 more edge sets, one per rule and
form, and random sets. `scripts/oracle/alembic/fuzz.py` writes them: a seed
gives a chain of two to five revisions or a fork and its merge, of plain and
batch operations, inspector guards, `if_exists` and `if_not_exists`, shared
index names, and operations written as a printed, returned or tuple value.
`TestAlembicOracleRandom` (skipped unless `GRAPHVEIN_ALEMBIC_ORACLE_RANDOM`
names roots and dumps) compares them; the comparison also counts the unique
keys of a complete table and takes `ON DELETE` both ways. 846 applied
revisions of the fixtures compared in order, the catalog after 726 of them
and at the heads of 339 runs; of 3,300 random sets (seeds 1 and 11 linear, 2,
12 and 31 fork; Alembic 1.20.1, seeds 1 and 2 also at the other two releases)
the catalog after 14,648 applied revisions and at the heads of 2,746 runs: no
disagreement, and 66% of the random tables are claimed complete.

Only SQLite and Postgres are run. The dialect-independent reading of MySQL
and SQL Server (AL-O4) rests on the SQL Alembic renders for them, read in
its source; MySQL also makes an index for each foreign key, which an index
list of a complete table does not name.

## Known gaps

- A literal `sqlalchemy.url` is not read; every set's dialect is unknown,
  and literal SQL is lexed but not applied with the Postgres rules.
- alembic_utils is read only where a `uv.lock` pins 0.8.x (a Poetry or
  pip lockfile, a requirements pin or a stale lock is not read); other
  registered plug-ins make the set partial.
- Guard helpers are followed one level and only in the closed forms of
  AL-C2; foreign-key and check-constraint reflection, the full dictionaries
  of `get_columns` (types and nullability depend on the dialect) and name
  lists built in two steps stay AL-C1.
- Literal SQL outside AL-O8 and AL-O11 (`DROP SEQUENCE`, `DROP FUNCTION`,
  `%` or `.format` text, an f-string with a field AL-K4 does not read)
  makes the set partial.
- A function in a column's `server_default` that a later row write runs is
  read as AL-V2 assumes: it changes no schema.
- A session statement stops the set's later operations for the rest of
  the set: the pass does not know where one `alembic upgrade` invocation
  ends, so a setting that a later invocation would not see is assumed to
  hold (the setting the set already uses, such as a `SET search_path` to
  the default, is not told apart).
- The scope walker does not unroll a loop over a local list, follow a
  method of an instance of the application's classes, or read
  `conn.dialect.name` checks; such statements keep a set-level reason.
- Loops over dict constants or `.items()`, list constants, and helpers
  that query the catalog with raw SQL (`pg_index`, `pg_constraint`) or take
  keyword-only parameters are not read (AL-C7 scopes them).

- Configuration in `pyproject.toml` (`[tool.alembic]`, Alembic 1.16+) and
  `version_locations` are not read; such sets keep the "found, not read"
  marker.
- A name of a naming convention is unknown when env.py takes its metadata
  from a call or from the running application (Flask-Migrate's template
  does): only `op.f` names are claimed there.
- The function rule reads calls; an operator, cast or view of an extension
  that runs a function is not seen.
- Several heads are ordered and kept; the operation front end decides which
  tables parallel revisions make partial.
