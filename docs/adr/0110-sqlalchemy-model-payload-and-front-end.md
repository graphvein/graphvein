# ADR 0110 - SQLAlchemy declarative and Core models: payload version 3 and front end

**Status:** Accepted (delegated review, 2026-12-21)

## Context

Graphvein reads SQLModel classes (ADR 0053, ADR 0054) but labels the two
other Python model sources "found, not read": SQLAlchemy 2.x declarative
classes (`DeclarativeBase`, `Mapped[...]`, `mapped_column(...)`, legacy
`Column(...)` attributes, Flask-SQLAlchemy `db.Model`) and Core
`Table("name", metadata, ...)` calls (rows U1 and U3 of
[python-models.md](../lang/python-models.md)). The T101 census (internal
task record) found them in three of five Python corpora: 149 named tables (4 of them
Core tables) and 1,259 column members, against none in the two corpora
already read.

The cached Python model payload version 2 cannot carry them. Gate G3
captures class members only for SQLModel-shaped classes, so a declarative
class has a header record and nothing else; a plain mixin without bases
(`class Timestamps: created: Mapped[datetime]`) has no record at all; gate
G1 skips a file that imports only `flask_sqlalchemy`; and gate G4 keeps
the line of a `Table(...)` call, not its arguments. A front end on the
model kit (ADR 0058) needs all of them, and two forms the census found in
large numbers (`declared_attr` methods returning a relationship,
`if TYPE_CHECKING:` blocks in class bodies) need the returned expression
and the condition to be decided at link time.

## Options considered

**Payload.**

1. Capture members of every class with a base in a G1 file. Complete
   without cross-file proof, but it captures Pydantic schemas, exceptions
   and services in every file that imports SQLAlchemy, and it changes what
   the SQLModel linker sees for every non-model base.
2. Widen G3 by spelling to the classes a declarative mapping can involve
   (chosen): a base whose last segment is `DeclarativeBase`,
   `DeclarativeBaseNoMeta` or `MappedAsDataclass` or a dotted base ending
   in `.Model`; a declarative decorator; a body with a declarative member
   (`Mapped[...]` annotation, a `Column`/`mapped_column`/`relationship`
   value, `__tablename__`, `__abstract__`, `__table_args__`,
   `__mapper_args__`, `__table__`, a `declared_attr` method); a class with
   a base and an empty body (a possible single-table subclass); plus the
   existing same-file fixpoints. G2 records a base-less class with a
   declarative body (a plain mixin). Spelling only, as G1-G5 are: the
   front end decides through the resolver.
3. A separate payload for SQLAlchemy. Duplicates the class, member and
   expression reduction the SQLModel payload already has.

**Core tables.** Keep only the lines (U3 stays a marker) or keep the
reduced call with its scope, the name a plain assignment binds it to and
whether it is conditional (chosen; the SC-1 row needs the name, the
metadata argument and the `Column(...)` items).

**Supported releases.** SQLAlchemy 2.0.x only, or 2.0.x and 2.1.x with
per-major cells (chosen: the audited `_type_map` differs only in
`Mapped[float]`, `Float` against `Double`). Flask-SQLAlchemy 3.x only
(2.x's naming rule differs and no corpus pins it).

## Decision

- **Payload version 3** (`facts.PythonModelsVersion = 3`, extractors-70):
  G1 also admits `flask_sqlalchemy` imports; G2 and G3 widen as option 2;
  `Tables` keeps every `Table(...)` call reduced (line, scope, binding,
  conditional, call); a `declared_attr` method with a single `return`
  keeps the returned expression; an `if` member without `elif`/`else`
  whose condition is a name keeps the condition; `Column(...)` keeps the
  values of `type_` and `insert_default` too, and a `mapped_column`'s type
  position keeps its text. Version 2 entries are a cache miss once.
- **Front end** `internal/extract/models/sqlalchemy` on the model kit:
  `source: "model"`, `tool: "sqlalchemy"`, one group per metadata
  (`models/sqlalchemy/<file of the declarative base or SQLAlchemy()
  instance>`), claims only under the contract of
  [schema-sqlalchemy.md](../extract/schema-sqlalchemy.md) (rows SA-K, N,
  M, C, X, SC-1, T1, U1, P1, D), with the assumptions SA-V1..SA-V6 shown on
  every claim. Facts that differ by dialect are claimed per dialect
  (`sqlite`, `postgresql`) only where the fixture oracle compares them.
- **Oracle.** The fixture package `testdata/fixtures/sqlalchemy-models`
  is applied with `metadata.create_all()` on SQLite and Postgres 17 under
  SQLAlchemy 2.0.59 and 2.1.10 (`scripts/oracle/sqlalchemy_catalog.sh`);
  any difference between a predicted or claimed fact and the catalog is a
  precision stop. Corpus code is never executed.
- **Audits.** The constructor keyword lists, the annotation type map, the
  `db.<Name>` resolution of Flask-SQLAlchemy and its `camel_to_snake_case`
  are read from the installed packages (`scripts/oracle/sqlalchemy_audit.py`)
  and checked by tests against the code's classification.

## Consequences

- The first index after the upgrade re-extracts every Python file that
  had a model payload (the version change), like any extractor bump.
- More classes carry member records in files that import SQLAlchemy;
  the SQLModel linker sees more captured bases and may prove more SQLModel
  classes complete (its rules are unchanged). Existing schema facts on the
  SQLModel corpora are compared before and after.
- Until the front end lands, the forms stay "found, not read"; the payload
  is ready for it without another cache change.

## Known gaps

- A class that maps through a base in another file and whose body has
  only methods (no declarative member, not empty) has no member record:
  its column set is partial (D), never guessed.
- `declared_attr` bodies other than a single `return`, `__table__`
  assignments, `map_imperatively`, `automap_base()` and
  `DeferredReflection` stay unread (SA-M4, SA-U1).
- Uppercase SQL types and Postgres dialect types outside row T1b (T1b
  reads `INTEGER`, `BIGINT`, `BOOLEAN`, `TEXT`, `VARCHAR`, `CHAR`,
  `TIMESTAMP`, `JSONB`, `TSVECTOR` and `ARRAY(Integer|String)`, oracle
  checked) and `TypeDecorator` subclasses give an unknown type.
- Naming conventions are never applied: generated index and constraint
  names stay unknown, and so do written ones when a convention is set at
  construction or later (Revision 3).
- Annotations are not checked for names used before they are bound
  (Revision 3): whether Python evaluates a class body's annotations when
  it runs depends on the Python version and on `from __future__ import
  annotations`.
- Alembic revisions (T101's second half) are a separate unit.

## Revision 1 (T101): the front end

**Status:** Accepted (delegated review, 2026-12-21)

Building the front end showed three gaps in payload version 3 and settled
the front end's open choices.

**Payload version 3, amended** (still version 3: the format is
unreleased, so no new version or extractors bump):

- An unannotated class-body assignment keeps its reduced value (any
  kind, not only a literal): legacy `name = Column(...)` and
  `name = db.Column(...)` (SA-M2) were otherwise unreadable. A private
  member (`_name`) keeps its line, annotation and value: SQLAlchemy maps
  `_fee: Mapped[int] = mapped_column("fee")` like any other attribute.
  The SQLModel rows read neither (M7, M12 as before).
- `ForeignKeyConstraint`, `PrimaryKeyConstraint` and options dicts in
  `__table_args__` keep their reduced arguments (SA-X1); SQLModel still
  reads them as TA-D.
- A base-less class that a captured class of the same file names as a
  base is recorded and captured, so a same-file mixin with only methods
  is proven to add no column. A mixin in another file whose body has no
  declarative spelling is still not captured (a known gap: partial).

**Front end decisions.**

- Discovery resolves bases through the module resolver and computes the
  C3 method resolution order over repository classes, with external
  classes as leaves; SQLAlchemy's attribute rules (`__tablename__`,
  `__table_args__`, `__mapper_args__` read by lookup only when a class
  that is not mapped defines them; mixin columns copied unless a nearer
  class defines the name) are applied to that order.
- Every group states the run-time dialects `postgresql` and `sqlite`
  (ADR 0065), with types, their modifiers and server-default presence per
  dialect. Nullability is not a per-dialect fact in the kit: where the
  dialects differ (an optional primary key) it is unknown. Proposed kit
  change for the developer: add `nullable` to the per-dialect facts.
- Verification is `oracle` for every claim except Python-side defaults
  and tables listing CHECK constraints (`mapped`): `TestSQLAlchemyOracle`
  compares the claims with the committed catalogs of both majors.
- The decisions on the census proposals: SA-M6 and SA-M4a
  accepted; SA-M4b (`polymorphic_load`) accepted on its oracle case; SA-X1b
  narrowed to `postgresql_with`, accepted by 2.1 only (2.0 rejects it at
  class creation, an import failure); T1b limited to the types an oracle
  case compares (`INTEGER`, `BIGINT`, `BOOLEAN`, `TEXT`, `VARCHAR`,
  `CHAR(n)`, `TIMESTAMP`, and on postgresql `JSONB`, `TSVECTOR`,
  `ARRAY(Integer)`, `ARRAY(String)`).
- A class decorator does not refuse the table (it runs after the table is
  made): the table is claimed with its column and constraint sets partial
  and its primary key open.
- The SQLModel front end leaves the classes and Core table calls the
  SQLAlchemy front end decides out of its U1 and U3 markers; the index runs
  the SQLAlchemy front end first.
- `ColumnReader` exposes the `Column(...)` and type reader for the Alembic
  front end (AL-O1/AL-O3), so both read a column the same way.

**Consequences.** The SQLModel link fixture's declarative classes and the
schema assumptions catalogue change; fastapi and langflow, which have no
SQLAlchemy declarative classes, keep their facts (the T101 task record
(internal) has the store comparison).


## Revision 2 (T101): coverage classes, per-dialect nullability, code-to-table linking

**Status:** Accepted (delegated review, 2026-12-21)

**Context.** The front end left redash's tables without columns
(`Column = functools.partial(db.Column, nullable=False)` in every model),
microblog's `User` without a table (an external base,
`flask_login.UserMixin`), redash's tables partial (class decorator
`sqlalchemy_utils.generic_repr`), and an optional primary key's
nullability unknown (the kit stated nullability once). Code-to-table
linking read only SQLModel tables.

**Decision.**

- **Row SA-M7.** A module-level `<Name> = functools.partial(<Column or
  mapped_column>, <literal keywords>)` is read as the wrapped constructor
  with the keywords merged under `functools.partial`'s semantics (a
  keyword of the call overrides the alias's). Positional arguments besides
  the constructor, non-literal keyword values (a name would resolve in the
  alias's module, not the call's) and `*`/`**` unpacking: the column is D.
  Any other alias form (a function returning a column, such as redash's
  `primary_key(name)`, which reads its type from a settings dictionary)
  stays SA-M3's refusal: a one-level helper returning a literal `Column`
  call (the ADR 0019 precedent) was not implemented, since no corpus has
  one.
- **Row SA-K4.** An allowlist audited from the packages' source at the
  versions the corpora lock (`scripts/oracle/sqlalchemy_extras_audit.py`):
  the external mixin `flask_login.UserMixin` (Flask-Login 0.6.3) adds no
  column and its names shadow a later class's column; the class decorator
  `generic_repr` (SQLAlchemy-Utils 0.42.1) sets only `__repr__`. Each entry
  holds only when the package is pinned to an audited version. The audit
  found that SQLAlchemy-Utils 0.42.1 does not import under SQLAlchemy
  2.1: a class it decorates under a 2.1 pin is SA-P1.
- **Kit: optional per-dialect nullability.** `nullable` joins the
  per-dialect facts as an optional one (`models.OptionalDialectFacts`): a
  front end states it once as before, or per dialect where the ORM's
  metadata differs; stated per dialect, the flat value is null. Existing
  front ends and records are unchanged. SA-C3 claims a primary key that is
  nullable in the metadata (an `Optional` or `nullable=True` primary key,
  a `nullable=True` column of a `PrimaryKeyConstraint`, a Core primary key
  column with `nullable=True`) per dialect: nullable on sqlite, not null on
  postgresql (oracle cases `f1_optional_pk`, `sa_c3_dialect_nullable`).
  The schema grid shows such a Null cell per dialect.
- **Default row D.** The front end's default row is named `D`, as every
  other front end's is (it was `SA-D`), so the precision views treat it as
  the default branch.
- **Diagnostics.** Every diagnostic of the front end ends with
  `[SQLAlchemy front end]`; the schema views no longer count them in the
  SQLModel group, which takes every other Python file's `schema_model_`
  diagnostics.
- **Code-to-table linking (ADR 0060).** Rows CT-P1..CT-P5 read the
  SQLAlchemy front end's class tables like SQLModel's (`tool:
  "sqlalchemy"`); a joined-inheritance class's table record states
  `inherits` (its parent's table), and its sites are partial with the
  ancestor tables as candidates; each SQLAlchemy metadata is a CT-P5
  source of its own. The SQLAlchemy statement oracle compares the claimed
  sites of a new fixture under 2.0.59 and 2.1.10.

**Consequences.** redash's and microblog's model tables gain read columns
and tables; the SQLModel corpora (fastapi, langflow) keep their facts and
links. The SQLModel link fixture's one SQLAlchemy diagnostic and the
schema views' SQLModel set counts change; the assumptions catalogue gains
rows SA-K4 and SA-M7 and renames SA-D.

## Revision 3 (T101): review fixes

**Status:** Accepted (delegated review, 2026-12-21)

**Context.** An independent review of the front end (the T101 task record (internal),
findings F9-F11, F15, F17-F19) confirmed, with SQLAlchemy 2.0.59 and
2.1.10 on SQLite and Postgres 17, claimed tables that SQLAlchemy never
creates and constraint names it rewrites: a `__table_args__` constraint
naming an attribute instead of a column, a Core constraint naming a
column by its `key=`, a class that uses a name bound later in its module,
and a naming convention assigned to the metadata after `MetaData()`.
Code-to-table linking claimed a select of a class complete although the
ORM also loads the tables of eager relationships and `polymorphic_load`
subclasses, and labelled sites without a claimed table `tool: "sqlmodel"`
in SQLAlchemy-only code. The area failed the review with class A, so only
closed, oracle-checked forms are claimed and everything else refuses.

**Decision.**

- **Constraint columns by key (SA-X1, SC-1).** A string column of a
  `UniqueConstraint`, `Index`, `PrimaryKeyConstraint` or the local list of
  a `ForeignKeyConstraint` (in `__table_args__` or a Core `Table`) is
  resolved as SQLAlchemy resolves it, by key in `table.c` (the column
  name unless `key=` is given), and claimed over the column's name. A
  string that names no key of a complete column set is SA-P1
  (`ConstraintColumnNotFoundError`); with an unread column or a
  non-literal `key=`, the constraint is not claimed (partial). Foreign
  key strings (`"<table>.<key>"`) and `<table>.c.<key>` targets resolve
  by key the same way. The payload keeps `Column(key=...)`'s value
  (payload content, not shape: the shared extractors-70 bump).
- **`__table_args__` shape (SA-X1, SA-P1).** Only a trailing dict is the
  options dict: a dict or a non-None literal elsewhere in the tuple is
  SA-P1 (`ArgumentError`). An options key that is neither a `Table()`
  keyword nor `<dialect>_<argument>` is SA-P1 (`TypeError`); a dialect
  argument other than the audited `postgresql_with` leaves the table
  unclaimed (whether the dialect accepts it is not audited).
- **Source order (SA-P1).** A class statement's decorators, bases,
  keywords and class-body values (assignments, method decorators), and
  a module-level `Table(...)` call, may only use names bound before them:
  a name whose one module-level binding comes later (a class is bound at
  the end of its statement) raises `NameError`, unless a class-body
  binding, a star import or a builtin of that name exists. This covers
  `ForeignKey(K.id)`, SA-M7 aliases, bases and `type_annotation_map`
  keys. Annotations are not checked (known gaps).
- **A failing module (SA-P1).** A class or table the source proves cannot
  be created raises when its module is imported, so every other table of
  that module is withdrawn too (`schema_model_not_claimed`, row SA-P1).
- **Naming conventions set later (SA-K1, TA1-TA3 of the SQLModel
  contract).** A statement that sets or changes `<metadata>.
  naming_convention` after `MetaData()` (assignment, subscript, method
  call, `setattr`) in any production Python file of the repository, an
  Alembic `env.py` included, makes the written constraint and index names
  of the metadata it reaches unknown, as `MetaData(naming_convention=...)`
  does; a receiver that does not resolve to one metadata reaches every
  group. The SQLModel front end applies the same rule to
  `SQLModel.metadata` (names written with `conv(...)` stay claimed).
- **Eager loading in code-to-table linking (CT-P1, CT-P3, CT-P4).** A
  claimed class table states `eager_loads`: the tables the ORM also reads
  when it loads the class as an entity, through relationships of its
  method resolution order with `lazy="joined"`, `"selectin"`,
  `"subquery"`, `"immediate"`, `lazy=False` or a non-literal `lazy`
  (an eager `backref(...)` gives the target the reverse relationship),
  through mapped subclasses with `polymorphic_load` (any value) and
  `secondary=` tables, followed transitively (null when a target is not
  known). A select of the class as an entity, `Session.get` and `refresh`
  of it are partial (`site_partial`) with those tables as candidates. The
  SQLAlchemy statement oracle now compiles each ORM statement and checks a
  partial site's other tables against its candidates.
- **Tool label (F15).** A Python site that claims no model table is
  labelled with the front ends whose groups the repository has (the one
  the file imports, when it imports only one), else with those the file
  imports.

**Consequences.** Fixture modules for each form (`sa_x1_keyed_columns`,
`sc1_keyed`, `sa_k1_naming_assigned` and nine `sa_p1_*` modules) are
oracle-checked on both majors and dialects; the oracle test now also
requires SA-P1 exactly where the import fails. polar's selects of classes
with eager relationships become partial; langflow's SQLModel constraint
and index names written without `conv(...)` become unknown (its Alembic
`env.py` assigns the naming convention). Annotation forward references and
the dialect keywords of `Index(...)` remain known gaps.

## Revision 4 (T101): columns with an unread part, aliases, helpers, legacy queries

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

**Context.** Three forms kept real repositories partial. redash builds every
key with a repository function (`Column(key_type("User"), ...)`,
`primary_key("User")`, whose type comes from a settings dictionary), so
those columns, and every constraint that names one, were missing. polar
writes shared columns as annotation aliases (`ExternalIDColumn =
Annotated[str | None, mapped_column(...)]`). And code that uses the legacy
query interface (`session.query(User)`, Flask-SQLAlchemy's `User.query`) had
no link to its tables. Reading them showed two wrong facts of the earlier
revisions: an annotation that does not resolve beside an explicit
`mapped_column(...)` was read as not optional and as setting nothing (an
`Annotated` alias can set a primary key, an index or a default), and an
annotated foreign key without a type was given the annotation's type, where
SQLAlchemy takes the target column's (`Mapped[int]` to a `BigInteger` key is
`BIGINT`).

**Options considered for a column whose call is partly unread.**

1. Leave it out, as before. Precise, but a reader sees a table without its
   keys, and a constraint over a proven name is lost.
2. Claim the attribute's name as the column's name. Wrong when the unread
   part is a string: `Column(key_type("x"), Integer)` makes a column
   called what `key_type` returns (SQLAlchemy reads a string in the first
   position as the name; the oracle case `sa_m10_unread` holds such a
   helper).
3. Claim it as a fact where the source proves the name, and as an inferred
   record where it does not (chosen). The name is proven when the call
   writes it, when the unread part cannot name the column, or when a
   constraint or index of the table, or a foreign key string, names the
   attribute: SQLAlchemy raises an error otherwise (SA-V2).

**Decision.**

- **Payload version 4** (`facts.PythonModelsVersion`): `Aliases` (module-level
  annotation aliases and PEP 695 `type` statements), `Helpers` (one-return
  module functions returning a call) and, in `Queries`, chains on
  `<r>.query(...)` and on a class's `query` attribute, whose unread
  arguments keep the names they hold. Version 3 entries are a cache miss
  once.
- **Row SA-M8.** Aliases are read through; the `mapped_column(...)` of an
  `Annotated[...]` is merged under the class's own call as SQLAlchemy's
  `Column._merge` does. Where 2.0 and 2.1 differ (a default on both sides)
  the fact is unknown. PEP 695 statements need a pin to 2.0.44 or later,
  the oldest release compared.
- **Row SA-M9.** A one-return module function returning a column call is
  read with the call's literal arguments in place of its parameters.
- **Row SA-M10 and assumption SA-V7.** A column
  with an unread part is claimed by name, and every fact that part may set
  is unknown. A name the source does not prove makes the record inferred:
  `tier: "inferred"`, `assumes: ["SA-V7"]`, confidence 0.3, its `contains`
  and foreign key edges inferred, the table's column set partial. The kit
  carries this as `models.Inferred` on a column, for any front end; a fact
  foreign key to such a column names the assumption in `inferred_facts`.
- **Row SA-C2b.** `<M>.as_mutable(<type>)` is the type it is given.
- **SA-C6.** An annotated foreign key without a type takes its target's.
- **Code-to-table row CT-P6** (ADR 0060). The legacy query interface, with a
  proven receiver (a session parameter, `db.session`, a name bound to a
  session factory) or a `db.Model` class's `query`: facts; a receiver only
  named like a session: inferred under TA-V3c. The table record states
  `query_attribute` (`default`, `custom` or `unread`) for a class that has
  Flask-SQLAlchemy's `query` or one set by `query_property()`.
- **One completeness rule for rows CT-P1, CT-P2 and CT-P6.** A statement is
  complete only when every link of its chain, every argument and every later
  use of a name that holds it is on a closed list of forms that add no table;
  anything else makes the site partial. A list of the forms that do add one
  was tried first and missed relationship joins, implicit FROM entries,
  loader options and statements extended through a local name. The payload
  therefore keeps comparisons, operators and the uses of held statements
  (literal values without their text).
- **What a class's load reads.** The table record states the class's
  relationships (with `local_key` for a many-to-one over one foreign key,
  which SQLAlchemy compares without a join), `polymorphic_loads`,
  `property_loads` and its single-table subclasses.
- **Types of other libraries.** `Mapped[<library type>]` may be an
  `Annotated` alias with a column of its own. When the lock file shows that
  the library installs neither SQLAlchemy nor SQLModel it cannot be one, and
  the call's facts stay facts; otherwise the facts an alias could set are
  unknown.

**Consequences.** redash's key columns appear, 50 of them as inferred
records, and its six constraints over such columns are facts. A column read
by an earlier revision under an annotation that does not resolve loses the
facts it could not prove. Every Python file with models or queries is parsed
again once.

**Known gaps (Revision 4).** The name of an unread column is not taken from a
migration set of the same repository. A foreign key string does not prove a
name beside `**kwargs`, which can hold both `name=` and `key=`.
A helper method, a helper calling a helper and a helper with several returns
are not read. A constraint string proves a name unless a second unread part
of the same table brings a column with that `key=` while the first is named
otherwise; no rule looks for that pair. `cls.query` in a mixin or in a class
with subclasses, and `self.query`, are not linked. A local name bound to
`aliased(M)` is not followed. The tables of a relationship read from a loaded
object (`item.owner`) are not linked.

## Revision 5: objects that were read

**Status:** Accepted (delegated review, 2026-12-28)

**Context.** The most common way to change a row in a FastAPI or Flask program
is to read an object, set its attributes and pass it to `session.add` or
`session.delete`. Row CT-P4 knew the class of new objects and annotated
parameters only, so such routes showed no write. In thirteen Python repositories
the objects of 1,348 `add`, `add_all`, `merge`, `delete` and `refresh` calls
outside tests came, after new
objects and parameters, mostly from a function call, a `select` that was run,
and `session.get`.

**Options considered.**

1. Resolve the object at link time from the cached bindings. Rejected: a
   binding keeps one value and a count, so a name set twice, or a loop
   variable, says nothing.
2. Take the class of the first assignment. Rejected: `row = session.get(A,
   1)` followed by `row = session.get(B, 1)` would give a wrong table.
3. Follow the name through its function at capture and keep every value that
   can reach the call (chosen). The link step claims a table only when all
   values are of one class.

**Decision.** Payload version 5 (`Queries[].Object`, `Updates`, `Returns`;
[python-models.md](../lang/python-models.md)) and the rows CT-P7 and CT-P8 of
[table-access.md](../extract/table-access.md). A link that rests on a
function's return annotation names the new assumption TA-V5 and has confidence
0.9: 30 such links in five projects were compared with the source, and all were
right. `add` of an object that was read is a write
only when a column was changed before it, because SQLAlchemy sends nothing
otherwise.

**Consequences.** Every Python file with models or queries is parsed again
once. The unknown entries of such calls either become links or name the table
they are about.

**Known gaps (Revision 5).** Listed under "Known gaps" of
[table-access.md](../extract/table-access.md).
