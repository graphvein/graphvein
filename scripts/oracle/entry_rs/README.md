# Rust entry oracle (T104: clap, rmcp)

Opt-in, never run by CI; it needs crates.io. It runs the real libraries
on fixture code only (never corpus code) and records what they build and
serve, so that every round-0 probe's truth is the libraries' own answer;
and it generates the API audit's listing from the published sources.

This oracle replaces the shelved one of the Rust entry branch
(`origin/wt/s42-ers2`: `clap/`, `rmcp/`, `run.sh`), which compiled the
shelf fixtures as libraries into one driver per library and called their
`run_*` functions. Here every probe is its own package and runs as its
own program, with nothing of the library replaced:

- **clap programs**: each program runs once per command path the
  manifest names (the served paths, the absent paths, the empty path and
  `help`), in a debug and a release build, with the program's own
  `parse` or `get_matches` and its own dispatch. The handlers print
  `ran <name>`; a run records the handlers it printed, its exit status
  and whether it panicked (clap's debug assertions panic at the first
  parse). A program whose truth names a `tree` expression is built with
  its `main` renamed and a new `main` that, with `ENTRY_RS_TREE=1`,
  prints clap's tree of that expression after `Command::build` (name,
  all aliases, visible aliases, hidden, `subcommand_required`, external
  subcommands, `arg_required_else_help`, `disable_help_subcommand`, the
  argument count and the children, the implicit `help` included) or the
  build's panic; without it the program's own `main` runs unchanged.
- **rmcp servers**: the copy's `rmcp::transport::stdio()` is replaced by
  one end of `tokio::io::duplex`; an rmcp client (the copy's rmcp gains
  the `client` feature) on the other end lists the tools (`tools/list`
  through `list_all_tools`: name, title, annotations) and calls each with
  no arguments, recording the answer, then the process exits. Everything
  the program does before `serve` (construction, run-time changes) runs.

Files:

| file | what |
|---|---|
| `run.sh OUT MANIFEST [DIR...]` | runs `run.py` per probe (with `ENTRY_ORACLE_LOCK=<file>`, each probe under `flock`), then `checkmanifest.py` into `OUT/summary.jsonl` |
| `run.py OUT MANIFEST [--probe DIR] [--selected-only] [--lock]` | copies each probe to `OUT/work/<lib>-<release>/`, moves its lockfile to the release under test (`cargo update --precise`), instruments the copy, builds it (`cargo build --bins`, debug and `--release`, per feature set) and runs it; writes `OUT/obs.jsonl`. `--lock` resolves the selected release with `cargo generate-lockfile` and `cargo update --precise` and writes the probe's `Cargo.lock` back to the fixture (used when the fixtures were made) |
| `checkmanifest.py MANIFEST OBS` | compares the observations at the selected release with the manifest's truth (exit 1 on a disagreement) and lists the other releases whose observations differ (to be explained by the behaviour lines) |
| `apilist.sh SCRATCH` | the API audit's listing: downloads every admitted release (`admitted.json`) from static.crates.io, checks each archive against the crates.io index checksum, extracts it, builds `apilist/` (syn) and prints the listing; with `FOLLOW=follow.txt` it prints the per-release hashes of the functions behind the read rows instead |
| `apilist/` | the generator (`Cargo.toml.in`, kept under that name so that no tool reads it as part of this repository; `apilist.sh` copies it into scratch) |
| `admitted.json` | the admitted releases of clap, clap_builder, clap_derive, rmcp, rmcp-macros |
| `follow.txt` | the functions and files whose tokens `FOLLOW` hashes per release |

Each probe runs at the release its `Cargo.lock` selects and, unless the
manifest marks it `pinned`, at one release of each other behaviour line
(the Rust API audit (an internal record)):

| library | releases (licence) |
|---|---|
| clap (clap_builder, clap_derive) | 4.6.9 (4.6.7, 4.6.9) selected; 4.6.4 (4.6.2, 4.6.4); 4.5.28 (4.5.27, 4.5.28) (MIT OR Apache-2.0) |
| rmcp and rmcp-macros | 3.11.0 selected; 2.2.0; 1.5.0; 1.3.0 (Apache-2.0) |

Other crates the fixtures use come from crates.io at the versions their
lockfiles select (tokio MIT, serde and serde_json MIT OR Apache-2.0,
schemars MIT, pastey MIT OR Apache-2.0, syn, quote and proc-macro2 MIT
OR Apache-2.0). Every run has a time limit (`ENTRY_ORACLE_TIMEOUT`
seconds, default 30). The probes of one release line share one build
target directory per profile, removed with the line's copies once its
observations are recorded; a run stops before a new line when less than
`ENTRY_ORACLE_MIN_FREE_GB` (default 5) is free. Writes only under OUT (and, with `--lock`, the
fixtures' `Cargo.lock`).

Manifest format (per probe): `fixture` (or `dir`), `family` (`clap-derive`,
`clap-builder`, `rmcp`, or both), `pinned`, and `truth`: one entry per
program, feature set and build profile: `kind` `clap` or `rmcp`,
`program` (the source file of the binary), `bin`, `features`, `profile`
(`debug`, `release` or `both`), and for clap `served` (command path to
the handler or handlers that run, exit 0), `absent` (paths that run no
handler), `attributes` (per path: `hidden`, `aliases` checked against the
built tree; `runnable` stated by `served`/`absent`), `panics`, `tree`
(the Rust expression of the tree to print), `built` (false: the program
is not built); for rmcp `tools` (tool name to the handler its call
runs) and `absent` (tools not listed).
