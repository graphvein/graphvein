"""driver.py: one observation of a Python entry program (T104 oracle).

Runs inside a scratch virtual environment holding one admitted release of
click, typer, the mcp SDK or fastmcp, always as `python -I driver.py ...`
(isolated mode: no user site, no PYTHON* variables, no current directory on
sys.path), on a copy of a round-0 fixture. Fixture code only, never corpus
code. Modes:

    driver.py walk FIXTURE TARGET
        imports `module:attr` (TARGET) the way a console script would, builds
        the command (typer through typer.main.get_command) and walks it with
        list_commands/get_command; prints one JSON object: the import error
        or SystemExit, the get_command error, and per command path `hidden`,
        `deprecated`, `group`, `invoke_without_command` and the unwrapped
        callback (`module.qualname`).
    driver.py run FIXTURE ENTRY WORD...
        runs the program as production runs it, with sys.argv = [prog,
        WORD...]: ENTRY `script:module:attr` (a console script:
        `sys.exit(attr())`), `module:pkg.mod` (`python -m`), `path:file.py`
        (`python file.py`). The fixture's handlers print `ran <name>`; the
        caller reads them, the exit status and the last error line.
    driver.py mcp FIXTURE ENTRY
        runs the program (ENTRY as above) with every MCP server run method
        (`run`, `run_async`, `run_stdio_async`, ...) of mcp's FastMCP and
        MCPServer and fastmcp's FastMCP replaced by an observer: at the
        program's own run call it connects an in-memory client to that
        server (the lifespan runs), lists the tools, calls each once with
        placeholder arguments and lists them again, prints `@@oracle
        {json}` and ends the process as a served program would never
        return. ENTRY `import:module:attr` imports the module and observes
        the server bound to attr instead (a server started by a runner
        such as `fastmcp run module:attr`).

The fixture root (and its `src/` when present) is put first on sys.path, as
an editable install would, after the directories ORACLE_SYS_PATH names (a
vendored copy of a library that shadows the installed one). Nothing of the library is replaced except the
run methods in `mcp` mode.
"""
import asyncio
import contextlib
import importlib
import inspect
import io
import json
import os
import runpy
import sys
import traceback


def setup_path(fixture):
    for p in (os.path.join(fixture, "src"), fixture):
        if os.path.isdir(p) and p not in sys.path:
            sys.path.insert(0, p)
    # Directories the manifest puts first (a vendored copy of a library).
    extra = os.environ.pop("ORACLE_SYS_PATH", "")
    for p in reversed([x for x in extra.split(os.pathsep) if x]):
        sys.path.insert(0, p)
    os.chdir(fixture)


def qual(fn):
    if fn is None:
        return None
    try:
        fn = inspect.unwrap(fn)
    except Exception:  # noqa: BLE001
        pass
    return f"{getattr(fn, '__module__', '?')}.{getattr(fn, '__qualname__', '?')}"


def err(e):
    text = str(e).splitlines()[0][:200] if str(e) else ""
    return f"{type(e).__name__}: {text}" if text else type(e).__name__


def load_target(target):
    mod, _, attr = target.partition(":")
    m = importlib.import_module(mod)
    obj = m
    for part in attr.split("."):
        obj = getattr(obj, part)
    return obj


def walk(fixture, target):
    out = {"mode": "walk", "target": target, "import_error": None, "build_error": None, "commands": []}
    sys.argv = [target.split(":")[-1]]
    try:
        obj = load_target(target)
    except SystemExit as e:
        out["import_error"] = f"SystemExit: {e.code!r}"
        return out
    except BaseException as e:  # noqa: BLE001
        out["import_error"] = err(e)
        return out
    cmd = obj
    if type(obj).__name__ == "Typer":
        try:
            import typer.main
            cmd = typer.main.get_command(obj)
        except BaseException as e:  # noqa: BLE001
            out["build_error"] = err(e)
            return out
    elif not hasattr(obj, "make_context"):
        out["build_error"] = f"not a command: {type(obj).__name__}"
        return out

    def visit(c, path, seen):
        group = hasattr(c, "list_commands")
        out["commands"].append({
            "path": " ".join(path), "group": group, "hidden": bool(getattr(c, "hidden", False)),
            "deprecated": bool(getattr(c, "deprecated", False)),
            "invoke_without_command": bool(getattr(c, "invoke_without_command", False)) if group else None,
            "callback": qual(getattr(c, "callback", None))})
        if group and id(c) not in seen:
            ctx = c.context_class(c)
            for name in c.list_commands(ctx):
                sub = c.get_command(ctx, name)
                if sub is not None:
                    visit(sub, path + [name], seen | {id(c)})
    try:
        visit(cmd, [], frozenset())
    except BaseException as e:  # noqa: BLE001
        out["build_error"] = "walk: " + err(e)
    return out


def run_entry(entry, words):
    kind, _, rest = entry.partition(":")
    if kind == "script":
        mod, _, attr = rest.partition(":")
        sys.argv = [attr.split(".")[-1]] + words
        fn = load_target(rest)
        sys.exit(fn())
    elif kind == "module":
        sys.argv = [rest] + words
        runpy.run_module(rest, run_name="__main__", alter_sys=True)
    elif kind == "path":
        sys.argv = [rest] + words
        runpy.run_path(rest, run_name="__main__")
    elif kind == "import":
        sys.argv = [rest] + words
        return load_target(rest)
    else:
        raise SystemExit(f"driver: unknown entry {entry}")
    return None


def placeholder(schema):
    t = (schema or {}).get("type")
    if isinstance(t, list):
        t = next((x for x in t if x != "null"), None)
    return {"string": "a", "integer": 1, "number": 1.0, "boolean": False, "array": [], "object": {}}.get(t, "a")


class Captured(io.StringIO):
    pass


async def observe(srv):
    """List, call each tool once, list again, through an in-memory client."""
    lib = type(srv).__module__.split(".")[0]
    result = {"server_class": f"{type(srv).__module__}.{type(srv).__name__}", "first": None, "calls": {}, "after": None}
    buf = io.StringIO()

    def ran_lines():
        text = buf.getvalue()
        buf.seek(0)
        buf.truncate()
        return [ln[4:].strip() for ln in text.splitlines() if ln.startswith("ran ")]

    def info(t):
        ann = getattr(t, "annotations", None)
        return {"title": getattr(t, "title", None),
                "read_only": getattr(ann, "readOnlyHint", None) if ann else None,
                "destructive": getattr(ann, "destructiveHint", None) if ann else None}

    async def run_with(list_tools, call_tool):
        first = await list_tools()
        result["first"] = {t.name: info(t) for t in first}
        for t in first:
            schema = getattr(t, "inputSchema", None) or getattr(t, "input_schema", None) or {}
            args = {n: placeholder(schema.get("properties", {}).get(n)) for n in schema.get("required", [])}
            ran_lines()
            try:
                with contextlib.redirect_stdout(buf):
                    r = await call_tool(t.name, args)
                is_error = bool(getattr(r, "isError", False) or getattr(r, "is_error", False))
                result["calls"][t.name] = {"ran": ran_lines(), "error": is_error}
            except BaseException as e:  # noqa: BLE001
                result["calls"][t.name] = {"ran": ran_lines(), "error": err(e)}
        result["after"] = sorted(t.name for t in await list_tools())

    if lib == "mcp":
        try:
            from mcp import Client  # mcp 2.x
        except ImportError:
            Client = None
        if Client is not None and hasattr(Client, "list_tools"):
            async with Client(srv) as client:
                async def lt():
                    r = await client.list_tools()
                    return getattr(r, "tools", r)
                await run_with(lt, lambda n, a: client.call_tool(n, a))
        else:
            from mcp.shared.memory import create_connected_server_and_client_session
            async with create_connected_server_and_client_session(srv._mcp_server) as client:
                async def lt():
                    return (await client.list_tools()).tools
                await run_with(lt, lambda n, a: client.call_tool(n, a))
    else:
        from fastmcp import Client
        async with Client(srv) as client:
            await run_with(client.list_tools, lambda n, a: client.call_tool(n, a, raise_on_error=False))
    return result


RUN_METHODS = ("run", "run_async", "run_stdio_async", "run_sse_async", "run_streamable_http_async",
               "run_http_async", "run_stdio", "run_http")


def emit(record):
    sys.__stdout__.write("@@oracle " + json.dumps(record, sort_keys=True) + "\n")
    sys.__stdout__.flush()


def mcp_mode(fixture, entry):
    observed = []

    def observe_and_stop(srv, how):
        try:
            rec = asyncio.run(observe(srv)) if how == "sync" else None
        except BaseException as e:  # noqa: BLE001
            rec = {"error": "observe: " + err(e), "trace": traceback.format_exc().splitlines()[-1][:200]}
        return rec

    def patch(cls):
        for name in RUN_METHODS:
            orig = cls.__dict__.get(name)
            if orig is None:
                continue
            if inspect.iscoroutinefunction(orig):
                async def arun(self, *a, __n=name, **k):
                    try:
                        rec = await observe(self)
                    except BaseException as e:  # noqa: BLE001
                        rec = {"error": "observe: " + err(e)}
                    rec["run"] = __n
                    observed.append(rec)
                    emit(rec)
                    os._exit(0)
                setattr(cls, name, arun)
            else:
                def srun(self, *a, __n=name, **k):
                    rec = observe_and_stop(self, "sync")
                    rec["run"] = __n
                    observed.append(rec)
                    emit(rec)
                    os._exit(0)
                setattr(cls, name, srun)

    for modname, clsname in (("mcp.server.fastmcp", "FastMCP"), ("mcp.server.mcpserver", "MCPServer"),
                             ("fastmcp", "FastMCP"), ("fastmcp.server.server", "FastMCP")):
        try:
            cls = getattr(importlib.import_module(modname), clsname)
        except Exception:  # noqa: BLE001
            continue
        for c in cls.__mro__:
            if c.__module__.split(".")[0] in ("mcp", "fastmcp"):
                patch(c)
    try:
        obj = run_entry(entry, [])
    except SystemExit as e:
        emit({"exit": f"SystemExit: {e.code!r}", "run": None})
        return
    except BaseException as e:  # noqa: BLE001
        emit({"error": err(e), "run": None})
        return
    if obj is not None:
        try:
            rec = asyncio.run(observe(obj))
        except BaseException as e:  # noqa: BLE001
            rec = {"error": "observe: " + err(e)}
        rec["run"] = "import"
        emit(rec)
        return
    emit({"run": None, "note": "the program ended without running a server"})


def main(argv):
    mode, fixture = argv[1], argv[2]
    setup_path(fixture)
    if mode == "walk":
        print(json.dumps(walk(fixture, argv[3]), sort_keys=True))
    elif mode == "run":
        run_entry(argv[3], argv[4:])
    elif mode == "mcp":
        mcp_mode(fixture, argv[3])
    else:
        raise SystemExit(f"driver: unknown mode {mode}")


if __name__ == "__main__":
    main(sys.argv)
