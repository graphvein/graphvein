# rust-method-calls

Fixture for the Rust method-call claim contract (T099,
docs/lang/rust-method-calls.md): `TestRustMethodCallFixture` (golden
`rust-method-calls.golden.json`), `TestRustMethodCallContract` (every row
and the default branch D reached) and the opt-in
`TestRustMethodCallOracle` (rust-analyzer). The `tracing` dependency is
declared only; nothing is downloaded or built.

`app/src/review.rs`, `review_macro.rs` and `review_glob.rs` (T109) hold the
shapes of the T099 review: shorthand field patterns, macro rebinding and
statement macros, a trait type parameter named like a struct, inherent
impls for one instantiation, under a bound or on an alias, a private field
behind a `Deref`, an item macro declaring a trait, and an item macro
shadowing a glob import. Every method returns its own number; rustc 1.97
runs them to show which method each call reaches.

T109 Revision 1 adds `app/src/review_macros.rs` (reviewed external macros
resolved by `use`, by path, from a non-dependency crate, at an unread
locked version; serde's listed derive), the crates `app2` (`#[macro_use]
extern crate`, a glob that may shadow it, a crate-local `macro_rules!` of a
reviewed name, attribute and derive macros of `pm`), `app3` (a macro in a
trait body) and `pm`, the fixture's own string-based proc-macro crate. The
`Cargo.lock` pins the versions the reviewed macro rule reads; the external
crates are declared only. rustc 1.97 ran the files with stand-in crates of
the same names (not the real ones) and `pm`.

T109 Revision 2 adds `app2/src/fn_attrs.rs` (tokio's `test` and `main`,
tracing's `instrument` and utoipa's `path` on the enclosing function:
exempt, with a `crate` argument, with a body naming `__tracing_`, a
same-named attribute of `pm`, an unread locked utoipa-gen) and
`app2/src/derives.rs` (a derive adding a trait with a same-named method, a
derive emitting a struct that shadows a glob import), with the derives and
the `instrument` attribute they need in `pm`.

T109 Revision 3 adds `app2/src/rev3.rs` (an attribute macro on an inline
module, `use pm::test`, the glob rule through `use super::Foo` and
`use super::*`), `app2/src/rev3_derive.rs` (`use pm::Clone`), and the
crates `app5` (`#[macro_use] extern crate pm` with `#[derive(Clone)]`),
`app6` (a stray `Cargo.lock`), `app7` (a git `log`), `app8` (a glob of a
table crate at an unread version next to `#[macro_use]`), `app9` (two
`#[macro_use]` crates exporting `info`), `app10` (an attribute macro on a
trait), `app11` (a `use` in another function's block) and `evil` (an
`info!` that binds its argument).
The workspace excludes `outside`, which keeps its own `Cargo.lock` (T109
Revision 3).
`app11/src/prelude_first.rs` keeps a `use evil::Other` in a module with an
item macro (T109 Revision 3).

T109 Revision 4 adds `app2/src/rev4_derive.rs` (`use pm3::derive`),
`app2/src/rev4_tools.rs` (modules named `rustfmt` and `clippy`, and a
tool attribute with none in scope), the crate `app12` (`#[macro_use]
extern crate pm3`, which exports a `derive` attribute), the proc-macro
crate `pm3`, and the workspaces `w8` (an unread top-level dotted
manifest), `w9` (an inner workspace excluding its package) and `w10`
(`members` and `exclude` naming the same package), which the fixture
workspace excludes. Each patches `log` with its own `evillog`; the
packages' own `Cargo.lock` files are stale ones cargo does not read.
`outside` is now refused: the workspace excludes it.

T109 Revision 5 adds the workspaces `w11` (a `.cargo/config.toml`
`paths` override of `log`), `w12` (a `.cargo/config.toml` patch of
`log`) and `w13` (a workspace manifest patching `log`, with a stale
lockfile), which the fixture workspace excludes; each has its own
`evillog`. The fixture `rust-method-calls-sub` is a package indexed with
no workspace manifest in view.

T109 Revision 6 adds the workspaces `w14` (a `[replace]` keyed by a
package ID spec), `w15` (a `.cargo/config.toml` that the workspace's own
ignore file hides: `w15/_gitignore` is stored under that inert name and
the tests restore it as `.gitignore` in their copy), `w16` (a version
requirement the locked version does not meet), `w17` (a lock entry with
a `replace` field) and `w18` (a cargo configuration naming a rustc
wrapper), which the fixture workspace excludes.

T109 Revision 7 adds the workspaces `w19` (a cargo configuration patching
`log` under an escaped key), `w20` (a cargo configuration starting with a
byte order mark), `w21` (a manifest patching `log` under an escaped key,
with a stale lockfile), `w22` (a `[build-dependencies]` requirement the
locked version does not meet) and `w23` (a cargo configuration setting
`[env]`), and Revision 8 makes `w23` set `OUT_DIR` (refused for `anyhow`,
whose build script reads it; kept for `serde_json` and `log`) and adds
`w24` (a name nothing reads: kept for `serde_json`, refused for `tokio`,
whose build script was not read) and `w25` (a `RUSTFLAGS`-prefixed name:
refused), which the fixture workspace excludes.

T109 Revision 9 adds the workspaces `w26` (a manifest patching
`proc-macro2`, a dependency of serde_derive, with the stand-in fork
`w26/pm2fork`, which appends `use crate::Rb2 as Ra2;` to a macro's
output; the lockfile as cargo writes it), `w27` (a lockfile naming a git
source for `syn`), `w28` (the control: serde_derive's whole locked
closure is crates.io and unpatched, so the call stays claimed), `w29`
(a patch of `unicode-ident` under another key through `package`, with a
stale lockfile), `w30` and `w31` (a cargo configuration's `[env]` setting
`LD_PRELOAD` and `LD_AUDIT`), which the fixture workspace excludes.
