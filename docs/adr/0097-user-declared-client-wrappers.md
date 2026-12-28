# ADR 0097 - User-declared HTTP client wrappers in graphvein.yaml

**Status:** Accepted (delegated review, 2026-11-30)
**Date:** 2026-11-28

## Context

A project's own transport function (owncast's `fetchData(url, options)`,
an `apiFetch`) is often not provable as an HTTP client wrapper by syntax:
owncast's `fetchData` builds its `RequestInit` in a local object it then
writes (`requestOptions.body = ...`, `requestOptions.headers = ...`), so
the wrapper rule of [client extraction](../extract/clients.md) (the
method from a literal, a direct parameter or `options.method`) does not
hold, and none of its about 62 invocation sites becomes a `client_call`
(T055 rows 11 and 18). Users asked for a way to say "this function is
our HTTP client" (coverage priorities, question 6). The developer's defaults (T055 section 5, questions 2 and 3,
2026-11-26): acceptable in principle as an assumption-labelled link, the
URL and method must still evaluate at the invocation, no admission before
the parameter-write check (T082 PW) landed. PW is on main.

`graphvein.yaml` is a public interface (strict decoding, every key
documented, Settings shows it, ADR 0088). A declaration is the user's
statement, not a proof, so every fact it gives must say it rests on it.

## Options considered

1. **No declarations; widen the syntactic wrapper rule** (local `RequestInit`
   objects, destructured options). Each form needs its own proof; owncast's
   form writes the object it sends, which no bounded rule can follow without
   dataflow. Not chosen for this task (rows stay for later recall work).
2. **A declaration list `clients.wrappers` read at link time** that replaces
   only the syntactic wrapper proof: the invocation is resolved by the
   existing module resolver, the URL and method are evaluated at the call
   site by the existing bounded evaluator, PW still refuses a written
   parameter, and each resulting call and link carries a named assumption.
   Chosen.
3. **A declaration that also names a transport library** (fetch, axios)
   so library-specific base rules apply. The declaration cannot be checked
   against the body, so a wrong library would silently change bases; not
   chosen. The call's `library` is `declared`.

For an invalid entry:

- (a) a config error like every other key (the whole file does not load);
- (b) the entry is ignored with a diagnostic, the rest of the file loads.

(b) is chosen for entries (the task's rule "an invalid entry is a
diagnostic, never a guess"): one mistyped declaration must not stop an
index. The key's own shape stays strict: `clients.wrappers` that is not a
list is a config error as before.

For the freshness record (ADR 0088's index inputs):

- record `clients.wrappers` always: every existing index would read as
  "not known" (the record lacks the key) until re-indexed, and every run's
  stored inputs would change;
- record it only when the list is not empty, and read a record without the
  key as "no declarations": chosen. That is a proof, not a guess: a version
  that did not know the key refused a file that set it, so a run that
  recorded inputs without the key had no declaration. Stores of
  repositories without declarations stay byte-identical.

## Decision

`clients.wrappers` is a list; each entry has exactly the keys

```yaml
clients:
  wrappers:
    - module: web/utils/apis.ts   # repository-relative file
      function: fetchData         # the name the module exports it under
      url: 0                      # the argument index of the URL ...
      # url: {argument: 0, property: url}   ... or an options property
      method: {argument: 1, property: method, default: GET}
      # method: POST | unknown | {argument: 0, default: GET}
```

- **Identity.** The module path and exported name resolve through the
  TypeScript module resolver's `Export` (re-exports of the module
  followed) to one repository callable with recorded parameters. Anything
  else (no such file in the index, no such export, a type-only or external
  export, a non-callable value) is the warning diagnostic
  `client_wrapper_not_found`; the declaration is unused.
- **Parameters.** The parameter at the URL index, and at the method's
  argument index when the method reads one, must be a named parameter
  that PW does not mark written (`ClientParameter.Written`); otherwise the
  warning `client_wrapper_refused`, and the declaration is unused. An index
  past the function's parameters is refused the same way.
- **Proof wins.** A function the source already proves a wrapper keeps its
  proven, assumption-free links; the declaration is unused (info
  `client_wrapper_proven`).
- **Invocations.** A call whose stored `calls` edge targets the declared
  function (imports, aliases, re-exports and namespace members through the
  existing resolver; a same-file plain call must see the function's own
  binding, row LF-3) is a `client_call` with `library: declared`,
  `wrapper` the function identity, `declared_wrapper` `{module, function}`
  and `user_declared_wrapper` in `assumes`. Its URL is the call's argument
  (or the options property) evaluated by the existing bounded evaluator:
  unknown stays dynamic. Its method follows the declaration's rule, with
  Fetch's method normalisation (row CP-2). Matching is unchanged
  (confidence tiers, unknown-prefix tier, `clients.base_paths`,
  generated-output rule, test scope).
- **Assumption.** Id `user_declared_wrapper`, text naming the declaration
  ("graphvein.yaml declares fetchData (web/utils/apis.ts) an HTTP client
  wrapper (clients.wrappers): the source does not prove it sends this
  request"). Every link from such a call carries it: caller reasons
  (`wrapper_assumed`), the link assumptions of flows, architecture chains
  and change impact, MCP results (`wrapper_assumptions`, the text in the
  envelope assumptions), and a project link's assumption text.
- **No chaining.** A declared invocation is never the request of another
  wrapper; the declared function's own request sites keep their node and
  status. A function forwarding to a declared wrapper needs its own
  declaration.
- **Settings and freshness.** `GET /api/v0/config` lists the declarations
  read-only (`client_wrappers`, each with its line and, for an invalid
  entry, the reason); the YAML view edits them. `clients.wrappers` is an
  index input recorded only when not empty.
- **Versions.** Link-time and config-driven only: no cached syntax or
  stored fact changes without a declaration, so `extractors-65` stays; the
  new attribute and assumption id are optional additions, so contract v1
  stays.

The claim table is [User-declared wrappers](../extract/clients.md#user-declared-wrappers-t088)
(rows UD-*), kept 1:1 with the code table by `TestUDContract`.

## Consequences

- owncast's `fetchData` sites become client calls, each labelled; those
  whose URL starts with `NEXT_PUBLIC_API_HOST` followed by no slash stay
  dynamic (the `NEXT_PUBLIC_*` base is out of scope, T055 question 4).
- A wrong declaration gives wrong calls, but each one says it rests on the
  declaration, and the declaration is one line in Settings to remove.
- Without declarations nothing changes (stores byte-identical).

## Known gaps

- No `base` key: a wrapper that prepends its own prefix cannot be declared
  faithfully (its paths would lack the prefix); `clients.base_paths`
  applies only to unresolved bases. Closed by
  [ADR 0136](0136-declared-helpers-prefix-property-attribute.md) (`prefix`).
- No library: axios `baseURL` or Angular interceptor rules never apply to a
  declared call.
- An options argument that is not an object literal at the call site
  (a const, a spread, a call) makes the method dynamic; the URL property
  form reads object literals only.
- Python, Go and Rust client wrappers are not declarable (no client calls
  are extracted there).
- A declaration is checked against the function's parameters, never its
  body: a declared function that sends nothing, or sends to another URL,
  gives calls the source does not support; the assumption says so.

## Revision note (T093, accepted 2026-11-30)

**Status:** Accepted (delegated review, 2026-11-30) (revision note only; the ADR's own status is unchanged).

A declared method argument (rows UD-M3 and UD-M4) is evaluated as the
fetch method evaluator reads a method (row CP-1, ADR 0029): an exported
or escaping object binding read there (`request(CFG.m, ...)` with
`export const CFG`) gives an unknown method instead of its initializer's
value, which an importing module may have replaced. The pattern-name
(CP-7) and importer-write (CP-8) rules apply to declared calls too.
Fixture `testdata/fixtures/user-wrappers` (`web/t093.ts`).
