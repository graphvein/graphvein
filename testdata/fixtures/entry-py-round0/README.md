# entry-py-round0

T104 round 0 for the Python entry rows (ADR 0103): one directory per
run-confirmed probe of the reviews of the Python family (click, typer, the
Python MCP SDK, fastmcp) and per class of forms the Python audits cover
from the start (`cls-*`: lazily evaluated operands, execution order, work
that never runs before the parse, registrations no run makes, startup
checks, dynamic features, library code inside the repository, identifier
rules, build and target selection, matching modes, process inputs). Each
is its own Python project (a `pyproject.toml` naming the library and its
pin or range, a package `p/`), so that a project-wide refusal changes only
its probe. The round-0 manifest (an internal record of the project) gives
per probe the run-time truth and the allowed verdicts (fact and inferred
tier: the truth, or a refusal; a probe that breaks an assumption may name
it where the manifest says so); the same truth is public in
`entry-py-round0.truth.jsonl`.

The fixtures are indexed, never installed or run, by the tests. The oracle
(`scripts/oracle/entry_py/run.sh`) runs each probe in scratch with
`python -I` (CPython 3.14) against the release the probe selects (click
8.5.1, typer 0.29.2, mcp 1.30.0 or 2.3.0, fastmcp 4.2.5 or 2.14.7 unless
the probe names another) and at every other behaviour line's
representative, as production runs it: one process per command path, and
an in-memory MCP client at the program's own run call.

Handlers print `ran <name>`; MCP handlers also return a text result. The
lock files are written for their probes (not produced by a resolver). The
packages named `click` in `cls-vendored`, `revepy2-g13-v02/vendor`,
`revepy3-h9-v02/internal-index` and `revepy3-h9-v04/vendor` are small
stand-ins written for the probes (they offer `group`, `command` and a
dispatching `__call__` and register names upper-cased); they contain no
click code. `revepy3-h18-k13/plugins` holds a plugin distribution's
metadata (`q-1.0.dist-info`) and module, written for the probe. Every
program here was written for this directory (from the review notes'
descriptions or for the class probes); no third-party text.

| directory | probe | origin |
|---|---|---|
| `revepy-f1-c3` | REVEPY F1 (c3) | written from the notes |
| `revepy-f1-t1` | REVEPY F1 (t1) | written from the notes |
| `revepy-f1-m3` | REVEPY F1 (m3) | written from the notes |
| `revepy-f2-c4` | REVEPY F2 (c4) | written from the notes |
| `revepy-f2-m7` | REVEPY F2 (m7) | written from the notes |
| `revepy-f3-c5` | REVEPY F3 (c5) | written from the notes |
| `revepy-f4-c6` | REVEPY F4 (c6) | written from the notes |
| `revepy-f5-c2` | REVEPY F5 (c2) | written from the notes |
| `revepy-f6-c9` | REVEPY F6 (c9) | written from the notes |
| `revepy-f7-m1` | REVEPY F7 (m1) | written from the notes |
| `revepy-f7-f2` | REVEPY F7 (f2) | written from the notes |
| `revepy-f8-t4` | REVEPY F8 (t4) | written from the notes |
| `revepy-f8-t5` | REVEPY F8 (t5) | written from the notes |
| `revepy-f9-t2` | REVEPY F9 (t2) | written from the notes |
| `revepy-f9-t3` | REVEPY F9 (t3) | written from the notes |
| `revepy-f10-t7` | REVEPY F10 (t7) | written from the notes |
| `revepy-f11-f9` | REVEPY F11 (f9) | written from the notes |
| `revepy-f11-f10` | REVEPY F11 (f10) | written from the notes |
| `revepy-f12-m5` | REVEPY F12 (m5) | written from the notes |
| `revepy-f13-f1` | REVEPY F13 (f1) | written from the notes |
| `revepy-f13-m4` | REVEPY F13 (m4) | written from the notes |
| `revepy-f14-m8` | REVEPY F14 (m8) | written from the notes |
| `revepy-f15-f6` | REVEPY F15 (f6) | written from the notes |
| `revepy-f15-f7` | REVEPY F15 (f7) | written from the notes |
| `revepy-f16-f4` | REVEPY F16 (f4) | written from the notes |
| `revepy-f17-f5` | REVEPY F17 (f5) | written from the notes |
| `revepy-f18-f3` | REVEPY F18 (f3) | written from the notes |
| `revepy-f19-c8` | REVEPY F19 (c8) | written from the notes |
| `revepy-b4-f12` | REVEPY B4 (f12) | written from the notes |
| `revepy2-g1` | REVEPY2 G1 (c01,c02,c10,c11,c12,c14,c19) | written from the notes |
| `revepy2-g2` | REVEPY2 G2 (c18,c09,c03,c17) | written from the notes |
| `revepy2-g3-c08` | REVEPY2 G3 (c08) | written from the notes |
| `revepy2-g3-t13` | REVEPY2 G3 (t13) | written from the notes |
| `revepy2-g3-f22` | REVEPY2 G3 (f22) | written from the notes |
| `revepy2-g4` | REVEPY2 G4 (c41,c42) | written from the notes |
| `revepy2-g5-c22` | REVEPY2 G5 (c22) | written from the notes |
| `revepy2-g5-f24` | REVEPY2 G5 (f24) | written from the notes |
| `revepy2-g6-m` | REVEPY2 G6 (m01,m02) | written from the notes |
| `revepy2-g6-f13` | REVEPY2 G6 (f13) | written from the notes |
| `revepy2-g7-m` | REVEPY2 G7 (m10,m11,m12) | written from the notes |
| `revepy2-g7-f` | REVEPY2 G7 (f10,f11,f12) | written from the notes |
| `revepy2-g7-t11` | REVEPY2 G7 (t11) | written from the notes |
| `revepy2-g8-c20` | REVEPY2 G8 (c20) | written from the notes |
| `revepy2-g9-m` | REVEPY2 G9 (m20,m21) | written from the notes |
| `revepy2-g9-f` | REVEPY2 G9 (f20,f21) | written from the notes |
| `revepy2-g10-c39` | REVEPY2 G10 (c39) | written from the notes |
| `revepy2-g11-c38` | REVEPY2 G11 (c38) | written from the notes |
| `revepy2-g12-v01` | REVEPY2 G12 (v01) | written from the notes |
| `revepy2-g13-v02` | REVEPY2 G13 (v02) | written from the notes |
| `revepy2-g14-f23` | REVEPY2 G14 (f23) | written from the notes |
| `revepy2-b3-c05` | REVEPY2 B3 (c05) | written from the notes |
| `revepy2-c2-c21` | REVEPY2 C2 (c21) | written from the notes |
| `revepy3-h1` | REVEPY3 H1 (k01,k02,k03) | written from the notes |
| `revepy3-h2-k04` | REVEPY3 H2 (k04) | written from the notes |
| `revepy3-h3-k05` | REVEPY3 H3 (k05) | written from the notes |
| `revepy3-h3-t04` | REVEPY3 H3 (t04) | written from the notes |
| `revepy3-h3-m02` | REVEPY3 H3 (m02) | written from the notes |
| `revepy3-h4-k06` | REVEPY3 H4 (k06) | written from the notes |
| `revepy3-h4-m01` | REVEPY3 H4 (m01) | written from the notes |
| `revepy3-h4-f03` | REVEPY3 H4 (f03) | written from the notes |
| `revepy3-h5-k` | REVEPY3 H5 (k07,k08,k09) | written from the notes |
| `revepy3-h5-t03` | REVEPY3 H5 (t03) | written from the notes |
| `revepy3-h6` | REVEPY3 H6 (t01,t02) | written from the notes |
| `revepy3-h7` | REVEPY3 H7 (f01,f02) | written from the notes |
| `revepy3-h8-v01` | REVEPY3 H8 (v01) | written from the notes |
| `revepy3-h9-v02` | REVEPY3 H9 (v02) | written from the notes |
| `revepy3-h9-v03` | REVEPY3 H9 variant (v03) | written from the notes |
| `revepy3-h9-v04` | REVEPY3 H9 variant (v04) | written from the notes |
| `revepy3-h10-u01` | REVEPY3 H10 (u01) | written from the notes |
| `revepy3-h10-u02` | REVEPY3 H10 variant (u02) | written from the notes |
| `revepy3-h11` | REVEPY3 H11 (vb1280140, vb1280131) | written from the notes |
| `revepy3-h12` | REVEPY3 H12 (fb341235, fb2147215) | written from the notes |
| `revepy3-h13-x01` | REVEPY3 H13 (x01) | written from the notes |
| `revepy3-h13-x` | REVEPY3 H13 (x02,x03) | written from the notes |
| `revepy3-h14` | REVEPY3 H14 (k10a,k10c) | written from the notes |
| `revepy3-h15` | REVEPY3 H15 (k11a,k11b) | written from the notes |
| `revepy3-h16-m05` | REVEPY3 H16 (m05) | written from the notes |
| `revepy3-h16-f05` | REVEPY3 H16 (f05) | written from the notes |
| `revepy3-h17-t07` | REVEPY3 H17 (t07) | written from the notes |
| `revepy3-h18-k13` | REVEPY3 H18 (k13) | written from the notes |
| `revepy3-h19-t08` | REVEPY3 H19 (t08) | written from the notes |
| `cls-lazy` | PY-C lazy | written for this unit |
| `cls-order` | PY-C order | written for this unit |
| `cls-deferred` | PY-C deferred | written for this unit |
| `cls-dead` | PY-C dead | written for this unit |
| `cls-startup-click` | PY-C startup-click | written for this unit |
| `cls-startup-typer` | PY-C startup-typer | written for this unit |
| `cls-startup-fastmcp` | PY-C startup-fastmcp | written for this unit |
| `cls-dynamic` | PY-C dynamic | written for this unit |
| `cls-vendored` | PY-C vendored | written for this unit |
| `cls-ident` | PY-C ident | written for this unit |
| `cls-targets` | PY-C targets | written for this unit |
| `cls-matching` | PY-C matching | written for this unit |
| `cls-typer-single` | PY-C typer-single | written for this unit |
| `cls-inputs` | PY-C inputs | written for this unit |
| `cls-range-ea2` | PY-C range-ea2 | written for this unit |
| `cls-mcp2-basic` | PY-C mcp2-basic | written for this unit |
| `cls-fastmcp3-decorator-mode` | PY-C fastmcp3-decorator-mode | written for this unit |
| `cls-guard-imported` | PY-C guard-imported | written for the claim pass (main guard per program) |
| `cls-guard-reversed` | PY-C guard-reversed | written for the claim pass (main guard per program) |
| `cls-guard-spec` | PY-C guard-spec | written for the claim pass (main guard per program) |
| `cls-reflective-unrun` | PY-C reflective-unrun | written for the recovery rows (unit PF1) |
| `cls-reflective-membership` | PY-C reflective-membership | written for the recovery rows (unit PF1) |
| `cls-guard-ne` | PY-C guard-ne | written for the recovery rows (unit PF1) |
| `cls-typer-annotated` | PY-C typer-annotated | written for the recovery rows (unit PF1) |
| `cls-typer-annotated-default` | PY-C typer-annotated-default | written for the recovery rows (unit PF1) |
| `cls-noeffect-click` | PY-C noeffect-click | written for the recovery rows (unit PF1) |
| `cls-noeffect-mcp` | PY-C noeffect-mcp | written for the recovery rows (unit PF1) |
| `cls-noeffect-fastmcp` | PY-C noeffect-fastmcp | written for the recovery rows (unit PF1) |
| `cls-typer-optional` | PY-C typer-optional | written for the optional typer parameter row |
| `cls-reach-import-literal` | PY-C reach-import-literal | written for the reach row of PYG-309 |
| `cls-reach-fresh-dict` | PY-C reach-fresh-dict | written for the reach row of PYG-308 |
| `cls-reach-import-repo` | PY-C reach-import-repo | near miss of the reach row of PYG-309 |
| `cls-reflect-modules` | PY-C reflect-modules | written for the startup reflection rows |
| `cls-reflect-modules-claims` | PY-C reflect-modules-claims | near miss of the startup reflection rows |
| `cls-reflect-hook` | PY-C reflect-hook | written for the startup reflection rows |
| `cls-reflect-hook-claims` | PY-C reflect-hook-claims | near miss of the startup reflection rows |
| `cls-reflect-exec` | PY-C reflect-exec | written for the startup reflection rows |
| `cls-reflect-globals` | PY-C reflect-globals | written for the startup reflection rows |
| `cls-reflect-globals-claims` | PY-C reflect-globals-claims | near miss of the startup reflection rows |
| `cls-wraps-asyncio` | PY-C wraps-asyncio | written for the inlined-helper row |
| `cls-wraps-tracked` | PY-C wraps-tracked | written for the inlined-helper row |
| `cls-wraps-click` | PY-C wraps-click | written for the inlined-helper row |
| `cls-wraps-fastmcp` | PY-C wraps-fastmcp | written for the inlined-helper row |
| `cls-wraps-near` | PY-C wraps-near | near miss of the inlined-helper row |
| `cls-cli-async` | PY-C cli-async | near miss of the inlined-helper row |
| `cls-typer-path` | PY-C typer-path | written for the typer and click parameter rows |
| `cls-typer-enum` | PY-C typer-enum | written for the typer and click parameter rows |
| `cls-typer-literal` | PY-C typer-literal | written for the typer and click parameter rows |
| `cls-typer-literal-l3` | PY-C typer-literal-l3 | near miss of the parameter rows |
| `cls-click-flags` | PY-C click-flags | written for the typer and click parameter rows |
| `cls-typer-flags` | PY-C typer-flags | written for the typer and click parameter rows |
| `cls-typer-flag-nonbool` | PY-C typer-flag-nonbool | near miss of the parameter rows |
| `cls-typer-single-maybe` | PY-C typer-single-maybe | written for the typer shape row |
| `shape-rebind` | PY-S rebind | written for the review of the parameter annotations |
| `shape-builtin` | PY-S builtin | written for the review of the parameter annotations |
| `shape-global` | PY-S global | written for the review of the parameter annotations |
