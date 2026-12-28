# ADR 0126 - Go calls on a declared type

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-25

## Context

"Who calls this method?" had an answer for few Go methods. A call `x.M()` was
linked only when `x` was a receiver, a parameter or a `var x T` with a type of
the same package (ADR 0068 Revision 1). A call through a field, a variable
declared with `:=`, a package variable or a result had no target, and neither
had any call inside a function literal. In miniflux 171 of 917 methods had a
stored caller, although 633 are called on a type the source states.

A stored call is a fact with confidence 1. A wrong one is worse than a missing
one, so the question is which forms are exact.

## Options considered

1. **`go/types` in the product.** The language's own rules, in the standard
   library. It needs the syntax of all packages at once on every run, reads
   one build at a time, and with a module missing it takes the next match
   without saying so: a method promoted from a type of the repository, where
   an embedded type of the missing module has one of the same name before it.
2. **Name only**: the one method of that name in the repository. Rejected: a
   guess.
3. **Read the declared types from syntax under a closed list of rows**
   (chosen), with `go/types` as the oracle of the tests. Every form without a
   row claims nothing.

For interfaces: the only type with the methods is no fact. In cli/cli one
interface has a single such type in the repository, a stand-in for tests,
while production uses a type of another module. No claim here.

## Decision

- Rows GS-T1 to GS-T6 (the type of a value) and GS-C1 to GS-C4 (the call) of
  docs/lang/go-structure.md, "Calls". `docs/lang/go-calls-audit.md`, written
  from the Go specification before the code, lists what else a selector can
  mean, with a verdict and a probe per form.
- **Parse time** (`internal/lang/golang/callsyntax.go`): per file, the types
  and expressions a call starts from, each written once and naming its parts
  by number, with local names already replaced by their declarations
  (go/parser's scopes), and the file's package-level declarations. New fields
  `facts.GoFacts.Calls` and `facts.Call.Callee`, `GoModelsVersion` 35.
- **Link time** (`callresolve.go`): names, fields and results are followed
  through the packages row GS-I1 reads, with Go's depth rule for promoted
  members and the build rule of ADR 0068 Revision 1 for every declaration on
  the way.
- **A call in a function literal belongs to the declaration around it.** The
  edge says where the call is written, not when it runs.
- **Same module only.** A `require`d module that also lies in the repository
  may be built from another version; `replace` and `go.work` count only where
  the build starts. Those imports are external already (row GS-I4).
- **No source may end the run.** Every recursion over declarations is guarded:
  what depends on itself or lies 10,000 deep is not read.
- The label stays Best effort (`code_calls`).

## Consequences

- Methods in production code with a stored caller there: miniflux 171 to 633
  of 917, owncast 315 to 701 of 1,969, memos 397 to 832 of 3,885 (most of the
  rest are generated), mattermost 3,236 to 5,289 of 16,198. No stored call was
  removed. Compared with `go/types` in nine repositories and in Go's own
  source: no wrong claim.
- The payload adds 4 MB to the store of memos and 30 MB (1.5%) to that of
  mattermost, and 100 to 140 MB (4%) to mattermost's peak memory.
- Callers, impact, chains and Flow reach further from the same request. Their
  limits did not change and are reported when they bind.
- A comparison with an index of an earlier version shows the new calls as
  added.
- `TestGoCallsOracle` compares every claim of the fixtures with `go/types` for
  four ports, with and without a tag and test files;
  `TestGoCallsCorpusOracle` (opt-in) does it for a repository,
  `TestGoCallsRandom` for random programs with a fixed seed.

## Known gaps

- Calls through interfaces and type parameters, of functions kept in
  variables, method expressions, and into other modules (Revision 1 reads some).
- Locals from operators, `append`, `min`, `max` and from ranging over a
  function; members of types declared in a function.
- Two declarations of one name for different builds, seen from a file built
  with both, also when both have the same result type.
- A method with type parameters (Go 1.27): the tree-sitter grammar does not
  know the form. The method and the calls in it are lost, in some files the
  other declarations too.
- A stored call in a function literal says that the call is written there. The
  literal may be kept and never run.
- A second declaration for another build in a file the scanner leaves out is
  not seen.

## Revision 1 (2026-12-25): modules of one repository

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

A repository often holds several modules that call each other. Their calls had
no target: which copy of a module is built depends on where the build starts,
and the published version may differ from the folder.

Options: (1) read every module that has a folder in the repository; wrong where
the version is what is built (mattermost's server requires its own public
module at a version); (2) read a folder only where the committed files prove
that it is built (chosen); (3) run `go list`; it runs the go command on user
code's metadata and needs the module cache.

Decision: the relation row GR-P3 already reads for router constants, moved to
`internal/lang/golang/modulecopies.go` and shared. A call into another module
needs the relation `go.work` or `replace` in every program of the repository
that holds the calling file; a required version is not enough. New for both
rows: `GOWORK=off` and `-modfile` in the repository's build files, and a
longer required module path without a folder, refuse.
All call rows apply unchanged beyond the module; the payload does not change.
Import edges stay external.

`TestGoCallsModules` asks the go command which folder each program uses and
compares every call with `go/types` over those folders. `TestGoCallsRandom` has
its second package in a module of its own.

Known gaps: calls in a library no program of the repository holds; settings
outside the repository (`go env -w`, an ignored `go.work`); import edges and
route handlers of another module stay external.
