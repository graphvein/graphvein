# ADR 0006 — Cached extraction and snapshot diffs

**Status:** Accepted (developer review, 2026-10-05)
**Date:** 2026-10-05

## Context

T006 makes the complete v1 snapshots from ADR 0005 practical for a built-in
indexer. Its developer review requires unchanged sources to avoid parsing and
unchanged graph records to avoid database writes. Cross-file links must still
respond to deleted or renamed targets. T002 also found repeated WASM compilation
and unconstrained worker counts expensive.

## Options considered

- Delta transport: changes contract semantics and requires a separate contract
  version, external-producer support and failure/publication design.
- Replace the whole graph after replaying extraction: saves parsing but rewrites
  unchanged rows and invalidates incremental storage benefits.
- Cache final cross-file edges: makes callers stale after target-only edits.
- Cache local extraction and unresolved candidates, relink against each complete
  inventory, and compare payloads inside the existing atomic transaction.
- Filesystem fact-cache sidecar: duplicates persistence/repository isolation
  logic; the existing store is already the supported persistence boundary.

## Decision

Keep contract v1 unchanged. Add `fact_cache` in schema migration 0002 for both
SQLite and Postgres, accessed only through `store.Store`. Keep the most recent
entry per logical repository/path; require matching content hash and extractor
version (including the file-size policy) for reuse. Cache source nodes,
containment, export/import bindings, call candidates and syntax diagnostics.
Do not cache transient parser/extractor failures. Corrupt JSON is a cache miss.
Changing grammar/extraction/naming semantics requires an extractor-version bump.

Cache entries are independent source-derived artifacts and may be saved before
ingestion. A failed stream can leave useful extraction cached, but cannot publish
an incomplete graph. Successful ingestion prunes cache entries for absent files.
Rebuild import/call edges on every run against the current inventory, including
for cached callers. Do not emit dangling edges; diagnose unavailable imports and
count unresolved calls per file. Resolution is intentionally best effort, without
TypeScript type checking, path aliases, inheritance or re-export traversal.

Within the serialized repository transaction, retain previous payloads and the
keys emitted this run. Upsert only changed payloads; delete absent edges, nodes
and files after valid footer/EOF. References must point to keys emitted in the
new snapshot, not merely rows left from the preceding run. A changed duplicate
file within one stream still deletes its previously emitted graph as v1 requires.
Diagnostics and run metadata are republished every run. `Transaction.Writes`
and `ingest.StreamWithWrites` expose graph-row counts for verification and CLI
reporting. The contract remains the sole application fact boundary.

Pin production wasitter v0.1.0 / wazero v1.10.1 and the existing audited JS/TS/TSX
assets. Compile each grammar once per process/cache configuration. A shared,
thread-safe wazero engine owns compiled code and WASI imports; each worker owns
independent guest module memory, wasitter runtime wrapper and parser, reused
sequentially. Trees are detached and closed before another parse; modules and
parsers close when the batch ends. Compiled engines remain until process exit.
This shares compilation, not mutable parser state, as required by ADR 0002.

Use `os.UserCacheDir()/graphvein/wazero/wasitter-0.1.0-assets-v1` for compilation.
Wazero additionally keys entries by its runtime version and module digest.
Unavailable disk caching falls back to memory. On corrupt-cache errors, discard
only that owned namespace and compile with a fresh runtime/cache; fall back to
memory if rebuilding disk storage fails. Close-on-context-done interrupts WASM;
the per-file deadline also bounds tree traversal. Default workers are
`min(4, CPUs)`, timeout five seconds, and parsing size limit 2 MiB.

CLI `index` and `status` accept a repository path and `--repository` logical ID
(directory basename by default); `index` also accepts `--workers`, `--timeout`,
`--max-file-size` and `--emit`. The emitted stream is also ingested atomically.
Use a temporary stream under the ignored `.graphvein/` directory rather than
keeping another complete serialized snapshot in CLI memory.

## Measurements

Windows/amd64, existing pinned RealWorld React checkout. Both cold and warm
measurements use a fresh child process and fresh SQLite store. Only compilation
files survive between them; all 73 supported source files are parsed in each.
The harness separately primes all three grammars to measure parser startup, then
measures full scanning, extraction, linking and ingestion. Process peaks include
everything, measured by `GetProcessMemoryInfo`.

| Workers | Cache | Parser startup ms | Index ms | Ingest ms | Peak resident MiB |
|---:|---|---:|---:|---:|---:|
| 1 | cold | 447.85 | 721.33 | 121.85 | 192.02 |
| 1 | warm | 50.54 | 740.72 | 133.07 | 190.51 |
| 4 | cold | 436.58 | 541.15 | 134.19 | 226.41 |
| 4 | warm | 51.22 | 553.52 | 133.92 | 234.03 |

The fixture body edit reparses one file and writes one file row/two node rows,
with no changed edge rows; its dump matches a fresh full index. The corpus's
second CLI run reparses zero files, reuses 73, writes zero graph rows, and takes
134.17 ms to index plus 91.12 ms to ingest (first: 917.89 + 129.45 ms).
Diffing is sufficient for this corpus; it does not justify a delta contract.

## Consequences

Complete snapshots preserve interchangeability and rollback guarantees while
avoiding expensive unchanged work. Link resolution still traverses cached call
candidates, and ingestion still reads every wire record. Old-payload and seen-key
maps require O(snapshot size) memory; the 128-record write buffer remains bounded,
but total ingestion memory is no longer claimed bounded independently of graph
size. This is a deliberate measurable tradeoff, not a streaming-delta solution.

## Known gaps

Postgres tests are wired to the same production golden and incremental cases,
but local execution is unavailable: no configured test URL or running Docker
daemon. Linux CI provides the configured Postgres service. Cross-platform runs
need CI execution after push; local cross-builds cannot prove those runs.
Measurements are individual samples, not statistical guarantees. They cannot
be compared as speed ratios with T002's five-language, 678-file parsing-only
corpus. Large repositories and long-running engine memory need further profiling.
Working-tree overlays, semantic disposition hashes, other languages, external
indexers and IDE coordinate conversion remain in their later tasks.

## Review notes (developer, 2026-10-05)

- Memory: about 190 MiB peak at one worker for 73 files, unchanged by the warm
  cache. Break peak memory down (compiled code, retained text, comparison maps)
  and profile a ~5k-file repository before M2.
- Postgres parity: CI must fail, not skip, when the Postgres URL is missing
  (T007). Local Postgres runs remain unverified.
- Repository ID: the basename default breaks team mode when checkouts are named
  differently. Move it into `graphvein.yaml` (T008).
- Scanner: record the language of every recognised file even without an
  extractor (Go files currently report `unknown`) (T007).
- Overload identities include parameter text; renaming a parameter changes
  identity. Accepted as semantic; document it alongside the T007 extractors.
- The parsing section (wasitter pin, shared compilation, cache namespace) is
  subject to the adapter-ownership ADR from T005 (ADR 0007), which must state
  whether it amends this section.
- Disk compilation cache verified on the developer machine (Windows) with fresh
  stores: self-index parse/extract 462 ms cold, 72 ms warm, cache created under
  the user cache directory. A reused fact cache parses nothing and therefore
  never compiles grammars. macOS runs on main after merge only, to save CI
  minutes.

## Review notes (developer, 2026-10-07, after T008c)

- The built-in indexer now validates every fresh and replayed record, including
  linker-created synthetic nodes, before streaming. A file with an invalid
  record keeps its file record, gains one extract_invalid_record diagnostic and
  contributes no nodes or edges; fresh cache entries are saved only after
  validation. Root cause fixed: web-root imports became an empty npm name.
  Postgres parity verified in CI.
- Rejection is per file: an invalid shared synthetic node rejects every file
  referencing it. Narrow to dropping the record and its edges if it ever fires
  on real code (zero occurrences in the T008c corpus sweep).
- Full validation of replayed cache entries is O(snapshot) work on every run.
  Measure the warm run in the ~5k-file profile before considering skipping
  validation for entries already validated under the same extractor version.
- Parser deadlines were hit when tests ran concurrently with corpus indexing.
  If CI fails with deadline diagnostics, investigate deadline-dependent tests.

## Review notes (developer, 2026-10-08, after T009)

- Langflow full root (7,341 files, ~200k records): cold peak 4.8-5.2 GiB at
  1 and 4 workers; Go heap 4.4-5.0 GiB, dominated by retained detached parse
  trees (parse.Batch returns every tree before extraction). Peak memory grows
  with total files, not workers (~0.7 MB per file). Before M2 route work:
  extract each file as its parse completes and release the tree (new ADR).
- Unchanged warm runs rewrite 65 nodes every time; the stream carries 67,674
  node records for 67,635 identities. Suspected duplicate-key diffing bug: if
  duplicates compare only against the previous run, the stored row alternates
  between runs, violating last-record-wins. Fix first; also find why the
  built-in indexer emits duplicate identities.
- Warm no-op cost: ~35 s index + ~24 s ingest. Replay validation 5.9 s and
  2.2 GiB allocated; ingest comparison 13.7 s; wire read/validate 10 s.
  Re-profile after the memory fix before optimising.
- Comparison maps: >= 142 MiB of live strings at ingest; not the peak driver.
- Private bytes minus Go runtime total is 48-52 MiB in every sample: native
  memory (compiled code, mappings) is not the driver.
- Q3 cold runs on fresh copies include ~60 s of first-read scan cost (170 s
  vs 109 s at 4 workers on the pinned checkout; warm scan 5 s), most likely
  antivirus first-touch. Use 109 s as the cold baseline.

## Review notes (developer, 2026-10-08, after T010a)

- The 65 warm node writes were intermediate writes caused by 26
  TypeScript/JavaScript identity collisions (ADR 0011), not a diffing bug.
  Last-record-wins holds, and a warm store equals a fresh index. The
  built-in indexer now emits unique identities (enforced for every language
  fixture); an unchanged Langflow rerun writes zero graph rows. External
  producers that emit duplicate keys still cause intermediate writes;
  accepted.
- First-touch scan cost confirmed: the pinned Langflow checkout scanned in
  103 s on its first read after cloning and in about 6 s afterwards. The
  real Langflow cold baseline is about 110 s index plus 40 s ingest.

## Review notes (developer, 2026-10-08, after T010b)

- The retained-tree memory issue noted after T009 is resolved by ADR 0012
  (bounded parse/extract pipeline), which amends this ADR's parsing section
  for result lifetime only.

## Revision 1 (2026-12-10): the entry point passes' output cache

**Status of this revision:** Accepted (delegated review, 2026-12-13; released in v0.4.0, export pull request graphvein/graphvein#47, CI green)

### Context

The Decision above caches per-file extraction and relinks everything on
every run, so a re-index of an unchanged repository still runs every
linker. The TypeScript CLI and MCP entry point pass (ADR 0103, T104) is
an evaluator, not a lookup: it runs each program of the repository, and
on opencollective-api it made a re-index of an unchanged repository about
12 s slower than v0.3.1 and its peak RSS about 11% higher (measured
before the cache, three interleaved pairs: 36 against 22 s, 1,419 against 1,284 MiB). Most
of the memory was not the evaluation but its input: the entry point
payloads (`TypeScriptFacts.Entry`) of the 2,173 captured files, 90 MB of
the 311 MB of cached JSON, held as Go values through the whole run
although only the entry point passes read them.

### Options considered

1. **Cache each program's output**, keyed by what the program reads.
   Not exact without tracing the evaluator: a program reads files it
   resolves at run time, shares memoised answers with the programs before
   it (the resolution memo, the prepared per-file tables) and reads
   repository-wide answers (global and prototype writes in every file,
   GTS-41's search of every source). A key that cannot be computed exactly
   means no cache.
2. **Cache each pass's output** (chosen), keyed by a digest of everything
   the pass can read.
3. **Keep relinking and only make the pass cheaper.** Leaves the payloads
   in memory and the evaluation's time on every run.

### Decision

- **One cache entry per pass and repository.** `entry.Link` gives each
  pass a view of the input (`pass.view`) and runs it on that view alone,
  so what the view leaves out cannot change its output. The key
  (`entry.cacheKey`) is a SHA-256 over the view and the pass's own data:
  the cache format, a digest of the running executable (a pass whose code
  changed never replays an earlier build's output, version bump or not),
  the extractor version with its file-size bound, the pass's payload
  version, library audit table and inferred tier table with its bands,
  the switches (TypeScript fact tier, fact-only, inferred override), the
  test rules, every path of each facts map with the content hash,
  language and extraction state (parsed or replayed, or not: a file that
  failed to parse holds placeholder facts a later run may replace) of the
  family's own files, the resolvers present, the unread paths, every
  source path with its content hash (or "blank"), the vendor files and
  the package nodes when the view holds them. A pass whose key matches
  the stored entry is not run: its records, edges and diagnostics are
  replayed. A pass that ran and did not fail stores its output; a failure
  is not stored. A test hook (`SetTagHook`, `SetAPIHook`, the TypeScript
  trace), a missing digest map or version, or an unreadable executable
  means no key and no cache.
- **Views.** TypeScript: the TypeScript facts of every file (the module
  resolver reads the non-entry facts too), the resolver and its unread
  paths, every source path, the bytes of every source except those of the
  other language families' code, HTML, CSS, Markdown, SQL, TOML and shell
  files and the Go module files, which no TypeScript row reads (closed
  lists 3c to 3f and the GTS rows read package.json, lockfiles, package
  manager, compiler and bundler configurations, workflows, Dockerfiles,
  Procfiles and the program's modules); a source of those that holds a
  text GTS-41 searches for stays in the view. Go: the Go facts, the
  go.mod, go.work and vendor/modules.txt sources, the vendor files next to
  each go.mod or go.work, and the test rules. The Python, Rust and
  declared stubs read nothing and have no view: a pass without a view
  runs on every run and is never cached. A family that merges gives its
  pass the view of what it reads and the data it depends on (and, if its
  payload is large, defers it as below).
- **Storage.** The entry is a fact cache row (no schema change) at the
  reserved path `store.LinkCachePath(pass)`, `/link/<pass>`, with the key
  in `content_hash`. No scanned path starts with `/`, so it names no file,
  and ingestion's pruning of the entries of removed files skips it. Saving
  replaces the pass's previous entry. A ref run (ADR 0056) reads the main
  repository's entry first, as for file facts, and writes its own.
- **Deferred payloads.** The cache phase decodes a replayed file's
  entry without its entry point payload (TypeScript or Go): a field that
  shadows the payload notes only that there is one. The payload version
  is still checked there; the payload itself is checked where the
  TypeScript pass reads it (`EntryValid`), as before, and a file whose
  payload fails that check holds the same payload when parsed again, so
  replaying it changes nothing. When a pass must run, the index reads the
  payloads of the files in its view back from the same fact cache rows
  (same path, content hash and version; the index lock keeps other runs
  out) and decodes only that field; a row that no longer holds it, or
  whose payload does not decode, fails the run.
- **Parallel decoding.** The cache phase reads entries in file order on
  the emitting goroutine and decodes them on up to GOMAXPROCS goroutines,
  at most 64 waiting, then applies them in file order: the run's state is
  what decoding each file in turn made. A decode panic is raised again on
  the emitting goroutine.

### Consequences

- A re-index whose entry point inputs did not change runs no entry point
  pass and holds no entry point payload. Measured against v0.3.1 in ADR
  0094 Revision 1, "Measurements at v0.4.0".
- The TypeScript pass releases each program's evaluator state and the
  per-file tables it prepared once the program is emitted (they were held
  to the end of the pass: about 50 MB on opencollective-api); a later
  program that evaluates the same file prepares its tables again, which
  made the pass about a fifth slower there (12 to 14-15 s, two pairs).
- No output changes. The `--emit` snapshots of a first index and of the
  re-index after it were byte-identical after the header to those of the
  v0.4.0 candidate (`9f144d0b`) on langflow and the 22 TypeScript corpora
  of T104 (opencollective-api, kaneo, gemini-cli, shadcn, umami and 17
  more).
- A change to any input of a pass reruns the whole pass and reads the
  payloads of its files back: a TypeScript edit reruns every TypeScript
  program, and reading back costs one more partial decode of the
  replayed TypeScript files' cache rows. A change to a file no pass reads
  the bytes of (a Python file, Markdown) reruns none, but adding,
  removing or renaming any file reruns the TypeScript pass (its view
  holds every path).
- The store holds one more row per cached pass and repository (two
  today: TypeScript and Go).
- The audit of what the TypeScript pass reads is part of the view: a row
  that starts reading the bytes of a blanked language must widen the
  view in the same change (the corpus emits would show the difference,
  since the pass runs on the view in every run, cached or not).

### Known gaps

- Per-program granularity is not exact (option 1) and is not offered.
- The executable digest makes every new build a cache miss for every
  pass, also when no pass changed; the next run after an upgrade runs
  them all once.
- The blanked languages are an audit of today's rows, checked by the
  emits of the corpora, not by a test that a row cannot read them.

## Revision 2 (2026-12-23): validating a record costs less

**Status of this revision:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

### Context

Every record is validated against contract v1 up to five times in one run:
in its file's facts, after linking, when it is written, when ingestion reads
it, and when the store saves it. One validation decoded the record's JSON
four times. On Mattermost's server (211,000 nodes and edges) validation was
half of a re-index's CPU time.

### Decision

- The checks and their messages do not change. One decoding now serves the
  duplicate-key check, the record type and the schema, and a record that is
  still a Go value is not decoded into one again (`contract.Encode`, which
  also returns the wire form its caller needs next). Its schema is checked on that
  value (`wellFormed`), which only accepts: a record it does not accept is judged
  by the schema, with the same message.
- The facts of the files, and the linked nodes and edges, are validated on
  up to GOMAXPROCS goroutines; the results are applied in file and record
  order.
- Linked nodes and edges that the last link pass found valid are written
  without a third check (`Writer.WriteValidated`). Everything else is
  validated when it is written, and ingestion still validates every record it
  reads and the store every record it saves.
- Ingesting the built-in indexer's finished snapshot reads and validates the
  next records on a second goroutine while a batch is written
  (`ingest.Options.ReadAhead`). External indexers' streams are read as
  before.

## Revision 3 (2026-12-24): the Python entry point payload in its own row

**Status of this revision:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

### Context

The Python entry point pass reads the payload of every Python file once and
then again for each program that imports the file, keeping 64 MiB of them
between programs (ADR 0094 Revision 2). Each reading decoded the file's whole
cache row, of which the payload is about a third. On polar (2,844 Python
files) that is 13,306 readings of 2.6 GB, a tenth of a first index's processor
time and a fifth of a re-index's after one changed Python file, before the
garbage it makes. An unchanged re-index does not run the pass.

### Options considered

1. **Keep more payloads between programs.** Fewer readings, more memory at
   the point where a run holds the most.
2. **A row of its own for the payload** (chosen). A reading costs the payload
   alone, and the same 64 MiB keep more of the files, since they count the
   payload's bytes and no longer the whole row's.
3. **The same for TypeScript, Go and Rust.** Their payloads are read once per
   run, in parallel. Not needed.

### Decision

- The payload of file `f` is a fact cache row at `store.EntryCachePath(f)`,
  `/entry/<f>`, with the content hash and version of the file's row. No
  scanned path starts with `/`. The file's row says only that there is one
  (`"Entry": true`). No schema change.
- Both rows are written in one transaction (`store.SaveFactCacheRows`),
  staged and promoted together, and masked by the same step from the same
  source (ADR 0122).
- A file dropped while linking keeps both rows staged; a lookup serves
  neither.
- Ingestion drops a payload row when no row of its file has the same hash and
  version: the file is gone, or its newer facts have no payload.
- A file's row that still holds its payload inside is a cache miss: the file
  is parsed again. Released versions wrote such rows under another extractor
  version, which is a miss already.
- A missing payload row, or one that does not decode, fails the run, as a
  changed row did before.

### Consequences

- No output changes. Against the build before it, two rounds: a first index
  takes 18% less processor time on polar, 10% on langflow and 3% on redash, a
  re-index after one changed Python file 30%, 17% and 5% less, with the same
  peak memory.
- The fact cache has one more row per Python file with a payload, at the same
  total size.

## Revision 4 (2026-12-31): the payload row for every language, and a promotion in place

**Status of this revision:** Accepted (delegated review, 2027-01-01)

### Context

A re-index after one changed file runs the entry point pass of that file's
language again, and a first index runs every pass. For TypeScript, Go and Rust
each reading of a payload decoded the file's whole row, so the cache of a
repository was read and gone over twice: 24 s of processor time on a first
index of 12,000 TypeScript files. Revision 3 left these languages out because
their payloads are read only once per run.

A first index also wrote each row twice. A staged row (ADR 0094 Revision 3)
gets its final version when its file is linked, and SQLite writes a row whose
length changes anew, with its facts: 17 s and 3 GB for the same repository.

### Decision

- The payloads of TypeScript, Go and Rust files are rows at
  `store.EntryCachePath(f)` too, under the rules of Revision 3. A row that still
  holds its payload is a cache miss.
- The staging version has the length of the version it becomes (`+` in place of
  the first character). SQLite then changes the row in place and writes one page.

### Consequences

- No output changes. The measurements are in the task record (internal).
- The fact cache has one more row for most code files, at the same total size.
