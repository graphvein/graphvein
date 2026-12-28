# ADR 0111 - Alembic revision payload and front end

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-20

## Context

Graphvein shows Alembic sets as "Alembic migrations found, not read yet".
Alembic is the migration tool of most SQLAlchemy and SQLModel projects
(fastapi's template, langflow, redash, polar); its revisions are Python
modules whose `upgrade()` functions call Alembic's operations API. The
schema pass (ADR 0047, ADR 0051) reads SQL migration sets at link time
from the retained sources; it has no Python parser, and the Python
extractor's model payload (ADR 0053, ADR 0060) holds model syntax only.

A census of four public sets (the T101 task record (internal): fastapi 5
revisions, langflow 119, redash 28, polar 213) found every revision bound
with a literal `revision` and `down_revision`, one head per set, 13 merges in
langflow and 1 in redash, 13 langflow revisions without an `op` import (12
of them merges; one langflow revision binds `down_revision` twice, the same
value), about 2,000
calls of the audited operations API (`op.get_bind()` included), 17 calls of
a registered plug-in (`op.create_entity`, polar), and control flow in
`upgrade()` concentrated in langflow (102 of 119 bodies, mostly checks of the
existing schema before an operation) and polar (autocommit blocks and
`try` around concurrent index builds).

## Options considered

1. **Parse revision files at link time inside the schema pass.** Needs a
   Python parser in a link-time pass, reparses every revision on every
   index, and duplicates the extractor's expression reduction.
2. **A parse-time Alembic payload in the Python facts (chosen).** The
   Python extractor already parses every file; a small reduced payload,
   cached with the file, lets the schema pass order revisions and apply
   operations without reparsing.
3. **Widen the model payload (ADR 0053).** Couples Alembic to the model
   payload version that SQLAlchemy work changes in the same release.

## Decision

- A new cached payload `PythonFacts.Alembic` (version 1, its own version
  constant), captured under gate AG: an absolute `alembic` import or a
  module-level `down_revision` assignment. It holds the module-level
  revision bindings, each module-level `upgrade()` body reduced to a
  closed set of statement kinds (calls with reduced arguments, assignments,
  with/if/for/while/try blocks with nested statements, other), and the
  `context.configure(...)` calls of an environment script. A parse-time
  cache change: extractors-70.
- The schema pass discovers Alembic sets from the retained `alembic.ini`
  files (literal `script_location`, `%(here)s`; Flask-Migrate's default
  `migrations/` layout), lists each versions directory, and orders the
  revisions from the payloads (row AL-K1 of docs/extract/schema-alembic.md):
  parents before children, revisions whose order Alembic may vary marked
  parallel; sets Alembic refuses (missing parent, cycle) are provable
  failures (AL-P1).
- The operation front end (rows AL-K2 to AL-U1) feeds the shared schema
  state of the SQL front end and emits the same records with `tool:
  "alembic"`. Facts come only from the audited operations with literal
  arguments; control flow that checks the existing schema becomes inferred
  records under the named assumption AL-A1 (text in the contract page,
  approved by the developer 2026-12-20); everything else is partial with its row.
- The oracle (`scripts/oracle/alembic/run.py`) runs `alembic upgrade heads`
  online on fixtures only, with its own `env.py`, on SQLite and Postgres 17.

### Revision 1: the operation front end

- The front end applies the operations to the shared schema records of the
  SQL front end (table, column, index, key and foreign key) without the
  Postgres `apply` of SQL statements, and the shared emitter writes them;
  migration records are one per revision with `tool: alembic`, the set's
  assumption list and why the table list may be open.
- The dialect is unknown on every set (the URL is set at run time); only
  dialect-independent facts are claimed (approved by the developer
  2026-12-20). A column record leaves `type`, `default`, `identity` and
  `generated` null, lists them in `unknown_facts` and adds `type_written`.
  Literal SQL is lexed by the SQL front end but not applied with its
  Postgres rules: data statements make no fact, a statement on a named
  table makes it partial, anything else the set.
- A revision a dialect refuses (F9 on Postgres, F11 on SQLite) is reported;
  under AL-V2 the facts are those of the dialects on which it succeeds.
- The inferred tier (AL-C1 under AL-A1, approved 2026-12-20) decides guards
  on the inspector's table names and `has_table` from the state at the time
  the inspector read it; records it creates carry `tier: inferred` and an
  inferred `contains` edge (confidence 0.3 until adjudicated).
  `if not op.get_context().as_sql:` is read under AL-V6 ("migrations run
  online, not as an offline SQL script", approved 2026-12-20) and the
  autocommit block as its body (Alembic's own behaviour at the three
  releases).
- Payload version 2 keeps the compacted text of a `with` statement's
  context expression and of an assignment value that reduces to `other`
  (still the shared extractors-70 bump).
- SQLAlchemy `Column(...)` reading stays behind one function
  (`alembicColumn`), so the shared SQLAlchemy model reader can replace it.
- The Schema view drops its "found, not read" marker for a script directory
  the pass read (a `schema_model_migrations` diagnostic names it), treats
  an Alembic set of unknown dialect as modeled, and shows the set's
  assumptions.

### Revision 2: coverage on real sets

- **Payload version 3** (still the shared extractors-70): gate AH keeps the
  short module-level helpers whose body reads a SQLAlchemy inspector, in
  revision files and in any file that imports sqlalchemy (such a file
  outside gate AG carries a payload with the helpers only); a `try`
  statement keeps its `except`, `else` and `finally` clauses apart;
  `return` statements keep their expression text.
- **Module constants (AL-K4).** A name the revision module binds once,
  unconditionally and outside a `try`, to a str literal, and that
  `upgrade()` neither assigns nor imports, reads as that literal.
- **Guard helpers (AL-C2).** A helper the revision calls, resolved one
  level through the Python module resolver (the index now passes it to the
  schema pass), is read as the inspector call it wraps when its body is
  one of three closed forms (table names, `has_table`, a table's column
  names). It builds a fresh inspector, so the guard is decided from the
  state at the call under AL-A1, as a direct inspector guard is (the ADR
  0019 precedent of following a helper one level). Index, constraint and
  foreign-key checks stay unread.
- **try statements (AL-C3).** A `try` with only `finally`, or whose
  handlers log and re-raise, is read as plain statements: under AL-V2 no
  error reached Alembic. A `try` whose handlers only log or pass could
  have swallowed an error part-way; its blocks are read as inferred
  records under AL-A2 ("the statements in the try block at `<file:line>`
  ran without error", approved by the developer 2026-12-20).
- **Early returns.** A `return` the reading reaches ends `upgrade()`; a
  refused block that holds one stops the reading of the revision (the set
  partial); a decided guard whose other branch returns makes the rest of
  the body inferred.
- **alembic_utils (AL-U2).** The entity operations of alembic_utils 0.8.8
  were audited (every entity class and the SQL each operation renders).
  Where the `uv.lock` governing a set pins alembic-utils 0.8.x from PyPI,
  functions, triggers, policies and grants change no claimed record, an
  extension opens the table list, and a view or materialized view is no
  table (a held table of its name becomes partial). A cascaded drop, an
  unimplemented replace, non-literal arguments or entity text that the SQL
  lexer reads as more than one statement keep AL-U1's marker. Reading the
  lockfile instead of assuming a version keeps this a fact tier without a
  new assumption; a set without such a lock keeps AL-U1.
- **A base made outside the set (AL-K5).** A root revision that alters a
  table no revision created (redash: the application runs `create_all`,
  then `stamp`) is no provable failure: the set is partial from there with
  a reason that names `env.py`'s `target_metadata`, the models the
  SQLAlchemy front end reads. No fact comes from such a set.
- Constraint names written as `op.f("<name>")` are taken verbatim (as
  index names already were); `RESET` is a session statement (AL-O8).
- Oracle: a guards set (both dialects) and an alembic_utils set (Postgres)
  added; zero disagreements.

### Revision 3: set-level blockers on real sets

- **Literal SQL without effect (AL-O11).** Statements the SQL front end
  recognises exactly as `CREATE SEQUENCE` (without `OWNED BY`), `CREATE
  [OR REPLACE] FUNCTION / PROCEDURE`, `CREATE [CONSTRAINT] TRIGGER`,
  `ALTER TABLE ... SET (...)` / `RESET (...)` on a held table, `COMMENT
  ON`, `GRANT` and `REVOKE` were audited against the Postgres 17 grammar:
  none changes a table, column, key or index the set claims, and a
  statement whose effect cannot touch a claimed record is no blocker (the
  rule this revision applies, pending the developer's review).
  A sequence's `OWNED BY` and `ALTER TABLE ... SET DEFAULT` stay AL-O8.
- **Code the set defines.** A function or trigger can run DDL when a later
  data statement runs it. Routine bodies are read as the SQL front end
  reads them (its P12 inventory): a body that runs no DDL, and a trigger on
  such a function, change no schema; any other makes later data statements,
  `bulk_insert`, operations whose literal SQL calls the routine on existing
  rows and alembic_utils materialized views set-level reasons. This also
  closes a Revision 2 gap: alembic_utils functions and triggers (AL-U2)
  now feed the same rule.
- **Reflection guards (AL-C4).** Column, unique-constraint and index lists
  read through an inspector (a local, or `sa.inspect(conn)` inline) and
  `in` / `any(... == [...])` conditions over them are decided under AL-A1,
  like table guards. An inspector caches its reads, so a read is decided
  only when the table's catalog is the same as when the inspector was made.
  Dialects list unique constraints and indexes differently; a name or
  column list one dialect would list in the other list is not decided.
  Partial reasons are split by what they may change: a key, index or
  column attribute the pass does not read leaves the column list known (a
  column guard, AL-C2 and AL-C4, is still decided); an attribute alone
  (an unread `alter_column` keyword, a refused block whose only operations
  on the table are `alter_column` without a rename) leaves keys and
  indexes known too.
- **Fixed loops (AL-C5) and the revision module's helpers (AL-C6).**
  Payload version 4 keeps loop targets and iterables, list and tuple
  constants, and the revision module's own functions (gate AI). A loop
  over a literal sequence or a tuple constant is read once per element; a
  call of a module function with literal arguments is read as its body with
  the parameters bound, one level deep (the ADR 0019 precedent), and only
  when the body calls nothing but operations, read-only calls and
  SQLAlchemy constructors.
- **The shared Column reader.** `Column(...)` is read by the SQLAlchemy
  front end's `ColumnReader` (ADR 0110) without its type argument (AL-V3
  keeps the written type as text). On the fixtures and the four corpus sets
  every record is identical to the local reading; the reader's stricter
  rule (a primary key written `nullable=True` has a per-dialect
  nullability) is covered by a forms fixture.
- `<batch>.f("<name>")` names are taken verbatim, as `op.f` names are.
- Oracle: a loops set (both dialects) and a literal SQL set (Postgres);
  zero disagreements.

### Revision 4: scoped blockers and session statements

- **Session statements (a precision fix).** Since Revision 2 a
  `SET search_path`, `SET ROLE`, `SET SESSION AUTHORIZATION` or `RESET`
  of them through `op.execute` was read as a session setting without
  effect. Alembic runs every revision of one invocation on one connection
  (one transaction unless `transaction_per_migration`), so such a setting
  reaches the later revisions, and their unqualified names may land in
  another schema. The SQL front end's U3 forms (also `SET SCHEMA`,
  `RESET ALL`, `DISCARD ALL`, `set_config` of `search_path`) and lexing
  settings now make the set partial and stop applying the set's later
  operations. Considered and refused: ending the effect at the revision
  (an invocation spans revisions), and reading "the schema the set already
  uses" (the default schema is unknown under AL-V3).
- **Scoped reasons (AL-C7).** A statement the pass does not read was
  either scoped to the literal table names its operations name or made the
  whole set partial. Its forms are now walked as a finite audit ("Scope
  audit"): operations, the SQL an execute or a bind runs, reads, logging,
  SQLAlchemy constructors, a few standard-library functions, the revision
  module's functions (three levels, their literal arguments bound), fixed
  loops unrolled, conditions and blocks. Each named table becomes partial
  at the level its forms can change (attributes, keys and indexes, or
  anything, the three levels of Revision 3); an index or constraint
  operation on a computed table name makes every held table partial at
  that level; only a form outside the audit keeps a set-level reason.
  Considered and refused: scoping by the names a block mentions without
  the audit (a call could still reach any table).
- **Facts a statement may have removed.** Revision 1 kept a partial
  table's listed facts. The oracle now shows that an unread drop, rename or
  attribute change makes such a fact wrong, so a scoped reason no longer
  claims what its forms may remove or change (columns dropped or renamed
  and indexes dropped are not emitted, keys and attributes unknown), and a
  set-level reason no longer claims any fact of the tables held then.
- **Literal SQL by the table it changes.** `ALTER TABLE <t>` (also with
  `SET`, `RENAME CONSTRAINT` or a foreign key's `ON DELETE CASCADE`),
  `CREATE STATISTICS ... FROM <t>`, and `ALTER INDEX` / `DROP INDEX` by the
  tables an index name may be on are scoped; `RENAME TO`, `CASCADE`,
  `ATTACH`, `DETACH` and `SET SCHEMA` stay set-level.
- **Payload version 5.** f-strings with their parts, methods of a call's
  result, operator expressions with their operands, reduced conditions,
  annotated, tuple and augmented assignments, f-string module constants
  and every parameter's spelling. An f-string whose fields are literals,
  module constants or bound names reads as its text (AL-K4); the SQL a
  bind runs is read as `op.execute` (AL-O8).
- **Logging in `try` handlers (AL-C3).** The module's import of a name
  `logger` counts as logging, as a `logging.getLogger(...)` binding does.
- **Application conditions (AL-A3, approved by the developer 2026-12-21).** A
  condition that calls the application's own code (polar's
  `settings.is_production()`) is read as calling nothing, and every record
  of the set rests on that assumption (inferred, 0.3).
- Oracle: four more fixture sets (`scope`, `session`, `pgscope`,
  `unknown`), zero disagreements; seven mutation checks caught.

### Revision 5: claims the revision files do not prove

An independent review of Revisions 1 to 4 against Alembic 1.18.5 found
claims that hold only under facts the pass had not checked. Each is fixed as
a class, and each repro is a fixture set the oracle runs
(`testdata/alembic-edge`).

- **Constraint names.** Alembic applies the naming convention of env.py's
  `target_metadata` to every operation, so a written name can be rewritten.
  The convention is read by the SQLAlchemy front end's rules (ADR 0110); a
  name is claimed only when no convention that may apply names
  `constraint_name` for its kind, or it is `op.f(...)`. The key or index
  itself stays claimed. Considered and refused: an assumption that names
  survive (langflow's own env.py sets a convention, so the common case is
  decidable, and Flask-Migrate's is not).
- **Bindings.** Payload version 6 records every form that binds or rebinds
  a name. A revision name (`revision`, `down_revision`, `branch_labels`,
  `depends_on`) bound by anything but a plain assignment refuses the set; an
  `upgrade` bound by anything but its `def` makes the set partial from
  there; a parameter, loop target or local bound again loses its value, or
  takes the new literal. A module constant is read only while nothing that
  ran could have rebound it: a call the pass does not read ends the reading
  of every module name for the rest of the revision. Considered and
  refused: ending only names a followed helper is seen to write (an unread
  function can reach its caller's globals).
- **Parallel revisions.** What a revision touches is taken from its syntax
  (the scope audit), so a step decided as a no-op and a table a guard only
  reads count. Where two revisions of unknown order touch a table, no guard
  or `if_exists` step on it is decided, and an operation that would fail
  there is not reported as a failure.
- **SQLite's batch.** A recreated table does not carry other tables'
  foreign keys to a renamed column, places an added column by the batch's
  own rules when the block has other operations, and keeps a column made a
  primary key nullable. Those three facts are unknown unless `recreate="never"` or the earlier state proves them.
- **Foreign keys to something that may be gone.** An unread drop or rename
  withheld the target's columns but kept the edge, which the record
  validator refused, dropping a revision file and with it the set. Such a
  key is no longer linked: `references` is unknown and the referencing
  table partial. A literal `ALTER TABLE` whose actions cannot drop or rename
  a column keeps the target's columns, so the key stays linked. A set whose
  member file the validator does drop is refused with that reason.
- **SQL functions.** A data statement that calls a function neither the set
  nor PostgreSQL's audited `pg_catalog` list defines may change the schema
  (AL-O8). Considered and refused: a list of known extension functions that
  run DDL (it can never be complete). Accepted instead: the value functions
  of `uuid-ossp` and `pgcrypto`, which come with PostgreSQL, once the set
  itself creates the extension.
- **The pinned release.** The repository's Alembic pin is read as the
  SQLAlchemy pin is; a release outside 1.18 to 1.20 refuses the set, and a
  release inside proves AL-V1, which is then not listed.
- **AL-V2's last clause** ("and nothing outside the revisions ... changes
  the schema") is approved by the developer (2026-12-22).
- Oracle: every edge set on both dialects and the three releases, and every
  set's final claims after all heads; no disagreement.

### Revision 6: the tier on the stored records, and four classes closed

A second independent review ran the front end through `graphvein index`
against Alembic on hand-written and random revision sets. It found that the
tier never reached the stored edges, and that two of Revision 5's fixes held
for their repros only.

- **The tier is published.** A set is emitted on its own and merged into the
  schema records; the merge wrote every edge as a fact. It now keeps the
  provenance, the weaker where two sets share an edge, and the test reads the
  stored records. A table that mixes proven and inferred parts is not marked
  whole: each part carries its own mark (`inferred_facts`), so a guarded
  unique key does not cast doubt on the columns, nor pass as proven.
  Considered and refused: marking the whole table (most tables of a set with
  one guarded change would lose their proven facts).
- **Evidence bands.** The confidence was a constant 0.3. The claims checked
  since (93 on AL-A3, none wrong) put it at the "checked" band of ADR 0103.
  Only claims the front end still makes count, which leaves 2 on AL-A1: it
  stays unchecked, at 0.3. A combination counts only its own claims, so AL-A1
  with AL-A3 stays unchecked too.
- **Batch blocks.** Alembic's recreate resolves an operation's columns by the
  names before the block. An operation on a renamed column is applied only
  where every reading agrees: in a block with `recreate="never"`, or in a
  block of its own.
- **Parallel revisions.** One function says what an operation touches (tables,
  both names of a rename, columns, foreign key targets, index names), and a
  test holds it against every audited operation. Considered and refused:
  withholding a table as soon as two parallel revisions touch it (two that add
  different columns are common and leave no doubt).
- **Nullability.** An ALTER that MySQL or SQL Server renders with the whole
  column drops a NOT NULL it does not repeat; the dialect is unknown, so the
  nullability is.
- **Values.** A returned, printed, logged or collected value is evaluated;
  the operations in it count.
- **Failures.** A table that is partial already proves no failure.
- **Requirements.** More lockfiles and forms pin a release, and a requirement
  that excludes the audited lines refuses the set. The SQLAlchemy front end
  shares the reader: `SQLAlchemy<2` is another major there (SA-V1).
- **Random sets join the oracle.** They found, besides the review's classes, a
  skipped `create_table` that still makes its indexes, and two foreign keys
  over one column that SQLite's batch merges.

## Consequences

- One shared extractor bump; Python files outside gate AG keep the same
  cached facts apart from the version.
- Alembic sets now emit schema records; fastapi's SQLModel model tables
  meet the migration tables of its Alembic set (two
  `schema_model_migration_overlap` diagnostics, the sources not merged).
- Control flow and helpers make most langflow and polar tables partial:
  the pass claims less rather than guess.
- A relative `script_location` rests on assumption AL-V5 (Alembic runs in
  the ini's directory).

## Known gaps

- `pyproject.toml` configuration (`[tool.alembic]`), `version_locations`,
  `recursive_version_locations` and `depends_on` are refused (the set's
  order unknown) in v1.
- A literal `sqlalchemy.url` is not read; literal SQL is not applied.
- alembic_utils entities are read only where a uv.lock pins 0.8.x; other
  plug-ins, and helpers outside the closed forms of AL-C2, make the set
  partial.
- On the four public sets the table counts did not rise in Revisions 2
  and 3 (Revision 3 removed 15 of polar's 88 set-level reasons, 10 net once
  unrolled loops expose the f-strings they hold, and 7 of langflow's 156; each set's first remaining blocker is a form outside
  Revision 3: an imported logger in a langflow `try` handler, polar's
  catalog-query helpers and f-strings, redash's create_all base).
- Revision 4: polar's set-level reasons fall from 79 to 0 (its tables
  inferred under AL-A3 or partial for table-level reasons); langflow's
  first remaining blocker is a loop over a local list passed to a helper,
  redash's its create_all base (AL-K5, by design).
- Revision 2 note: each set's first
  set-level blocker is a form outside Revision 2 (index, column and
  constraint guards on tables already partial in langflow, `CREATE SEQUENCE` and other
  literal SQL in polar, the create_all base in redash).
