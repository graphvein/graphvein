# ADR 0108 - Help Graphvein read more: questions, presets and declarations

**Status:** Proposed

## Context

"What Graphvein couldn't read" (ADR 0089) lists what the index does not
know, but the user can answer some of it in one sentence: the prefix a
router mounted from configuration adds, the base an environment variable
holds, whether a function forwards its argument to `fetch`, whether a
folder is build output. Explorer path values (ADR 0081) answer the first
for the Explorer only, and `clients.wrappers` (ADR 0097) answers the third
by hand in the YAML view. The developer decided (2026-12-13, from the T118
task record (internal), which measured the gain per kind on nine
repositories) a first version: one ranked list of questions at the top of
the page (variant A of the mockups), inline answer, preview and confirm,
answers chosen from presets the index found wherever it gives a finite
set, and the records an answer changes labelled "declared by you"
everywhere. The kinds are route prefix, client wrapper, environment base
with the environments section, unplaced outbound call and leave out
folder.

## Options considered

**Where the questions come from.**

- A. Parse source at request time. Rejected: a second reader beside the
  extractors, and slow.
- B. Read the stored index only: nodes, edges, diagnostics, the generated
  document's unresolved mounts, and the run's settings. Chosen. The two
  files read at request time are committed `.env` files and the stored
  span of a wrapper candidate (its parameter list), and only when the
  checkout content's hash is the stored one, so what is shown is what was
  indexed. No index pass changes, so indexing time and memory do not
  change.

**How answers are written.**

- A. A new writer per kind. Rejected: one writer per file is the
  guarded-edit rule (ADR 0088).
- B. The preview endpoint computes the edited text; the confirm posts it
  to `POST /api/v0/config` (and the new `POST /api/v0/ignore` for
  `.graphveinignore`, with the same guards and lock). Chosen.

**What a declaration changes.**

- A. Request-time only, as explorer path values. Rejected for prefixes and
  bases: links are made at index time, and a prefix that only the
  Explorer sees changes no link.
- B. Index inputs read at link time (no cached syntax changes): a declared
  prefix adds full `paths` entries to the routes below the hop after every
  route linker and before any HTTP consumer; a declared environment base
  gives matching calls a configured base before the matcher runs. Chosen.
  Both carry an assumption id on every record and link (inferred tier,
  confidence at most the code tier: an exact link 0.9, never a fact).

**Previews.** Link-side kinds rerun the link pass's matcher
(`clients.NewStoredRouteMatcher`) twice over the stored calls, with the
stored routes and with the declaration added in memory, and list each
changed call; this is exact for the repository's own links.
Extraction-side kinds (wrappers, leave out) are estimated from stored
records and say "exact after the next index run".

**Secrets.** The secret classifier of the outbound HTTP design
(SEC-0..SEC-7, section "Secret classifier" of
`docs/contract/claims/outbound-http.md`) is the one rule set; it lives in
`internal/secretclass`, and the outbound identity work calls the same
package (`outbound.Redact` delegates to it). A withheld value never
leaves the server; a kept URL value is shown masked.

## Decision

- A closed kind table (`internal/helpkind`): `route_prefix`
  (`routes.prefixes`), `client_wrapper` (`clients.wrappers`), `env_base`
  (`clients.env_bases`), `unplaced_outbound` (`clients.external_bases`, `clients.example_bases`, `clients.request_helpers`)
  and `ignore_folder` (`.graphveinignore`).
- `GET /api/v0/questions` (in process too), `POST
  /api/v0/questions/preview`, `POST /api/v0/ignore`; the MCP server gains
  the read-only tool `unknowns` (row MC-45).
- New `graphvein.yaml` keys, decoded strictly and recorded as index inputs
  only when set (as `clients.wrappers`): `routes.prefixes` (`{hop, value,
  registration}`), `clients.env_bases` (`{expression, environments,
  use}`), `clients.external_bases` (a list of base keys).
- Assumption ids: `user_declared_route_prefix` (and
  `user_declared_route_prefix_shadowing` for a Go hop whose sibling checks
  need the prefix), `user_declared_env_base`; labels "declared by you"
  (index inputs) beside "set by you" (explorer path values), never merged.
- Links use one environment per repository: `use`, `production` unless
  chosen. An origin value is shown and offered to try-it whole; links
  use the path part it implies (`/` when it has none), so the panel's
  example origin never yields a declaration that links nothing.
- The panel is collapsible (open on first visit when there are questions;
  the choice is stored per browser in `graphvein.help-panel.v1`); collapsed
  it is one line with the question count and the gain per unit.
- Every answer is revertible (developer direction 2026-12-13): an
  answered question stays listed with its answer and offers "change
  answer" and "remove declaration", previewed like an answer
  (`action: remove`) and written through the same guarded edit; removing
  restores the question. Every "declared by you" marker of a record or link
  links to its question. A dedicated declarations section comes later.
- The unplaced outbound kind reads the outbound passes' stored status
  `unplaced` and reasons: `placeholder_host` (project service / external
  / example), `request_passed_to_helper` and `url_from_parameter` (yes /
  no about the helper or the function), `local_port_not_unique` (the
  candidate services as presets), writing `clients.external_bases`,
  `clients.example_bases` or `clients.request_helpers`. The Go and Python
  outbound passes read them (release fix of 2026-12-14): rows SI-D and
  SI-D2 of the outbound claim contract, and the declared helpers'
  requests read where they are built or at their call sites.
- Ranking: stale declarations, then reads-more questions by gain (the
  exact kinds by the preview of their first preset), then left-out ones,
  then answered ones (claim row HR-5).

## Consequences

- A declaration is a statement, never a proof: the index shows what it
  makes as inferred with the assumption named, and a stale one (hop moved,
  registration changed) applies to nothing and is listed first.
- Re-linking needs no extractor version bump: the keys never enter
  extraction, and the next index run reuses every cached file fact.
- The claim contract `help-read-more.md` (HR-1..HR-35, HR-D) is kept 1:1
  with `helpRows` by a test.

## Known gaps

- A declared Python helper is followed only at call sites that name a
  module-level function through the resolver; its methods and nested
  functions are not followed.
- Project mode: the panel shows on a single repository only; the API
  answers per member with `repository=`. A project member is declared with
  a `consumes` entry of the project manifest, which the panel does not
  write.
- Compose and Kubernetes service presets for bases, and condition,
  framework alias, schema location, dispatch and test scope kinds, are
  later kinds.
- The wrapper's parameters are read from its stored span with a small
  list reader (names only); a destructured or unusual list offers no
  parameter preset.
- Copy as text does not include the questions yet.
