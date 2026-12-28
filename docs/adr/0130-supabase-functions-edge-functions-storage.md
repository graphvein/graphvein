# ADR 0130 - Supabase functions, edge functions and storage

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

ADR 0077 links the table calls of a Supabase JavaScript client
(`from('t').select()`). The same client calls SQL functions (`rpc`), edge functions
(`functions.invoke`) and storage buckets (`storage.from`). Those calls gave
nothing but a note that some tables may be used, so a change to a function of the
migrations, an edge function or a bucket reached no code.

Five public projects were counted (chatbot-ui, supabase-stripe, atomic-crm,
mvp-boilerplate and wacrm; the last chosen by stars and licence before any output
was seen): 27 `rpc` calls, 7 `functions.invoke` calls and 26 storage calls, nearly
all with a literal or constant name.

Two of the projects build the client on first use and keep it in a module `let`.
ADR 0077 refuses a `let`, so in both almost every table call was unread. Edge
functions import the client as Deno does (`jsr:`, `npm:`, a URL or an import map).

## Options considered

**What a call reaches.**
1. Reuse the kinds `function` and `route`. An SQL function is no code symbol, and
   an edge function as a route would appear among the application's own endpoints.
2. New kinds `db_function`, `edge_function` and `storage_bucket` with edges of
   their own (chosen). Kinds are extensible identifiers in contract v1, so the
   contract version stays.

**Which definition a call runs.** PostgREST picks among functions of one name by
the argument names.
1. Claim only a name with one definition.
2. Also select an overload as PostgREST's `findProc` does, where the argument
   object is written out (chosen). An argument whose value may be undefined is left
   out of the request, so it is counted both ways and a tie stays open.

**The state of a function.** The schema pass already keeps routine definitions to
decide whether later statements may fail.
1. Extend that record. Its rules decide table facts, and a change to them would
   change tables.
2. A separate list for the end state (chosen), with a reason for every function it
   may miss.

**Code of a migration that cannot be read.** It may drop a function that stood
before it.
1. Refuse every function before such code. All 9 `rpc` links of wacrm stand before
   some, and all are right.
2. Refuse unless the words and constants of the code, and the form of every
   `EXECUTE`, show that it changes no function (chosen; SB-F1 has the exact rule).
   `TestSupabaseFunctionsPostgres` runs every form of the rule on PostgreSQL and
   compares the functions and buckets that are left.

**A project elsewhere in the repository.**
1. Take the repository's only project for any package. An example's functions would
   then answer for the application.
2. Leave the call open and name the project's directory (chosen).

**A kept client.**
1. Leave a `let` unproven.
2. Prove it when every write of the name in the file assigns a proven client
   (chosen). Only the module can write its own `let`, so the file shows them all.

**A client that is handed on.** Many projects create the client in one function
and use it in another. In seven public projects 85 of 266 calls used a client that
was a parameter (34), a class field (19), an entry of an object handed over (11), a
hook's result (10) or another form.
1. Take a parameter of the type `SupabaseClient` as a client. Other classes with the
   same methods exist (357 calls in two of the projects), and a type says nothing of
   the Supabase project.
2. Follow the client to its creation through every caller (chosen), as ADR 0128 does
   for paths, with the same bound of four functions. A use of the function that is
   no call means that not every caller is known, and then nothing is linked.

**Several creations for one parameter.** A page and a background job often hand
different clients to one function.
1. Compare only the default schema.
2. Compare the schema, the address and the key by the text or environment variable
   they come from. Every function that serves both the user's client and the service
   client then stays open.
3. Compare the schema and the address (chosen). The address names the project. The
   key decides what the caller may do there, not which function, table or bucket is
   meant, and SB-V7 already states that the caller is allowed.

**Where the callers are read.** Counting the uses of a name needs the syntax tree.
1. Keep every use of every function in the parse facts.
2. Read the trees again at link time, for the files that name such a function
   (chosen): only repositories with a call on a client that is not proven pay for it.

## Decision

The rows are in `docs/contract/claims/supabase-calls.md`; the records and reasons
in `docs/extract/supabase.md`.

- `internal/extract/schema` keeps the functions and buckets a Supabase migration
  set holds at its end (SB-F1, SB-S1). A function's identity is the statement that
  created it, as a table's; `definition` names the current body.
- `internal/extract/supabase` finds the projects, the edge functions the Supabase
  CLI deploys and the buckets of `config.toml` (SB-E1, SB-S1), and what an edge
  function's entry file runs (SB-E5).
- `internal/extract/tableaccess` links the calls (SB-R, SB-E, SB-S). Open calls are
  kept on the caller with a reason and candidates; a call that names a function,
  edge function or bucket on a client that is not proven has that record as a
  candidate, never as a link.
- What the migrations, `config.toml` or the written arguments refute gives no link:
  a disabled edge function, a function that may have been dropped or rolled back,
  arguments that do not fit the only definition.
- The TypeScript facts gain the module `let` names that are only given the results
  of calls (`RouteFacts.LazyLets`).
- `supabase_clients.go` and `supabase_callers.go` follow a client that is handed on
  (rows SB-K4 to SB-K8). A link through such a client has the confidence of its
  kind. Where a published package exports the function, code outside the repository
  may call it too: the link then rests on SB-V10 and has confidence 0.3.
- A link is inferred with the confidence of its weakest assumption: 0.3 until it was
  confirmed for five different functions, edge functions or buckets on real code, then by the bands of the
  other families (SB-V7 19 functions, SB-V8 14 edge functions, SB-V9 7 buckets: 0.6).
  It rests on SB-V1 and on one of three new assumptions: the API serves the schema
  (SB-V7), the deployed edge function is this one (SB-V8), the bucket exists
  (SB-V9).
- The links are shown where tables are: the call chain (CH16), the Flow tab, the
  architecture (CE11 for edge functions, counts on the database card), change
  impact (C24, I22 to I25), `callers` and `impact`, the searches, the MCP tools, and
  the Schema section as further groups. `GET /api/v0/schema/objects` serves them.

## Consequences

- A change to an SQL function, an edge function or a bucket reaches the code that
  uses it, and an edge function leads on to the tables it uses.
- Clients that are kept in a `let` and clients of edge functions are proven for
  table calls too: atomic-crm goes from 5 to 24 table links, mvp-boilerplate from 1
  to 14 and wacrm from 9 to 215. No link is lost.
- Clients that are handed on are followed too: wacrm goes from 257 to 434 linked calls
  and has all 12 of its open `rpc` calls linked. No link is lost.
- Every change summary has one more group, `supabase`.

## Known gaps

- Arguments of `rpc` that are a variable, a spread or a computed name are not checked
  against the only definition of a name; the link stays.
- A client is not followed through a method's parameter, a callback, a React context,
  `useRef`, a `Proxy`, a class with a superclass or subclass, a constant object of a
  module, or a function that is loaded while the program runs; the function, table or
  bucket such a call names lists it as a possible use where it can.
- A module loaded with a specifier that is no text (`import(name)`) is not taken
  into account as a possible caller, nor is a member that code outside the class
  writes with a computed name.
- A bucket name with a default from the environment stays open.
- Code that builds a column list or another part of a statement from a text (`(%s)`)
  leaves every function before it open.
- SQL that a job of the database runs later (`cron.schedule`) is not read as a
  statement of the migration.
- Functions known only from generated types are not linked, and the tables a
  function's body uses are not read.
- Table calls use the migrations of their own package; the calls of this ADR also
  find a project above the package. A project in a sibling package (a shared
  `packages/db`) is not used.
- An edge function in a repository without migrations is in the graph and in the
  chain, but the Schema section, which needs a schema, does not open for it.
- What a policy permits is not read (ADR 0077).
