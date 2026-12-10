# ADR 0094 - Default soft memory limit

**Status:** Accepted (delegated review, 2026-11-30)

## Context

Go's garbage collector, at its default `GOGC=100`, lets the heap grow to
about twice the live heap before it collects, and it reads neither the
cgroup memory limit nor the machine's memory by itself. An index run
holds every file's facts until linking (ARCHITECTURE, step 3), so its
live heap grows through parsing.

T079 measured t3code (8,839 files after excluding its vendored
`.repos/`) under a 7 GiB cgroup cap: the live heap grew smoothly to
3.7 GB, the GC's goal reached 6.9 GB, and with the parser memory on top
the process passed 7 GiB and was killed while about half of its memory
was garbage. The same run with `GOMEMLIMIT=5GiB` finished at 5.2 GB
anonymous RSS. Nothing in the run was wrong except the GC's headroom.

## Options considered

1. **No default** (status quo): users who hit the kill must know to set
   `GOMEMLIMIT`. Rejected: the failure is a kill with no message, and the
   remedy is a runtime detail.
2. **A fixed default** (for example 4 GiB): too low on a large machine
   (needless GC work on big repositories) and too high on a small one or
   in a small container (the kill stays). Rejected.
3. **A fraction of the memory actually available** (chosen): the
   process's cgroup limit where there is one, else physical memory, the
   smaller of the two when both exist.

## Decision

`internal/memlimit` runs at the start of every graphvein command
(`cmd/graphvein` `main`), since index, serve (re-index, workspace add),
the web UI with no arguments and `changes` all index, and a command with
a small heap never reaches the limit:

- `GOMEMLIMIT` set and non-empty (any value, including `off`): do
  nothing; the runtime has applied it. An empty value is unset, as the
  runtime treats it.
- Otherwise the bound is the smallest of: the cgroup limit (cgroup v2
  `memory.max`, cgroup v1 `memory.limit_in_bytes`, read for the
  process's cgroup from `/proc/self/cgroup` and `/proc/self/mountinfo`,
  and for each ancestor up to the hierarchy's mount, since a parent's
  limit binds a child too; `max`, values of 2^62 or more and unreadable
  files count as no limit) and physical memory (Linux `/proc/meminfo`
  `MemTotal`; macOS `hw.memsize` through `golang.org/x/sys/unix`;
  Windows `GlobalMemoryStatusEx` through `golang.org/x/sys/windows`; no
  cgo). Other systems read nothing.
- The soft limit is 70% of that bound (`debug.SetMemoryLimit`). If
  nothing can be read, no limit is set.
- The decision (limit, source, bound) is logged with `slog` at debug
  level; normal output is unchanged. The CLI has no `--verbose` flag.

70% follows T079's measurement (a 5 GiB limit, 71% of a 7 GiB cap,
peaked at 5.2 GB anonymous RSS) and leaves room for memory the limit
does not govern or the cgroup also charges: the tree-sitter guest
memory and compiled code outside the Go heap, the per-call goroutines
wazero starts while parsing (T079: up to about 0.5 GB), page cache
charged to a cgroup v1 limit, and other processes on the machine when
the bound is physical memory.

The decision function (`memlimit.Decide`) is pure and table-tested; the
cgroup reader takes a file system rooted at `/`, so tests run on fixture
trees on every platform, and the platform readers sit behind the
`memlimit.System` interface.

## Consequences

- A repository whose live heap is clearly below the limit finishes where
  the default GC was killed. No fact changes: the limit only changes when
  the GC runs.
- GC CPU rises as the heap nears the limit (T079: 17% at the end of the
  t3code run), so such a run is slower than an uncapped one on a machine
  with memory to spare would be. Where memory is ample the limit is never
  reached and costs nothing.
- A live heap above the limit still grows: the runtime caps GC CPU at
  about half and lets the heap exceed a soft limit. A repository too
  large for the machine is still killed by the operating system; a
  run-level memory budget that fails with a message (T079 option 3) is
  the honest failure and is separate work.
- `GOMEMLIMIT` remains the override, and `GOMEMLIMIT=off` restores the
  default GC behaviour.
- Two new files import `golang.org/x/sys` (darwin, windows), listed in
  the network boundary test's syscall allow-list. `golang.org/x/sys` was
  already a dependency.

## Known gaps

- Windows job object memory limits and macOS process limits are not
  read; physical memory is the bound there.
- Memory other processes use is not subtracted: on a busy machine whose
  bound is physical memory, 70% may still be more than is free.
- cgroup v1's `memory.memsw.limit_in_bytes` and v2's `memory.high` are not
  read; `memory.high` throttles rather than kills, so it is not a hard
  bound.
- A cgroup path outside the hierarchy's mounted root (a process moved
  into another cgroup namespace's tree) is not read for that hierarchy.
- The fraction is not configurable other than by setting `GOMEMLIMIT`.

## Revision 1 (2026-12-09): a lower GC target during index runs

**Status of this revision:** Proposed

### Context

T116 (the bounded-memory design record, internal) measured where an index
run's memory goes. Peak RSS is 1.9-2.2 times the peak live heap on every
corpus above 1,000 files (opencollective-api 1,618 / 735 MB, langflow
3,211 / 1,539 MB): at Go's default `GOGC=100` the heap grows to twice the
live data before the collector runs. The soft limit of this ADR does not
change that on a machine with memory to spare: on a 15 GB machine it is
about 10.5 GB, which neither run approaches, so the GC's headroom is
spent in full. On an ordinary 16 GB laptop with other applications open,
that headroom is memory the user does not have free.

The developer set two time limits for any change (2026-12-08), measured
on langflow with interleaved pairs: a first index at most 25% slower
(wall time), a re-index at most 15% slower. Within them, the setting with
the largest peak-memory drop wins, and a first index and a re-index may
use different settings.

### Options considered

1. **Leave `GOGC` at 100** (status quo).
2. **One lower target for every index run** (25, 50 or 75).
3. **A target per kind of run** (chosen): a first index and a re-index
   peak in different places and pay a different price for collections.
4. **A soft limit computed from available rather than physical memory**
   (`MemAvailable` and its equivalents): reacts to other applications,
   but has no exact macOS equivalent and changes nothing on a machine
   with memory to spare. Not pursued here.

### Measurements

One 4-CPU Linux container with 15 GB, shared with other work (targeted
Go test runs, Node oracle checks and corpus greps ran beside;
load average 1.3-5.4 at the start of a sample; other heavy work waited on
the session's lock). Default flags, `GOGC` and `GOMEMLIMIT` unset, a
fresh SQLite store per first index and its re-index on the same store
(no file changed, zero files parsed), `/usr/bin/time -v` peak RSS and
wall time of `graphvein index`. Order per corpus: one discarded warm-up,
then three interleaved rounds. Lower targets were measured on main with
`GOGC` set, which the runtime applies to the whole process. Medians of
the per-round change against main, ranges in brackets:

| Corpus | Target | First index peak RSS | First index wall | Re-index peak RSS | Re-index wall |
|---|---:|---:|---:|---:|---:|
| langflow | 75 | -12% [-15, -12] | -1% [-2, +6] | -4% [-12, -4] | +3% [+3, +14] |
| langflow | 50 | -28% [-28, -28] | +7% [+4, +9] | -16% [-18, -13] | +9% [+5, +12] |
| langflow | 25 | -42% [-44, -42] | +18% [+10, +21] | -29% [-29, -27] | +21% [+16, +25] |
| opencollective-api | 75 | -14% [-18, -10] | +3% [-1, +7] | -6% [-6, -4] | +2% [-4, +4] |
| opencollective-api | 50 | -27% [-28, -22] | +4% [-8, +4] | -17% [-19, -13] | +6% [-7, +8] |
| opencollective-api | 25 | -42% [-43, -35] | +18% [+5, +20] | -24% [-25, -22] | +15% [+9, +20] |

At 25 a first index stays within its limit and a re-index does not; at
50 both do. A first prototype that lowered the target to 25 only while
files were parsed and returned to 50 for the link passes kept only the
50 result (langflow -30%): a first index's RSS peaks in the link passes,
when every parsed file's facts are still held, so the lower target must
last to the end of the run.

The implemented selection, measured the same way (three rounds after a
warm-up, main against the branch build):

| Corpus | Run | Main peak RSS MB | Branch peak RSS MB | Change | Main wall s | Branch wall s | Change |
|---|---|---:|---:|---:|---:|---:|---:|
| langflow | first index | 3,299 | 1,895 | -42% [-43, -41] | 153.7 | 172.8 | +13% [+11, +15] |
| langflow | re-index | 2,274 | 1,837 | -19% [-19, -16] | 61.0 | 63.0 | +2% [+1, +5] |
| opencollective-api | first index | 1,673 | 971 | -42% [-44, -31] | 42.3 | 51.5 | +22% [+16, +26] |
| opencollective-api | re-index | 1,173 | 1,032 | -12% [-17, -12] | 14.5 | 15.8 | +8% [+7, +14] |

The snapshots of main and the branch were byte-identical after the
header on both corpora, and the re-index parsed zero files.

### Decision

While a built-in index run is in progress (`indexrun.Run` and its ref
runs: `graphvein index`, a project's member runs, the server's re-index
and `graphvein changes`), `internal/memlimit` sets the GC target:

- **50** from the start of the run (`memlimit.IndexGCPercent`);
- **25** from the moment the run starts parsing, if it parses at least
  half of the files it scanned (`memlimit.FirstIndexGCPercent`,
  `memlimit.FirstIndex`), to the end of the run. The index reports the
  scanned files in its cache phase and the files to parse when parsing
  starts; a re-index replays most files from the fact cache and parses
  few or none, so it keeps 50.
- At the end of the run the previous target returns, so graphvein serve
  continues at its own. Runs in one process may overlap (one per
  workspace): the lowest target of the runs in progress applies, and the
  target found before the first returns after the last.
- `GOGC` set by the user wins (any value, `off` included), and so does
  `GOMEMLIMIT`: a user who set a memory limit chose the GC's headroom up
  to it. Empty values are unset, as the runtime treats them.

The soft limit of the Decision above is unchanged and still applies;
queries, the server's reads and the other commands keep Go's default
target. External indexers (`--indexer`) and stream ingestion are not
index runs of the built-in indexer and are unchanged.

### Consequences

- A first index of a large repository needs about two fifths less peak
  memory, a re-index about a sixth less; neither produces different
  facts, cache entries or store contents: the target only changes when
  the collector runs.
- A first index takes about an eighth longer on langflow, and about a
  fifth longer on opencollective-api, whose dense route syntax makes
  collections dearer (one pair +26%: the limits are defined on
  langflow). A re-index takes 2-8% longer.
- A re-index peaks at about the first index's peak or slightly above it
  (opencollective-api 1,032 against 971 MB), where it used to need about
  three quarters of it. Since the entry point passes' cache (ADR 0006
  Revision 1), an unchanged re-index holds no entry point payload and
  runs no entry point pass; see "Measurements at v0.4.0" below.
- `GOGC=100` restores the previous behaviour; `GOMEMLIMIT` also leaves
  the target alone.

### Known gaps

- The half-of-scanned-files rule is a heuristic: a re-index after a
  large change (a branch switch touching half the repository) counts as
  a first index and pays its price; a first index of a repository whose
  scanned files are mostly not parsed keeps 50.
- Only 25, 50 and 75 were measured. A re-index target between 25 and 50
  (35-40) may fit the 15% limit with a larger drop; not measured.
- The numbers are Linux RSS. Windows reports working set and private
  bytes, macOS RSS; the developer checks the effect on Windows.
- Small repositories peak with the parsers' WebAssembly memories (T116),
  which are not garbage, so the target changes their peak less; not
  measured with the implemented selection.

### Measurements at v0.4.0 (2026-12-10)

Both corpora were re-measured against v0.3.1
after the entry point passes' cache (ADR 0006 Revision 1) and the
TypeScript evaluator's per-program release, on the branch at
`f880e88e` (`extractors-68`), with this revision's targets in force on the
branch (v0.3.1 has none). Same container and method as above (default
flags, `GOGC` and `GOMEMLIMIT` unset, a fresh SQLite store per first
index and its re-index on the same store, `/usr/bin/time -v`, one
discarded warm-up of the branch, then three interleaved pairs v0.3.1,
branch, each sample under the heavy-work lock; other targeted
tests ran beside). Medians, MiB and seconds, the ranges of the per-pair
change in brackets:

| Corpus | Run | v0.3.1 peak RSS | Branch peak RSS | Change | v0.3.1 wall | Branch wall | Change |
|---|---|---:|---:|---:|---:|---:|---:|
| langflow | first index | 3,189 | 2,193 | -31% [-32, -30] | 241.7 | 267.1 | +9% [+3, +18] |
| langflow | re-index | 2,178 | 1,848 | -16% [-17, -15] | 101.7 | 99.0 | -3% [-8, -2] |
| opencollective-api | first index | 1,511 | 1,339 | -12% [-14, -9] | 67.7 | 93.3 | +37% [+33, +45] |
| opencollective-api | re-index | 1,279 | 1,034 | -19% [-19, -18] | 23.6 | 21.7 | -10% [-11, -4] |

A re-index of an unchanged repository now needs about four fifths of
the first index's peak (opencollective-api 1,034 against 1,339 MiB,
langflow 1,848 against 2,193 MiB) and is no slower than v0.3.1's. Before
the cache, the v0.4.0 candidate's re-index of
opencollective-api measured +11% peak RSS and +72% wall against v0.3.1: the
TypeScript entry point pass ran on every run and every replayed file's
entry point payload was held. A first index of opencollective-api is
still about a third slower than v0.3.1's: this revision's lower target,
the TypeScript entry point payloads (captured and cached on a first
index) and the TypeScript pass, which runs on every first index. The
snapshots of the branch's first index and re-index were byte-identical
after the header to the v0.4.0 candidate's (`9f144d0b`) on both corpora.
