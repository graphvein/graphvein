# Schema from SQLAlchemy models

ADR 0110 (T101). The SQLAlchemy front end reads SQLAlchemy 2.0.x and 2.1.x
declarative classes (`DeclarativeBase`, `Mapped[...]`, `mapped_column(...)`,
legacy `Column(...)` attributes), Flask-SQLAlchemy 3.1 `db.Model` classes
and Core `Table("name", metadata, ...)` calls from the cached Python model
payload version 3 ([python-models.md](../lang/python-models.md)) and hands
its tables to the tool-neutral model kit (ADR 0058,
[schema-models.md](schema-models.md)), which emits the records every ORM
front end shares (`source: "model"`, `tool: "sqlalchemy"`, group
`models/sqlalchemy/<file of the declarative base or SQLAlchemy() instance>`).

**Status (2026-12-20):** the claim contract below is final for Part A and
implemented by the front end `internal/extract/models/sqlalchemy` (T101
T101): every form the census of five corpora found maps to one row
(inventory and oracle baselines in the T101 task record (internal)), and
the front end's claims agree with the fixture oracle's catalogs on SQLite
and Postgres 17 under SQLAlchemy 2.0.59 and 2.1.10 (zero disagreements,
`TestSQLAlchemyOracle`, "Oracle" below). Classes and Core `Table` calls
the front end decides (claimed, refused by a row, or marked) no longer
carry the SQLModel front end's "found, not read" markers (rows U1, U3 of
python-models.md); forms it does not discover keep them.

**Revision 3 (2026-12-21, review fixes):** constraint and index columns
resolve by key, `__table_args__` options only as the trailing dict, names
used before they are bound, a failing module and naming conventions set
after `MetaData()` (rows SA-K1, SA-C5, SA-C6, SA-X1, SC-1, SA-P1; ADR 0110
Revision 3).

**Revision 4 (2026-12-23):** annotation aliases (SA-M8), one-level helpers
returning a column (SA-M9), columns with an unread part claimed by name
(SA-M10, SA-V7), mutable types (SA-C2b), and the type of an annotated
foreign key (SA-C6; ADR 0110 Revision 4).

Line numbers are from SQLAlchemy 2.0.51 (the design read) unless marked;
every row was re-checked against 2.0.59 and 2.1.10, and the keyword lists
the rows name are the audited signatures of those two releases
(`internal/lang/python/testdata/sqlalchemy-audit`). Flask-SQLAlchemy is
cited at 3.1.1.

## Assumptions

Shown with every claim of the group (the kit's `assumptions`).

- **SA-V1 Pins.** The SQLAlchemy version in the lockfile (`uv.lock`,
  `poetry.lock`, `pdm.lock`, `Pipfile.lock`, exact pins in
  `requirements*.txt`, `requirements/*.txt`, `pyproject.toml` (Poetry's
  dependency tables included) or `setup.py`; pip's `--hash` options and line
  continuations are read) created the tables. Without a pin, a requirement
  that admits no 2.0 or 2.1 release (`SQLAlchemy<2`) stands for another
  major; one the reader does not evaluate excludes nothing. 2.0.x and 2.1.x are read with per-major cells
  (`Mapped[float]`: `Float` in 2.0, `Double` in 2.1); 1.4 and older: a
  marker, no claims. A missing or ambiguous pin: `pins: null`, claims kept
  with this assumption shown and the type cells that differ by major
  unknown.
- **SA-V2 Import succeeds.** The model modules import as the application
  imports them; failures the source proves are SA-P1.
- **SA-V3 One metadata per base.** Every class mapped from one declarative
  base registers in that base's `metadata`; Flask-SQLAlchemy: `db.metadata`
  of one `SQLAlchemy()` instance. `__bind_key__` (any value) is D for the
  class.
- **SA-V4 Schema deployed.** The database was made by `create_all` for the
  reached classes or by migrations that match them; an Alembic set in the
  same repository is compared and reported as overlap, never merged.
- **SA-V5 No runtime type map edits.** `type_annotation_map` is read only as
  a literal class attribute of the base; event hooks that resolve types
  (2.1) are absent.
- **SA-V6 Dialect.** Facts that differ by dialect (nullability of a
  primary key annotated optional, enum types, the rendering of `Uuid`,
  `Interval`, `LargeBinary`, `DateTime`, `Float`) are claimed per dialect
  for `sqlite` and `postgresql` only; the dialect itself is never
  inferred from the models.
- **SA-V7 Column named after its attribute.** The call at `<file:line>`,
  which Graphvein could not fully read, does not give the column another
  name. Each record that rests on it states it with its own file and line
  (`assumption_texts`), and is an inferred record (SA-M10), never a fact.
  Confidence 0.3: the 50 names of one public repository that were read are
  all correct, but 49 of them come through one settings function, which is too
  few independent cases for a higher band.

## Discovery

- **Declarative base.** A class whose base resolves (Python resolver) to
  `sqlalchemy.orm.DeclarativeBase` or `DeclarativeBaseNoMeta`; a name bound
  once at module level by `declarative_base()` (only `metadata=` read);
  `MappedAsDataclass` mixed in (dataclass arguments have no table fact).
  `registry().generate_base()`, a decorated base and the decorators
  `as_declarative`, `registry.mapped`, `mapped_as_dataclass` are
  discovered and refused (SA-K1, D). Flask-SQLAlchemy 3.x: `db.Model`
  where `db` is a module-level binding of `flask_sqlalchemy.SQLAlchemy(...)`
  (`app`, `session_options`, `engine_options`, `query_class`,
  `add_models_to_shell` read as having no table fact; `metadata=`,
  `model_class=`, `disable_autonaming=`: D). Flask-SQLAlchemy 2.x: D (its
  naming rule differs).
- **Mapped class.** A class whose bases (C3 method resolution order over
  repository classes, external classes as leaves) reach a declarative
  base, not `__abstract__ = True` and not the base itself. A base that
  does not resolve: the class is not discovered (no marker beyond the
  SQLModel front end's U1).
- **Core tables.** `Table("<name>", <metadata>, <items>...)` with the
  callee resolving to `sqlalchemy.Table` and `<metadata>` resolving to a
  module binding of `MetaData(...)`, to `<Base>.metadata` or to
  `db.metadata`.
- **Group.** One group per metadata: the file of the declarative base or of
  the `SQLAlchemy()` instance (a Core-only `MetaData` binding: its file);
  when one file owns several metadata, `#<name>` of the owner is appended.
  A base whose `metadata` is a module `MetaData()` binding shares its group
  with the Core tables on that binding. Foreign keys resolve within the
  group. Every group states the dialects `postgresql` and `sqlite`
  (ADR 0065's run-time dialects): the facts that differ by dialect are
  written per dialect.
- **Pins.** The nearest directory from the group's file up to the
  repository root that pins `sqlalchemy` (and `flask-sqlalchemy`) in
  `uv.lock`, `poetry.lock`, `requirements*.txt` or an exact
  `pyproject.toml` requirement; several versions there: no pin.

## Claim contract

Row kinds: **K** scope and resolution, **N** table names, **M** members,
**C** column facts, **X** constraints and indexes, **SC** Core tables,
**T1** type rendering, **P** provable failures, **U** unread markers,
**D** the default branch. Rows K1-K6, T1 (the type class list) and TA1-TA3
of python-models.md are reused where this table cites them. Each row maps
to exactly one claim branch of the front end; `TestSQLAlchemyClaimContract`
keeps this table and the code 1:1.

| id | form | claim | refusal / unknown | assumptions |
|---|---|---|---|---|
| SA-K1 | scope: package pins, the declarative bases (Discovery), the classes mapped from them, the base's `metadata = <MetaData binding>` | the group, `pins`, the reached classes | another major, an unresolved base, `__bind_key__`, `model_class=`/`metadata=`/`disable_autonaming=` on `SQLAlchemy()`, `MetaData()` arguments other than `naming_convention` (with it, or with a statement in any production Python file of the repository, an Alembic `env.py` included, that sets or changes `<metadata>.naming_convention` after `MetaData()`: assignment, subscript, method call, `setattr`; the metadata's written and generated constraint and index names unknown; a receiver that does not resolve to one metadata reaches every group), a `registry` member, `registry().generate_base()`, decorated or conditional bases, `declarative_base()` arguments other than `metadata=`: D for the classes it governs (marker); a class whose bases come from two bases: D | SA-V1, SA-V3 |
| SA-K2 | `type_annotation_map = {<python type>: <T1 type>, ...}` literal on the base | annotation types mapped through it before the default map | a non-literal map, a key that is not a resolvable class, a value outside T1: type unknown for every annotation-derived column of that base; an enum annotation with a map: type unknown | SA-V5 |
| SA-K3 | Flask-SQLAlchemy `db.<Name>`: `relation` as `relationship`, `event` as `sqlalchemy.event`, else `sqlalchemy.<Name>` when that module has the name, else `sqlalchemy.orm.<Name>` (`extension.py:994-1008`; the audited name lists of both majors) | as the resolved name | `db` not provably a `SQLAlchemy(...)` instance (reassigned, conditional, imported from an unread module); a name the front end's list does not hold: D | SA-V2 |
| SA-K4 | audited external classes (`internal/lang/python/testdata/sqlalchemy-audit/extras-*.json`, read from the packages at the versions the corpora lock): the mixin `flask_login.UserMixin` (Flask-Login 0.6.3: methods and properties only, no column, no attribute declarative mapping reads, `type` metaclass) as a base; the class decorators `sqlalchemy_utils.generic_repr` / `sqlalchemy_utils.models.generic_repr` (SQLAlchemy-Utils 0.42.1: sets `__repr__` and returns the class), bare or called with literal str field names | the mixin adds no column and its names (`is_active`, `get_id`, ...) shadow a column a later class of the order defines (SQLAlchemy does not copy it); the decorator leaves the table, its column and constraint sets and primary key as read (oracle cases `sa_k4_audited`, `sa_k4_generic_repr`) | the package not pinned (nearest `uv.lock`, `poetry.lock`, `requirements*.txt`, `pyproject.toml`) to an audited version: the base or decorator is not read (D: partial, primary key open); a decorator call with other arguments: D; SQLAlchemy-Utils 0.42.1 under a SQLAlchemy 2.1 pin does not import (the audit): SA-P1 for the decorated class | SA-V1, SA-V2 |
| SA-N1 | `__tablename__ = "<str>"`: the nearest in the MRO, read when a class that is not mapped (the class, a mixin, an `__abstract__` base) defines one (`decl_base.py:839-845`) | table name as written | non-literal, `declared_attr`, an unread base or statement before it: name unknown (no table, `schema_model_name_unknown`) | - |
| SA-N2 | plain declarative, no `__tablename__` in the chain | no table: single-table inheritance when a mapped base has a table (the subclass's columns join that table, each keeping its own nullability), else SA-P1 | an unread base: unknown; a subclass whose decision is unknown makes the base's column set partial | - |
| SA-N3 | Flask-SQLAlchemy, `should_set_tablename` true (`model.py:267-310`): no `__tablename__` in the MRO, or the nearest one is on a mapped parent model; the class not `__abstract__` and not a direct `DeclarativeBase` subclass | the name `camel_to_snake_case(ClassName)` (`model.py:315-318`, checked against the audited vectors); then `__table_cls__`: a primary-key column among the class's own items, or no base with a table, gives a table (joined inheritance when a parent is mapped); none, with a parent that has a table: single-table inheritance, no table; none and no parent table: SA-P1 | a literal `__tablename__` on a plain mixin or `__abstract__` base is used as written (SA-N1); a `declared_attr` `__tablename__` anywhere: name unknown; any unread member or base: unknown; Flask-SQLAlchemy not pinned to 3.x: generated names unknown | - |
| SA-M1 | `name: Mapped[<T>] = mapped_column(<args>)`, `name: Mapped[<T>]` (no value) | a column named `name` (or the first str positional, or `name=`) | `Mapped` not resolving to `sqlalchemy.orm.Mapped`; `**kw`; a keyword outside the audited `mapped_column` signature; `Mapped[...]` with a `Column(...)` value; an annotation without value whose type neither maps (SA-C1) nor names a mapped class: column D | SA-V2 |
| SA-M2 | `name = Column(<args>)` / `name = mapped_column(<args>)` without annotation | a column per K1-K6; type from the positional type only | no type argument: type unknown | - |
| SA-M3 | `relationship(...)` (annotated or not), `association_proxy`, `column_property`, `composite`, `hybrid_property`, `synonym`, methods with the read decorators, nested classes, `ClassVar`, literal-valued attributes, plain annotations without value | no column (relationships are never claimed) | `deferred`/`column_property`/`composite` wrapping a `Column`; any other value that may be a column (a call to a repository function, a name): D, the class partial | - |
| SA-M4 | `declared_attr` members, `__table__ = Table(...)`, `__mapper_args__` with keys outside `polymorphic_on`, `polymorphic_identity`, `eager_defaults` | none | always: the class's column set partial (no table when `__table__` is assigned) | - |
| SA-M4a | a `declared_attr` method whose body (docstring aside) is exactly `return relationship(...)` or `return association_proxy(...)` | no column; the class stays complete | any other body: SA-M4 | - |
| SA-M4b | `__mapper_args__` key `polymorphic_load` (with the SA-M4 keys) | no table fact; the class stays complete (oracle case `sa_m4b_polymorphic_load`, both majors) | other keys: SA-M4 | - |
| SA-M5 | mixins and `__abstract__` declarative classes: a non-mapped base whose members are `mapped_column`/`Column` attributes (copied per subclass) | the mixin's columns on each mapped subclass | a mixin column whose `ForeignKey` names a column object (needs `declared_attr`): SA-P1; unread mixin members, an uncaptured mixin body: partial | - |
| SA-M6 | `if TYPE_CHECKING:` (resolving to `typing.TYPE_CHECKING`, no `else`) in a class body | adds no member (Python never runs the block); the class stays complete | any other statement: D | - |
| SA-M7 | a call of a module-level alias `<Name> = functools.partial(<Column or mapped_column>, <keyword>=<literal>, ...)` (`functools.partial` or `from functools import partial`; the constructor as SA-K3 resolves it, `db.Column` included; literals `True`, `False`, `None`, integers, plain strings), in a class body (SA-M1, SA-M2) or a Core `Table` (SC-1) | read as the wrapped constructor with the alias's keywords merged under `functools.partial` (a keyword of the call overrides the alias's; the call's positional arguments follow the constructor) (oracle cases `sa_m7_column_alias`, `sa_m7_core_alias`) | an alias with positional arguments besides the constructor, a keyword whose value is not such a literal (a name would resolve in the alias's module), `*`/`**` unpacking: the column D, the class partial; an alias bound more than once or conditionally, any other alias form: SA-M9 or SA-M3's refusal | - |
| SA-M8 | an annotation alias in `Mapped[<Alias>]`, also under `Optional[...]` or `\| None`: a module-level name bound once, unconditionally, in the module or imported, by an assignment (`X = Annotated[...]`, `X = Optional[...]`, `X = A \| B`, `X = int`, with or without `: TypeAlias`) or a `type X = ...` statement; and `Annotated[T, <metadata>]` with at most one relevant `mapped_column(...)`, aliased or inline | read as the aliased annotation (of `Literal[...]`, another library type's subscript and `NewType("X", T)` only that they are neither optional nor carry a column; a class nested in the class body resolves there; oracle case `sa_m8_closed_annotations`); the first `mapped_column(...)` among the metadata is merged under the class's own call as `Column._merge` does: a type, `nullable`, `index`, `unique` or `server_default` the call writes wins, a primary key flag of either holds, foreign keys are added, its `name=` and `key=` are ignored (oracle cases `sa_m8_annotated_alias`, `sa_m8_type_statement`) | a string among the metadata (SQLAlchemy evaluates it), metadata that is a name, a repository call or another SQLAlchemy call, `Annotated` inside `Annotated`, an alias bound more than once or conditionally, a `type` statement without a pin to 2.0.44 or later: with an explicit `mapped_column(...)` SA-M10, without a value SA-M1's refusal; a name the class body binds to anything but a nested class (the annotation then means that) is treated the same; a default on both sides (2.0 keeps the alias's, 2.1 the call's) and foreign keys on both sides: unknown | SA-V1, SA-V5 |
| SA-M9 | a call of a repository function: module-level, undecorated, not `async`, bound once, whose only `return` is its last statement and returns a `Column(...)`, `mapped_column(...)` or SA-M7 alias call; in a class body or a Core `Table` | the returned call, resolved in the function's module, with literal arguments (and literal defaults) of the call in place of the parameters; a literal passed through as the name is the column's name (oracle case `sa_m9_helpers`) | an argument that is not a literal, a parameter the body binds again, `*args`, `**kwargs` and a call with unpacking: that part is unread (SA-M10), and a column whose first argument is such a parameter is D (it may be the name); any other function (several returns, a method, a nested helper): SA-M3's refusal | SA-V2 |
| SA-M10 | a column call (SA-M1, SA-M2, SA-M7, SA-M9, SC-1) with a part the rows do not read: a positional argument that is no type or `ForeignKey(...)`, `**kwargs`, an annotation that may be an alias beside an explicit `mapped_column(...)` (a type of another library is none when the nearest `uv.lock` or `poetry.lock` lists the package named like the import, and neither SQLAlchemy nor SQLModel among all it can install) | the column by name, every fact the call writes itself, and unknown every fact the unread part may set (type, nullability, defaults, foreign keys, index, unique; the constraint set partial). The name is a fact when the call writes it, when the unread part cannot be a string in the type position (a class of the repository, or a call of one whose bases are repository or SQLAlchemy type classes) nor bring `name=`, or when a constraint or index of the table, or a `ForeignKey("<table>.<x>")` of any table of the metadata, names the attribute as a string (under SA-V2 the string names a column of the table; not with `**kwargs`, which can hold both `name=` and `key=`) (oracle case `sa_m10_unread`) | any other attribute name: the column is an inferred record on SA-V7 (confidence 0.3, no claim checked), the column set partial, its edges inferred; a foreign key to such a column is a fact whose target is not (`inferred_facts`); an assumed name another column of the table is written with: D; a literal, a lambda, an unpacked `*args` or an unread parameter as the first argument, and an unread first argument beside a type written elsewhere in the call (it is the name): D; other sources that read a column through this package (Alembic): D as before | SA-V2, SA-V7 |
| SA-C1 | annotation types without an explicit type: `int`, `str`, `bool`, `float`, `bytes`, `decimal.Decimal`, `datetime.date`/`datetime`/`time`/`timedelta`, `uuid.UUID` (the audited `_type_map`) | `Integer`, `String` (no length), `Boolean`, `Float` (2.0) / `Double` (2.1), `LargeBinary`, `Numeric`, `Date`, `DateTime`, `Time`, `Interval`, `Uuid`, rendered by T1 | a type outside the map and outside SA-K2, `Literal[...]`, a generic (`list[...]`, `dict[...]`), an alias the resolver cannot read, a string annotation it cannot read, `float` without a pin: type unknown | SA-V5 |
| SA-C2 | explicit type: first non-str positional of `mapped_column`/`Column`, or `type_=`; a T1 class | as T1 | T1 refusals (uppercase SQL types such as `TIMESTAMP`, dialect types such as `JSONB`, `TypeDecorator` subclasses: type unknown) | - |
| SA-C2b | `<M>.as_mutable(<type>)` in the type position, `<M>` one of `sqlalchemy.ext.mutable`'s `Mutable`, `MutableDict`, `MutableList`, `MutableSet` or a repository class whose bases are those (or builtins) and that does not define `as_mutable` | the type it is given (`as_mutable` returns it; oracle case `sa_c2b_mutable`) | another base, several arguments, an argument that is no type: SA-M10 | - |
| SA-C3 | nullability: `nullable=` literal, else a `PrimaryKeyConstraint` column (not null), else the annotation (`Optional[X]`, `X \| None`, `Union[X, None]`: nullable), else `not primary_key` | one value when it holds on both dialects; a primary key that is nullable in the metadata (an `Optional` or `nullable=True` primary key, a `nullable=True` column of a `PrimaryKeyConstraint`, a Core `Column(..., primary_key=True, nullable=True)`): per dialect, nullable on sqlite and not null on postgresql (oracle cases `f1_optional_pk`, `sa_c3_dialect_nullable`) | non-literal `nullable`, an unread annotation; a column nullable in the metadata whose primary-key status is not known (the table's primary key open): unknown | SA-V6 |
| SA-C4 | enum columns: a repository `enum.Enum` subclass annotation, `Enum(<that class>)`, `Enum("<a>", "<b>", name="<str>")` | postgresql: a native enum type named `name=` or the lower-cased class name; sqlite: `VARCHAR(n)`, n the longest literal label; labels and CHECK constraints never claimed | `native_enum=False`, `values_callable=`, `length=`, `create_constraint=`, a non-literal member set, `Literal[...]`: type unknown; a class-based enum on sqlite (its member names are not read): type unknown | SA-V6 |
| SA-C5 | `primary_key`, `index`, `unique`, `default`, `insert_default`, `server_default`, `onupdate`, `server_onupdate`, `autoincrement`, `comment`, `key` keywords; `doc`, `info`, `use_existing_column`, `sort_order`, `deferred*`, `active_history` and the dataclass keywords (`init`, `repr`, `default_factory`, `kw_only`, `compare`, `hash`, `dataclass_metadata`) | as K2/K4/K5 (`insert_default` as `default`); `key=` (a str literal) is the column's key in `table.c`, which SA-X1, SC-1 and SA-C6 resolve strings through (no fact of its own); `server_default=None` is none; `index=True`: an index over the column, its generated name never claimed; `unique=True`: a unique fact over the column, no name; `index`/`unique` false only when the table's constraint set is complete and lists no single-column one; `server_default` per dialect, absent: false, except a primary key with an integer or unknown type or `autoincrement=` on postgresql (SERIAL): unknown | as K2/K4/K5; `default_factory`: default unknown; a `key=` that is not a str literal: the table's constraint strings and the foreign keys that target it unresolved; `quote`, `system`, `insert_sentinel`, dialect keywords: column D | - |
| SA-C6 | `ForeignKey("<t>.<c>"[, ondelete=, onupdate=])` positional; `ForeignKey(<Class>.<attr>)`, `ForeignKey(<Class>.__table__.c.<col>)` and `ForeignKey(<table>.c.<col>)` resolving to a claimed column of the group | a foreign key (K3's last-dot split for strings); the target column found by key in the target's `table.c` (SQLAlchemy's `_link_to_col_by_colstring`) and claimed by name; the type of an annotated column that writes none is its target's, not the annotation's (oracle case `sa_c6_annotated_fk`), unknown when the target's is not read | as K3; another keyword, an object target that does not resolve, a target that names no key of a read table: the foreign keys unknown; an object target bound after its use: SA-P1 | - |
| SA-X1 | `__table_args__` tuple of TA1-TA3 elements, `ForeignKeyConstraint([...], [...][, ondelete=, onupdate=, name=])` and `PrimaryKeyConstraint(...)` with literal column lists; a trailing literal dict (or a dict alone) with only `schema` or `comment` | constraints, their string columns resolved by key in `table.c` (the column name unless `key=` is given, never the attribute name) and claimed by column name; `schema` claimed; names only as written and only without a `naming_convention` (SA-K1) | a string that names no key of a complete column set, a dict or a non-None literal anywhere but the last element, an options key that is neither a `Table()` keyword nor `<dialect>_<argument>`: SA-P1; a dialect argument other than SA-X1b's `postgresql_with`: no table claimed (not audited); a column the string may name not read, a non-literal `key=`: the constraint not claimed (TA-D); an `Index` or `UniqueConstraint` with a `<dialect>_where` keyword (`postgresql_where`, `sqlite_where`, any dialect; a partial index, which holds only for the rows the predicate selects): not claimed, the constraint set partial (oracle case `sa_x1_partial_index`); another `Table()` keyword such as `extend_existing`: TA-D, the column set partial too | - |
| SA-X1b | the `__table_args__` options key `postgresql_with` | SQLAlchemy 2.1: no fact, the table stays complete (oracle case `sa_x1b_dialect_option`) | 2.0 rejects the key when the class is created (`ArgumentError`, the oracle's import error): SA-P1; unpinned: no table claimed; any other dialect-prefixed key: TA-D | SA-V1 |
| SA-X2 | post-definition mutation sites (X1 of python-models.md) and DDL hooks | none (completeness only) | as L8: an unresolved production site reaches every production table of every group; an attribute assignment that may rename a table refuses it | - |
| SC-1 | `Table("<name>", <metadata>, Column(...)..., <constraints>..., schema="<str>"?)` | a table with K-row columns and TA/SA-X1 constraints (strings resolved by key, as SA-X1) | a constraint string that names no key, a name the call uses before its module-level binding: SA-P1; non-literal name, `autoload_with`, `extend_existing`, `*columns` unpacking, a conditional call, a metadata argument that is not a module-level `MetaData()`, `<Base>.metadata` or `db.metadata`, a `Column` that K1 refuses: partial or D as the K rows say | SA-V3 |
| T1 | type rendering of the T1 classes per dialect (table below) | the rendered type for `sqlite` and `postgresql` | a class or argument the table does not list: type unknown | SA-V1, SA-V6 |
| T1b | the uppercase generic types `INTEGER`, `BIGINT`, `BOOLEAN`, `TEXT`, `VARCHAR`/`VARCHAR(n)`, `CHAR(n)`, `TIMESTAMP`/`TIMESTAMP(timezone=True)` and the postgresql types `JSONB`, `TSVECTOR`, `ARRAY(Integer)`, `ARRAY(String)` (`sqlalchemy.ARRAY` or `sqlalchemy.dialects.postgresql.ARRAY`) | the rendered type per dialect (table below; oracle cases `t1b_types`, `t1b_postgresql`) | other arguments, other uppercase or dialect types (`CITEXT`, `INET`, ...): type unknown; a postgresql type on sqlite (no rendering: create_all fails there): type unknown on sqlite | SA-V1, SA-V6 |
| SA-L1 | the kit's records (ADR 0058) for the claimed tables | table and column nodes, `contains` edges, claims | - | - |
| SA-L2 | foreign keys within one group | `foreign_key` edges to the one table of the group with that name and schema | none or several: unresolved or ambiguous, a diagnostic | SA-V3 |
| SA-L3 | a migration set that defines a claimed table's name | `schema_model_migration_overlap`, never merged | - | SA-V4 |
| SA-U1 | `map_imperatively`, classical mappers, `DeferredReflection`, `automap_base()` | none | always: marker "tables defined at run time, not read" | - |
| SA-P1 | provable import failures: no `__tablename__`/`__table__` and no mapped base with a table, `__table_args__` or a primary key on a single-table subclass, a column name already on the inherited table, a complete column set without a primary key; a constraint or index string that names no column key (`ConstraintColumnNotFoundError`), a `__table_args__` element or options key `Table()` rejects (SA-X1); a name a class statement (decorators, bases, keywords, class-body values, method decorators) or a module-level `Table(...)` call uses before its one module-level binding (`NameError`; a class is bound at the end of its statement; not when a class-body binding, a star import or a builtin of the name exists; annotations are not checked) | `schema_model_import_failure`, no table for the class or call; every other table of the module withdrawn (`schema_model_not_claimed`, SA-P1: the import fails) | - | SA-V2 |
| D | any other form; a class decorator (the table claimed, its column and constraint sets partial and its primary key open) | nothing; the class or column partial with the reason | always | - |

### Models in Alembic revisions (row SA-R1)

A revision that needs a model defines its own copy, as the table was at that
revision. A class or Core table written in a revision file is therefore no
table of today's schema: no table, column, key or table access comes from the
file, and the info diagnostic `schema_model_in_revision` names the classes with
a `__tablename__` and the Tables it left out ("This Alembic revision defines
models for its own use, which are not shown as part of today's schema: OldUser,
old_links").

A revision file is a Python file that assigns `revision` at module level, below
a directory the Alembic settings name, whether or not the set's revisions are
read: `script_location` or `version_locations` in the `[alembic]` section of an
`alembic.ini` or the `[tool.alembic]` table of a `pyproject.toml`, or
Flask-Migrate's `migrations/`. A `package:path` location is the path below any
directory that ends in the package's (`shop:migrations` is
`src/shop/migrations`). Any other file of the directory (a helper) is read as
usual, and so is a revision in a directory no settings file names.
The same files are left out of the SQLModel reader. Fixture:
`testdata/fixtures/alembic-revision-models`.

### T1 rendering (oracle-checked)

| class (arguments) | sqlite | postgresql |
|---|---|---|
| `Integer` | `INTEGER` | `INTEGER` |
| `BigInteger` | `BIGINT` | `BIGINT` |
| `SmallInteger` | `SMALLINT` | `SMALLINT` |
| `String` / `String(n)` | `VARCHAR` / `VARCHAR(n)` | `VARCHAR` / `VARCHAR(n)` |
| `Text` | `TEXT` | `TEXT` |
| `Boolean` | `BOOLEAN` | `BOOLEAN` |
| `Numeric` / `Numeric(p, s)` | `NUMERIC` / `NUMERIC(p, s)` | `NUMERIC` / `NUMERIC(p, s)` |
| `Float` (2.0 `Mapped[float]`) | `FLOAT` | `DOUBLE PRECISION` |
| `Double` (2.1 `Mapped[float]`) | `DOUBLE` | `DOUBLE PRECISION` |
| `Date` | `DATE` | `DATE` |
| `DateTime` / `DateTime(timezone=True)` | `DATETIME` / `DATETIME` | `TIMESTAMP WITHOUT TIME ZONE` / `TIMESTAMP WITH TIME ZONE` |
| `Time` | `TIME` | `TIME WITHOUT TIME ZONE` |
| `Interval` | `DATETIME` | `INTERVAL` |
| `Uuid` | `CHAR(32)` | `UUID` |
| `LargeBinary` | `BLOB` | `BYTEA` |
| `JSON` | `JSON` | `JSON` |
| `Enum` | SA-C4 | SA-C4 |
| T1b: `INTEGER`, `BIGINT`, `BOOLEAN`, `TEXT` | as named | as named |
| T1b: `VARCHAR` / `VARCHAR(n)` / `CHAR(n)` | `VARCHAR` / `VARCHAR(n)` / `CHAR(n)` | `VARCHAR` / `VARCHAR(n)` / `CHAR(n)` |
| T1b: `TIMESTAMP` / `TIMESTAMP(timezone=True)` | `TIMESTAMP` / `TIMESTAMP` | `TIMESTAMP WITHOUT TIME ZONE` / `TIMESTAMP WITH TIME ZONE` |
| T1b: `JSONB`, `TSVECTOR` | unknown (no rendering) | `JSONB`, `TSVECTOR` |
| T1b: `ARRAY(Integer)`, `ARRAY(String)` | unknown (no rendering) | `INTEGER[]`, `VARCHAR[]` |

`Unicode`, `UnicodeText` and the other T1 arguments are claimed only once a
fixture row compares them; until then their type is unknown.

## Decisions taken with Part A (provisional, developer may revise)

- Both 2.0.x and 2.1.x are read, with per-major cells (only `Mapped[float]`
  differs in the audited type map; `Table` gains two private keywords and
  `String` gains `collation_schema` in 2.1, neither read).
- Flask-SQLAlchemy 2.x is D.
- Nullability is claimed per dialect where the oracle shows it (SA-C3); an
  enum on sqlite is `VARCHAR(n)` where the oracle compares it, and CHECK
  constraints are never claimed (SA-C4).
- An Alembic set and the models of the same repository are both shown,
  never merged.
- Naming conventions (`MetaData(naming_convention=...)`) are never claimed:
  generated index and constraint names stay unknown.

## Proposed rows (census findings): decisions

The census found forms that the first table sent to D or left partial.
Decided and implemented with oracle cases (T101):

| proposal | decision |
|---|---|
| SA-M6 (`if TYPE_CHECKING:` adds no member) | accepted: row SA-M6, fixture `sa_m6_proposed` |
| SA-M4a (`declared_attr` returning `relationship(...)`/`association_proxy(...)` adds no column) | accepted: row SA-M4a, fixture `sa_m6_proposed` |
| SA-M4b (`polymorphic_load`) | accepted: the oracle case shows the facts unchanged under both majors (row SA-M4b) |
| SA-X1b (dialect-prefixed `__table_args__` keys) | narrowed to `postgresql_with`, the key the census found: SQLAlchemy 2.1 accepts it with the facts unchanged, 2.0 rejects it (an import failure); every other dialect-prefixed key stays TA-D (row SA-X1b) |
| T1b (uppercase generic types, postgresql types) | the types each oracle case compares (row T1b); `CITEXT` (needs an extension) and every other type stays unknown |

## Oracle

`scripts/oracle/sqlalchemy_catalog.sh` imports each module of
`testdata/fixtures/sqlalchemy-models` (fixtures only, never corpus code) in
a scratch virtual environment per major, applies its metadata with
`metadata.create_all()` on SQLite and on a scratch Postgres 17 database,
reads the catalog back with `sqlalchemy.inspect` (columns, compiled types,
nullability, primary keys, foreign keys with ON DELETE, indexes, unique
constraints, Postgres enum types) and compares it with the facts the rows
predict (`testdata/fixtures/sqlalchemy-models.oracle/expect.json`). Any
difference is a disagreement and a precision stop. The catalogs read are
kept as `catalog-2.0.59.json` and `catalog-2.1.10.json`; the front end's
claims are compared with them.

Result (2026-12-20, Part A): 14 modules, 25 tables, both dialects, both
majors: zero disagreements.

Result (2026-12-20, front end): 18 modules (the T1b, SA-M4b and SA-X1b
cases added; a module may name the dialects it is compared on, for the
postgresql-only types), 31 tables under 2.0.59 and 32 under 2.1.10 (2.0
rejects `postgresql_with`): zero disagreements between the predictions
and the catalogs. `TestSQLAlchemyOracle` then compares the front end's
own claims with the committed catalogs, pinned to each release: the
tables and complete column sets, every claimed type, nullability,
server-default presence, primary key, index and unique flag, foreign key
(with ON DELETE) and listed index and unique constraint, on both dialects:
1,463 facts (2.0.59) and 1,492 (2.1.10), zero disagreements. A table whose
create_all fails on a dialect (a postgresql type on sqlite) must leave
that column's type on the dialect unknown. Python-side defaults and CHECK
constraints are not in the catalog: their claims are verification
`mapped`.

Result (2026-12-20, T101 coverage classes): 23 modules (`sa_c3_dialect_nullable`,
`sa_m7_column_alias`, `sa_m7_core_alias`, `sa_k4_audited`,
`sa_k4_generic_repr` added; the venvs add Flask-Login 0.6.3 and
SQLAlchemy-Utils 0.42.1): zero disagreements between the predictions and
the catalogs on both majors and dialects. `sa_k4_generic_repr` does not
import under 2.1.10 (SQLAlchemy-Utils 0.42.1 reads a name 2.1 removed),
which the front end states as SA-P1 under a 2.1 pin.
`TestSQLAlchemyOracle` also compares per-dialect nullability: 1,910 facts
(2.0.59) and 1,867 (2.1.10), zero disagreements; a planted swap of the
two dialects' nullability gave 12 disagreements.

Result (2026-12-21, T101 review fixes): 34 modules (`sa_x1_keyed_columns`,
`sc1_keyed`, `sa_k1_naming_assigned`, and `sa_p1_attr_unique`,
`sa_p1_attr_index`, `sa_p1_dict_middle`, `sa_p1_option_keyword`,
`sa_p1_core_name`, `sa_p1_alias_later`, `sa_p1_fk_later`,
`sa_p1_base_later`, which fail to import on both majors): zero
disagreements between the predictions and the catalogs on both majors and
dialects. `TestSQLAlchemyOracle` also requires an SA-P1 diagnostic and no
table exactly for the modules whose import fails: 2,093 facts (2.0.59)
and 2,050 (2.1.10), zero disagreements.

Result (2026-12-21, partial indexes): 35 modules (`sa_x1_partial_index`
added: `postgresql_where` and `sqlite_where` indexes, a unique index
carrying both, beside a plain index). The catalogs now record whether an
index is partial (`pg_index.indpred`, SQLite's `PRAGMA index_list`), and
neither the predictions nor `TestSQLAlchemyOracle` may match a claimed
index or unique fact to a partial index: zero disagreements on both
majors and dialects, 2,169 facts (2.0.59) and 2,126 (2.1.10). With the
refusal disabled the same comparison gives 4 disagreements per release
(each predicate index claimed as a plain unique index on the dialect that
applies it).

Result (2026-12-23, Revision 4): 43 modules (`sa_m8_annotated_alias`,
`sa_m8_closed_annotations`,
`sa_m8_type_statement`, `sa_m9_helpers`, `sa_m10_unread`, `sa_c2b_mutable`,
`sa_c6_annotated_fk` and the imported `sa_m8_shared` added): zero
disagreements between the predictions and the catalogs on both majors and
dialects. `TestSQLAlchemyOracle`: 2,869 facts (2.0.59) and 2,826 (2.1.10),
zero disagreements; a column whose name rests on SA-V7 is not compared when
the catalog has no such name (`sa_m10_unread` holds a helper that returns the
name of its column), and `TestSQLAlchemyAssumedNames` keeps the list of
those columns. `scripts/oracle/sqlalchemy_random.sh` (never run by CI)
compares 700 classes with generated columns (32,626 facts) and hand-written
edge cases with SQLAlchemy's metadata: no wrong fact on either release.

## Audits

`scripts/oracle/sqlalchemy_audit.py` writes, per release, every keyword of
`mapped_column`, `Column`, `relationship`, `ForeignKey`, `Table`, `Index`,
`UniqueConstraint`, `CheckConstraint`, `ForeignKeyConstraint`,
`PrimaryKeyConstraint`, `Enum`, `String`, `Numeric`, `DateTime` and
`MetaData`, the annotation type map, the generic type classes, the module
each Flask-SQLAlchemy `db.<Name>` resolves to, and `camel_to_snake_case`
vectors. `TestSQLAlchemyAudit` (`internal/lang/python`) checks that the
payload classifies every audited keyword of the constructors it captures;
the front end's `TestSQLAlchemyAudit` checks its own tables against the
same audits of both majors: the annotation type map (SA-C1), every
`db.<Name>` it resolves (SA-K3), the classification of every
`mapped_column` and `Column` keyword (SA-C5), the T1 and other type
classes, and `camel_to_snake_case` (SA-N3).

`scripts/oracle/sqlalchemy_extras_audit.py` audits SA-K4's external
classes in the same environments: the names `flask_login.UserMixin`'s body
defines (none a column, relationship or mapping attribute; metaclass
`type`; base `object`), and `generic_repr` applied bare and with field
names to a plain class (it returns the class and changes only
`__repr__`), or the import failure under a major.
`TestSQLAlchemyExtrasAudit` checks the front end's allowlists, names,
versions and SA-P1 majors against both audits.

## Known gaps

- Annotations are not checked for names used before they are bound
  (SA-P1): whether a class body's annotations are evaluated when it runs
  depends on the Python version and on `from __future__ import
  annotations`.
- `Index(...)` dialect keywords other than `<dialect>_where` (for example
  `postgresql_using=`) are not audited: the index is claimed with its
  columns and uniqueness, the keyword's effect not stated. An index or
  unique constraint with a `<dialect>_where` predicate (a partial index)
  is not claimed (SA-X1).
- A module that fails to import withdraws its own tables only; the
  modules that import it are not followed.

- Enum labels are never claimed, and a class-based enum's sqlite type
  (`VARCHAR` sized by the longest member name) is unknown: the enum class
  body is not in the payload.
- A table with a postgresql-only type cannot be created on sqlite; the
  table is still listed for both dialects with that column's sqlite type
  unknown.
- A class decorator runs after the table is made: the table is claimed
  with its column and constraint sets partial and its primary key open.
- A column whose call has a part that is not read (redash's
  `id = primary_key("Org")`, which reads its type from a settings
  dictionary) is claimed by name only (SA-M10); a repository function
  outside SA-M9's shape, and a mixin from another file whose body has only
  methods, leave the column set partial.
- External mixins and class decorators other than SA-K4's audited list
  (and those on the list at another version) are not read: the classes
  using them keep a partial column set, and a Flask-SQLAlchemy class
  whose generated name could be overridden by such a base has no table.
