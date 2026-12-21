# FastAPI router factories and factory starts (T083, T092 and its Revisions 1 to 4)

Router factories (docs/extract/routes.md "Router factories", rows FR-1 to
FR-5, ADR 0096): a module-level function that builds one `APIRouter`,
registers on it and returns it, included directly as
`X.include_router(F(args))`. Every case below names the row that claims it.

`scripts/oracle/fastapi_paths.sh` builds every app of this fixture with
FastAPI 0.161.1 and compares the served method and path pairs with the
stored paths (`oracle.json` lists the expected differences: the refused
instances FastAPI serves and Graphvein does not claim, and the conditional
paths FastAPI does not serve). It counts the routes of every FastAPI app
created while a module is imported, and replaces `uvicorn.run` with
uvicorn 0.54.0's own `Config(...).load()` (no server starts). No
inert-name restoration is needed.

Positive (`main.py`, `factories.py`, `tests/test_instance.py`):

- P1 (FR-3) `make_items()` with the default prefix, included at `/v1`.
- P2 (FR-3) `make_items(prefix="/other")`: a supplied literal.
- P3 (FR-3) `make_items(prefix=DEFAULT_PREFIX)`: a stable module literal (resolution `constant`).
- P4 (FR-1, FR-2) the langflow shape: `create_workflow_router` with a nested async handler that has its own returns, and a helper call `_register_jobs(router, host)` under `if host.flag and auto_register_job_routes:`, folded false at `auto_register_job_routes=False`: `POST /api/v2/workflows` only.
- P5 (FR-4) `make_flags(Host())`: registrations folded true (`a`, `not b`, `a or host.flag`), false (`b`, `b and host.flag`, `c` as None) and unknown (`host.flag`, an if/else chain).
- P6 (FR-4) `reassigned()`: a condition parameter reassigned in F is unknown (conditional).
- P7 (FR-2) a competitor module router `jobs` serving `GET ""` and `POST /stop` below the same `/api/v2/workflows` prefix keeps its paths.
- P8 (FR-2) a test-scope app includes the factory directly: test-scope `POST /workflows`.
- P9 (FR-2) order: a parameter route (`/order/{name}`) included before a literal route of another router (`/order/fixed`). Both paths are kept; Starlette would answer `/order/fixed` with the parameter route first (route order between routes is not modelled).

Refused (`refused.py`, one `refused_app`; FastAPI serves these, Graphvein
claims no path for the instance):

- R1 (FR-2) the result bound to a name first.
- R2 (FR-2) a function-local include of a name bound in an if/else.
- R3 (FR-1) the helper call not folded false (`auto_register_job_routes` defaulted).
- R4 (FR-1) a second own `return`.
- R5 (FR-1) `router` passed to a helper outside an `if`.
- R6 (FR-1) `router.prefix =`.
- R7 (FR-1) the router name rebound.
- R8 (FR-1) a second router in the body.
- R9 (FR-1) `**options` reaching `APIRouter(...)`.
- R10 (FR-2) an ambiguous factory (defined twice).
- R11 (FR-2) argument unpacking at the call.
- R12 (FR-3) a supplied prefix no rule reads (`compute_prefix()`): a hop in `unresolved_mounts`.
- R13 (FR-3) a non-literal default.
- R14 (FR-3) the prefix parameter rebound in F.
- R15 (FR-D) a prefix that reads a parameter in an f-string.
- R16 (FR-2) a helper context: the include is on an ADR 0019 helper's parameter receiver.

Review fixes (T092; `review.py`, one `review_app`, with `shared_router.py`):

- P10 (FR-1) the constructor as `fastapi.APIRouter(...)` through a namespace import.
- P11 (FR-2) a module-level alias of a factory.
- P12 (FR-1) an own `raise` under an `if` folded false.
- R17 (FR-1) the router name bound to an attribute (`shared_router.router`), included twice: FastAPI serves the shared router's own prefix through both includes; Graphvein claims no instance.
- R18 (FR-1) bound to an imported router.
- R19 (FR-1) bound to a call of a function returning that router.
- R20 (FR-1) bound to a module-level router, included twice.
- R21 (FR-1) bound to another factory's result (`outer` over `inner`).
- R22 (FR-1) bound to a conditional expression of two routers.
- R23 (FR-1) a subclass of `APIRouter` (it rewrites the prefix).
- U1 (FR-4) registrations in an empty loop, a `while False` loop, a loop that runs once, a `try` body that raises and its `except` clause, and two `match` arms: conditional, served or not.
- U2 (FR-4) an `if` folded false inside a loop: no path (`/false-in-loop/x`); the unconditional route after the loop keeps its path.

Module-level registrations (T092; `module_conditional.py`): under a false
`if` (`/module/if`, not served), in its `else`, in a loop and in an
`except` clause are conditional; one in a `try` body and a plain one are
not.

Function bodies (T092 Revision 1; `function_bodies.py`): a registration
inside a function body is unconditional only in an ADR 0019 helper with an
unconditional bound call (`install(app)`); one in a function never called
(`never_called`, the local app of `make_app`) or in a nested function
(`install_nested`'s `inner`) is conditional. `setup()`, called at module
level with no argument, was conditional in Revision 1 and is started in
Revision 3 (FS-1): unconditional. A class body at module level
counts as module level. `review.py`'s `asserts_when_checked` (P13, FR-1)
has an own `assert` under an `if` folded false.

Includes in function bodies and conditional class bodies (T092 Revision
2; `app_factory.py`): `create_app()`, an app factory nothing calls (an ASGI
server's factory option would), includes `built` conditionally; the ADR
0019 helper `install(app)` includes it unconditionally; `setup()`, called
at module level with no argument, conditionally in Revision 2 and
unconditionally once started (Revision 3, FS-1). Registrations in a class
body under a false `if` or in a loop are conditional.

Application factory starts (T092 Revision 3, docs/extract/routes.md
"Application factory starts", rows FS-1 to FS-3; `app_starts.py`,
`starts_pkg/factory.py`, `starts_launch.py`):

- S1 (FS-1) `build()` at module level: its local app's route and its include are unconditional.
- S2 (FS-1) `outer()` started at module level starts `inner()` (transitive); `guarded()`, called under an `if` in `outer`, is not started.
- S3 (FS-1) an include under an `if` in the started `build()` stays conditional (not served).
- S4 (FS-3) `s4_app = make_app()`: unconditional.
- S5 (FS-1) not started, conditional: an async, a generator and a decorated function; a call in a lambda, after `and`, in a comprehension, under an `if`; a call missing an argument (it raises, caught); a call passing the proven app (`proven_argument`, no ADR 0019 helper: served, conditional); a method.
- S6 (FS-2) `uvicorn.run("starts_pkg.factory:create_app", factory=True)`: unconditional.
- S7 (FS-3) `uvicorn.run(make_s7(), ...)`: unconditional.
- S8 (FS-2) no `factory=True`: uvicorn calls the function anyway; served, conditional.
- S9 (FS-2) a factory needing an argument: uvicorn exits; conditional, not served.
- S10 (FS-2) a generator factory: uvicorn's call runs no body; conditional, not served.
- S11 (FS-2) an unresolved module, an attribute path and `**` unpacking: no start (the unpacked call starts `create_app` in uvicorn, already served through S6).

Command-line starts (T092 Revision 4, row FS-4; the `cmd/` tree: the
package `cmd/svc/cmdapp` under the package root `cmd/svc`, one factory per
case in `cmd/svc/cmdapp/main.py`, each serving `GET /cmd/<case>`). The
oracle runs the K cases and N1, N3, N8, N9, N10, N11 and N14 from `cmd/svc`
with uvicorn's click command and gunicorn's parser (`oracle.json`
"commands"). The Dockerfiles, compose file, Makefile, Procfile and
`package.json` are live names (no ignore rule matches them; no inert-name
restoration is needed).

- K1 (FS-4) `cmd/svc/run.sh`: a top-level `uvicorn --factory` line with flags and values.
- K2 (FS-4) `cmd/compose.yml`: `command: bash -c "uvicorn --factory ..."` (the langflow shape), `working_dir` mapped by a bind volume.
- K3 (FS-4) `cmd/svc/Dockerfile`: exec-form `CMD`, `WORKDIR /srv` mapped back to `cmd/svc` by `COPY . /srv`.
- K4 (FS-4) `cmd/Makefile`: a recipe line `cd svc && uv run uvicorn --factory ...`.
- K5 (FS-4) `cmd/svc/Procfile`: `python -m uvicorn --factory ...`.
- K6 (FS-4) `cmd/package.json`: a script `cd svc && uvicorn --factory --app-dir . ...`.
- K7 (FS-4) `cmd/svc/pyproject.toml`: a `[tool.poe.tasks]` table with `cmd`.
- K8 (FS-4) `cmd/svc/gunicorn.sh`: `exec gunicorn -k uvicorn.workers.UvicornWorker ... 'cmdapp.main:create_gunicorn()'`.
- K9 (FS-4) `cmd/stack-k9.yml`: a compose file of no standard name, read because `cmd/Makefile` names it with `docker compose -f` (row DC-S1 of the deploy reader, T096), with the K2 shape.
- N1 (FS-4, FS-D) no `--factory`: uvicorn calls the function anyway; served, conditional.
- N2 (FS-4, FS-D) `fastapi run --entrypoint ...`: no factory form.
- N3 (FS-4, FS-D) `--fac`: click has no abbreviations (the command exits).
- N4 (FS-4, FS-D) gunicorn `-c conf.py`.
- N5 (FS-4, FS-D) gunicorn with another worker class.
- N6 (FS-4, FS-D) `--port "$PORT"`: an expansion.
- N7 (FS-4, FS-D) `PYTHONPATH=elsewhere` before the command (`cmd/svc/pyproject.toml`).
- N8 (FS-4, FS-D) an attribute path `cmdapp.main:neg_attr.app` (uvicorn fails).
- N9 (FS-4, FS-D) a module no candidate root holds; N9b (`cmd/dup/run.sh`) `cmdapp.main` found under `cmd/dup` and under the package root `cmd/svc`: ambiguous.
- N10 (FS-4, FS-D) an async factory (its call runs no body).
- N11 (FS-4, FS-D) a factory needing an argument (uvicorn exits).
- N12 (FS-4, FS-D) inside a shell `if` block; N13 after `||`; N13b (`cmd/svc/entry.Dockerfile`) a `CMD` under an `ENTRYPOINT`.
- N14 (FS-4, FS-D) gunicorn `--work`: an abbreviation (argparse refuses it as ambiguous here).
- N15 (FS-4, FS-D) (T108 B8) after `if [ -d .. ]; then cd ..; fi` in `cmd/svc/run.sh`: a `cd` the reading does not follow, so the later start is refused (uvicorn would run from `cmd/`, where `cmdapp` is not importable; the oracle runs it there).

Helper calls in positions that may not run (T092 Revision 4,
`lazy_helpers.py`; docs/extract/routes.md "Helper parameters and trailing
slashes"): each helper includes the module router at its own prefix.

- L0 a direct call: unconditional (a called helper; no start: it passes the proven app).
- L1 a call in a lambda nobody calls: conditional, not served.
- L2 after `and` (runs): served, conditional; L3 after `or` (does not run): conditional, not served.
- L4 in a comprehension over an empty list: conditional, not served.
- L5 the two branches of a conditional expression: the taken one served, both conditional.
- L6 in an `assert` (runs here; skipped under `python -O`): served, conditional.

Local literal prefixes (T096, row FR-3; `local_prefix.py`, one
`local_app`):

- P14 (FR-3) `p = "/t096/local"` as a direct statement of the factory body, then `APIRouter(prefix=p)`.
- P15 (FR-3) the annotated form `p: str = ...`.
- R24 (FR-3, FR-D) bound in an `if` block.
- R25 (FR-3, FR-D) bound twice.
- R26 (FR-3, FR-D) a `global` declaration.
- R27 (FR-3, FR-D) rebound by a nested function through `nonlocal` before the call.
- R28 (FR-3, FR-D) bound in a `with` block.

Star-imported factories (T096, row FR-2; `star_plain.py`, `star_listed.py`,
`star_refused.py`, `star_appended.py`, and T108's `star_globals.py`,
`star_namespace.py`, `star_alias.py`, with the package `star/`):

- P16 (FR-2) `from star.plain import *` (no `__all__`), then `include_router(make_star())` at module level.
- P17 (FR-2) `from star.listed import *` with a literal `__all__` naming a public and a private factory.
- R29 (FR-2) the same factory called in a started function body (it may run before the import).
- R30 (FR-2) two star imports.
- R31 (FR-2) an `__all__` built by `append`.
- R32 (FR-2) (T108 B9) `globals()["make_star"] = other.make_other` in the calling module rebinds the star-imported name (`star_globals.py`; FastAPI serves `star/other.py`'s router).
- R33 (FR-2) (T108 B9) the star-imported module rebinds its own factory through `vars()` after the `def` (`star_namespace.py`, `star/namespace.py`).
- R34 (FR-2) (T108 B9) `globals` through an alias (`namespace = globals`) in the calling module (`star_alias.py`).

Rebound receivers (T125 FXD, `rebound_receivers.py`; docs/extract/routes.md
"FastAPI (ADR 0015)", rebound receivers): a registration binds the object
its receiver names when it runs.

- B1 a router rebound after its first registration (`/a` is on a router nothing includes): no route for `/a`; `/fx-router/v2/b` read.
- B2 an app rebound between two includes: the first include (FastAPI serves `/fx-first/x` on the first app) is not read; `/fx-second/x` read.
- B3 a helper registers on its parameter and then rebinds it (FastAPI serves `/fx-helper/early`): not read.
- B4 a nested function registers on a module name rebound after it ran (FastAPI serves `/fx-inner` on the first app; the mounted app is the second): not read.
- B5 a conditional rebinding after the registration (FastAPI serves `/fx-cond/c` while the variable is unset): not read.
- B6 an alias taken before the rebinding names the first router, which nothing includes: no route.
- P1 a registration after the last, unconditional binding: `/fx-after` read.

Raising modules (each `crash_*.py`; importing it raises, so FastAPI serves
nothing there and Graphvein claims no path):

- C1 (FR-1) an async factory (`crash_async.py`).
- C2 (FR-1) a generator factory (`crash_generator.py`).
- C3 (FR-1) a factory returning a `FastAPI` app (`crash_not_router.py`).
- C4 (FR-3) a supplied prefix without a leading slash (`crash_prefix.py`).
- C5 (FR-2) router prefix, pattern and include prefix all empty (`crash_empty.py`).
- C6 (FR-1) `APIRouter("/positional")` in a factory: `__init__` is keyword-only (`crash_positional.py`).
- C7 a module-level `APIRouter("/positional-module")`: no router at all (`crash_positional_module.py`).
- C8 (FR-1) an own `raise` reached at the instance (`crash_raise.py`).
- C9 (FR-1) an own `assert` outside a false-folded `if` (`crash_assert.py`).
- C10 a module-level `FastAPI(True)`: no app (`crash_positional_app.py`).
- C11 (FR-3) a local prefix bound after the `APIRouter(...)` call: `UnboundLocalError` (`crash_local_after.py`).
- C12 (FR-3) a local prefix deleted before the call (`crash_local_del.py`).
- C13 (FR-2) a factory the star import's `__all__` does not list: `NameError` (`crash_star_unlisted.py`).
- C14 (FR-2) a private factory without `__all__`: `NameError` (`crash_star_private.py`).
- C15 (FR-2) an `__all__` naming an unbound name: `AttributeError` at the import (`crash_star_missing.py`).
