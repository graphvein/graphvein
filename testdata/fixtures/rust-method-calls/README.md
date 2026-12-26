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

T113 adds the crates `app13` (clap 4.6.9 locked: each clap derive with
its own helper attributes on the item and its fields, kept by RM-1 and,
from `clean.rs`, by RM-2; `command`, a method name of clap's
`CommandFactory`, refused for RM-2; `#[command]` on an item without a
clap derive, which is pm's attribute macro there; a `Parser` that a `use`
binds to pm's derive) and `app14` (clap_derive 4.6.8 locked, a version not
read), and pm's `command` attribute and `Parser` derive. rustc 1.97 ran
them with stand-in `clap` and `clap_derive` crates (the trait
declarations of clap_builder 4.6.7 and the shape of clap_derive 4.6.9's
output, not the real crates) and pm.

T113 Revision 1 adds the crates `app15` (review finding F1: pm's `command`
and `serde` attributes, named like clap's and serde's helpers, on inline
modules holding a clap-derived and a serde-derived struct, refused; the
same derives and helpers in modules without an attribute, kept), `app16`
(review finding F2: `use clap::Parser` and `use serde::Serialize` in a
package that enables the derive features only under features of its own,
next to a glob import of pm3's `Parser` and `Serialize` derives, which
emit a struct shadowing a glob-imported one, refused; `use
clap_derive::Parser`, row DF-1, kept) and `app17` (row DF-5: the derive
features through workspace inheritance, from the root's
`[workspace.dependencies]`, kept), pm's `serde` attribute and pm3's
`Parser` and `Serialize` derives. rustc 1.97 ran them with the real clap
4.6.9 and serde 1.0.229 from crates.io in a scratch workspace: the refused
calls reach Rb2's `m3` (32) and pm3's emitted `Inner` (9, 8; with the
package's features `cli` and `ser`, 1), the kept ones the claimed method.


T113 Revision 2 adds to `app16` (review finding G1) `self::Parser`,
`self::Serialize` and paths through a local module re-exporting `clap`'s
`Parser` and `serde`'s `Serialize` (`g1_self_*.rs`, `g1_mod_*.rs`),
refused without the derive features, and `clap::Parser` and
`::serde::Serialize` (row DF-2, `g1_direct.rs`), kept; to `app17` the same
`self::` and module paths with the features on (`g1.rs`), kept; the crate
`app18` (review finding G2: an entry `x = { workspace = true, git = ..,
package = "clap", features = ["derive"] }` inheriting the root's `x`, the
local proc-macro crate `fakeclap`; cargo ignores the member's `git` and
`package` keys, so `x` is fakeclap: a bare `Parser` next to a glob of
pm3's, and `x::Parser`, both refused); the crate `fakeclap` (version
4.6.9, a `derive` feature, a `Parser` derive emitting an `Inner` whose
`go` returns 7); and the root's `[workspace.dependencies]` entry `x`.
rustc 1.97 with the real clap 4.6.9 and serde 1.0.229, each package built
alone: the refused calls reach pm3's emitted `Inner` (9, 8) and
fakeclap's (7), the kept ones `other::Inner::go` (1; `g1_direct.rs` with
`cli` and `ser`, without which it does not compile).

T113 Revision 4 adds the crate `app19` (rows CF-1 to CF-10 of the section
"Configured code"; the package has no feature `nope`, so every
`#[cfg(feature = "nope")]` is off, and clap's and serde's derive features
are on): derive names and paths through a configured `use` (`c1.rs`,
`c2.rs`, `c5.rs` for row DF-1), a re-export under a cfg (`c4.rs`,
`c7.rs`), a configured inline module (`c6.rs`) and a module file starting
with `#![cfg]` (`c8.rs`), each next to a glob supplying pm3's derive,
refused; the controls `c3.rs` (the `use` without a cfg) and `c9.rs` (a
configured derived item and a `cfg_attr` helper on a field), kept; a
macro name through a configured `use` (`m1.rs`, evil's `info!` from a
glob) and through a configured `#[macro_use] extern crate` (`m2.rs`);
type paths through a configured `use` (`r1.rs` with a glob, `r5.rs` with
the prelude's `String`, RM-1 and RM-2), a configured item and impl
(`r2.rs`), a configured glob (`r13.rs`), a configured inline module and a
module file named `std` shadowing the extern prelude (`r6.rs`, `r7.rs`,
RM-1 and RM-2), a configured function returning another type (`r8.rs`,
row RM-T6), a configured inherent method, impl block and impl in a
configured module next to a trait method of the name (`r9.rs` to
`r11.rs`), and two fields of one name under cfgs (`r12.rs`), all refused;
an impl in `#[cfg(test)] mod tests` called from inside it (`r11.rs`) and a
method without a cfg (`r9.rs`), kept. rustc
1.97 ran the crate with the real clap 4.6.9 and serde 1.0.229 in a
scratch workspace: every refused call reaches another method than the
one main claimed, the kept ones the claimed method.

T113 Revision 5 applies the same rows to path calls (rows RM-E1 and
RM-E2): `r8.rs` loses its `calls` edge to the configured-out `make`, and
`p1.rs` holds one inline module per case, each a path call that the cfg
union resolved to configured code: a configured `use` next to a glob
(`e1`, CF-1), a configured glob supplying the prelude's `drop` (`e2`,
CF-2), a configured inline module `std` (`e4`, CF-4), a configured
inherent method next to a trait method, by path and through `self` (`e6`,
CF-6), a configured trait impl method overriding a provided one (`e6t`,
CF-6), an impl in a configured module (`e7`, CF-7); `p2.rs` loads a
module file `std` starting with `#![cfg]` (CF-5). All refused; the
controls `e6::control` and `tests::inside` (a call inside `#[cfg(test)]
mod tests`, CF-10) keep their edges. rustc 1.97 (`cargo test` in scratch,
these files alone) returns the unconfigured target's number at every
refused call.

T113 Revision 6 (resolution by candidates) adds the crate `app20` (feature
`nope`, off) and the path libraries `j5a`, `j5b`, `j5c` (`f` returns 1, 2,
3): inner `#![cfg]`/`#![cfg_attr]` attributes of a function body (`j1.rs`:
a function next to a glob, an associated function next to a trait
method, a function whose return type types a receiver), of inherent impl
bodies (`j2.rs`, by path and by method call) and of trait impl bodies
(`j3.rs`, next to a blanket impl, and a method body inside a trait impl
whose trait provides it); `extern crate j5a as j5b` under a cfg and
`extern crate j5a as j5c` in the root, and an alias in a module (`lib.rs`,
`j5.rs`); trait candidates whose trait is not in scope (`j6.rs`: a
blanket impl in scope, a derived `Default` next to a trait method
`default` out of scope); a private inherent associated function next to
a trait method (`j7.rs`); functions of extern
blocks under an outer and an inner cfg and a trait under an inner cfg,
each next to a glob (`x1.rs`). All refused; the controls `j5a::f()`, a
trait in scope through `use` and `as _`, the prelude's `Default`, a blanket
impl of the candidate's own trait, a call inside an impl of the trait, `pub(crate)`, `pub(super)` from the parent
module and a private method from its own module keep their edges. rustc 1.97 (`cargo test` in scratch with
the three libraries) returns, at every refused call, a different
function than the one `2189377e` claimed; with `nope`, `j3.rs` and
`x1.rs` do not compile (E0034, E0790), the default build is the one that
does. Method names are unique to `app20`, so that its trait methods do
not refuse RM-2 claims elsewhere.

T113 Revision 7 (review findings K1 to K8) adds the crates `app21`,
`app22`, `app23`, `k7a`, `k7b`, `k7u` and `k7r`, and pm's derive `InhK3`.
`app21` (feature `nope`, off): a trait in scope only through a configured
`use`, glob or `as _` import next to a derived `Default` or `Clone` (`k1.rs`,
K1); inherent impls on an alias and in a function body next to a trait
method (`k3.rs`, K3); an inherent associated const named like a trait
method, of the type and of another type, and an enum variant named like an
inherent function (`k4.rs`, K4); `self.m()` whose target takes the
receiver in another form (`k6.rs`, K6); an inherent `&self` method called
inside an impl of an external trait with a by-value blanket method, by path
and through a re-export (`k8.rs`, `k8re.rs`, K8). `app22`: inherent impls a
module-level `macro_rules!`, pm's `InhK3`, an `include!` and a statement
macro emit (`k3m.rs`, K3); items a macro expands next to a glob, through a
`use`, by path, in one module and by `include!`, and a block item from a
statement macro (`p07*.rs`, `p08.rs`, `p09.rs`, `p16.rs`, K5). `app23`: a
`no_std` crate and modules under `no_implicit_prelude` (inner, outer on an
inline module, and a module inside one) next to an external blanket trait
(K2). `k7u`: dependencies renamed across the path libraries `k7a` and
`k7b` (K7); `k7r`: a crates.io dependency named like the scanned `k7b`
(K7's registry variant, not built). `ext21` is a crates.io dependency that
is not scanned (declared only). All refused; the controls (a trait in scope
through an unconfigured `use`, a trait candidate with no unseen inherent
candidate, `self.m()` in the same form and an owned `self` calling a `&self`
method under RM-2, RM-2 outside an external trait's impl, a call without a
statement macro, and the path dependency `k7a`) keep their edges. rustc
1.97 (a scratch workspace with these crates and a stand-in `ext21`, `cargo
run`): every refused call returns another number than the target the
branch before Revision 7 claimed, except `k6.rs` `from_mut` (a correct
`&mut self` to `&self` claim that K6's default refuses); with `nope`, `app21` does not compile
(E0034, the configured `use` and glob next to the derived traits), the
default build is the one that does.

`app24` holds the names a pattern (`if let`, `while let`, a match arm, a
shorthand field), an inner function's parameter or a type parameter binds:
the module's `run` and `A::new` return 1, everything else 2, and only the
functions named `right_*` keep a calls edge to them (rustc 1.97: they
return 1, every other function 2).
