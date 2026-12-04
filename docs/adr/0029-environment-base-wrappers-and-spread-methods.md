# ADR 0029 - Environment-base wrappers and spread methods

**Status:** Accepted (developer review, 2026-10-24)
**Date:** 2026-10-24

## Context

ADR 0018 permits a narrow environment-shaped leading URL base in direct calls,
but its wrapper recognizer requires every prefix piece to be literal. Fetch's
old method reader also ignores object spreads, incorrectly treating an unknown
spread without an own method as GET. Admitting these wrappers requires proving
the method separately at every invocation.

## Options considered

- Admit the URL shape while retaining GET for unknown spreads: risks false links.
- Reject every spread: loses methods from literal invocation options and proven
  const objects, including defaults.
- Retain ordered init syntax and compose methods at link time: chosen.

## Decision

Amend ADR 0018's fetch wrapper prefix rule to permit one leading environment base
under its existing direct-call proof, followed by literal/const pieces and the
URL parameter last. Transparent assertions do not affect proof. Freeze that base
as link-pass syntax before crossing files; preserve its request-site source
spelling. Existing URL normalization, slash boundary, configuration, matching
tiers and confidences remain unchanged. For new environment wrapper chains,
follow whole URL parameters between wrappers. A resource helper interpolating
an ID into its argument stays an ordinary request intent rather than hiding its
edge behind another wrapper. Existing literal-prefix wrapper behavior is kept.

Evaluate fetch object entries in source order. A later own method or proven
spread method replaces the previous value. Proven absence, null and undefined
spreads preserve it. Unknown spreads make it unknown until a later own method
overrides it. An absent or undefined method means GET. Preserve the existing
dynamic-method attributes and omit route edges when the method is unknown.
Axios configuration handling is unchanged.

An options-parameter spread binds a literal invocation object recursively.
Missing or unshadowed undefined arguments bind undefined when there is no
declared default. A default proven to be an object, null or undefined binds that
value; an unproven declared default stays unknown and cannot imply GET. Other
supplied options stay unknown, including a const identifier
at the invocation boundary. Preserve this distinction while forwarding through
the existing three-wrapper limit and repeated-group/cycle guards. Existing
options.method forwarding reads spread-aware own properties too. Constants in
the wrapper body are frozen in their defining lexical context. Defaults are
evaluated in the scope enclosing the function, before body or inner-block
declarations exist, with parameter references unknown (including earlier
parameters). Existing cached URL scopes express this distinction; no new cache
field is needed and extractors-19 is retained. Invocation object values are
evaluated in the caller's context.

Ordered cached entries in spread-containing objects retain each property's value,
including duplicate keys. Objects without spreads reuse their existing map of
last own properties rather than duplicating values in the cache. Wrapper
parameter defaults use the richer client syntax, and
parameter shadowing of undefined is retained. Invalidate aggregate caches with
extractors-19. Contract v1, source identity rules, dependencies, storage schema
and store interfaces are unchanged. A corrected dynamic method changes the
method component of that client's identity under the existing identity rule.

The empty environment base_expression came from evaluating an identifier through
its compacted initializer, which intentionally lacked source text. Keep the
identifier expression at the request site instead. Direct environment members
and fallbacks retain their own spelling; wrappers retain the spelling at their
fetch site. All-null paths continue omitting base_expression, and configured
bases continue clearing it: neither has an unresolved, usable leading base to
describe.
Whole-URL const aliases retain an empty base_expression when no separate base
expression is written at the request site. Their compacted initializers still
provide path evaluation; the complete URL alias is not mislabeled as a base.

## Consequences

Unknown options cannot create speculative GET links. Source-ordered duplicates
and spreads survive cache replay. Imported defaults relink unchanged callers.
The synthetic fixture and the public census record the behavior and existing
golden changes; private per-site evidence remains outside the repository.

## Known gaps

Direct nonliteral fetch init objects retain the existing dynamic boundary.
The existing bounded object/helper evaluator, module table mutation rules and
HTTP method normalization limits remain. General URL helpers, string member
calls, resource attributes/CSS and axios spread semantics are outside this change.

## Review notes (developer, 2026-10-24)

- Accepted. Private corpus gate: 44 request intents, 43 linked exact at 0.9,
  1 dynamic (URL helper), 0 wrong links; wrapper invocation methods
  GET/POST/PATCH/DELETE 15/15/4/7; 44 distinct routes linked. The PLAN
  criterion holds for fetch request intents; routes reached only through
  element attributes (img/video src, poster) and the dynamic URL helper
  remain backlog items.
- No existing calls_route edge changed in any corpus or the self-index; all
  41 fixed Langflow sample outcomes are unchanged. Precision corrections
  from GET to unknown: one React inner fetch, nine Orval fixture inner
  fetches and one private inner fetch; none had edges. Their identities
  change in the method component under the existing identity rule.
- Revision 1: spread-referenced option defaults that were not proven were
  bound as empty and produced a speculative GET link; they are now unknown.
  Defaults are evaluated in the scope enclosing the function, so body
  declarations never bind them (the baseline produced a linked GET for a
  body-shadowed default). Primitive defaults are conservatively unknown.
- Gaps: a const options identifier at an invocation stays dynamic while the
  same const spread into a literal resolves; new environment wrapper chains
  keep URL-composing resource helpers as request intents while literal-prefix
  chains still treat them as wrappers; 373 Langflow whole-URL alias sites
  keep an empty base_expression (omission would be cleaner); identity
  compaction drops whitespace between identifier tokens
  (`(process.env.APIasstring)`), inherited from ADR 0018 and affecting
  identities, to fix before M4 persists dispositions.
- Timing against main, three interleaved pairs (medians): fresh index -0.65%,
  warm index -3.07%, ingest within +0.12%. Revision 1 is link-time only and
  changed no cached syntax.

## Revision note (T081, accepted 2026-11-30)

**Status:** Accepted (delegated review, 2026-11-30) (revision note only; the ADR's own status is unchanged).

Proven spread sources and other object values the fetch method evaluator
reads (a spread `{...O}`, `options.method`, a member read in a method
value, options frozen at a wrapper invocation or bound from a default) are
read only when the binding is not exported and every reference to it in
its whole lexical scope is a direct fetch init argument, a spread source in
an object literal or an unwritten, uncalled member read (row CP-1 of
`docs/extract/clients.md`, cached flag `URLBinding.Escaped`,
extractors-65). Before, only module-level member writes disqualified a
source: a local or aliased object written after its declaration, a
`this` write through a function-valued property and an importer's write of
an exported object were read as their initializer (linked GET or the
initializer's method against a different runtime method).

## Revision note (T085, accepted 2026-11-30)

**Status:** Accepted (delegated review, 2026-11-30) (revision note only; the ADR's own status is unchanged).

A direct fetch whose init argument is a plain identifier now reads its
method from the identifier's object-literal initializer when the binding
is a non-exported, unescaped single-declarator `const` of the call's file
(top level, row FI-1) or of an enclosing function or block declared before
the call (row FI-2), under the same reference guard as spread sources
(row FI-3, the cached `URLBinding.Escaped` flag of row CP-1);
`docs/extract/clients.md`, "Fetch init identifier (T085 FI)",
extractors-65. The initializer is read as an inline init is (own entries
and proven spreads, source order). Following the Fetch standard, a
`__proto__` key, a method, accessor or computed key, a function-, arrow-
or class-valued property, a top-level call before the declaration, and a
GET or HEAD method with a body that may be present and non-null (the
`Request` constructor throws) keep the method dynamic. Wrappers keep this
ADR's object-literal options rule (row FI-4): their method is evaluated at
the invocation, in the caller's scope, where an identifier would capture
the caller's binding. Before, every direct nonliteral init was dynamic.

## Revision note (T093, accepted 2026-11-30)

**Status:** Accepted (delegated review, 2026-11-30) (revision note only; the ADR's own status is unchanged).

The init identifier rows (FI-1, FI-2) and the spread and member reads of
row CP-1 see the names parameter, for-head and catch patterns declare
(row CP-7 of `docs/extract/clients.md`): a destructured parameter `{ O }`
shadows an outer `const O`, so the method stays dynamic. User-declared
wrapper methods (ADR 0097, rows UD-M3 and UD-M4) are now evaluated with
this ADR's reference guard: an exported or escaping object read there
gives an unknown method. extractors-65, precision corrections.

## Revision note (T094, accepted 2026-11-30)

**Status:** Accepted (delegated review, 2026-11-30) (revision note only; the ADR's own status is unchanged).

The spread sources, member reads and init identifiers this ADR reads under
row CP-1's reference guard also see the T094 rows of
`docs/extract/clients.md`: an alias of a member (`const a = O.inner;
a.method = ...`) or a written spread copy makes the object at that path
unknown (row CP-9), so `{...O.inner}` and `O.inner.method` are dynamic,
while `O.method` stays read; a file with `with`, `eval`, the `Function`
constructor or a timer given a possible code string reads no binding
(row CP-10); and an importer's calls, aliases and member calls of an
imported object are member writes or alias paths of it (row CP-8). The
runtime base check of row UP-40 decides as before T094. extractors-65,
precision corrections.

## Revision note (T096, accepted 2026-11-30)

**Status:** Accepted (delegated review, 2026-11-30) (revision note only; the ADR's own status is unchanged).

The fetch method this ADR reads from an init (inline at a direct fetch,
an init identifier's initializer, or a wrapper's init with an
invocation's options frozen into it) is now refused when the `Request`
constructor would throw for that init or the request would never reach
the server (rows FI-5 to FI-14 of `docs/extract/clients.md`, "Fetch init
members (T096 FIP)"): a GET or HEAD method with a body not proven `null`
or `undefined` (before, only init identifiers), and the members `window`,
`mode`, `credentials`, `redirect`, `referrerPolicy`, `priority`, `cache`,
`referrer`, `duplex`, a body not proven no stream and `headers` unless
proven harmless, and a `signal` proven to be no `AbortSignal`, `null` or
`undefined` (Revision 2). A wrapper's recognition does not read these rows.
extractors-65, a precision correction that may remove client links.
