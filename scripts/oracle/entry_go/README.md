# Go entry oracle (T104: cobra, go-sdk, mark3labs/mcp-go)

Opt-in, never run by CI; it needs the Go module proxy. It runs the real
libraries on fixture code only (never corpus code) and records what they
serve: for cobra the command tree cobra would dispatch on (paths, aliases,
hidden, deprecated, runnable, the handler function's runtime name) and the
implicit commands; for the two MCP SDKs the listed tools (name, title,
annotation title, read-only and destructive hints) and the text each
handler answers (the fixtures' handlers answer with their own name); and
every panic and exit.

These drivers replace the scratch drivers that produced the dumps of
`TestCobraOracle`, `TestGoMCPOracle` and `TestGoClosedOracle` on the
shelved branch `wt/s42-ego3` (never committed; reconstructed from that
branch's summary and the tests' expectations).

## How it works

`run.sh OUT [FIXTURE_DIR...]` (default `testdata/fixtures/entry-go-round0`):

1. Every probe (a directory with a `go.mod` or `go.work`; a directory
   holding several modules is one probe per subdirectory) is copied to
   `OUT/work/`.
2. For each library the probe's modules require, the version the build
   selects (`go list -m`, the probe's own `replace` or `go.work`
   included) is downloaded and copied to `OUT/libs/`, and the copy is
   patched (`hooks/`): cobra's `ExecuteC` first runs cobra's own dispatch
   (`Find`) for each implicit command's word (`help`, `completion`) and
   records where it leads (`dispatch`: a user child named or aliased
   `help` takes the word; the dump's `defaults` lists only implicit
   commands their own word reaches), then dumps the tree after the
   implicit commands are added and the group check ran, then returns
   without running a handler; go-sdk's `NewServer` remembers each server
   and `Server.Run` lists and calls its tools over in-memory transports
   and returns; mark3labs' `NewMCPServer` remembers each server and
   `StdioServer.Listen`, `SSEServer.Start`, `StreamableHTTPServer.Start`
   list and call its tools through `HandleMessage` and return. The probe's
   `go.mod` (or `go.work`) is pointed at the patched copies.
3. `gendriver/` writes a driver that calls one exported function of the
   module per process (functions without parameters, `(context.Context,
   Transport)` functions, methods without parameters of exported struct
   types on a new value); a module with main packages is run as its main
   packages instead. Every call runs twice: base (`CGO_ENABLED=0`, no
   `ENTRY_FIXTURE_*`) and extra (`CGO_ENABLED=1`, `ENTRY_FIXTURE_EXTRA`,
   `_TASKS`, `_SELF`, `_BAD`, `_FATAL` set), with the argument
   `completion`, so that cobra v1.9.0+ shows the completion command it
   adds on demand. After the call, every server built and not served is
   listed too.
4. Each probe that does not choose the library version itself (no
   `replace`, no workspace) is run again at the other admitted behaviour
   lines' representatives.
5. `summarize/` writes `OUT/truth.jsonl` (one row per probe, run, mode and
   call) and, from the runs at the selected versions, the dumps the oracle
   tests read: `cobra-{base,extra}.json` (`GRAPHVEIN_COBRA_ORACLE`),
   `mcp-{base,extra}.json` (`GRAPHVEIN_GO_MCP_ORACLE`),
   `closed-{base,extra}.json` (`GRAPHVEIN_GO_CLOSED_ORACLE`). For the
   ego3 fixtures run `run.sh OUT testdata/fixtures/entry-go-cobra` (and
   `entry-go-mcp`, `entry-go-closed`) once they are on the branch; set
   `ORACLE_MAIN_ALIASES` to the import paths the tests expect for the
   handlers of main packages (`IMPORT=ALIAS,...`; the original cobra driver
   imported the two main packages of `entry-go-cobra` as copies named
   `example.com/entrycobra/oracle/pfx` and `.../brand`).
6. `checkmanifest/` compares `OUT/truth.jsonl` with the round-0 manifest:

       go run ./scripts/oracle/entry_go/checkmanifest \
         -manifest MANIFEST.jsonl -truth OUT/truth.jsonl

   (the manifest is the internal round-0 record of the Go family; run.sh
   runs this step itself when ORACLE_MANIFEST names the manifest). A
   program that serves more than once in a call (a root event in `init`
   and another in `main`) matches an entry when one of its dumps does;
   two commands at one path are told apart by the dispatch run. A probe
   whose truth comes from a direct run (a `replace` with a directory of
   the probe, which the oracle overrides) has no oracle row.

Writes only under OUT and the Go module cache. Bash 3.2 compatible.
Run it with a Go toolchain new enough for every library version
(mark3labs/mcp-go v1.7.0 requires Go 1.25.5) and `GOTOOLCHAIN=local`, so
that a probe's `go` directive does not switch to an older toolchain. A
probe whose package initialization panics or exits (cobra v1.6.0 checks
group IDs in `AddCommand` itself) is recorded as `exit:init` for that run;
its calls do not run. Every call runs under a time limit
(`ENTRY_ORACLE_TIMEOUT` seconds, default 20): a call still running then
(a `select {}`, a loop nothing ends, a server) is killed and recorded as
`blocks`; what it listed before (a cobra tree dumped from another
goroutine) is kept.

A module with main packages runs its main packages and, through the
driver, every exported function of its other packages. A package whose
initialization builds objects (an `init` function, a package variable set
by a call) also gets the call `<package>.init`, which runs nothing: the
servers and programs its initialization built are listed under it. A
method whose doc comment says `(oracle: after M)` runs on a value on which
the method `M` ran first (a program that calls them in that order).

## Versions (defaults; override with the variables named)

| library | versions | variable |
|---|---|---|
| github.com/spf13/cobra (Apache-2.0) | v1.10.2, v1.9.1 (line C5), v1.8.1 (C4), v1.6.0 (C3), v1.5.0 (C2), v1.1.3, v1.0.0 (C1) | `ORACLE_COBRA_VERSIONS` |
| github.com/modelcontextprotocol/go-sdk (MIT, moving to Apache-2.0) | v1.9.0, v1.8.0 (line S1); v0.2.0 only where a probe replaces it | `ORACLE_GOSDK_VERSIONS` |
| github.com/mark3labs/mcp-go (MIT) | v1.7.0 (M2), v0.44.0 (M1) | `ORACLE_M3_VERSIONS` |
| github.com/google/jsonschema-go (MIT) | v0.4.3, as go-sdk requires it | - |

The behaviour lines are those of the internal Go API audit. A
probe that does not compile against a version is recorded as
`build_failed` for that run (for example a probe using `GroupID` against
cobra before v1.6.0).

## Audit tools

`apilist/` lists the exported API of an extracted module release and
`apieffect/` computes which fields each function may write; both read the
source with go/parser only and back the internal Go API audit.
