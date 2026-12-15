# entry-rs-round0

T104 round 0 for the Rust entry rows (ADR 0103): one directory per
run-confirmed probe of the reviews of the Rust family (clap derive and
builder, rmcp; listed in an internal record), and per class of forms
the Rust audits cover from the start (`cls-*`: lazily evaluated operands,
control flow, registrations no run makes, startup checks, macros, library
code inside the repository, identifiers, build targets, matching modes,
process inputs, and the rmcp router rules). Each is its own Cargo package
with its own `Cargo.lock` (a `[workspace]` table keeps it standalone,
except `revers-c2` and `revers3-c1-pd`, which test a package without
one), so that a package-wide refusal changes only its probe. The round-0
manifest (an internal record of the project) gives per probe the
run-time truth and the allowed verdicts (fact and inferred tier: the
truth, or a refusal; a probe that breaks an assumption may name it); the
same truth is public in `entry-rs-round0.truth.jsonl`.

The lockfiles select clap 4.6.9 (clap_builder 4.6.7, clap_derive 4.6.9)
and rmcp 3.11.0 (rmcp-macros 3.11.0), the newest admitted releases
(the Rust API audit (an internal record)); `cls-patch` replaces clap with a
crate of its own (`vendor/clap`, written for the probe). The fixtures are
indexed, never built or run, by the tests. The oracle
(`scripts/oracle/entry_rs/run.sh`) copies each probe to scratch, builds
it in debug and release for each feature set its truth names, at the
locked release and at one release of each other behaviour line, and runs
it: clap programs once per command path with their own parse and
dispatch (and clap's built tree printed by an added `main`), rmcp servers
with the transport swapped for an in-process duplex stream and an rmcp
client that lists and calls every tool.

Handlers print `ran <name>`; rmcp tools also return `ran <name>`. Every
program here was written for this directory (from the review notes'
descriptions or for the class probes); no third-party text. The local
proc-macro crates (`pmac/`) are part of their probe (macros outside the
reviewed list, EA-1).

| directory | probe | origin |
|---|---|---|
| `revers-a1` | REVERS A1 | written from the notes |
| `revers-a2a` | REVERS A2a | written from the notes |
| `revers-a2b` | REVERS A2b | written from the notes |
| `revers-a3` | REVERS A3 | written from the notes |
| `revers-a4a` | REVERS A4a | written from the notes |
| `revers-a4b` | REVERS A4b | written from the notes |
| `revers-a5` | REVERS A5 | written from the notes |
| `revers-a6a` | REVERS A6a | written from the notes |
| `revers-a6b` | REVERS A6b | written from the notes |
| `revers-a7` | REVERS A7 | written from the notes |
| `revers-a8a` | REVERS A8a | written from the notes |
| `revers-a8b` | REVERS A8b | written from the notes |
| `revers-a9` | REVERS A9 | written from the notes |
| `revers-a10a` | REVERS A10a | written from the notes |
| `revers-a10b` | REVERS A10b | written from the notes |
| `revers-a11` | REVERS A11 | written from the notes |
| `revers-a12` | REVERS A12 | written from the notes |
| `revers-a13` | REVERS A13 | written from the notes |
| `revers-a14` | REVERS A14 | written from the notes |
| `revers-b2` | REVERS B2 | written from the notes |
| `revers-c2` | REVERS C2 | written from the notes |
| `revers2-a1-d1` | REVERS2 A1 d1 | written from the notes |
| `revers2-a1-d2` | REVERS2 A1 d2 | written from the notes |
| `revers2-a1-d9` | REVERS2 A1 d9 | written from the notes |
| `revers2-a1-d10` | REVERS2 A1 d10 | written from the notes |
| `revers2-a2-d3` | REVERS2 A2 d3 | written from the notes |
| `revers2-a2-d4` | REVERS2 A2 d4 | written from the notes |
| `revers2-a2-b5` | REVERS2 A2 b5 | written from the notes |
| `revers2-a3-d8` | REVERS2 A3 d8 | written from the notes |
| `revers2-a3-b4` | REVERS2 A3 b4 | written from the notes |
| `revers2-a4-s9` | REVERS2 A4 s9 | written from the notes |
| `revers2-a5-b1` | REVERS2 A5 b1 | written from the notes |
| `revers2-a5-b2` | REVERS2 A5 b2 | written from the notes |
| `revers2-a6-b3` | REVERS2 A6 b3 | written from the notes |
| `revers2-a7-pr` | REVERS2 A7 pr | written from the notes |
| `revers2-a8-c3` | REVERS2 A8 c3 | written from the notes |
| `revers2-a8-c4` | REVERS2 A8 c4 | written from the notes |
| `revers2-a9-s27` | REVERS2 A9 s27 | written from the notes |
| `revers2-a10-pm` | REVERS2 A10 pm | written from the notes |
| `revers2-a10-pm2` | REVERS2 A10 pm2 | written from the notes |
| `revers2-a10-pr2` | REVERS2 A10 pr2 | written from the notes |
| `revers2-a11-g1` | REVERS2 A11 g1 | written from the notes |
| `revers2-a12-b6` | REVERS2 A12 b6 | written from the notes |
| `revers2-a12-b7` | REVERS2 A12 b7 | written from the notes |
| `revers2-a13-pr3` | REVERS2 A13 pr3 | written from the notes |
| `revers2-a14-h1` | REVERS2 A14 h1 | written from the notes |
| `revers2-a15-u1` | REVERS2 A15 u1 | written from the notes |
| `revers2-a16-r1` | REVERS2 A16 r1 | written from the notes |
| `revers2-c2-v2` | REVERS2 C2 v2 | written from the notes |
| `revers3-a1-m1` | REVERS3 A1 m1 | written from the notes |
| `revers3-a1-m2` | REVERS3 A1 m2 | written from the notes |
| `revers3-a2-a1` | REVERS3 A2 a1 | written from the notes |
| `revers3-a2-a2` | REVERS3 A2 a2 | written from the notes |
| `revers3-a2-a3` | REVERS3 A2 a3 | written from the notes |
| `revers3-a3-c1` | REVERS3 A3 c1 | written from the notes |
| `revers3-a4-s1` | REVERS3 A4 s1 | written from the notes |
| `revers3-a5-h1` | REVERS3 A5 h1 | written from the notes |
| `revers3-a6-b5` | REVERS3 A6 b5 | written from the notes |
| `revers3-a6-b7` | REVERS3 A6 b7 | written from the notes |
| `revers3-a7-b2` | REVERS3 A7 b2 | written from the notes |
| `revers3-a8-b8` | REVERS3 A8 b8 | written from the notes |
| `revers3-a9-dv` | REVERS3 A9 dv | written from the notes |
| `revers3-a10-hy` | REVERS3 A10 hy | written from the notes |
| `revers3-a11-ab` | REVERS3 A11 ab | written from the notes |
| `revers3-a11-rf` | REVERS3 A11 rf | written from the notes |
| `revers3-a12-rp` | REVERS3 A12 rp | written from the notes |
| `revers3-a13-pastey` | REVERS3 A13 pastey | written from the notes |
| `revers3-a14-i5` | REVERS3 A14 i5 | written from the notes |
| `revers3-a14-bx` | REVERS3 A14 bx | written from the notes |
| `revers3-b1-i2` | REVERS3 B1 I2 | written from the notes |
| `revers3-b2-t1` | REVERS3 B2 t1 | written from the notes |
| `revers3-c1-pd` | REVERS3 C1 pd | written from the notes |
| `cls-lazy` | RS-C lazy | written for RA2 |
| `cls-dead` | RS-C dead | written for RA2 |
| `cls-uncalled` | RS-C uncalled | written for RA2 |
| `cls-assert-arg` | RS-C assert-arg | written for RA2 |
| `cls-rmcp-dup` | RS-C rmcp-dup | written for RA2 |
| `cls-rmcp-default-router` | RS-C rmcp-default-router | written for RA2 |
| `cls-rmcp-server-handler` | RS-C rmcp-server-handler | written for RA2 |
| `cls-macro-rules` | RS-C macro-rules | written for RA2 |
| `cls-cfg-attr` | RS-C cfg-attr | written for RA2 |
| `cls-patch` | RS-C patch | written for RA2 |
| `cls-ident` | RS-C ident | written for RA2 |
| `cls-matching` | RS-C matching | written for RA2 |
| `cls-argv-rewrite` | RS-C argv-rewrite | written for RA2 |
| `cls-defer` | RS-C defer | written for RA2 |
| `cls-mod-std-args` | RS-C mod-std | written for RA2 |
| `rec-enum-name` | RS-R enum-name | written for the recovery rows |
| `rec-build-script` | RS-R build-script | written for the recovery rows |
| `rec-test-macro` | RS-R test-macro | written for the recovery rows |
| `rec-own-lib` | RS-R own-lib | written for the recovery rows |
| `rec-tokio-main` | RS-R tokio-main | written for the recovery rows |
| `rec-rmcp-field` | RS-R rmcp-field | written for the recovery rows |

The `rec-*` probes test the rows that recover real-repository records
(a Parser enum's own `name`, a Parser file shared with the build script,
an item macro in test code, a call into the package's own library,
`#[tokio::main]` at tokio 1.54.1 and tokio-macros 2.7.2, and an rmcp
router kept in a field with two initialisers and literal run-time
removals); `rec-rmcp-field` runs without `WIDE`, so its narrow
initialiser serves.

The `shape-*` probes read the repository code that runs where the rows
once read it as inert: `shape-startup` (a `let _` of a value whose Drop
exits, handler arguments that leave first, a `#[tokio::main]` function
called inside a runtime, local items shadowing the parse), `shape-stack`
(a stack overflow before the parse: EA-3 breaks), `shape-names` (heck
casing, a Parser enum as a subcommand field's type), `shape-values` (key
values, builder arguments and a tree function that exit while clap
builds the command) and `shape-class` (the class forms: followed calls
and panics before the parse, plain and calling key values and builder
arguments, a Drop that only prints, plain and calling handler arguments).

| directory | probe | origin |
|---|---|---|
| `shape-startup` | RS-S startup | written for the review of the startup shapes |
| `shape-stack` | RS-S stack | written for the review of the startup shapes |
| `shape-names` | RS-S names | written for the review of the derive names |
| `shape-values` | RS-S values | written for the review of the key values |
| `shape-class` | RS-S class | written for the class of the startup shapes |
| `shape-default-feature` | RS-S default feature | written for review finding RV-C1: clap's derive feature through the package's own `default` feature (Cargo row DF-10, inferred under EA-7) |
