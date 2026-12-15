# entry-rs-pass

Fixtures of the Rust entry pass (ADR 0103 Revision 6,
`docs/contract/claims/entry-rust.md`), indexed (never built or run) by
`TestEntryRustGolden` against `entry-rs-pass.golden.json`. Each directory
is its own Cargo package with its own lockfile (a `[workspace]` table
keeps it standalone):

| directory | what it shows |
|---|---|
| `derive` | a derive tree with nested subcommands, an alias, a hidden command, handlers through a hand-over and an arm binding (facts; the handler of `remote add`, which has an argument, rests on EA-3) |
| `ea2` | clap 4.6.10 locked (read as 4.6.9, EA-2) and a call before the parse (EA-3, EA-5): inferred records only |
| `builder` | a builder tree from a function, a dispatch on `subcommand()`, a dead arm for an alias |
| `server` | an rmcp router served by the default router: facts (tools are claimed per server type, so the `#[tokio::main]` of the program does not apply to them) |

The lockfiles are those of the round-0 probes (`entry-rs-round0`), with
the package renamed; `ea2`'s names clap 4.6.10 with the earlier release's
checksums (the fixture is never built). Every program here was written
for this directory.
