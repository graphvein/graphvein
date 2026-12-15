# Entry points in Python: click, typer, the MCP Python SDK and fastmcp

T104 (ADR 0103 and its Revisions 1 to 5). The shared record shapes,
identities and diagnostic codes are rows EF-1..EF-18 of
[entry-points.md](entry-points.md); this file is the Python family's claim
table: `click` (framework `click`), `typer` and `typer-slim` (framework
`typer`), the MCP Python SDK `mcp` (library `mcp_python`: `FastMCP` of
`mcp.server.fastmcp` in 1.x, `MCPServer` in 2.x) and `fastmcp` with
`fastmcp-slim` (library `fastmcp`). Files of the language `python`
(`.py`; `.pyi` stubs are never run) are read; the family declares both
transports read (`entrypoint.MarkTransportRead("python", cli, mcp)`), and
the six packages are on the read list of
[frameworks-not-read.md](../../extract/frameworks-not-read.md) (rows
FN-F75..FN-F79 and FN-F88 retired).

Code: `internal/extract/entry/pass_python.go` (`PythonTable`,
`PythonInferred`, programs), `pass_python_eval.go` (the evaluator),
`pass_python_lib.go` (what the read library members do and the accepted
shapes), `pass_python_emit.go` (closed world and records),
`pass_python_versions.go` (version selection) and
`pass_python_runtime.go` with `pass_python_runtime_data.go` (the runtime
audit's classes, generated) over the cached entry syntax
(`PythonFacts.Entry`, payload version 6; the capture is
`internal/lang/python/entry*.go`). Which value is a library object, which
file a program runs and what a call does are decided at link time;
nothing is executed.

## Versions

The rows apply at the releases the library API audit read (every
non-prerelease, non-yanked release in the ranges): click 8.1.0..8.5.1,
typer 0.9.0..0.29.2 (typer-slim carries the same package), mcp
1.17.0..1.30.0 and 2.0.0..2.3.0, fastmcp 2.14.0..2.14.7, 3.0.0..3.4.11
and 4.0.0..4.2.5 (fastmcp-slim from 3.3.0). Each library's releases fall
in behaviour lines (click CK-L1..CK-L5, typer TY-L1..TY-L5, mcp
MC-L1..MC-L4 and MV-L1..MV-L3, fastmcp MF-L1..MF-L9; section "API
audit").

The version of a library for a program is read from the project of the
program's entry file (the nearest `pyproject.toml` above it that declares
the distribution in `[project] dependencies` or the default dependency
group `dev`; toolchain rows GPY-22..GPY-31; "fact" names the fact-tier
mode, as shipped every record is inferred, section "Tiers and
assumptions"):

| declaration and lock | tier |
|---|---|
| a fresh `uv.lock` covering the project (its own lock naming it as the editable or virtual root, a workspace root's lock listing it as a member, or a virtual workspace root's own lock for the root's dependency groups, recorded under `[manifest.dependency-groups]`) that locks the library, every code-carrying distribution from the default registry `https://pypi.org/simple`, at an audited release | fact (`version_basis: lockfile`) |
| the same lock, a release after the newest audited release of a line's minor (typer 0.29.3, fastmcp 4.2.6) | inferred, EA-2 naming the line's newest audited release |
| no lock read; a specifier bounded above, admitting at least one audited release, all of them in one line, and no release outside that line but patch releases of the line's newest audited minor (`mcp>=1.28.0,<1.31`, `click==8.5.1`) | inferred, EA-2 (`version_basis: manifest_range`) |
| a range spanning a behaviour change, unbounded above, admitting no audited release, `===`, a marker other than `python_*`, a direct reference, an extra or non-default group only, `tool.uv.sources` naming the library, another registry, an override or constraint without a fresh lock, a lock that does not cover the project or locks the library in two lines | unknown: nothing of the library is claimed for the program |
| a stale lock (the `requires-dist` it records for the project differs from the declared specifier) | not read: the range decides |

What else the behaviour depends on (API audit): typer before 0.26
(TY-L1..TY-L4) builds on the installed click, whose version must be
proven too (a range or lock as above, or, when the project does not
declare click, the release the fresh lock that pins typer pins; EA-2 when
either is EA-2); mcp
MC-L1 and MC-L2 import only with pydantic below 2.14.0, which only a lock
proves. `poetry.lock`, `pdm.lock`, `pylock.toml` and requirement files are
not read.

## Proof rules

- A program is one process: each console or gui script of an installed
  project (`[project.scripts]`, `[project.gui-scripts]`; Poetry's table
  only under poetry-core without `[project]` scripts; a project is
  installed unless `tool.uv.package = false`; GPY-3, GPY-4, GPY-8), whose
  wrapper imports the module (after its parent packages) and calls the
  attribute; and each non-test file with a full capture that is run as
  `__main__` (a package's `__main__.py`, a module with a main guard, a
  PEP 723 script; GPY-5, GPY-6, GPY-40).
- The program runs in evaluation order (section "Rules of Python and its
  packaging implemented by hand"): a module body runs once per program
  where its first import runs, after its parent packages; the module run
  as `__main__` is a module of its own (an import of its name runs the
  file again); statements run in source order, a decorated definition
  applies its decorators bottom-up, a class body runs at definition; a
  call of a repository function runs its body at the call site with the
  arguments bound; a generator or coroutine function runs nothing when
  called; values are abstract (literals, library objects, repository
  functions and modules, unknown).
- A value is a library object only when it comes from an import the
  module resolver proves to be the library outside the repository
  (`Module.External`; a package of the library's name inside the
  repository is not the library, GPY-32) through the rows below. A method
  name alone proves nothing.
- Root events end registration: a click command's or typer app's call or
  `main()` (the parse), `typer.run(f)`, a server's `run(...)`. A
  program's commands are its root's registrations made before its first
  root event; a server's tools those made before `run`. A root event that
  runs for sure ends the program (SystemExit); a conditional one makes
  what follows conditional.
- Blocks are decided where the rows read the condition: the main guard
  (`__name__ == "__main__"`, either operand order, `!=` with `else`) is
  true exactly in the module the program runs as `__main__` and false in
  every imported module, a console script's module included (GPY-7);
  `TYPE_CHECKING` is false (GPY-15); `sys.version_info` comparisons with
  literal tuples are decided at 3.14 (GPY-20); literals decide. A test of
  the main module in any other form (`__spec__`, `__package__`,
  `sys.modules["__main__"]`, `__file__`) makes the program claim nothing.
  A platform test (`sys.platform`, `os.name`, `platform.*`) is not decided
  and what its branches register is not claimed (no platform is
  standing).
- Closed world (rows ECK-U1, ETY-U1, EMC-U1, EMF-U1): every occurrence of
  a module-level name that held a library object, in every module the
  program runs (an import alias of the module included), must be one the
  evaluator read (a receiver of a read member, an argument of a read
  member or of a call the pass cannot follow, an alias binding, a return,
  a binding target). An occurrence in a block no instance of its module
  runs, or in a function nothing names, reads nothing; one in a command's
  or tool's handler runs after the parse (for a server: its tools may
  change while serving, `runtime_changed_unknown`). Any other occurrence
  makes the object unread: its command and the commands below it, or
  every tool of its server, are not claimed. A store into a library
  object, into a library's own classes (`click.Group.command_class = ...`)
  or rebinding a module attribute that held one from another module, a
  star import of its module, and a refused grammar form in its module make
  it unread; a reflective form in code the program runs or may run (`exec`,
  `eval`, `globals()`, `vars()`, `sys.modules`, `__dict__`, `import
  __main__`, frames, the object graph, imports by computed name,
  3-argument `type`) makes every object unread (visible: refused in both
  tiers), except the forms rows EPY-R1 to EPY-R4 bound (`sys.modules`,
  meta-path finders and path hooks, `exec`/`eval` with a namespace,
  `globals()`, `vars()`, `locals()`), which on targets the pass cannot
  identify put every record of the program on EA-1 and refuse only when
  they reach what the claims depend on; one in a function the evaluator does not
  run is reached only through calls it cannot follow (conditional in the
  fact tier, EA-5 in the inferred tier); one in a block no instance of its
  module runs reaches nothing. Reach rows bound three forms, which reach
  no module or object of the program: a membership test `name in
  sys.modules` (or `not in`) yields a boolean, and the branches it decides
  are conditional (the capture leaves no PYG-308 marker on `sys.modules`
  there); `importlib.import_module`, `import_module` or `__import__` with
  a literal absolute module name that the module resolver proves outside
  the repository and that is no admitted library reads as the plain
  import (the imported dependency's code is a call the pass cannot
  follow, EA-5); the `__dict__` of a call of `logging.makeLogRecord`,
  `logging.LogRecord`, `types.SimpleNamespace` or `argparse.Namespace`
  (named through plain module-level imports of a module outside the
  repository) whose arguments are all literals is the namespace of a
  fresh object holding only those literals. A relative or computed name,
  a repository module or an admitted library, a non-literal argument, or
  any other reflective form keeps the refusal (or moves to EA-1 under
  rows EPY-R1 to EPY-R4). A reflective call with a literal
  name (`getattr(x, "name")`) reads as the plain form: a library object or
  a module holding one handed to it is unread. An import the module
  resolver does not decide makes the objects of every repository module
  it may name unread.
- A registration is conditional (`conditional: true`) when it runs in a
  branch, a loop, a `try`, `with` or `except` block, a lazily evaluated
  operand, a comprehension, after a step that may end the program (a
  conditional raise or exit, an assert, a standard-library call the
  runtime audit classes as may-raise or may-block), or below a
  conditional registration or root event. In the fact tier it is also
  conditional when a call the pass cannot follow ran before it; the
  inferred tier states it unconditional under EA-5.
- Dispatch (which function runs for a command path) rests on EA-6: the
  arguments the program parses are the ones its user gave. The fact tier
  states a command's existence, path, hidden and deprecated flags and
  conditionality, with `handler: unproven` and `runnable_unknown`; the
  inferred tier refines the record with its handler under EA-6. A visible
  write of the arguments (`sys.argv` stores, list methods, through
  `os.sys`), a parse of a vector or `standalone_mode=` leaves every
  handler unproven in both tiers (GPY-34). A group callback above a
  command that runs anything but `print` (it may exit or invoke another
  command before the subcommand) leaves the handlers below it unproven.
- A public method of a read object that the API audit classes no-effect
  (`entry.PythonNoEffectMethods`, a table generated from the audit: 152
  members, of which the rows read 100 as registering, renaming and
  removing nothing at every release of the program's line and 52 refuse)
  leaves the claims as they are; its arguments are not checked, so what
  follows the call is conditional. One absent at a release of the
  program's line makes the object unread.
- Startup checks (ECK-E3, ETY-E2, EMC-P3, EMF-P3) are decided by the
  accepted shapes (section "Accepted shapes"): a proven failure (a name
  given twice, a bare `@mcp.tool` of the SDK, a tool parameter starting
  with `_` under the SDK, a click decorator on a command, `.command` on a
  click command) ends the program at import and nothing of it is claimed;
  a check outside the shapes leaves every handler of the program unproven
  in both tiers (a failing check anywhere ends the program; EA-3 is not
  admitted for a handler: the round-0 probes show failing checks in
  visible code).

## Claim contract

### click (ECK)

| id | form | claim | refusal / unknown |
|---|---|---|---|
| ECK-V1 | the click version of the program (section "Versions") | `version_basis`; names per line | unknown: nothing of click in the program |
| ECK-K1 | `@click.command(...)` / `@click.group(...)` (bare or called; `click.decorators.*`) on a function, read keywords `name`, `help`, `short_help`, `epilog`, `hidden`, `deprecated`, `no_args_is_help`, `add_help_option`, `options_metavar`, `context_settings` (a literal dict of help and terminal keys), for groups `invoke_without_command`, `chain=False`, `subcommand_metavar` | a command or group object; name = the literal first argument or `name=`, else the function name lower-cased with `_` -> `-` and, from 8.2 (CK-L3..CK-L5), one trailing `-command`, `-cmd`, `-group`, `-grp` removed; an empty literal is the derived name before 8.2 and empty (not claimed) from 8.2 | a non-literal name, a decorator below that is not click's (the name is not known); another keyword, `cls=`, a positional `cls`, `**kwargs`, a chain group: the object is unread |
| ECK-K2 | the root: the object a console script names (`program` = the script name), or called (`cli()`, `cli.main()`) in code that runs as the program's main module | the root record (path empty), `program_file` the module run or imported first | any argument but a literal `prog_name`, `standalone_mode=`: dispatch unproven (GPY-34); not the root of any program: not claimed |
| ECK-R1 | `hidden=`, `deprecated=` literals (a nonempty string counts as deprecated) | `hidden`, `deprecated` | non-literal: `hidden_unknown`, `deprecated_unknown` |
| ECK-C1 | `@grp.command(...)`, `@grp.group(...)` (bare or called) with `grp` a proven group | a child named as ECK-K1, `has_subcommand` (evidence: the decorator) | `.command` on a command that is no group: a crash at import (nothing claimed) |
| ECK-C2 | `grp.add_command(cmd)`, `grp.add_command(cmd, "n")`, `name="n"` with `cmd` a proven command | the child under the literal name, else its own name (`name or cmd.name`) | `cmd` not proven or other arguments: the group is unread |
| ECK-H1 | a command's decorated function (click's own parameter and pass decorators kept), dispatch under EA-6, no group callback above that runs code | `exposes_cli_command` in the inferred tier; `runnable` true for a command, `invoke_without_command` (literal) for a group; a group without it `handler: none` | fact tier, a decorator below that is not click's (outside row EPY-W1), an undecided check, a changed argument vector, a callback above that runs code, a coroutine or generator function (click and typer drop what the callback returns: its body never runs): `handler: unproven`, `runnable_unknown` |
| ECK-P1 | two registrations of one name on one group | the later wins (`commands[name] = cmd`): one record, at the later registration | a later conditional registration of the name, a registration of unknown name after it: `handler: unproven` |
| ECK-E3 | click's parameter decorators (`option`, `argument`, `version_option`, `help_option`, `confirmation_option`, `password_option`) | checks at decoration decided by the accepted shapes | outside the shapes: every handler of the program unproven |
| ECK-U1 | an occurrence the closed world does not read, a store into the object or click's classes, a reflective form, a decorator above a registration, a star import of its module | the object and the commands below it are not claimed | always |
| ECK-D | anything else (`click.Command(...)`/`click.Group(...)` constructors, `CommandCollection`, Flask's `AppGroup`, entry-point plugins, commands made in functions no program runs) | nothing | always |

### typer (ETY)

| id | form | claim | refusal / unknown |
|---|---|---|---|
| ETY-V1 | the typer version of the program (and click's before 0.26) | `version_basis`; sub app handling per line | unknown: nothing of typer in the program |
| ETY-K1 | `typer.Typer(...)` with keywords `name`, `help`, `epilog`, `short_help`, `hidden`, `deprecated`, `no_args_is_help`, `invoke_without_command`, `add_completion`, `rich_markup_mode`, `rich_help_panel`, `pretty_exceptions_*`, `add_help_option`, `options_metavar`, `callback` | an app; a group node's identity at the constructor | another keyword (`cls=`, `chain=`, `context_settings=`, ...), a positional argument: the app is unread |
| ETY-K2 | the root: the app a console script names, or `app()` in code that runs as the main module; `typer.run(f)` | the root; `typer.run` makes a one-command program whose handler is `f` | as ECK-K2 |
| ETY-R1 | `@app.command()`, `@app.command("n")`, `@app.command(name="n")` on a function, read keywords `help`, `epilog`, `short_help`, `hidden`, `deprecated`, `no_args_is_help`, `rich_help_panel`, `add_help_option`, `options_metavar` | a command; name = literal, else (also `None` or `""`) the function name lower-cased with `_` -> `-` (typer removes no suffix) | a non-literal name: a command of unknown name (siblings before it uncertain); a bare `@app.command`, `cls=`, another keyword: the app is unread |
| ETY-R2 | `@app.callback(...)` (the last one), `typer.Typer(callback=f)`, `add_typer(sub, callback=f)` | the group's handler by typer's priority (add_typer, @callback, the constructor; `None` counts: no callback); flags `hidden`, `deprecated`, `invoke_without_command` by the same priority | `@app.callback(name=)` (differs by line), a conditional callback: the app is unread |
| ETY-R3 | `app.add_typer(sub, name=...)` with `sub` a proven app | a child group named by the first level that gives a name (`add_typer`'s, `Typer(name=)`; `None` counts as given and names nothing); nameless: its solved entries merged into the level at the `add_typer` position (TY-L3..TY-L5), dropped (TY-L2) | nameless at TY-L1 (named from the callback): a child of unknown name; `sub` not proven: the app is unread |
| ETY-R4 | `get_command`'s shape: a root app with exactly one command registered unconditionally, no callback and no sub app is that command; otherwise a group | single: the root record is that command (path empty); a registration made after a call the pass cannot follow settles the shape under EA-5 in the inferred tier (the call registers nothing), as conditionality does; a registration conditional only by an earlier step that may end the program (a standard-library call the runtime audit classes may-raise or may-block) settles it too (if the step ends the program, nothing is parsed) | a shape that depends on a registration in a branch, loop, `try` or conditional caller (or, in the fact tier, on one after a call the pass cannot follow): nothing of the app |
| ETY-R5 | `hidden=`, `deprecated=` literals on commands and groups | `hidden`, `deprecated` | non-literal: `hidden_unknown`, `deprecated_unknown` |
| ETY-H1 | the command's function, a group's callback with `invoke_without_command=True`, `typer.run`'s function, dispatch under EA-6 | `exposes_cli_command` in the inferred tier; a group without a runnable callback `handler: none` | as ECK-H1 |
| ETY-P1 | the entries of one level as typer builds its dict: commands in registration order, then sub apps in `add_typer` order, a merged sub app's entries at its position | the last assignment of a name wins | a later conditional entry of the name, an entry of unknown name after it: `handler: unproven` |
| ETY-E2 | typer's parameter building at `get_command` | decided by the accepted shapes | outside the shapes: every handler of the program unproven |
| ETY-U1 | as ECK-U1 | the app and everything below it are not claimed | always |
| ETY-D | anything else (`typer.main.get_command` calls, apps with nothing registered and no root) | nothing | always |

### MCP Python SDK (EMC)

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EMC-V1 | the mcp version of the program (pydantic for MC-L1, MC-L2) | `version_basis` | unknown: nothing; `FastMCP` of `mcp.server.fastmcp` at a 2.x line or `MCPServer` at a 1.x line: the import fails, nothing |
| EMC-K1 | `FastMCP(...)` of `mcp.server.fastmcp` (1.x), `MCPServer(...)` of `mcp.server.mcpserver` or `mcp.server` (2.x), a name and keywords `instructions`, `version`, `website_url`, `icons`, `host`, `port`, `log_level`, `debug`, `json_response`, `stateless_http`, `mount_path`, `sse_path`, `message_path`, `streamable_http_path`, `dependencies`; `lifespan=` a repository function (read as code that runs while serving; a use of the server parameter it is handed marks the tools `runtime_changed_unknown`) | a server | `tools=`, `middleware=`, `auth=`, another keyword, a lifespan that is no repository function: the server's tools are not claimed |
| EMC-K2 | the server's `run(...)` in code the program runs | its tools are served by the program | no run: no tool claimed |
| EMC-R1 | `@mcp.tool(...)`, `mcp.tool(...)(f)`, `mcp.add_tool(f, ...)`, keywords `name`, `title`, `description`, `annotations` (`ToolAnnotations(...)` or a literal dict), `structured_output`, `meta`, `icons` | a tool named by the literal name, else the function name; `title`; `read_only`, `destructive` from literal `readOnlyHint`, `destructiveHint` | a bare `@mcp.tool`: TypeError at import (nothing claimed); another keyword: the server's tools are not claimed; a non-literal title: `title_unknown` |
| EMC-R2 | `@mcp.resource`, `@mcp.prompt`, `@mcp.custom_route`, `@mcp.completion` | no tool (no effect) | - |
| EMC-H1 | the decorated or added function, every check decided | `exposes_tool` (fact when the version is) | an undecided check, a duplicate, a tool table that may change while serving: `handler: unproven` |
| EMC-P1 | two registrations of one name | the first wins (the tool manager keeps it): one record, at the first | a registration of unknown name before it: `handler: unproven` |
| EMC-P3 | the SDK's schema checks at registration | a parameter starting with `_` fails at every line (nothing claimed); the accepted shapes pass | outside the shapes: every handler of the program unproven |
| EMC-U1 | as ECK-U1; a library member that hands back the server or the request context (`Context`) imported by the program | the server's tools are not claimed; with a context: `runtime_changed_unknown`, handlers unproven | always |
| EMC-D | anything else (the low-level `Server` with its own `call_tool` handler, servers built in functions no program runs) | nothing | always |

### fastmcp (EMF)

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EMF-V1 | the fastmcp version of the program | `version_basis` | unknown: nothing |
| EMF-K1 | `FastMCP(...)` of `fastmcp` or `fastmcp.server` with the keywords of EMC-K1 | a server | `tools=`, `middleware=`, `auth=`, `providers=`, `transforms=`, `include_tags=`, `exclude_tags=`, another keyword: the server's tools are not claimed |
| EMF-K2 | the server's `run(...)` in code the program runs | its tools are served | no run: no tool claimed |
| EMF-R1 | `@mcp.tool`, `@mcp.tool()`, `@mcp.tool("n")`, `@mcp.tool(name=...)`, `mcp.tool(f, name=...)`, keywords `name`, `title`, `description`, `annotations`, `tags`, `meta`, `icons` | a tool as EMC-R1 | the value the decorator returned used anywhere (a FunctionTool in 2.x, chosen by a setting in 3.x, the function in 4.x: `disable()`, a decorator above): the server's tools are not claimed; `add_tool`, `mount`, `import_server`, `add_middleware`, `add_provider`, `remove_tool`, `disable`, another keyword (`enabled=`, `version=`, `output_schema=`, ...): the server's tools are not claimed |
| EMF-R2 | `@mcp.resource`, `@mcp.prompt` (bare or called) | no tool | - |
| EMF-H1 | as EMC-H1 | `exposes_tool` | as EMC-H1 |
| EMF-P1 | two registrations of one name | the later replaces the earlier (`on_duplicate` default): one record, `handler: unproven` | always unproven |
| EMF-P3 | fastmcp's parsing at registration | the accepted shapes pass | outside the shapes: every handler of the program unproven |
| EMF-U1 | as EMC-U1 (`get_server`, `get_context`, `CurrentFastMCP`, `Context`) | as EMC-U1 | always |
| EMF-D | anything else | nothing | always |

### Recovery rows shared by the families (EPY)

Forms the four families share: startup reflection on targets the pass
cannot identify (moved to EA-1 instead of refused, as TypeScript's rows
TSS-B3 and TSS-B4 are), repository decorators that pass a function
through (`functools.wraps`), and parameter forms of typer and click. A
form outside a row keeps the refusal or the undecided check it had.
"The claims depend on" names the repository modules that bind a library
object, hold a registration site, a handler, a callback or a lifespan of
one, and every module whose first import in the program led to one of
them, up to the program's own module; "names" a module means a literal
string that is its dotted name, that of a package above it, or a package
prefix ending in a dot.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EPY-R1 | in code the program runs, a store or delete of `sys.modules[k]` (also `pop`, `setdefault`, `__setitem__`, `__delitem__`), a read (`sys.modules[k]`, `get`, `__getitem__`, `__contains__`), with `k` a literal, `__name__` or a name the pass does not identify | every record of the program names EA-1 ("The program does not change its commands, tools or the library's objects through reflection or code built at run time"); the sites are cited in the pass's trace | a write whose key, or for a key the pass does not identify any string literal of the writing function, the functions it is written in and its module's body, names the main module, an admitted library's module, or a module the claims depend on or a package above one; a read whose key names the main module, a library's module or a module binding a library object; any other use of `sys.modules` (iterated, handed on, `update`, `clear`, through an alias or `os.sys`); an occurrence the walk cannot place: the program claims nothing, in either tier |
| EPY-R2 | a meta-path finder or path hook installed in code the program runs (a `sys.meta_path` or `sys.path_hooks` method call, a store into them) | every record of the program names EA-1 | a string literal of the installing function, the functions it is written in, its module's body or the finder's class (when the argument is an instance of a repository class made there) that names the main module, a library's module, or a module the claims depend on or a package above one: the program claims nothing |
| EPY-R3 | `exec` or `eval` in code the program runs, with a namespace built for the call (PYG-306) or the module's own (PYG-305) | every record of the program names EA-1 | the module's own namespace (the default, `globals()`, `vars()`, `locals()`) in a module the claims depend on or one binding a library module, member or object: the program claims nothing |
| EPY-R4 | `globals()`, `vars()` or `locals()` without an argument in code the program runs: a write (a subscript store or delete, a changing method, the namespace handed on) or a read (a subscript, `get`, `keys`, `items`, `values`, `copy`, a membership test) of the module's namespace; `locals()` and `vars()` in a function (its own namespace, PEP 667); `vars(x)` of a name | every record of the program names EA-1 | a write in a module the claims depend on or one binding a library module, member or object; a read in a module binding a library object; `vars(x)` of a name bound to a library object or to a module binding one, or of an expression: the program claims nothing |
| EPY-W1 | a repository decorator of the registered function's own module, `def d(f)` whose body is only local imports of standard-library modules, `@functools.wraps(f)` (or `wraps` from functools) on a wrapper `def w(*args, **kwargs)`, and `return w`; the wrapper calls `f(*args, **kwargs)` exactly once, in its body or a `try` body, with no return or raise before the call outside an except or finally clause, and uses `f`, `args` and `kwargs` nowhere else (`f.__name__`, `__qualname__`, `__doc__`, `__module__` read) | the command or tool keeps the function's name, parameters (the libraries read the signature through `__wrapped__`) and handler: plain when the wrapper is `return f(*args, **kwargs)`, `return await f(*args, **kwargs)` or `return asyncio.run(f(*args, **kwargs))` and nothing else; with other code around the call the handler names EA-5 | click and typer: a coroutine function the wrapper does not run with `asyncio.run`, an async wrapper; mcp and fastmcp: a wrapper and function that differ in being coroutine functions or an `asyncio.run` wrapper: `handler: unproven`; a decorator outside the form: the function's name and identity are not known (as before) |
| EPY-P1 | a typer parameter annotated `pathlib.Path` (plain, in `Optional[...]`/`... \| None` or `Annotated[...]`), its default a string literal (or `None` when optional) | the parameter passes typer's building (a `click.Path`) at every admitted line | any other default: the check is undecided |
| EPY-P2 | a typer parameter annotated with a repository Enum class of the module's scope (one base `enum.Enum`, `enum.StrEnum` or the pair `str, enum.Enum` bound to the standard library, no keywords or decorators, a body of string literal assignments only), its default a member (`E.name`), a member's value or `None` when optional | the parameter passes (a Choice of the members' values) at every admitted line; a class whose one base is `enum.Enum` (no `str` mixin) only at TY-L4 and TY-L5 (before typer 0.20 its member default is rejected at the parse) | another class (an int Enum, methods, a base the rows do not read), a plain `enum.Enum` at TY-L1 to TY-L3: undecided |
| EPY-P3 | a typer parameter annotated `typing.Literal` of string literals at the lines TY-L4 and TY-L5 (typer reads Literal from 0.19.0), its default one of the values | the parameter passes (a Choice) | the lines TY-L1 to TY-L3 (typer before 0.19 raises RuntimeError at `get_command`): undecided |
| EPY-P4 | a boolean option declared with its off switch after one `/` (`--force/--no-force`, `-v/-q`): typer.Option on a `bool` parameter; click.option with `is_flag` absent or true, no `type`, a boolean default or none | the option passes (a boolean flag with secondary options) | `/` on a non-boolean option (click raises TypeError: a secondary flag of a non-boolean flag; typer's own click copy from 0.26 accepts it, left undecided at every line), `is_flag=False`, a type: undecided |
| EPY-D | anything else of these forms | as the rows above leave it | always |

### Family attributes

`program_file` (the repository path of the module a program runs as
`__main__`, or of the module a console script names; identifies the
program beside `program`), `hidden_unknown`, `deprecated_unknown`,
`runnable_unknown` on `cli_command`; `runtime_changed_unknown` and
`title_unknown` on `mcp_tool`. Records are made per program: a module two
programs run gives each its own records (`@2` identities, EF-3).

### Tests

`TestEntryTables` keeps `PythonTable` and the rows above 1:1;
`TestEntryRound0Py` (two parts, `internal/index/entrypy/shard1` and
`shard2`) checks the 137 round-0 probes in the fact tier, the inferred
tier and the table as shipped, each in the fact-tier mode, and as shipped
(no record a fact, each naming EA-3 and EA-7); `TestEntryPyRecoveryRows`
that the probes of the recovery and reach rows (EPY rows included, with
the assumption they name) claim what the oracle observed; `TestEntryPyMainGuard` the main guard forms per program;
`TestEntryPyFactTier` the fact and inferred tiers on a locked project
(fact-tier mode); `TestEntryPyInferredOnly` the same project as shipped; `TestEntryAPIAuditPyPrograms` one generated
program per refused or no-effect member of the read objects (a refused
member leaves the object unclaimed, none adds or changes a claim) and
`TestEntryGrammarAuditPyPrograms` one per reflective form;
the private audit test `TestPyRuntimeTable` that the runtime table
equals the runtime audit;
`TestPyVersionSelection` the version rows.

## Payload

The pass reads `PythonFacts.Entry` (payload version 6): every Python file
that imports a library (or is a `__main__.py`, has a main guard or a
PEP 723 block) keeps a full record; every other file keeps a lite record
with the same lists (records, blocks, bindings, calls, stores, raises,
returns, uses, flow, imports, refusals), read when a program runs it.
Version 2 keeps a lite record's expression trees and call arguments at
full depth (version 1 cut them at depth 4 and one level): an occurrence
the closed world must check sits in a module without a library import as
often as in one with it. Version 3 marks a `__name__ != "__main__"` test
as the main guard gate and leaves no PYG-308 marker on `sys.modules` as
the right operand of a membership test. Version 4 leaves out what no
consumer reads (the statement flow, block spans, class bases, keywords,
type parameters and members, a raise's cause); spans are 32-bit and the
strings interned (also when a payload is read back from the fact cache).
Version 5 keeps a class's bases and keywords again (row EPY-P2 reads an
Enum class's bases). Version 6 keeps everything version 4 left out again
(the statement flow, block spans, class type parameters and members, a
raise's cause): the payload keeps what the Go and TypeScript payloads
keep, whether or not a row reads it yet, and memory is bounded by when
payloads are held instead. The index leaves every Python payload in the
fact cache (a parsed file's staged row, a replayed file's cached row,
ADR 0094 Revision 2); the pass reads each one once for its checks and
its list of programs, keeping only the gates and the imported names, then
again when a program runs the file, and keeps the payloads of the most
recently run files between programs up to 64 MiB of encoded rows.
Measured on langflow, fastapi and polar (peak index RSS with and without
the cut): see section "Corpus runs".

The pass's output is kept in the shared entry point cache (ADR 0006
Revision 1): its view is the Python facts of every file, the module
resolver and what it is built from (every source path, the bytes of the
`pyproject.toml` files, the unread paths and every directory the scan
walked, since an empty directory is a namespace package), the bytes of
the Python sources, `pyproject.toml`, `setup.py`, `setup.cfg` and
`uv.lock` files, the test rules, and its own data (the payload version,
`PythonInferred`, `PythonStanding`, the fact tier switch, the member and
runtime tables); a re-index whose view is unchanged replays the stored
records, and the files it replays leave the payload undecoded (the pass
reads it back per file when it runs).

## Tiers and assumptions

**Python has no fact tier in v0.4.1** (developer decision 2026-12-10;
ADR 0103 Revision 5). Python follows TypeScript's path: every
`cli_command` and `mcp_tool` record of this family, and its
`exposes_cli_command`, `exposes_tool` and `has_subcommand` edges, is
inferred: it names EA-3 and EA-7 always (`entry.PythonStanding`), plus
every other assumption the rows name for it (EA-1, EA-2, EA-5, EA-6).
What the pass refuses still refuses (visible reflective forms, refused
grammar and API forms, undecided startup checks leave handlers
unproven); what this file calls a fact is shown as inferred with the
same content; no fact run splits a record, so no record of this family
carries a refinement (row EF-18). Why: Python's module loading,
launchers and packaging vary as TypeScript's do (`.pth` files,
`sitecustomize`, import hooks, editable installs, launchers outside the
closed list), so what runs is the source's reading only under EA-7. A
Python fact tier is a backlog item, not part of any v0.4.x release. The
fact tier's code stays in place behind a switch
(`entry.SetPythonFactTier`, off as shipped): round 0 runs it in a
"fact-tier" mode, so the rows keep their meaning and checks, and checks as
shipped that no record of this family is a fact and that every one names
EA-3 and EA-7. The rest of this file describes the two tiers as the
fact-tier mode reads them. The CLI and MCP tabs of a Python repository
show the empty fact state of row EF-126 ("no fact" with the inferred
count), and the inferred-only note says that Python has no fact tier.

### Standing premise

EP-1 (row EF-38) covers, for Python: the files parse under CPython 3.14,
the imports the rows read resolve and load, `pyproject.toml` and
`uv.lock` are valid for the installer, and the console scripts and `-m`
targets name importable modules.

### Assumptions

| id | Python detail |
|---|---|
| EA-1 | every record of a program whose startup code runs a form of rows EPY-R1 to EPY-R4 on a target the pass cannot identify (`sys.modules` reads and writes, meta-path finders and path hooks, `exec`/`eval` with a namespace, `globals()`, `vars()`, `locals()`); such a form that reaches what the claims depend on, frames, `gc`, `__dict__` and imports by computed name refuse in both tiers |
| EA-2 | the release read: a locked release after the newest audited release of its line, or a range inside one line (section "Versions") |
| EA-3 | every record (the program starts: its own startup code and the libraries' checks at startup run without error); a startup check the accepted shapes leave undecided still leaves the program's handlers unproven | Repository code the libraries run while they build or check the commands counts as the program's own startup code: click's parameter `callback`s and the `convert` method of a custom parameter type (run at parse time, before the handler), and typer's evaluation of the parameter annotations and defaults when it builds the command. The pass reads the annotation shapes of the parameter rows (names bound once in the module, review finding PV-A1); it reads no callback or conversion code, which rests on EA-3.
| EA-4 | not admitted: middleware, providers and transforms leave the server's tools unclaimed |
| EA-5 | a call the pass cannot follow (a dependency, a stdlib module the runtime audit does not list, a class call) returns normally and does not register, rename or replace commands or tools; a library object handed to one; the handler of a function passed through a repository decorator whose wrapper runs other code around the call (row EPY-W1) |
| EA-6 | dispatch: the program's arguments are the user's (no `.pth`, `sitecustomize`, wrapper or launcher outside the repository rewrites them, GPY-17) |
| EA-7 | every record: the program runs as its source reads (no `.pth`, `sitecustomize`, import hook, editable install or launcher changes which code runs or in what order) |

### Inferred tier confidence

The evidence bands of [entry-go.md](entry-go.md) ("Inferred tier
confidence") apply, per family and assumption set
(`entry.PythonInferred`, keyed as the Go table, design record D3): 30 or
more adjudicated claims, all correct: `checked`, the Wilson lower bound
capped at 0.9; 5 to 29: `limited`, capped at 0.6; 0 to 4: `unchecked`,
0.3; rounded down to 0.05. A set with an adjudicated wrong claim whose
assumption held is withheld. The counts are those of the adjudication
below; a record takes the lowest confidence and the weakest band of the
sets it names.

| family | set | adjudicated | wrong | evidence | confidence |
|---|---|---|---|---|---|
| click | EA-1 | 0 | 0 | unchecked | 0.30 |
| click | EA-2 | 0 | 0 | unchecked | 0.30 |
| click | EA-3 | 3 | 0 | unchecked | 0.30 |
| click | EA-5 | 0 | 0 | unchecked | 0.30 |
| click | EA-6 | 0 | 0 | unchecked | 0.30 |
| click | EA-7 | 3 | 0 | unchecked | 0.30 |
| typer | EA-1 | 0 | 0 | unchecked | 0.30 |
| typer | EA-2 | 0 | 0 | unchecked | 0.30 |
| typer | EA-3 | 159 | 0 | checked | 0.90 |
| typer | EA-5 | 145 | 0 | checked | 0.90 |
| typer | EA-6 | 35 | 0 | checked | 0.90 |
| typer | EA-7 | 159 | 0 | checked | 0.90 |
| mcp-python | EA-1 | 104 | 0 | checked | 0.90 |
| mcp-python | EA-2 | 0 | 0 | unchecked | 0.30 |
| mcp-python | EA-3 | 104 | 0 | checked | 0.90 |
| mcp-python | EA-5 | 0 | 0 | unchecked | 0.30 |
| mcp-python | EA-6 | 0 | 0 | unchecked | 0.30 |
| mcp-python | EA-7 | 104 | 0 | checked | 0.90 |
| fastmcp | EA-1 | 0 | 0 | unchecked | 0.30 |
| fastmcp | EA-2 | 0 | 0 | unchecked | 0.30 |
| fastmcp | EA-3 | 0 | 0 | unchecked | 0.30 |
| fastmcp | EA-5 | 0 | 0 | unchecked | 0.30 |
| fastmcp | EA-6 | 0 | 0 | unchecked | 0.30 |
| fastmcp | EA-7 | 0 | 0 | unchecked | 0.30 |

### Inferred tier adjudication

Rule D3 of the resume design with the evidence bands, counted per family
and assumption set (a claim counts once in each set it names; sets are not
pooled across families). A claim is an inferred record (no Python record
is a fact, section "Tiers and assumptions"); its inferred edges
(`has_subcommand`, `exposes_cli_command`) are adjudicated with it and not
counted again. The sample is every inferred record and edge of langflow,
polar and fastapi as the table then shipped emits them (every set at 0.3),
and of six further public repositories indexed at a pinned commit: the
MCP servers of mcp-email-server, cve-mcp-server, mcp-musescore,
winremote-mcp and excel-mcp-server gave no claim (a server built from a
`FastMCP` subclass, tools registered through setup functions or chosen
at run time, and forms outside the rows), and modelcontextprotocol/servers
gave the three roots of mcp-server-git's click command (console script,
`python -m mcp_server_git`, the package's `__init__.py` run as the main
module). The developer capped the sample at these nine repositories
(2026-12-14): sets below 30 keep the `limited` or `unchecked` band. No set
needed a random sample: every claim was read. Each claim was decided by
reading the source (never installing or running it): whether the record
is what the program does (the command exists at that path and is
registered on the runs that serve it, the tool is served under that name,
the handler where one is claimed is the function that runs), and
separately whether each named assumption holds there. Where a library
check decides a claim, a synthetic program of the same forms was run
against the locked release (typer 0.24.2 with click 8.4.2, 0.27.1 and
0.29.2; mcp 1.28.1 with pydantic 2.13.4). The per-claim record (corpus,
pin, licence, identity, assumptions, verdict, whether the assumptions
held, file:line citations, reason) stays with the T104 task records
(internal): 266 claims (159 typer, 104 mcp-python, 3 click) and 93 edges
from four repositories, all correct with their assumptions held. The
records of a module two programs run are counted once per program (EF-3,
`@2` identities): langflow's 46 typer claims are 23 commands of the `lfx`
console script and of `python -m lfx`, its 104 tools the 19 tools of the
agentic server and the 33 tools of `lfx-mcp`, each in two programs. No
claim names EA-2 (every version came from a lock at an audited release);
no fastmcp claim was found.

| family | set | adjudicated | correct | wrong, assumption held | Wilson lower bound | evidence | confidence | corpora |
|---|---|---|---|---|---|---|---|---|
| click | EA-1 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| click | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| click | EA-3 | 3 | 3 | 0 | 0.4385 | unchecked | 0.30 | modelcontextprotocol/servers |
| click | EA-5 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| click | EA-6 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| click | EA-7 | 3 | 3 | 0 | 0.4385 | unchecked | 0.30 | modelcontextprotocol/servers |
| typer | EA-1 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| typer | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| typer | EA-3 | 159 | 159 | 0 | 0.9764 | checked | 0.90 | fastapi/fastapi, langflow-ai/langflow, polarsource/polar |
| typer | EA-5 | 145 | 145 | 0 | 0.9742 | checked | 0.90 | fastapi/fastapi, langflow-ai/langflow, polarsource/polar |
| typer | EA-6 | 35 | 35 | 0 | 0.9011 | checked | 0.90 | polarsource/polar |
| typer | EA-7 | 159 | 159 | 0 | 0.9764 | checked | 0.90 | fastapi/fastapi, langflow-ai/langflow, polarsource/polar |
| mcp-python | EA-1 | 104 | 104 | 0 | 0.9644 | checked | 0.90 | langflow-ai/langflow |
| mcp-python | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| mcp-python | EA-3 | 104 | 104 | 0 | 0.9644 | checked | 0.90 | langflow-ai/langflow |
| mcp-python | EA-5 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| mcp-python | EA-6 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| mcp-python | EA-7 | 104 | 104 | 0 | 0.9644 | checked | 0.90 | langflow-ai/langflow |
| fastmcp | EA-1 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| fastmcp | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| fastmcp | EA-3 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| fastmcp | EA-5 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| fastmcp | EA-6 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| fastmcp | EA-7 | 0 | 0 | 0 | - | unchecked | 0.30 | none |

### Inferred tier families

click, typer (with typer-slim), mcp-python (SDK 1.x and 2.x) and fastmcp
(with fastmcp-slim) are counted separately: the startup checks EA-3
covers and the registration patterns EA-5 covers differ by library. EA-4
(middleware) is no set of any Python family.

| family | sets its inferred records can name | withheld | adjudicated claims |
|---|---|---|---|
| click | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 3 |
| typer | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 159 |
| mcp-python | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 104 |
| fastmcp | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 0 |

## Accepted shapes

The checks a library makes at registration or at the parse are not
reproduced in full; a closed list of forms is known to pass at every
admitted line, and every other form is undecided:

- click `option`: string declarations (at least one starting with `-`,
  no `/`, `=` or space), keywords `help`, `envvar`, `metavar` (strings),
  `default` (a string, number, boolean or `None` literal), `required`,
  `show_default`, `hidden` (booleans), `is_flag` (a boolean; with it no
  `type` and a boolean `default`), `type` (`str`, `int`, `float`, `bool`
  of the builtins); `argument`: one identifier declaration, keywords
  `required`, `default`, `type`, `metavar`, `envvar` as for options;
  `help_option`, `confirmation_option`, `password_option` with literal
  arguments; `version_option` with a literal version or package name.
- typer parameters: also `Annotated[T, typer.Option(...)]` or
  `Annotated[T, typer.Argument(...)]` (`typing.Annotated`, T an accepted
  builtin, one metadata item without a default of its own, declarations
  and keywords as below), an optional annotation `T | None`, `None | T`
  or `typing.Optional[T]` (T an accepted builtin) whose default may be
  `None`, and a `typer.Option(...)`/`typer.Argument(...)` default: an
  optional first default (a literal, `None` or `...`), string
  declarations starting with `-` (options), keywords `help`, `envvar`,
  `metavar`, `rich_help_panel` (strings), `show_default`, `hidden`,
  `is_eager` (booleans), `default=`, and `callback` naming an exit
  callback (a function that does nothing or prints and raises
  `typer.Exit`/`SystemExit`: a `--version` option).
- typer parameters also annotated `pathlib.Path`, a repository Enum class
  of string members or (typer 0.19.0 and later) `typing.Literal` of
  strings, with the defaults rows EPY-P1 to EPY-P3 give; boolean options
  of typer and click declared with their off switch (`--x/--no-x`, row
  EPY-P4).
- typer parameters, mcp and fastmcp tool parameters: positional-or-keyword
  or keyword-only parameters only (no `*args`, `**kwargs`, positional-only
  parameters), annotated with nothing or a builtin `str`, `int`, `float`,
  `bool` that the module does not rebind, a default absent or a literal
  of the annotated type (a boolean default needs a `bool` annotation under
  typer); for mcp and fastmcp no name starting with `_`, no first `self`
  or `cls`, and a return annotation that is absent, `None` or one of those
  builtins.
- typer reads a parameter's annotation when it builds the command
  (`get_command`: PEP 649/749 under CPython 3.14, `typing.get_type_hints`
  under `from __future__ import annotations`), with the module's bindings
  after the whole module ran (grammar row PYG-264): a typer parameter
  whose annotation names a name the module binds again after the `def`
  (any binding of the module body or of the def's enclosing record that
  starts after the `def`, a `from m import *` there, or a `global`
  declaration of the name in any function of the file) is outside the
  shapes (rows EPY-P1 to EPY-P3 and the builtins above), whatever the
  later value is.

## Audits

### Grammar audit

The capture reads the syntax tree of the bundled tree-sitter-python
v0.25.0; every named kind is classed read, refuse or inert (rows PYG-n).
The pass reads the payload only: the record kinds, blocks (lazily
evaluated operands, comprehensions, generators, annotations and
decorators as their own blocks), bindings, calls, stores, raises,
returns, uses and the refusals the capture records (PYG-305..PYG-313,
PYG-320 reach the whole program; any other refusal its file's objects).

### API audit

Every public member of the libraries' read classes at every admitted
release is classed read, refuse or no-effect; the read rows are the forms
of the claim contract above; a member the rows do not read that is
handed a library object, or called on one, makes it unread.

### Runtime audit

Standard-library calls follow the runtime audit's classes (rows PYR-n,
table `pyRuntimeData`): `exits` ends the program (conditionally in a
branch), `may-raise`, `may-block` and `unknown` make what follows
conditional, `defers` runs nothing now, `reflective` makes every object
unread, `returns` changes nothing; a standard-library name the audit does
not list is a call the pass cannot follow (EA-5).

### Toolchain rows

| row | read as |
|---|---|
| GPY-1 | `.pyi` files are never run; a rejected file claims nothing |
| GPY-2 | imports through the shared module resolver (ADR 0015, 0017) |
| GPY-3, GPY-4, GPY-8 | programs from console and gui scripts (section "Proof rules") |
| GPY-5, GPY-6, GPY-7, GPY-40 | files run as `__main__`; the main guard per program |
| GPY-10, GPY-11 | modules run once per program, parents first; a partially initialised module returns its bindings so far |
| GPY-14 | test files are no programs |
| GPY-15, GPY-20 | `TYPE_CHECKING`, version tests decided; platform tests not |
| GPY-22..GPY-31 | section "Versions" |
| GPY-32 | a package named like a library inside the repository is not the library (no claim) |
| GPY-34 | argument writes and fixed vectors: dispatch unproven |
| GPY-17, GPY-18, GPY-19 | environment: EA-6, the standing interpreter CPython 3.14 without `-O` |

## Rules of Python and its packaging implemented by hand

| rule | reference | probe |
|---|---|---|
| A module body runs once per process at its first import, after its parent packages; `sys.modules` returns the partially initialised module on a circular import | Python reference "The import system" 5.3.1 "The module cache", 5.4.2 "Submodules" | PY-C order, REVEPY2 G2 (c09) |
| The module run by `-m` or as a script is `__main__`, distinct from the module of the same name an import loads | Python library `__main__` "`__main__.py` in Python Packages"; `runpy.run_module` | PY-C order (module run) |
| `if __name__ == "__main__":` is true only in the main module; a console script's wrapper imports the module, so it is false there | Python library `__main__` "`__name__ == '__main__'`"; PyPA entry points specification | REVEPY F3 (c5), `TestEntryPyMainGuard` |
| Decorators are evaluated top to bottom and applied bottom to top at definition | Python reference 8.7 "Function definitions" | PY-C lazy, REVEPY F1 (c3) |
| A class body runs at definition | Python reference 8.8 "Class definitions" | PY-C order (`in_class`) |
| Annotations are evaluated lazily (PEP 649/749) and parameter defaults at definition | Python reference 8.7; PEP 649 | PY-C lazy |
| A generator function or coroutine function runs nothing when called | Python reference 6.2.9 "Yield expressions", 8.9 "Coroutines" | PY-C deferred |
| `sys.exit` raises SystemExit; an uncaught exception at import ends the program | Python library `sys.exit`; reference 4.3 "Exceptions" | REVEPY3 H5 (k07) |
| The right operand of `and`/`or`, a conditional expression's branches, comprehension bodies run only as decided | Python reference 6.11, 6.13, 6.2.4 | PY-C lazy |
| Console scripts are installed only for an installed project; Poetry's script table only under poetry-core | uv `uv-install-wheel` (script wrapper); poetry-core `factory.py` | PY-C targets |
| uv.lock covers a project when it locks it as editable or virtual root or lists it as a workspace member; a stale `requires-dist` is re-resolved | uv `uv-lock` `Lock::satisfies`, `[manifest] members` | REVEPY3 H8 (v01), REVEPY2 G12 (v01) |
| PEP 440 specifiers: `==`, `!=`, `<`, `<=`, `>`, `>=`, `~=`, `==X.*` | PEP 440 "Version specifiers" | PY-C range-ea2, REVEPY3 H11 |
| click's derived command name: `__name__` lower-cased, `_` -> `-`, one trailing `-command`/`-cmd`/`-group`/`-grp` removed from 8.2 | click 8.2.0 `decorators.command` | REVEPY3 H8 |
| typer's command name: `name.lower().replace("_", "-")`; sub apps by name priority, merged when nameless from 0.15 | typer 0.15.0 `main.get_group_from_info`, `get_command_name` | REVEPY F8 (t4), REVEPY F9 |
| An import consults `sys.modules` first, then the finders of `sys.meta_path` in order: a module stored there, or answered by an earlier finder, replaces the repository file | Python reference "The import system" 5.3.1, 5.3.2, 5.5 | PY-C reflect-modules-claims, PY-C reflect-hook-claims |
| `locals()` and `vars()` in a function return a snapshot of its own namespace; at module level they are the module's namespace | PEP 667; Python library `locals` | PY-C reflect-globals |
| `functools.wraps` copies `__module__`, `__name__`, `__qualname__`, `__doc__`, `__annotate__`, `__type_params__`, updates `__dict__` and sets `__wrapped__`; `inspect.signature` follows `__wrapped__` | Python library `functools.update_wrapper`, `inspect.signature` | PY-C wraps-asyncio, wraps-tracked, wraps-click, wraps-fastmcp |

## Corpus runs

Records with the inferred tier table as shipped (fact records, those the
inferred tier refines, inferred-only records), against the shelved
branch's head: langflow 46 commands (head: 20 tools, 1 typer top);
fastapi 4 commands (head 0); polar 88 commands, 26 fact and 62 refined,
with 4 inferred handler edges (head: 98 records, 19 handler edges); the
Python parts of modelcontextprotocol/servers 0 (head 0). The lite depth
cut changed peak index memory by +3.2% on langflow (removed). Details in
the corpus notes, which also record per repository what the recovery rows
(EPY-R1..EPY-R4, EPY-W1, EPY-P1..EPY-P4) recovered against the
inferred-only state before them.
