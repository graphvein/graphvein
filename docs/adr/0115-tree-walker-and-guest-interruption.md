# ADR 0115 - Reading syntax trees with a guest walker, and how a parse is stopped

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

Graphvein parses with tree-sitter grammars compiled to WebAssembly and run by
wazero (ADR 0002). On large repositories the parse phase took far longer than
parsing: owncast's 1,492 parsed files (43 MB, many of them minified bundles)
needed 99 s with four workers on a quiet machine and almost five minutes on a
busy one, where eleven of them ran past their deadline and were parsed twice. CPU profiles gave three causes, none of them the grammar:

1. **Interruption by the runtime.** The runtimes were built with
   `WithCloseOnContextDone`, so that a deadline can stop a running guest.
   With it, wazero starts a goroutine for every guest call, and compiles into
   every loop of the guest a jump out to Go that checks the context, on each
   iteration. Reading one syntax node takes about ten guest calls; the
   goroutines alone were about half of the parse workers' CPU time.
2. **Quadratic lists.** The n-th child of a node, and its field name, are
   found by walking the children before it. A bundle's array or statement
   list of many thousand elements cost the square of its length.
3. **One call per fact.** Kind, bytes, points, flags and children are
   separate calls, and kinds and field names were copied out of guest memory
   for every node.

## Options considered

1. **Keep the accessors, drop the runtime's interruption.** A few lines. It
   removes cause 1 only: owncast's files still take 94 s to parse (19 s with
   options 2 and 1 together).
2. **A walker inside the guest, with the runtime's interruption kept**
   (chosen). It removes causes 2 and 3 and the goroutines, but not the jump
   out of every loop iteration.
3. **Both: the walker, and tree-sitter's own stop instead of the runtime's.**
   The fastest form, and the first one built. An independent review refused
   it: one file can freeze the whole process (below).
4. **The runtime's interruption for Dart alone**, in a second runtime. It
   closes the known case and leaves the others to a reading by hand.
5. **Rebuild the grammar modules** with a bulk export. The modules are pinned
   artifacts built in CI (ADR 0007); rebuilding ten of them for this is a
   larger supply-chain change than a walker of our own.
6. **Another binding** (cgo, a pure Go runtime): ADR 0002's decision, not
   reopened here.

## Decision

- **Walker** (`internal/parse/walker.go`). A WebAssembly module of about 200
  instructions imports a grammar instance's memory and its exported
  accessors, moves one tree cursor over the tree and writes a 40-byte record
  per node (kind, bytes, points, field, flags, depth) into a buffer of 2,048
  records. Go builds the detached nodes from the records. The module is
  assembled by a Go function from its instruction list, so nothing binary is
  committed and no toolchain is needed. Kind and field names are static
  strings of the grammar and are read once per instance.
- **Stopping a parse.** `WithCloseOnContextDone` stays on for every grammar:
  the end of the context stops a guest at the next iteration of whatever loop
  it is in, and the module's calls out of its loops let Go collect garbage
  meanwhile. Tree-sitter's own stop is used too: a flag that wasitter sets
  when the context ends, and its clock, set to the file's deadline plus one
  second, both looked at every 100 parser operations. A file that runs past
  its deadline is reported and retried exactly as before (ADR 0090, T074).
- **A failed instance is given up.** After any error of a guest call the
  module is closed before anything else touches it, its own cleanup does not
  run on what may be damaged memory, and the next file of the language gets a
  new instance. A trap while the finished tree is deleted keeps the tree and
  gives up the instance.

## Why tree-sitter's own stop is not enough

It works only between parser operations, and one operation has no useful
bound:

- **The lexer's error loop.** In the error state `ts_parser__lex` (tree-sitter
  0.25) skips a character that starts no token and tries the external scanner
  and the lexer again at the next one, all in one operation. A scanner that
  reads far ahead and then fails makes that quadratic. Dart's does: it reads
  to the next quote, `$`, backslash or line end. 32 KB of U+007F took 19 s in
  one call and 32 KB of `é` 7 s, on a loaded machine; the size limit is 2 MB.
- **Late stops.** A hundred operations that each read to the end of the file
  are one stretch without a look at the clock: up to 15 s at 2 MB (Python, a
  backslash and a line end repeated), 3 to 11 s in six other grammars.
- **Everything waits.** Go cannot stop a goroutine that runs guest code
  without calls out of it, so a garbage collection, and with it every other
  goroutine, waits for such a stretch. A watchdog in the process would wait too.
- **Damaged memory.** Some C# input ends in a trap after a deep recursion has
  overwritten guest memory; no argument about loops holds after that.

With the runtime's interruption the same inputs stop 0 to 3 ms after their
deadline, and a collection waits some tens of milliseconds.

The external scanners were also read by hand at the pinned sources: every
loop in them ends with the input. `scannerAudits` (`internal/parse`) records
the digests of the sources that were read, and `TestScannerAuditIsCurrent`
fails when a grammar changes without a new reading. That reading is not what
keeps a run alive; it says which grammars can be slow.

## Consequences

- The detached trees are the same. `TestWalkerMatchesAccessors` compares
  every field of every node with the accessors' reading for fixtures of all
  ten grammars, whole and cut in half (error and missing nodes); corpus tests
  (build tag `graphveincorpus`) do the same for 14,819 trees of ten
  repositories and for mutated inputs of all ten grammars.
- A first index's parse and extraction step takes about a third to a half of
  the time (langflow 117 to 56 s, LibreChat 338 to 128 s, one interleaved pair
  each on a shared machine, so rough). The form without the runtime's
  interruption was 1 to 2 s faster on small repositories and 10 to 17 s on
  owncast, about 0 to 30% of the run.
- Facts, cache entries and snapshots are unchanged, so no extractor version
  changes. Files that used to run past their deadline on a loaded machine are
  read in the first pass.
- `TestLexerErrorLoopEndsAtDeadline`, `TestSlowLexerFileFailsAlone` and
  `TestTrappedInstanceIsNotReused` hold the cases above.
  `TestMutatedInputsEnd` (build tag `graphveincorpus`, read-only) runs damaged
  and extreme inputs in a child process; run it when a grammar, wasitter or
  wazero changes.

## Known gaps

- The jump out of every loop iteration costs 10 to 30% of a first index. It
  could go when the grammar modules are rebuilt with a check of the clock
  inside the lexer's `advance`, which every one of the loops above calls.
- A file that takes quadratic time still costs its deadline twice (the
  parallel pass and the retry).
- Deleting a finished tree, and the calls that set up a parse, run without a
  deadline.
