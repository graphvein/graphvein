"""The FastAPI router-factory path oracle of T083 (scripts/oracle/fastapi_paths.sh).

Imports every module oracle.json lists from the copied fixture directory
(never corpus code) and records, for every FastAPI app created while
importing it (a module-level app, an app a started function builds, an
app uvicorn loads), the method and path of every APIRoute it serves,
included routers flattened as FastAPI itself flattens them. A module whose
import raises serves nothing; the exception is recorded.

Each command of oracle.json's "commands" list (T092 Revision 4, row FS-4)
runs in a fresh interpreter (fastapi_paths.py --command) from its stated
working directory with the server's own command-line parser: uvicorn's
click command with its internal run() replaced by Config(app,
**kwargs).load() after the same app_dir step, or gunicorn's
WSGIApplication parser, worker-class check and app load. No server
starts and no socket opens; the apps created are recorded as above.

uvicorn.run is replaced by a function that builds uvicorn's own
Config(app, **kwargs) and calls Config.load() (T092 Revision 3): uvicorn
resolves the import string and calls a factory exactly as it would before
serving, but no server starts and no socket opens. A load that exits or
raises is recorded per call and the module continues (real uvicorn.run
would end the process).

Usage: python fastapi_paths.py FIXTURE_COPY OUTPUT_JSON
"""

import importlib
import json
import os
import subprocess
import sys

import fastapi
import starlette
import uvicorn
from fastapi import FastAPI
from fastapi.routing import APIRoute, _iter_routes_with_context

# created holds every FastAPI app built since the last reset.
created = []
_init = FastAPI.__init__


def _recording_init(self, *args, **kwargs):
    _init(self, *args, **kwargs)
    created.append(self)


# loads records each replaced uvicorn.run call: the import string or
# object kind, and how Config.load ended.
loads = []


def _load_only(app, **kwargs):
    what = app if isinstance(app, str) else type(app).__name__
    try:
        config = uvicorn.Config(app, **kwargs)
        config.load()
        loads.append({"app": what, "result": "loaded"})
    except SystemExit as e:
        loads.append({"app": what, "result": f"exit {e.code}"})
    except Exception as e:  # noqa: BLE001 - a failing load serves nothing
        loads.append({"app": what, "result": f"{type(e).__name__}: {e}"})


def served_routes(label, apps):
    """The method and path pairs every app in apps serves."""
    served = []
    for index, value in enumerate(list(apps)):
        name = f"app{index}"
        for route, context in _iter_routes_with_context(value.routes):
            if not isinstance(route, APIRoute):
                continue
            path = context.path if context is not None else route.path
            methods = context.methods if context is not None and getattr(context, "methods", None) else route.methods
            for method in sorted(methods):
                served.append({"module": label, "app": name, "method": method, "path": path})
    return served


def _uvicorn_run(app, **kwargs):
    """uvicorn.main.run up to the server: the app_dir step, then Config.load()."""
    app_dir = kwargs.pop("app_dir", None)
    if app_dir is not None:
        sys.path.insert(0, app_dir)
    uvicorn.Config(app, **kwargs).load()


def run_command(argv):
    """Runs one command line's parser and app load in this process."""
    # A console script's sys.path[0] is its own directory, not the
    # working directory; drop this script's directory the same way.
    sys.path.pop(0)
    FastAPI.__init__ = _recording_init
    words = list(argv)
    if words[0].startswith("python") and words[1] == "-m":
        words = words[2:]
    program, args = words[0], words[1:]
    result = "loaded"
    try:
        if program == "uvicorn":
            import uvicorn.main  # noqa: F401 - the package's `main` attribute is the command

            um = sys.modules["uvicorn.main"]
            um.run = _uvicorn_run
            um.main.main(args=args, prog_name="uvicorn", standalone_mode=False)
        elif program == "gunicorn":
            from gunicorn.app.wsgiapp import WSGIApplication

            sys.argv = ["gunicorn"] + args
            app = WSGIApplication("%(prog)s [OPTIONS] [APP_MODULE]", prog="gunicorn")
            if app.cfg.worker_class_str != "uvicorn.workers.UvicornWorker":
                raise RuntimeError(f"worker {app.cfg.worker_class_str}")
            app.cfg.worker_class  # imports the worker class, as the arbiter does
            app.chdir()
            app.load()
        else:
            raise RuntimeError(f"no runner for {program}")
    except SystemExit as e:
        result = f"exit {e.code}"
    except BaseException as e:  # noqa: BLE001 - a failing start serves nothing
        result = f"{type(e).__name__}: {e}"
    return result


def _gunicorn_version():
    import gunicorn

    return gunicorn.__version__


def main():
    if sys.argv[1] == "--command":
        cwd, argv, output = sys.argv[2], json.loads(sys.argv[3]), sys.argv[4]
        os.chdir(cwd)
        result = run_command(argv)
        with open(output, "w", encoding="utf-8") as f:
            json.dump({"result": result, "served": served_routes("command", created)}, f)
        return
    root, output = sys.argv[1], sys.argv[2]
    with open(f"{root}/oracle.json", encoding="utf-8") as f:
        plan = json.load(f)
    sys.path.insert(0, root)
    FastAPI.__init__ = _recording_init
    uvicorn.run = _load_only
    served, raised = [], {}
    for module in plan["modules"]:
        created.clear()
        try:
            importlib.import_module(module)
        except Exception as e:  # noqa: BLE001 - a raising module serves nothing
            raised[module] = f"{type(e).__name__}: {e}"
            continue
        served += served_routes(module, created)
    commands = []
    for index, c in enumerate(plan.get("commands", [])):
        out = f"{output}.command{index}.json"
        subprocess.run([sys.executable, "-I", os.path.abspath(__file__), "--command", os.path.join(root, c["cwd"]), json.dumps(c["argv"]), out], check=True)
        with open(out, encoding="utf-8") as f:
            ran = json.load(f)
        os.remove(out)
        label = f"command {c['case']}"
        commands.append({"case": c["case"], "result": ran["result"], "served": len(ran["served"])})
        for s in ran["served"]:
            s["module"] = label
            served.append(s)
    versions = {"fastapi": fastapi.__version__, "starlette": starlette.__version__, "uvicorn": uvicorn.__version__, "gunicorn": _gunicorn_version(), "python": sys.version.split()[0]}
    with open(output, "w", encoding="utf-8") as f:
        json.dump({"versions": versions, "served": served, "raised": raised, "loads": loads, "commands": commands}, f, indent=1, sort_keys=True)


if __name__ == "__main__":
    main()
