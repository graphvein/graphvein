# Entry points in Rust: clap and rmcp

T104 (ADR 0103 and its Revisions 1 to 6). The shared record shapes,
identities and diagnostic codes are rows EF-1..EF-18 of
[entry-points.md](entry-points.md); this file is the Rust family's claim
table: clap's derive and builder (framework `clap`; the crates `clap`,
`clap_builder`, `clap_derive`) and rmcp's tool routers (library `rmcp`;
the crates `rmcp`, `rmcp-macros`). Files of the language `rust` are read;
the family declares both transports read
(`entrypoint.MarkTransportRead("rust", cli, mcp)`).

Code: `internal/extract/entry/pass_rust.go` (`RustTable`, `RustInferred`,
programs, items and their nodes), `pass_rust_walk.go` (the walk from
`main` to the parse and the accepted startup shapes),
`pass_rust_derive.go` (the derive tree), `pass_rust_builder.go` (the
builder tree and its dispatch), `pass_rust_dispatch.go` (the derive
dispatch and the occurrence checks), `pass_rust_emit.go` (records,
tiers, duplicate words), `pass_rust_rmcp.go` (routers, served sets,
tools), `pass_rust_attrs.go` (attribute keys, heck casing),
`pass_rust_versions.go` (version selection), `pass_rust_api.go` with
`pass_rust_api.txt` (the API audit's rows the pass reads by name) over
the cached entry syntax (`RustFacts.Entry`, payload version 1; the
capture is `internal/lang/rust/entry*.go`) and the shared Rust module
resolver (`internal/lang/rust/entry_link.go`: binary targets, crate
files, external crates, locked releases under the lockfile rules of
[rust-method-calls.md](../../lang/rust-method-calls.md), the derive
feature, path resolution without configured code). Which crate a path
names, which file a target compiles and what a call does are decided at
link time; nothing is executed.

## Versions

Every row is version-dependent (`version_basis` `lockfile`). For a file,
each crate of the family is the release the workspace's `Cargo.lock`
locks for the file's package (the lockfile rules CA-1..CA-29 of
[rust-method-calls.md](../../lang/rust-method-calls.md): the package's own
dependency, every requirement met, a crates.io source with a checksum,
nothing patched or replaced, the checked closure clean): clap and the
`clap_builder` it pins (the derive also `clap_derive`), rmcp and the
`rmcp-macros` it requires.

| locked release | tier |
|---|---|
| an admitted release: clap 4.5.28..4.6.9, the clap_builder and clap_derive releases those pin, rmcp and rmcp-macros 1.0.0..3.11.0 (`scripts/oracle/entry_rs/admitted.json`, kept equal to `rsAdmitted` by `TestRustAdmittedReleases`) | fact |
| a release newer than the newest admitted release of the same major version (clap 4.6.10, clap_builder 4.6.10, rmcp and rmcp-macros 3.12) | inferred, EA-2, read as that newest admitted release; a record resting on several such crates lists each (`releases_read`) |
| no lockfile, an unmet requirement, a source other than crates.io, a `[patch]`, `[replace]`, `paths` override or vendored source of the closure, an older or unlisted release | nothing (rows ECL-V1, EMR-V1): stricter than the toolchain rows GRS-28 and GRS-29, which would allow EA-2 for vendored and replaced library code |

The rmcp-macros line decides the default router a `#[tool_handler]`
serves: rmcp-macros 1.0.0..1.3.0 serve the field `self.tool_router`
(read by the field form of EMR-C1), from 1.4.0 `Self::tool_router()`.
The derives resolve to clap only when the package enables clap's
`derive` feature in every build (rows DF-4..DF-6) for every crate holding
the file that may be a program's: a build script's crate (row DF-7: its
dependencies resolve their features apart) is left out, since a build
script runs at build time and serves no command.
The feature enabled only through the package's own `default` feature
(`[features] default = ["cli"]`, `cli = ["clap/derive"]`, also
`clap?/derive`, with clap a normal, non-optional dependency named by its
key) is read under EA-7 (row DF-10 of the Rust method-call rules): Cargo
turns `default` on unless the build runs with `--no-default-features`, a
build option the index does not read, so every record of the tree is
inferred and names EA-7, never a fact. Any other feature path (a feature
other than `default` reaching it, an optional dependency, a value not
read) is refused (row DF-D).

## Programs and accepted shapes

A program is a binary target (toolchain rows GRS-3..GRS-5): `src/main.rs`,
`src/bin/*.rs`, `src/bin/*/main.rs` and every `[[bin]]`, as cargo
discovers them; its files are its crate and the library crates it links
from the repository (its package's library and path dependencies,
GRS-6, GRS-27). A `[[bin]]` with `required-features` makes every record
of the program `conditional`, as does a file whose module chain carries
`#[cfg]` (GRS-13). A crate root with `#![no_main]`, `#![no_std]` or
`#![feature(..)]` is not read (GRS-14, GRS-2). Records are made per
program: a tree two programs parse gives each its own records (`@2`
identities, EF-3), each with `program` (the binary's name) and
`program_file` (its crate root).

The walk starts at the program's `main` (grammar row RSG-200) and reads
the calls of each body block (not of branches, loops, closures or async
blocks) in source order: the first that is a parse ends the walk (rows
ECL-K1, ECL-B4); a call that resolves, without configured code, to a
function of the program's files with a body is walked in turn, to a
depth of four functions. A parse is `X::parse()`, `X::try_parse()`,
`X::parse_from(a)` or `X::try_parse_from(a)` with X a clap Parser type
(and no impl, blanket impl, impl of a trait of the program declaring a
method of that name, or item macro of the program's code outside test
code naming the type or the function may define a function of that name
for it; an impl for
it of a dependency's trait other than std's or clap's adds EA-1 and EA-5), or a matches method
(`get_matches`, `try_get_matches`, `get_matches_mut` and their `_from`
forms) on a builder tree. A `_from` form reads the program's command line
only with `std::env::args()` or `std::env::args_os()`, std resolved
(GRS-19, RSG-203); with another argument the parse claims nothing.

The code that runs before the parse (in `main` and in each function on
the way) is read against a closed list of accepted shapes: local items,
`use` declarations and `let` bindings of plain values (literals, names,
paths, tuples, arrays and references of those). Anything else moves
every record of the parse to the inferred tier:

| form before the parse | assumptions |
|---|---|
| a call or method call | EA-3, EA-5 |
| a std macro (`println!`, `include!`, ...) | EA-3 |
| any other macro invocation | EA-1, EA-3, EA-5 |
| a branch, loop, `?`, `.await`, store, closure, a statement attribute, a binding of any other value, a panic or the unwrap family (runtime audit class `may-panic`) | EA-3 |
| an item-position macro of a dependency in the program's code whose tokens the capture does not keep (it might define the parse function) | EA-1, EA-5 |
| `#[tokio::main]` on `main` or on a function on the way at an audited tokio-macros release (row ECL-A1) | nothing: the body runs as written |
| any other attribute macro on `main` or on a function on the way (`#[tokio::main(crate = ..)]`, `flavor = "local"`, another release, any other attribute that is not inert, grammar row RSG-196) | EA-1 |
| a function on the way under `#[cfg]` | EA-3 |
| a kind the grammar audit refuses (an `unsafe` block, an unread macro) | EA-3 |
| a `return`, `process::exit`, `abort`, `exec` (class `exits`), a parse error or a form the capture could not read | nothing is claimed |
| a panic of class `panics` (`panic!`, `unreachable!`, `todo!`, `unimplemented!`) in the body or a plain block of it (a visible failure: every run ends there) | nothing is claimed |
| a call in the body or a plain block of a repository function that fails visibly: an exit or a panic in its body or a plain block, a declared `-> !`, or such a call in turn (followed to a depth of four functions; an async function only when the call is awaited) | nothing is claimed |
| inside an async runtime (an ECL-A1 `main`, an async function on the way), a call of a `#[tokio::main]` function (its `block_on` panics inside a runtime, the tokio audit) | nothing is claimed |
| a value of a repository type with a `Drop` impl (a unit or tuple struct, a variant, a struct literal, a constant, a repository function's result; drop glue through the fields' types), dropped where the startup code runs (`let _ = Guard;`, a temporary): the drop is code that runs | EA-3; nothing is claimed when the drop fails visibly; a `drop` with no call, macro, exit, store or nested record adds nothing |
| a value of a type the pass cannot name while the program has a repository `Drop` impl | as the worst of the program's Drop impls |

The same shapes read the repository code clap runs while it builds the
command, inside the parse or matches call (review findings RV-A4,
RV-A5): the key values of the clap helper attributes (`command`, `clap`,
`arg`, `value`, `group`) of every item, field and variant of the derive
tree, the arguments of every builder method (`.about(side())`), and the
statements of a tree function before its tail (row ECL-B2). A literal,
a path, std's compile-time macros (`env!`, `concat!`, `include_str!`,
`stringify!`, ..), clap's value macros (`value_parser!`, `arg!`,
`crate_version!`, ..) and clap's own value chains (`Arg::new(..)
.long(..)`, `clap::value_parser!(u8).range(1..)`: a path or macro of
clap and its methods, unless a trait of the program declares a method of
that name) pass; any other call or method call puts every record of the
tree on EA-3 and EA-5, another macro as before the parse, a closure (run
only at parse time) EA-3; a call of a repository function that fails
visibly claims nothing of the tree. `default_value_t` (and its list and
`os` forms) formats its value when the argument is built: a value that is
not a literal, a constant of a primitive type or a `value_enum` value, and
the flag form on a field of a non-primitive type (its `Default`), put the
tree on EA-3 and EA-5.

A repository `.cargo/config.toml` (or `.cargo/config`) at the package's
directory or above that names a `runner` (GRS-25) leaves the program's
handlers unproven: the runner may change its arguments.

## Claim contract

| id | form | claim | refusal / unknown |
|---|---|---|---|
| ECL-V1 | the version of clap, clap_builder and (derive) clap_derive for the file of the tree's root (section "Versions") | fact at an admitted release; EA-2 for a newer release of the same major | any other: no record of the tree |
| ECL-K1 | a parse reach of a struct or enum whose derives resolve to clap's `Parser` (section "Programs and accepted shapes") | the root `cli_command` (path empty), owner the type, `program` the binary's name; the tree its fields (and, for an enum, its variants) build; existence under the startup's assumptions | no reach, a reach that is no command-line parse, an inherent, trait, blanket or macro-made function of the method's name, an unread derive (another crate, the `derive` feature off), a type in another derive's or attribute macro's reach (EA-1: the record is inferred) |
| ECL-A1 | `#[tokio::main]` or `#[tokio::main(<keys>)]` on an async `main` or function on the way: the path written `tokio::main`, resolving through the package's own dependency to tokio's `main` (the re-export of tokio-macros' `main`, or of `main_rt` without tokio's `rt-multi-thread` feature), the lockfile selecting tokio-macros 2.5.0, 2.6.0, 2.6.1, 2.7.0, 2.7.1 or 2.7.2 for every crate holding the file, the keys among `flavor` (`"multi_thread"` or `"current_thread"`), `worker_threads`, `start_paused`, `unhandled_panic`, `name` | no assumption: the expansion (read at each release) keeps the outer attributes, visibility and signature less `async`, moves the body into `let body = async { .. };` and returns `Builder::new_multi_thread()` (or `new_current_thread()`) with the keys' runtime settings `.enable_all().build().expect(..).block_on(body)`: the body runs once, as written, its `return` and `?` leaving the function as before; only for the outermost runtime: a `#[tokio::main]` function reached from code already inside a runtime panics before its body (the tokio audit, "Runtime re-entry") | another path, `crate = ..`, `flavor = "local"`, another key or release: EA-1; reached inside a runtime: nothing (the walk), `handler: unproven` (a handler) |
| ECL-K2 | a `#[command(subcommand)]` field of type `E`, `Box<E>` or `Option<E>` (prelude names not shadowed), `E` an enum deriving clap's `Subcommand` or `Parser` | `E`'s variants are children of the command; a type other than `Option<..>` makes the command need a subcommand (`runnable: false`, `handler: none`) whatever the enum's read gives; a Parser enum's own `name` names no command here (clap reads the field through the enum's Subcommand impl) | `E` not such an enum: `children_unread` and a `cli_child_unproven` diagnostic; a second subcommand field: `children_unread`; an enum whose keys are not read: none of its variants, `children_unread` |
| ECL-R1 | a variant of a reached enum: unit, named fields, or one unnamed field of an `Args` struct; a Parser struct's or Parser enum's own literal `name` (the root command's name, which names no path) | a child owned by the enum; name a literal `name` key (last writer), else the identifier (`r#` removed) in the variant's last `rename_all`, else the enum's, else kebab-case (heck 0.5 word boundaries) | a non-literal `name`, `rename_all` or key list, a non-ASCII identifier, two unnamed fields, a `name` on a Subcommand enum: no node, `children_unread` on the parent |
| ECL-R2 | a `#[command(subcommand)]` variant with one unnamed field of a Subcommand enum | a child whose children are the field enum's variants; it needs a subcommand | another field type: `children_unread` on the child |
| ECL-R3 | `#[command(flatten)]`: a field of an `Args` struct, or a variant with one unnamed field of a Subcommand enum | the struct's fields and keys, or the enum's variants and keys, apply at this level in order | another type: `children_unread` on the level |
| ECL-R4 | literal `alias`, `aliases`, `visible_alias`, `visible_aliases`, `hide` keys | `aliases` (appended in order; `None` clears), `hidden` (last writer) | a non-literal value: `aliases_unknown` or `hidden_unknown`, the field left out |
| ECL-R5 | `#[command(external_subcommand)]`, `allow_external_subcommands`, `external_subcommand_value_parser` | no node; the level carries `external_subcommands: true` | a configured external variant: `children_unread` |
| ECL-R6 | `#[command(skip)]` on a variant | no node | - |
| ECL-S1 | the settings a command reads, in clap_derive's emission order (a struct's fields then its own keys; an enum's variants then its own keys, applied to the command holding the field; a field's implicit `subcommand_required(true)` after the field enum's keys; a variant's own keys last) | `subcommand_required` last written true, or a needed subcommand: `runnable: false` and `handler: none` | a non-literal writer, `arg_required_else_help` other than a literal `false`, an argument group (`#[group]`, `group`, `groups`) on the command or an ancestor: `runnable_unknown` |
| ECL-U1 | `infer_subcommands` not proven `false` on the command or an ancestor (a global setting) | `matching_unread: true` (a typed prefix may select it) | always |
| ECL-C2 | a clap type, variant or field under `#[cfg]`, a module chain under `#[cfg]`, a dispatch match under a statement-level `cfg`/`cfg_attr` or in a block a `cfg!` condition decides | the registration and its subtree are `conditional`; a configured dispatch proves no handler | `#[cfg_attr]` on a clap field or variant: `children_unread` (ECL-D) |
| ECL-B1 | `Command::new(<name>)` with `Command` resolving to clap's or clap_builder's, `<name>` a string literal or clap's `crate_name!()` (the package name) | a command object owned by the enclosing function | another name: no tree, `cli_name_dynamic`; `clap::command!()`: ECL-D |
| ECL-B2 | `.subcommand(<tree>)` on a tree, `<tree>` an ECL-B1 chain, one immutable binding whose only other occurrence is this one, or a call of a repository function without parameters whose body's tail is a tree and which has no other exit (`return`, `?`), its statements before the tail read as startup code (section "Programs and accepted shapes"); `.name(<literal>)` | children in order, `has_subcommand`; `.name` renames (last writer) | another argument: `children_unread`, `cli_child_unproven`; `.subcommands`, `.mut_subcommand(s)`, `.defer`: `children_unread`; a non-literal `.name`: no tree |
| ECL-B3 | `.alias(lit)`, `.visible_alias(lit)`, `.alias(None)`, `.hide(lit)` in call order | `aliases`, `hidden` | a non-literal argument, `.aliases(..)`, `.visible_aliases(..)`, the flag forms: `aliases_unknown` or `hidden_unknown` |
| ECL-B4 | a matches call (section "Programs and accepted shapes") on a tree | the tree's root is a program root, its commands emitted | a tree whose methods include a refused or unlisted one (Q-RA2-5: a user trait could give it a meaning): no tree |
| ECL-C1 | a builder registration in a branch, loop or arm | the child and its subtree are `conditional` | - |
| ECL-H1 | the derive dispatch: the parse's value bound by one immutable `let`, a match on its subcommand field directly, handed to a repository function (its parameter one plain binding), or the receiver of a method the one impl of the parser type defines (`X::parse().run()`, its `self`); the match or hand-over in plain blocks of the value's scope with no exit or `return` before it since the value (what runs there adds its assumptions to the handlers, as the startup shapes do); the name closed by occurrence (otherwise only reads of other fields; no macro token, method call on it, closure capture, second binding or store); for each child the first arm that can match its variant (`E::V`, `E::V(..)`, `E::V { .. }`, `Some(..)`/`None` for an `Option` field, a catch-all), every earlier alternative a different variant of the same enum, unguarded, outside `cfg`, its sub-patterns irrefutable; nested levels through the arm binding (an `Args` value, a subcommand field, a subcommand enum) the same way | a body that is one call resolving to a repository function (not shadowed by a local binding or a name an unread macro invocation may bind), awaited or tried, every argument a plain value (a literal, a binding or path, a field read or a reference of one; another argument is evaluated first and may leave the arm), or a method of the arm binding's `Args` type that exactly one inherent impl defines, or a block holding exactly that and nothing else: `handler: function` with an `exposes_cli_command` edge; another body: `inline`; a level whose arguments or asserted settings clap checks at parse time (ECL-P2): the handler rests on EA-3 | any other occurrence, a second dispatch match, a guard, a refutable sub-pattern, an unresolved call or method call, a block with an exit or `return`: `handler: unproven` |
| ECL-H2 | the builder dispatch: `match m.subcommand()` with `m` the matches call's value (one immutable binding, directly, or handed on as in ECL-H1), `m` otherwise only the receiver of methods that read argument values (never `subcommand_matches`, `subcommand_name`, `remove_subcommand` or a second `subcommand`); arms `Some(("<lit>", sub))`, `None`, catch-alls | for the child of that name the first arm whose literal is its name, as ECL-H1; nested levels through `sub` | as ECL-H1 |
| ECL-P1 | an ECL-H2 arm whose literal is no child's name (an alias: clap reports the canonical name) | a `cli_dispatch_dead_arm` info diagnostic (the arm never runs) | always |
| ECL-P2 | the words of a level's subcommands (each name and alias, an alias equal to its own name or repeated included) and the implicit `help` unless `disable_help_subcommand` is proven set on the level or an ancestor, every registration unconditional with its name and aliases read | a repeated word: debug builds panic when the level is built, release builds take the first registration (the implicit `help` before any user command): an `entry_registration_error` warning, `duplicate: true`; a command whose name an earlier registration holds `runnable: false`, the others sharing a word `runnable_unknown`; `handler: unproven` on the level and below. Arguments and asserted settings (the API audit's ECL-P2 rows) make the level's handlers rest on EA-3 | a conditional registration, `aliases_unknown` or `children_unread` on the level: no verdict, `handler: unproven` below |
| ECL-D | anything else: an unaudited or refused key or method, `#[structopt]`, `#[cfg_attr]` on clap items, clap 2 and 3 `App`, `command!()`, `FromArgMatches` built by hand, other argument parsers | nothing | always |
| EMR-V1 | the version of rmcp and rmcp-macros for the router's file (section "Versions") | fact at an admitted release; EA-2 for a newer release of the same major | any other: no tool |
| EMR-K1 | an impl with `#[tool_router]` resolved to rmcp (or rmcp-macros), its self type resolved (through type aliases) to a struct or enum of the repository, a literal `router = <ident>` or the default `tool_router`, in a file a program compiles, outside test code | a router `Self::<router>()` of the type; a configured impl or module chain makes its tools `conditional` | an unread key, another non-inert attribute on the impl (EA-1), an unresolved type: no router |
| EMR-R1 | a method of an EMR-K1 impl with an attribute resolved to rmcp's `tool` | an `mcp_tool` owned by the self type (when it is in the same file), library `rmcp`; name a literal `name` key, else the method identifier | a non-literal `name`, an `r#` method, another non-inert attribute on the method, an unread key: the router's tools are `tools_unread` |
| EMR-R2 | literal `title`, `annotations(read_only_hint = <bool>, destructive_hint = <bool>)` | `title`, `read_only`, `destructive` | another value: left out |
| EMR-C1 | `#[tool_handler]` resolved to rmcp on `impl ServerHandler for T` (ServerHandler resolved to rmcp), with `router = Self::r()` or a parenthesised `+` chain of such calls, or the line's default `Self::tool_router()` (rmcp-macros 1.4.0 on), or `#[tool_router(server_handler)]` (1.4.0 on); field form: `router = self.f` or the field default `self.tool_router` of rmcp-macros 1.0.0..1.3.0, where T is a struct of the repository whose field `f` is not `pub` (only T's crate writes it), deriving only std's `Debug` and `Clone`, with no `Default` impl, and every occurrence of `f` in the crate's code outside test code is one the row reads: a struct-literal initialiser of T whose value is a `+` chain of T's router functions, or a call of the one function of T without arguments whose body is such a chain, or `let mut r = <chain>;` then `r.remove_route("<lit>");` statements and the tail `r`; a read `x.f.m(..)` (`list_all`, `get`, `has_route`, `is_disabled`, `call`, `clone`); a literal run-time change (EMR-U1) | the tools of every router named: `served: true`; tools are claimed only when served; through a field, a tool is `conditional` unless every initialiser serves it (less the names its router function removes); a macro of the crate whose tokens the capture does not keep adds EA-1 | any other expression, a hand-written `call_tool`, `list_tools` or `get_tool` or a `Service` impl of T: nothing served, no tool claimed; through a field, any other occurrence (a store, a borrow, a struct pattern, a shorthand or `..base` initialiser, another value, a macro naming it, `include!` in the crate), a file of the crate without a payload, a `pub` field, a `Default` impl or another derive: nothing served |
| EMR-H1 | the tool method, its attributes inert or rmcp's `tool` | `handler: function` and an `exposes_tool` edge from the method | a router with `tools_unread`, a shadowed tool: `unproven` |
| EMR-P1 | two tools with one name in one router, or in a served `+` chain (the right operand wins) | the earlier carries `shadowed: true`, `handler: unproven`; an `mcp_tool_duplicate` warning | one conditional: both `tools_unread` |
| EMR-P2 | `input_schema`, `output_schema` keys, or a tool method with parameters at rmcp 1.8.0 or later (the route checks its input schema when it is built and panics on an invalid one) | the tool rests on EA-3 | always |
| EMR-U1 | `remove_route`, `disable_route`, `enable_route`, `with_disabled`; through a served field `f`: `x.f.remove_route("<lit>")`, `x.f.disable_route("<lit>")`, `x.f.map.remove("<lit>")` | no effect on a router served as `Self::r()` (a fresh router per request); through a field, the tools of that name carry `runtime_changed: true` (never a claim that the tool is gone) | through a field, another argument or method: nothing served (EMR-C1) |
| EMR-D | anything else: `ToolRoute::new`, `with_route`, `add_route`, `with_sync_tool`, `with_async_tool`, `#[tool]` outside a `#[tool_router]` impl, rmcp 0.x, `rust-mcp-sdk` | nothing | always |

### Family attributes

`program_file`, `aliases_unknown`, `hidden_unknown`, `runnable_unknown`,
`children_unread`, `matching_unread`, `external_subcommands`, `duplicate`
on `cli_command`; `tools_unread`, `shadowed` on `mcp_tool`. Tools are
made per server type; `started_by` is not set (a follow-up).

### Tests

`TestEntryTables` keeps `RustTable` and the rows above 1:1;
`TestEntryRound0Rust` (packages `internal/index/entryrs/shard1` and
`shard2`) checks the 98 round-0 probes in the fact tier, the inferred
tier and the table as shipped; `TestEntryInferredTableRust` the inferred
tier table; `TestEntryAPIAuditRust` the API rows the pass reads;
`TestEntryToolchainRust` the toolchain rows; `TestRustAdmittedReleases`
the admitted releases; `TestEntryCacheReindexRust` and
`TestCacheKeyInputClasses` the re-index cache.

## Payload

The cached entry syntax of each Rust file (`facts.RsEntry`, payload
version 1): records (functions, closures, async blocks, initialisers)
with their blocks, bindings, calls, matches, jumps, `?`, `.await`,
exits by name, statement attributes, value occurrences and control-flow
graph; items with attributes, fields, variants and impl types; macro
invocations with the token trees of the macros the capture reads; the
refused kinds. A file a program's crate does not reach claims nothing
(GRS-11). A payload of another version is a cache miss.

## Re-index cache

The pass declares its view of the shared entry pass cache (ADR 0006
Revision 1): the Rust facts of every file, the bytes of the Rust sources,
of every `Cargo.toml`, `Cargo.lock`, `.cargo/config`,
`.cargo/config.toml`, `rust-toolchain` and `rust-toolchain.toml`, every
other source's path, the test rules, the cargo configurations the index
read from disk and whether the indexed root is a repository root
(`rust.ModuleResolver.EntryKey`), and its own data: the payload version,
the admitted releases, the API table and the inferred tier table. An
unchanged re-index replays the pass's output; the evaluator's state is
the pass's own and is released when the pass returns.

## Tiers and assumptions

### Standing premise

Every record of this family rests on the standing premise EP-1 (ADR 0103
Revision 4; `entry.Premise`, API row EF-38). What Graphvein leaves to it:

| id | what Graphvein does not check |
|---|---|
| RSP-1 | that the crate compiles with the toolchain that builds it: the files parse, type-check and borrow-check, its paths resolve, its macros expand, its derives' and attribute macros' input is valid (clap_derive and rmcp-macros reject some forms at compile time), and the keys used exist at the locked release |
| RSP-2 | that the build options are valid: the features a build selects, the profile, the target and a stable toolchain (GRS-1, GRS-2) |

### Assumptions

| id | Rust detail |
|---|---|
| EA-1 | an attribute macro on `main`, a function on the way or a clap or rmcp item (`#[tokio::main]` outside row ECL-A1 included), a macro of a server type's crate whose tokens the capture does not keep (a field router, EMR-C1), a derive the rows do not read on a clap type, a macro invocation before the parse that is not std's: the macro does not rewrite the item or register commands or tools |
| EA-2 | the release read: a locked release newer than the newest admitted release of its major version (section "Versions"); a record resting on several crates lists each in `releases_read` |
| EA-3 | the startup code before the parse, and the repository code clap runs while it builds the command (key values, builder arguments, tree functions, drops), runs without error (section "Programs and accepted shapes"); clap's checks at parse time pass for a level with arguments or asserted settings (the handlers); rmcp's schema check when a route is built passes (EMR-P2) |
| EA-5 | a call before the parse, or while clap builds the command, that the pass does not follow returns and registers, renames or replaces nothing |
| EA-6 | not named yet: dispatch claims are made only for `parse`, `get_matches` and their `_from` forms with `std::env::args()`; a rewrite of the arguments the repository shows refuses (GRS-20) |

### Inferred tier confidence

The evidence bands of [entry-go.md](entry-go.md) ("Inferred tier
confidence") apply, per family and assumption set (`entry.RustInferred`,
keyed as the Go table): 30 or more adjudicated claims, all correct:
`checked`, the Wilson lower bound capped at 0.9; 5 to 29: `limited`,
capped at 0.6; 0 to 4: `unchecked`, 0.3; rounded down to 0.05. A set with
an adjudicated wrong claim whose assumption held is withheld. The counts
are those of the adjudication below; a record takes the lowest
confidence and the weakest band of the sets it names.

| family | set | adjudicated | wrong | evidence | confidence |
|---|---|---|---|---|---|
| clap | EA-1 | 27 | 0 | limited | 0.60 |
| clap | EA-2 | 4 | 0 | unchecked | 0.30 |
| clap | EA-3 | 31 | 0 | checked | 0.85 |
| clap | EA-5 | 32 | 0 | checked | 0.85 |
| clap | EA-6 | 0 | 0 | unchecked | 0.30 |
| clap | EA-7 | 0 | 0 | unchecked | 0.30 |
| rmcp | EA-1 | 0 | 0 | unchecked | 0.30 |
| rmcp | EA-2 | 6 | 0 | limited | 0.60 |
| rmcp | EA-3 | 3 | 0 | unchecked | 0.30 |
| rmcp | EA-5 | 0 | 0 | unchecked | 0.30 |

### Inferred tier adjudication

Rule D3 of the resume design with the evidence bands, counted per family
and assumption set (a claim counts once in each set it names; sets are not
pooled across families). A claim is an inferred record (no Rust fact
record carries a refinement); its inferred edges are adjudicated with it
and not counted again. The sample is evidence batch 01: every inferred
record of four public repositories indexed at a pinned commit (kftray
`e3116e0c`, GPL-3.0, 7 claims; rust-docs-mcp-server `7ee11e78`, MIT, 1;
llmfit `09fcbb67`, MIT, 6; tokei `c14f7447`, MIT OR Apache-2.0, 0: its one
record is a fact). Each claim was judged by an outside reader against the
public source at the pin only (never building or running it): whether the
program behaves as the claim says when built and run as its repository
documents, and whether a false claim is false only because a named
assumption fails. 14 of 14 were correct, none wrong, none with an
assumption broken; three verdicts were checked again against the source
before counting. Evidence batch 02 added 52 claims of four repositories
(crates.io `4e6ac5a4`, MIT OR Apache-2.0, 15 clap claims; kftray
`e3116e0c`, GPL-3.0, 4; vibe-kanban `85f224ca`, Apache-2.0, 1 clap claim
and 28 rmcp `mcp_tool` claims of the fact tier, which count in no set;
zoxide `155acd3c`, MIT, 4), judged the same way: 52 of 52 correct, none
wrong, none with an assumption broken. Over both batches: 66 claims of
six repositories, all correct. The per-claim record (repository, pin, licence,
identity, assumptions, verdict, file:line citations, reason) stays with
the T104 task records (internal).

| family | set | adjudicated | correct | wrong, assumption held | Wilson lower bound | evidence | confidence | corpora |
|---|---|---|---|---|---|---|---|---|
| clap | EA-1 | 27 | 27 | 0 | 0.8754 | limited | 0.60 | Govcraft/rust-docs-mcp-server, hcavarsan/kftray, rust-lang/crates.io |
| clap | EA-2 | 4 | 4 | 0 | 0.5101 | unchecked | 0.30 | ajeetdsouza/zoxide |
| clap | EA-3 | 31 | 31 | 0 | 0.8897 | checked | 0.85 | BloopAI/vibe-kanban, Govcraft/rust-docs-mcp-server, ajeetdsouza/zoxide, hcavarsan/kftray, rust-lang/crates.io |
| clap | EA-5 | 32 | 32 | 0 | 0.8928 | checked | 0.85 | BloopAI/vibe-kanban, Govcraft/rust-docs-mcp-server, ajeetdsouza/zoxide, hcavarsan/kftray, rust-lang/crates.io |
| clap | EA-6 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| clap | EA-7 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| rmcp | EA-1 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| rmcp | EA-2 | 6 | 6 | 0 | 0.6097 | limited | 0.60 | AlexsJones/llmfit |
| rmcp | EA-3 | 3 | 3 | 0 | 0.4385 | unchecked | 0.30 | AlexsJones/llmfit |
| rmcp | EA-5 | 0 | 0 | 0 | - | unchecked | 0.30 | none |

### Inferred tier families

clap (derive and builder) and rmcp are counted separately: the startup
checks EA-3 covers and the registration forms EA-5 covers differ by
library. EA-4 (middleware) is no set of any Rust family.

| family | sets its inferred records can name | withheld | adjudicated claims |
|---|---|---|---|
| clap | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 32 |
| rmcp | EA-1, EA-2, EA-3, EA-5 | - | 6 |

## Audits

### Grammar audit

The Rust grammar audit (an internal record; tree-sitter-rust 0.24.2: 163
concrete kinds and their deciding fields, 215 rows: 175 read, 32 inert, 8
refused) decides the capture: `TestEntryDispatchRS` checks that the
capture handles every read kind, skips every inert kind and sends every
refused kind, the parser's error node and every unlisted kind to the
refusal list. The pass reads the refusals (a refused kind in code before
the parse refuses), the lazily evaluated parts (only body blocks are
walked), exits and panics by name, macros by what the capture kept, and
attributes by the path rows RSG-14 and RSG-196.

### API audit

The Rust API audit (an internal record; 841 public items of clap 4.5.28..
4.6.9, clap_builder, clap_derive, rmcp and rmcp-macros 1.0.0..3.11.0: 182
read, 71 refused, 588 no-effect). The pass reads 318 of them by name
(`pass_rust_api.txt`: clap_builder's `Command` and `ArgMatches` methods,
the derive traits' methods and the exported macros, clap_derive's keys,
helpers and derives, rmcp-macros' attribute macros and keys, rmcp's
`ToolRouter` methods). A `#[command(..)]` key that is no magic key is
classed as the `Command` method of its name; a key or method the table
does not list, or a refused one, refuses the tree or the router.
`TestEntryAPIAuditRust` checks that every read row names a claim row of
`RustTable` (EMR-P2 included) and that the table equals the audit's data
where the data is present.

### Runtime audit

The Rust runtime audit (an internal record; 393 items of the standard
library of Rust 1.97.0 in classes `exits`, `may-block`, `may-panic`,
`returns`, `defers`, `unknown`) is read through the capture's exit names
and the startup shapes: a call before the parse is never assumed to
return in the fact tier (EA-3 and EA-5 in the inferred tier), an exit
before it refuses, a panic or the unwrap family rests on EA-3.

### Toolchain rows

| row | class | how the pass reads it |
|---|---|---|
| GRS-1 | environment | standing environment (EP-1, RSP-2) |
| GRS-2 | handled | `#![feature]` on a crate root: not read; the toolchain file is in the cache view |
| GRS-3 | handled | binary targets from the manifests (`EntryPrograms`) |
| GRS-4 | handled | auto-discovery as cargo 1.97 (`EntryPrograms`) |
| GRS-5 | handled | `required-features`: every record `conditional` |
| GRS-6 | handled | libraries are code of the programs that link them; proc macros not read (EA-1) |
| GRS-7 | handled | test and bench targets are no programs |
| GRS-8 | handled | workspaces through the lockfile rules (CA-26) |
| GRS-9 | handled | module files through the resolver; configured module chains `conditional` |
| GRS-10 | handled | an item-position `include!` may define items: a parse reach of the crate claims nothing |
| GRS-11 | handled | files no program's crate reaches claim nothing |
| GRS-12 | handled | `#[cfg(test)]` and `#[test]` items are test code (no router, no program) |
| GRS-13 | handled | configured code `conditional` (ECL-C2) |
| GRS-14 | handled | `#![no_main]`, `#![no_std]`: not read |
| GRS-15 | handled | editions through the resolver's path rules |
| GRS-16 | handled | build scripts are no programs; generated includes as GRS-10 |
| GRS-17 | handled | feature-gated code `conditional`; the derive feature through DF rows |
| GRS-18 | handled | both profiles stated: duplicate words (ECL-P2) |
| GRS-19 | handled | `_from` parses only with `std::env::args()` or `args_os()` |
| GRS-20 | refused | a rewrite before the parse is startup code (EA-3) or another argument (no dispatch) |
| GRS-21 | handled | environment reads before the parse are startup code (EA-3) |
| GRS-22 | handled | `program` is the binary target's name; `multicall` refuses (ECL-D) |
| GRS-23 | handled | exits before the parse refuse |
| GRS-24 | handled | cargo configurations through the lockfile rules (CA-14..CA-21) |
| GRS-25 | refused | a repository runner: no dispatch |
| GRS-26 | handled | section "Versions" |
| GRS-27 | handled | per package and per program |
| GRS-28 | refused | vendored library code: nothing (stricter than the row's EA-2) |
| GRS-29 | refused | patched or replaced library code: nothing (stricter than the row's EA-2) |
| GRS-30 | refused | a path, git or other-registry dependency named like the library is not the library |
| GRS-31 | handled | the committed lockfile |
| GRS-32 | handled | no effect |
| GRS-33 | handled | no effect |
| GRS-34 | environment | native code and other processes: EA-5 |
| GRS-35 | handled | doctests are test code (never walked) |

## Rules of Rust and its toolchain implemented by hand

The pass reimplements, from the Cargo Book and the Rust Reference of
release 1.97.0 and the sources of the admitted releases: heck 0.5's word
boundaries and clap_derive's `rename_all` styles; clap_derive's emission
order of keys and fields; the implicit `help` subcommand and the
debug-only registration assertions of clap_builder; rmcp-macros' default
router per line and the right-operand rule of router `+`; target
discovery, `required-features` and the lockfile rules through the
resolver. The round-0 probes check these against the real libraries (the
oracle `scripts/oracle/entry_rs`).
