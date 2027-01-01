# ADR 0148 - Callers outside functions, `new X()` and functions handed over

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-30

## Context

"Who calls this?" is asked by a person, by an agent and, from the next
release on, by the report on a pull request. The answer rested on `calls`
edges that had gaps nobody was told about:

- TypeScript and JavaScript kept a call only inside a function with a record.
  A handler written in place of `router.get("/x", ...)`, the body of
  `export const make = Effect.gen(...)`, a class field, a test: their calls
  were dropped and not counted. In seerr 2,748 of 6,460 direct calls went that
  way.
- `new X()` was no call, and not counted as unread either.
- A Go function that is only handed over (`m.Post("/x", handler)`,
  `&cli.Command{Action: run}`) had no link at all.
- A remote procedure could not be found by the path its clients use, and its
  callers were not followed in the terminal and over MCP.

## Options considered

**The source of a call outside every function.**
1. A new record per function without a name. Exact, but it adds tens of
   thousands of records that no one can name, and changes identities whenever
   such a function moves. Rejected.
2. Always the file. Simple, but "the file `routes/user.ts` calls it" hides
   which of its thirty routes does.
3. The innermost record that exists: the registration that the function is
   written in, else the exported constant, else the class, else the file
   (selected). Python does this for modules and classes, and remote procedures
   written in place for their handlers (ADR 0104).

**A function written in place inside a named function**
(`export function register(app) { app.get("/x", () => helper()) }`). The edge
from `register` was published and stays. The route gets one of its own: it is
the record that runs the code.

**The target of `new X()`.**
1. The constructor when the class has one, else the class. A question about the
   callers of the class then finds nothing as soon as someone adds a
   constructor.
2. The class, always (selected). Python's `X()` does the same. A question about
   the constructor is answered with the callers of its class.

**What a walk follows from a class.** Two readings of "`new X()` calls the
class" gave wrong answers. In seerr `removeMovie = async () => { await
this.getMovieByTmdbId(...) }` is a call of the class `RadarrAPI`, so every
route that creates a `RadarrAPI` seemed to reach `getMovieByTmdbId`.
1. Give a function in a field a record of its own. Exact, and it changes
   identities and adds records; left for later.
2. Follow the calls of the class with less confidence. They are facts; what is
   wrong is the step from creating to calling.
3. From a class that a call reached, follow only its constructor (selected). A
   field that does call at creation is left out and named, and the tables of
   the route are said to be incomplete.

**A chain of registrations** (`program.command("a").action(...).command("b")`).
The span of the later record holds the earlier function. Only the argument list
of the call that registers decides, and for a CLI command its own `.action`. The chain of a remote
procedure builds one procedure, so all of it counts.

**A function handed over.** A `calls` edge would claim a call that nobody
read. `passes_function` exists for this in TypeScript (ADR 0079); Go gets the
same edge. `callers` lists such places apart from the callers, because what
takes a function may never call it.

**Entries of packages that a checkout does not hold** (`dist/index.js`), and
`x.js` required where only `x.ts` exists. The package says which file is the
source, or the compiler's configuration says that it writes beside it. Nothing
proves which build ran, so these links are inferred. Fifty of each form were
judged, all correct. What counts as evidence are the different things behind
them: 6 packages for `source` entries (confidence 0.6), 1 configuration for
`.js` that requires `.ts` (0.3). A script that loads TypeScript directly (`tsx`) is no
reason of its own: the two give the same file.

## Decision

- The rows of [docs/lang/callers.md](../lang/callers.md): CW-1 to CW-6 (the
  source of a call), NX-1 to NX-4 (`new X()`), WK-1 and WK-2 (what a walk
  follows), HV-1 and HV-2 (Go functions
  handed over). Everything else goes to CW-U, NX-U and HV-U.
- What a function written in place calls is given to its registration after
  every linker has run (`typescript.InPlaceCallers`), so one rule serves every
  transport. The linkers before it see the edges as they are written.
- One function, `traverse.FromCreated`, holds rows WK-1 and WK-2 for callers,
  impact, change impact, the chain, the flow, the tables, the outside systems
  and the shared code of a route, and what stands in front of a call. A test
  fails when a new file reads `calls` edges without it.
- The page "What is not read" counts a call as not linked when a function,
  method or class of its language has its name, or when it has no name. The
  others and those in tests stand apart.
- Calls in code that no row reads are counted (`calls_not_read` on the file
  node). The answers about callers name that count, the unresolved calls of the
  same name, and the places that hand the function over (`handed_over`).
- `callers` and `impact` find a remote procedure by its path unless something
  has exactly that name, and follow the calls of every transport, in the terminal, over
  MCP and at project scope.
- Three rules of the binding model change: `this.m()` in a class field is
  resolved (TSX-28); a write under a computed key no longer blocks a `#private`
  method (TSX-26), because ECMAScript gives no way to replace one; and a Go
  value made by `sync.OnceValue` has the type its function returns (GS-T7).
- A package that names its source, and a `require` of a TypeScript file, are
  rows WS-5 and WS-6; an import with a bundler query is row TS-I8.

## Consequences

- Two answers of v0.4.4 change on purpose: a file that only calls a changed
  function no longer leads to the files that import it (Python and TypeScript),
  and what creates a Python class is no caller of what the body of the class
  calls.
- More edges and a slightly larger store. The numbers are in the task record
  (internal).
- Views that follow calls reach further: the chain goes from a route written in
  place into the functions it calls, and through a class to its constructor
  (row CH18), the flow of such a route shows its callees, and "shares code
  with" covers it.
- A class that the code creates is a step of a chain. Its other methods are
  not: only the constructor runs. The tables a route can write follow the same
  rule for TypeScript and JavaScript.
- Client calls through a request function are also found outside functions,
  because their rows start from `calls` edges: a wrapper called in a constant
  or a test, and a helper declared in `graphvein.yaml` in its older form (ADR
  0136 left such calls out because they had no edge).
- The number of unresolved calls grows (`unresolved_calls_unknown`), because calls that were dropped in
  silence are now counted.
- Contract v1 is unchanged: every source and target is a node kind it has, and
  the two attributes are optional.

## Known gaps

- Calls in a Rust `const` or `static` are counted, not linked.
- Java, C# and Dart have no calls.
- A Go function that is assigned to a field or returned is not listed.
- A constructor that a class inherits is not followed. For TypeScript and
  JavaScript the answers say so; Python says nothing.
- A handler written in place of a route inside a Go function belongs to that
  function only.
