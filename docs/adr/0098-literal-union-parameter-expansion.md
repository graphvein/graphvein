# ADR 0098 - Literal-union parameter expansion for client URLs

**Status:** Proposed
**Date:** 2026-11-29

## Context

A TypeScript client often builds a URL from a parameter whose declared
type is a small union of string literals:

```ts
type Props = { type: 'movie' | 'tv'; id: number };
const url = `/api/v1/${type}/${id}`;
```

The bounded URL evaluator of [client extraction](../extract/clients.md)
reads `type` as a dynamic segment. The call then matches every route of
the shape `/api/v1/{x}/{id}`: when two routes have that shape the call is
ambiguous and stays unlinked, and when the dynamic piece meets a literal
route segment (`/api/v1/movie/{id}` and `/api/v1/tv/{id}` beside other
literal routes) it can be unmatched. The T050 recall census found 5
seerr application-code calls of this kind (3 ambiguous, 2 unmatched,
T050 section 5.7, T055 row 15). The routes they mean exist; the URL is
one of two to four strings, each of which names one route.

TypeScript types are erased at run time. A declared union is a statement
about the program only when the program type-checks and nothing escapes
the checker (`as` casts, `any`, JavaScript callers, spread props). The
type alone is therefore no proof; what the code passes at each call site
is evidence that can be read.

This ADR introduces a named assumption, as T050 open question 8 asks
("LU and SO introduce named assumptions; decide in their ADRs").

## Options considered

1. **Type alone.** Expand any parameter typed as a literal union. Rejected:
   an `as` cast, an `any` argument, a JavaScript caller or a build that
   does not type-check sends another value, and no such caller would be
   seen. A wrong link without evidence breaks VISION principle 6.
2. **Invocation evidence alone.** Expand from the literals every resolved
   invocation passes, whatever the declared type. Sound for a closed set
   of callers (row LU-3 below uses it for a `useCallback`-bound arrow,
   whose invocations are all in one component), but for an exported
   component or function the set of callers is only the resolved one, and
   a forwarded prop (`<Child type={type} />`) has no literal at the site.
3. **Type and invocation evidence together.** The declared union bounds
   the values; every resolved invocation (or JSX site) must pass a member
   literal, a value whose own type is LU-typed (a forwarded prop), or a
   ternary of these, with no cast, `any` or spread props. The residual
   doubt (unresolved callers, a program that does not type-check) is
   named in an assumption shown on every link. Chosen.
4. **A generic ambiguity rule** (link an ambiguous dynamic segment to all
   candidates as "may call"). Rejected: it links without evidence of which
   route, and the contract has no "may call" link kind (T055 row 24).

## Decision

Claim table (draft for Part A of the implementation task; the code table
and a `TestLUContract` test keep it 1:1):

| id | modelled form | facts claimed | refusal (to LU-D) / diagnostic |
|---|---|---|---|
| LU-1 | a required parameter or destructured prop whose declared type is a union of 2 to 4 string literals (an inline annotation, or a type alias or interface property declared in the same file), **and** every resolved invocation or JSX site passes member literals, LU-typed values or ternaries of these, with no `as`, `any` or spread props | one conditional alternative per member (at most 4), each evaluated by the existing URL evaluator with the member as a literal piece; the call links only when every alternative links; `assumes` LU-V1 | `string`; a non-literal member; an imported type (v1); more than 4 members; optional (`type?:`) or defaulted without a literal default; an unresolved invocation; an `as` cast or `any` at a caller; spread props at a JSX site |
| LU-2 | a `useState<{k: 'a' \| 'b'; ...}>` member read `s.k` where every setter call passes an object literal with a literal for `k` | as LU-1 | any other state shape; a setter with a non-literal `k`; a functional update `set(prev => ...)`; the setter passed out of the component |
| LU-3 | a `useCallback`-bound arrow whose every resolved invocation passes literals for the parameter | as LU-1, the members being the invocation literals (no declared type needed) | an unresolved invocation; a non-literal argument; the bound arrow passed as a value (prop, argument, return) |
| LU-D | anything else | as today: the parameter is a dynamic segment | - |

- **Assumption LU-V1**, text "the program type-checks and the resolved
  callers are all the callers: `<param>` is one of `<members>`". Shown
  wherever link assumptions are shown (caller reason, flow, architecture
  chain, change impact, MCP envelope), as the path assumptions are
  ([path assumptions](../extract/clients.md#path-assumptions-on-links)).
- **Confidence** is each alternative's existing tier (exact 0.9, suffix
  0.6 with the unresolved-base guards); LU adds no tier.
- **All or nothing.** When any member's alternative finds no route, or more
  than one, the call keeps today's result (no partial expansion): a member
  without a route says the union and the routes disagree, which the
  assumption cannot explain.
- **Facts.** `facts.ClientParameter` gains the literal members and an
  optional flag (parse time); the invocation and JSX attribute arguments
  needed for the evidence check are read at parse time as well. This is a
  stored-fact change: it sets the session's extractor version bump.
  Contract: an optional `assumes` id on existing attributes, contract v1.

## Consequences

- The 5 seerr calls of the census can link (T050 projects seerr
  application code from 93.4% to 96.2% with LU alone, section 7.4).
- Every such link says it rests on the type checker and the resolved
  callers; a reader can see which parameter was expanded.
- A component used from a file the index cannot resolve (a dynamic
  import, a re-export through a barrel the resolver does not follow)
  refuses the expansion: a possible miss, never a false link.

## Known gaps

- Imported union types (v1 refuses them; a later revision can resolve the
  alias through the module resolver).
- Enums, `as const` arrays (`(typeof A)[number]`) and template literal
  types are not read.
- A program that does not type-check is not detected; LU-V1 names it.
  Graphvein does not run `tsc` on the indexed repository.
- Callers in other repositories of a project are not seen (the project
  link pass keeps the member's own result).

## Oracle plan

Fixture `testdata/fixtures/client-literal-union` with calls for every row
and every refusal. Two oracles, both on fixtures only, never on corpus
code:

1. **TypeScript checker** (pinned `typescript`, for example 5.4.5, the
   version seerr pins; installed in scratch). A small compiler-API script
   reports, for every parameter LU-1 or LU-2 expanded, the checker's type
   at the parameter (`checker.getTypeAtLocation`) as a set of string
   literal types, and for every caller argument whether its type is
   assignable to one member. Graphvein's member set must equal the
   checker's, and every caller Graphvein accepted must be assignable. The
   fixture must type-check under `tsc --noEmit --strict`; a negative file
   (a caller passing a non-member) must fail it, which shows the
   assumption's content is what the checker enforces.
2. **Node run** of the fixture functions with `fetch` stubbed: for each
   member, the URL sent must equal that alternative's template with its
   parameters filled.

Any disagreement is a precision stop. On the corpora the unit re-measures
seerr, langflow and owncast; any link lost elsewhere needs a stated
reason.
