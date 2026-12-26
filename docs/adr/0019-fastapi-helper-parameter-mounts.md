# ADR 0019 - FastAPI helper parameter mounts and slash preservation

**Status:** Accepted (developer review, 2026-10-11)
**Date:** 2026-10-11

## Context

T011f's source inventory finds an undecorated deployment include helper and two
test-app helpers in Langflow. Receiver or included-router parameters prevent
composition despite explicit resolved call sites. Normalization also hides
distinct FastAPI empty-pattern and slash-pattern registrations.

## Options considered

- Infer routers from parameter names or annotations: lacks object evidence.
- Execute Python or arbitrary helper evaluation: executes repository code and
  exceeds offline deterministic extraction.
- Bind one level of explicit uniquely resolved calls using cached syntax:
  chosen; keeps object evidence and bounded scope.

## Decision

Cache eligible module-function signatures and trimmed static call arguments in
Python facts. Bind explicit positional and keyword arguments with Python's
positional-only, keyword-only, defaults and variadic rules. Reject duplicate,
missing or otherwise invalid bindings and every actual argument unpack. Omitted
defaults, variadic containers and rebound parameters establish no object.
An explicitly awaited async helper can execute its body; an ordinary async call
cannot. Decorated functions, methods and nested functions are excluded.

Resolve supplied arguments with the shared current-inventory Python resolver;
annotations never prove FastAPI objects. Substitute proven objects only for
include_router/mount receivers and included router/app arguments. Never forward
an enclosing parameter or evaluate a parameter prefix. Function-local imports
already resolve through the shared resolver; no resolver behavior changes.

Instantiate each call separately; local helper objects get call-specific keys
to prevent mixing receiver/child pairs between calls. Existing source route
identities and registrations stay unchanged. Conditions combine body and call
site contexts using the existing list; ordinary helper bodies add no condition.
Existing deduplication and per-chain cycle guards remain.

FastAPI output entries add trailing_slash=true when the full concatenated raw
path ends with a slash and normalizes to something other than root. Omit false.
Deduplicate by template plus slash flag, independently merging conditions and
resolution strength; sort template, then absent flag before true. Express and
Axum stay unchanged. Client matching is unchanged pending the later task.

Increment aggregate extractor version from extractors-11 to extractors-12,
because cached Python syntax changes. Contract v1 attributes remain extensible;
no transport, store schema, dependency or source identity change is required.

## Consequences

Langflow's 18 deployment registrations gain feature-conditional paths; six
policy registrations also gain the actual test-app paths identified in the investigation.
Target-only edits relink unchanged helper bodies. Slash twins remain distinct
source identities and distinct composed entries. Baseline flags intentionally
change without rewriting route hashes or other source facts.

Real-semantics corrections to the task: positional-only names can be captured
by **kwargs if supplied separately positionally; declared variadics accept
extra explicit arguments. Bare async calls do not execute bodies. Current
FastAPI uses lazy includes (older versions copy registrations); all inventoried
affected routes are registered before inclusion, so both yield the same paths.
See the source references in the T011f task record (internal), the investigation.

## Known gaps

No default evaluation, argument unpack evaluation, type inference, arbitrary
control-flow execution, interprocedural parameter forwarding or registration on
a parameter receiver. Conditions represent syntactic contexts rather than flag
evaluation. Non-FastAPI ASGI mounts remain ignored. General include-order and
runtime launch configuration analysis are outside this bounded task.

## Review notes (developer, 2026-10-11)

- Accepted. Langflow: all 18 deployment routes compose under
  /api/v1/deployments, conditional on the feature flag, matching source;
  route_unmounted 21 -> 3, route_mount_unresolved 9 -> 7. No other route
  template, condition or resolution changed. FastAPI template unchanged apart
  from 8 trailing_slash flags; Express, Axum, axum-ddd, React and Angular are
  byte-identical. 23 Langflow slash twins are now distinguishable.
- One new Langflow client link (tests deployments-page.spec.ts:344 to
  GET /api/v1/deployments, exact, 0.9) is correct; the task's expectation of
  an unchanged distribution was wrong and was reported rather than hidden.
- Test-app roots: six policy routes gain unconditional /model-provider-policy
  paths from FastAPI apps created in test files. This follows the existing
  every-app-is-a-root rule (as do the existing /registration and /api/mcp
  entries), but clients could link to paths production never serves. Label or
  exclude roots defined in test files before the architecture view (M2).
- Timing: +9.14% median on warm cached runs (zero parsed files), close to the
  gate and measured warm rather than fresh. Likely cause: cached Python call
  arguments. T012d measures fresh and warm runs against post-T011f main.
- Open: defaults, forwarding, unpacking, registrations on parameter receivers;
  the Axum equivalent (ADR 0016 note); six **config api_route decorators
  (nine runtime method twins) still have no identities (ADR 0015 note).

## Revision 1 (T083, 2026-11-28)

**Status:** Accepted (delegated review, 2026-11-30)

Router factories (ADR 0096, rows FR-1 to FR-5 of `docs/extract/routes.md`)
follow a factory's parameters in exactly two places: a bare parameter
passed as the router's `prefix=` (FR-3: the bound literal or module
literal at the include, else a string default) and `if` conditions over
parameters bound to `True`, `False` or `None` (FR-4). The rule above ("no
parameter prefixes, default expressions or enclosing-helper parameters are
followed") is otherwise unchanged; no object is proven through a parameter
by ADR 0096, and an include inside a helper context composes no factory
instance.

## Revision 2 (T127, 2026-12-20)

**Status:** Accepted (delegated review, 2026-12-21)

The Known gaps left "registrations on parameter receivers" open, and a
registration whose receiver no row reads was dropped without a trace
(langflow: `setup_static_files(app, ...)`, `_register_job_routes(router,
...)`), as were websocket routes. Rows FP-1 to FP-3 of
`docs/extract/routes.md` ("Registrations inside functions and websocket
routes (T127)"):

- FP-1: a registration on a parameter of a module-level helper is read
  when the helper has exactly one bound call (ADR 0019's binding rules),
  unconditional, in a start position (module level or a started
  function's own body, T092), binding the parameter to a read app or
  router that no router factory copies. Such a function is a helper for
  its registrations only (`RegistrationsOnly`, cached syntax,
  extractors-70): for every other statement of its body it stays a plain
  function body, so T092's conditionality there is unchanged.
- FP-2: every other FastAPI or Starlette registration whose receiver is
  not read, in a file that imports `fastapi` or `starlette`, is stored as
  an info diagnostic `route_registration_unread` naming the registration
  and the reason; the Couldn't read page lists them (row CR-46 of the
  Couldn't read contract).
- FP-3: websocket registrations (`websocket`, `websocket_route`,
  `add_api_websocket_route`, `add_websocket_route`) on a read object are
  listed the same way: contract v1 stores HTTP routes only. Storing them as
  routes (a method value such as `WEBSOCKET`) is a contract change left to
  the developer.

## Note (T125, 2026-12-20)

**Status:** Accepted (delegated review, 2026-12-21)

A helper that registers on its parameter and then rebinds it, and a
module that rebinds a receiver name after registering on it, kept the
registrations on the name's last object (a router nothing includes was
composed through the later router's include and prefix). The rule above
already excludes rebound parameters from binding; receivers now resolve
by position as well (docs/extract/routes.md, "Rebound receivers"): a name
bound more than once in its scope names an object only after its last,
unconditional binding in that scope, otherwise none. Precision-safe: the
earlier object's routes get no path rather than the later object's.
