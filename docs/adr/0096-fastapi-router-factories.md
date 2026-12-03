# ADR 0096 - FastAPI router factories

**Status:** Accepted (delegated review, 2026-11-30)
**Date:** 2026-11-28

## Context

A FastAPI router is often built by a module-level function that creates
one `APIRouter`, registers routes on it and returns it, and an app
includes a direct call of it: `router_v2.include_router(create_workflow_router(host, ...))`
in Langflow. Graphvein read such a call as an unproven router
(`route_mount_unresolved`) and the factory's routes as unmounted, because
ADR 0019 follows no parameter prefix, default expression or enclosing
parameter. The T050 client recall design (section 5.6) drafted the claim
table `fastapi-router-factories` (rows FR-1 to FR-5) for this form.

## Options considered

- Keep ADR 0019's rule (no factory parameter is ever followed): the
  factory's routes stay unmounted; clients of the served path find nothing.
- Evaluate the factory in Python, or follow every parameter: executes
  repository code or claims paths from parameters no rule reads.
- Read the factory's syntax, bind the include's call arguments with ADR
  0019's rules and follow parameters only in the router's `prefix=` and in
  `if` conditions over literal booleans and `None`: chosen.

## Decision

Cache, for every module-level undecorated function whose last statement
returns a name its own body assigns, a router-factory payload
(`PythonScope.Factory`): the signature with string, `True`, `False` and
`None` defaults, the returned name, the own returns, a generator mark,
the own `if` statements with reduced conditions (`and`, `or`, `not`,
names, constants; everything else unknown), the calls the router name is
passed to, and the first reference of the name no FR-1 form allows.

At link time, `X.include_router(F(args))` with F such a function, resolved
uniquely, and X a proven app or router (outside an ADR 0019 helper
context) is one instance of F's router when FR-1 holds: the router object
is copied with an instance key (baseKey the router), its own prefix read by
FR-3 at the include (the bound literal or module literal, else a string
default; an unreadable supplied argument is an own-prefix hop), and every
registration of F is folded by FR-4 for the instance (false: no path for
the instance; unknown: conditional). The instance then composes as any
included router does; every instance's chain is merged on the
registration's route node, whose identity is unchanged.

This changes ADR 0019 in one place: factory parameters are followed, but
only through FR-3 (the router's `prefix=`) and FR-4 (`if` conditions); no
object is ever proven through a parameter by this rule.

The rows were checked against FastAPI 0.161.1 (`APIRouter.__init__`,
`include_router`, `add_api_route`): a non-empty prefix must start with `/`
and not end with `/`, and an include without a prefix of a route whose
router prefix and pattern are both empty raises; an instance that would
raise gets no path. A path oracle (`scripts/oracle/fastapi_paths.sh`)
builds every app of the fixture with FastAPI and compares the served
method and path pairs with the stored paths.

Increment the aggregate extractor version to extractors-65 (shared with
the other changes of the same unreleased bump): the Python cached syntax
gains the factory payload.

## Consequences

Langflow's workflow router gains `POST /api/v2/workflows` through the
backend include (the job-route helper call folds false there), and test
apps that include the factory with `auto_register_job_routes=False` give a
test-scope `POST /workflows`. No existing route, path or edge changes on
other repositories unless a factory qualifies (fastapi corpus: none;
polar: its two factories build the prefix with an f-string over a
parameter, which is not FR-3, so nothing changes).

## Known gaps

A factory result bound to a name before the include, a factory called
from a helper or another factory, registrations through `add_api_route`,
`include_router` inside the factory, prefixes built from a parameter in
any other form than the bare name, string or identifier operands in
conditions, and `elif`/`else` chains are not composed or folded (FR-D or
unknown). Route order between an instance's routes and other routes is not
modelled (Starlette dispatches the first match).

## Revision 1 (T092, review fixes)

**Status:** Accepted (delegated review, 2026-11-30)

An independent review (probes run against FastAPI 0.161.1) found FR-1
claiming paths for a factory whose router name is bound to an existing
router (`r = shared.router`, an imported or module-level router): every
include shares that one router, which keeps its own prefix, so the claimed
instance paths were wrong. FR-1 now requires the name's one binding to be
a call whose callee resolves to `fastapi.APIRouter`, with no positional
argument (`APIRouter.__init__` is keyword-only, so such a call raises;
the general recognition of `APIRouter(...)` refuses it too: no router).
An own `raise` refuses the factory unless an `if` around it folds false
for the instance, the rule FR-1 already applies to the router's call uses.
FR-4 treats a registration (or call use) inside a loop body or the loop's
`else`, a `match` arm, a `try` body, an `except` clause or a `try`'s
`else` as unknown, since the statement may run zero times or stop first;
the cached payload gains the own raise offsets and these spans
(`PythonFactory.Raises`, `PythonFactory.Blocks`), still under the
unreleased extractors-65.

The same review found that module-level registrations in a branch or
loop were stored unconditional while includes and mounts there were
conditional (docs/extract/routes.md). A registration's own conditional
context (an `if`, a loop, a match case, an except clause or an else of its
module or function body) now marks its paths conditional; paths and
templates are unchanged. A factory instance uses its FR-4 fold instead.
A follow-up of the same revision refuses an own `assert` as a raise
(`PythonFactory.Asserts`), treats a positional `FastAPI(...)` as no app,
and marks conditional the paths of a registration inside a function body
unless the function is an ADR 0019 helper with an unconditional bound call
(a function never called, or called in a way no row models, may never
register the route). These are precision corrections: they remove or
condition claims, never add one. On the pinned corpora (fastapi, langflow) and polar no existing
route changes.

## Revision 2 and 3 (T092 Revisions 2 and 3, application factory starts)

**Status:** Accepted (delegated review, 2026-11-30)

Revision 2 applies the function-body rule to includes and mounts: one in
a function body that is no called ADR 0019 helper is conditional (its
paths stay), and a class body under an `if`, in a loop, a match case, an
except clause or an else makes its registrations, includes and mounts
conditional (the cached `PythonScope.Conditional` flag). On langflow this
conditioned 298 of 318 routes, because langflow builds its app in
`def create_app()`, which no row then read as run.

Revision 3 adds the claim table "Application factory starts" (rows FS-1
to FS-3 of docs/extract/routes.md): a module-level, undecorated,
non-async, non-generator function is started by an unconditional call at
module level or in a started function's own body (`F()`, `app = F()`,
`uvicorn.run(F(), ...)`), with no proven app or router among the
arguments, or by `uvicorn.run("<module>:<F>", ..., factory=True)` whose
module the shared Python resolver resolves from the calling file. A
started body's registrations, includes and mounts keep the conditionality
of their own statement context. Options considered: reading the uvicorn
command line in scripts, Procfiles, Dockerfiles and compose files (not
read: the command's working directory and module search path are not
known, so the module cannot be resolved without a guess); following
uvicorn's factory detection without `factory=True` (uvicorn calls any
callable target and keeps it when the call raises `TypeError`; not read,
an under-claim); treating every called function as started (wrong for
conditional calls, lambdas and coroutines). The cached payload gains the
start signatures (`PythonScope.Start`) and start calls
(`PythonFacts.Starts`) of files that import fastapi, starlette or uvicorn
(module-level start calls in every file), still under the unreleased
extractors-65. Revision 3 adds certainty (a conditional path becomes
unconditional only through a proven start) and never adds or removes a
path. Known gaps: starts through a function in a file outside the gate,
`asyncio.run`, Gunicorn, `functools.partial` factories, and the command
line forms above stay conditional.

## Revision 4 (T092 Revision 4, command-line starts)

**Status:** Accepted (delegated review, 2026-11-30)

Revision 3 left langflow's `create_app()` unstarted: its starts are
`uvicorn --factory langflow.main:create_app` command lines in a shell
script, a compose file, the Makefile and CI configuration. Revision 4
adds row FS-4 of docs/extract/routes.md: a uvicorn (`--factory`) or
gunicorn (`-k uvicorn.workers.UvicornWorker`, `module:F()`) command line
in a Dockerfile, compose file, Procfile, Makefile recipe, `package.json`
script, `pyproject.toml` task table or `*.sh` script, read at link time
from the retained sources with each server's own option table (uvicorn
0.54.0's click command, gunicorn 27.0.1's argparse parser), starts F when
`module` resolves to exactly one scanned module under the candidate roots
(the file's directory, the repository root, a Dockerfile `WORKDIR` or
compose `working_dir` mapped back through a literal `COPY` or bind
volume, moved by `cd`, `--app-dir` or `--chdir`, and the shared
resolver's package roots standing for the installed packages). The
earlier objection (the working directory and search path are not known)
is met by requiring one module across every candidate: a second distinct
module, a substitution, an option the parser does not define or a line
under a shell or make conditional refuses. Options considered: reading
CI workflow files and test-runner configuration (Playwright's
`webServer.command` in TypeScript; not listed: CI is not a deploy and a
TypeScript string needs the TypeScript reader); following an image's
`ENTRYPOINT` from another file (not read: a `CMD` under an
`ENTRYPOINT` of its own stage is no start); `fastapi run` (fastapi-cli
0.0.34 has no factory option: never a start). No cached payload changes
for FS-4.

Revision 4 also makes an ADR 0019 helper call in a lambda, a
comprehension or generator expression, a conditional expression, an
`assert` or the right operand of `and`/`or` conditional (the cached
`PythonHelperCall.Conditional` flag now includes these positions, a
parse-time cache change under the unreleased extractors-65): such a call
may not run. It conditions paths, never removes one. Known gaps: an
image's `ENTRYPOINT`, `WORKDIR` or `PYTHONPATH` set outside the command's
file, environment variables (`UVICORN_APP_DIR`) set elsewhere, `uvicorn`
factory detection without `--factory`, and gunicorn calls with literal
arguments stay unread.
