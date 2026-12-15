"""run.py: the Python entry oracle's runner (README.md next to this file).

For every probe of a round-0 manifest and every release it runs at, copies
the probe's fixture to OUT/work/<probe>/<release>, restores the inert file
names (`_gitignore` and the like, see the fixtures' README), and observes
each truth entry's program with driver.py inside the release's virtual
environment (`python -I`):

- click and typer programs: one `walk` of the program's root object and
  one `run` per command path the entry names (served, absent, the empty
  path), each a separate process, so import-time errors, SystemExit and
  registrations after the program's own parse are what production sees;
- MCP programs: one `mcp` run (the program's own run call observed through
  an in-memory client).

Each probe runs at the release its pyproject pins (or the manifest's
`oracle_runs.selected`) and, unless the manifest marks it `pinned`, at the
representative release of every behaviour line of its library (LINES, the
audit's line table). Output: OUT/truth.jsonl, one row per probe, truth
entry and release.

Usage: python3 run.py OUT VENVS MANIFEST [FIXTURE_ROOT] [PROBE_ID...]
VENVS holds one virtual environment per release (`click-8.5.1`, ...; run.sh
makes them). Fixture code only, never corpus code.
"""
import concurrent.futures
import json
import os
import re
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
TIMEOUT = int(os.environ.get("ENTRY_ORACLE_TIMEOUT", "60"))

# Representative releases of the behaviour lines (the API audit's line table).
LINES = {
    "click": ["8.1.3", "8.1.8", "8.2.0", "8.3.1", "8.4.2", "8.5.1"],
    "typer": ["0.12.5", "0.14.0", "0.15.4", "0.20.1", "0.25.1", "0.29.2"],
    "mcp": ["1.17.0", "1.21.0", "1.22.0", "1.30.0", "2.0.0", "2.2.0", "2.3.0"],
    "fastmcp": ["2.14.7", "3.0.2", "3.1.1", "3.2.3", "3.4.11", "4.0.10", "4.1.8", "4.2.5"],
}
# Inert names in committed fixtures and their real names (fixture README).
INERT = {"_gitignore": ".gitignore", "_venv": ".venv", "_pth": ".pth"}


def library(fixture):
    """The library and pin a fixture's pyproject names (first match)."""
    text = open(os.path.join(fixture, "pyproject.toml"), encoding="utf-8").read()
    for lib in ("fastmcp", "mcp", "typer", "click"):
        m = re.search(r'"%s(?:\[[^\]]*\])?\s*([=<>~!][^"]*)?"' % re.escape(lib), text)
        if m:
            spec = (m.group(1) or "").strip()
            pin = spec[2:] if spec.startswith("==") and "," not in spec else None
            return lib, pin
    return None, None


def restore(work):
    for dirpath, dirs, files in os.walk(work):
        for name in list(dirs) + files:
            if name in INERT:
                os.rename(os.path.join(dirpath, name), os.path.join(dirpath, INERT[name]))


def call(py, args, cwd, env):
    full = {"PATH": os.environ.get("PATH", ""), "HOME": os.environ.get("HOME", ""), "LANG": "C.UTF-8"}
    full.update(env or {})
    try:
        r = subprocess.run([py, "-I", os.path.join(HERE, "driver.py")] + args, cwd=cwd, env=full,
                           capture_output=True, text=True, timeout=TIMEOUT)
        return r.returncode, r.stdout, r.stderr
    except subprocess.TimeoutExpired as e:
        return "timeout", (e.stdout or b"").decode() if isinstance(e.stdout, bytes) else (e.stdout or ""), ""


def last_error(stderr):
    lines = [ln for ln in stderr.splitlines() if ln.strip()]
    for ln in reversed(lines):
        if re.match(r"^[A-Za-z_][\w.]*(Error|Exception|Exit|Warning|Group|Signature|Abort)\b", ln) or ln.startswith("Error:"):
            return ln[:300]
    return lines[-1][:300] if lines else ""


def observe(py, work, t):
    env = dict(t.get("env") or {})
    # A truth entry may name the project directory inside the fixture
    # (`root`) and directories put before it on sys.path (`sys_path`,
    # relative to the fixture: a vendored package that shadows the
    # installed one).
    if t.get("sys_path"):
        env["ORACLE_SYS_PATH"] = os.pathsep.join(os.path.join(work, p) for p in t["sys_path"])
    work = os.path.join(work, t["root"]) if t.get("root") else work
    obs = {"kind": t["kind"], "program": t["program"], "runs": {}}
    if t["kind"] == "mcp":
        code, out, errtext = call(py, ["mcp", work, t["entry"]], work, env)
        line = next((ln for ln in out.splitlines() if ln.startswith("@@oracle ")), None)
        obs["runs"][""] = {"exit": code, "err": last_error(errtext), "server": json.loads(line[9:]) if line else None}
        return obs
    if t.get("walk"):
        code, out, errtext = call(py, ["walk", work, t["walk"]], work, env)
        try:
            obs["walk"] = json.loads(out.strip().splitlines()[-1])
        except (ValueError, IndexError):
            obs["walk"] = {"error": last_error(errtext) or f"exit {code}"}
    paths = [""] + list((t.get("served") or {}).keys()) + list(t.get("absent") or [])
    for p in dict.fromkeys(paths):
        words = p.split(" ") if p else []
        code, out, errtext = call(py, ["run", work, t["entry"]] + words, work, env)
        ran = [ln[4:].strip() for ln in out.splitlines() if ln.startswith("ran ")]
        obs["runs"][p] = {"exit": code, "ran": ran, "err": last_error(errtext)}
    return obs


def one(args):
    probe, ver, lib, selected, out, venvs, root = args
    py = os.path.join(venvs, f"{lib}-{ver}", "bin", "python")
    rows = []
    if not os.path.exists(py):
        return [{"id": probe["id"], "release": f"{lib}@{ver}", "error": f"release not prepared: {py}"}]
    work = os.path.join(out, "work", re.sub(r"[^A-Za-z0-9]+", "-", probe["id"]).strip("-"), ver)
    shutil.rmtree(work, ignore_errors=True)
    shutil.copytree(os.path.join(root, probe["fixture"]), work)
    restore(work)
    for i, t in enumerate(probe["truth"]):
        o = observe(py, work, t)
        o.update({"id": probe["id"], "entry": i, "release": f"{lib}@{ver}", "selected": ver == selected})
        rows.append(o)
    return rows


def main(argv):
    out, venvs, manifest_path = argv[1], argv[2], argv[3]
    root = argv[4] if len(argv) > 4 else os.path.abspath(os.path.join(HERE, "..", "..", ".."))
    only = set(argv[5:])
    manifest = [json.loads(ln) for ln in open(manifest_path, encoding="utf-8") if ln.strip()]
    jobs = []
    for probe in manifest:
        if only and probe["id"] not in only:
            continue
        # The library comes from the pyproject of the first program's
        # project (the fixture root unless the truth entry names `root`).
        lib, pin = library(os.path.join(root, probe["fixture"], probe["truth"][0].get("root") or ""))
        runs = probe.get("oracle_runs") or {}
        selected = runs.get("selected") or pin
        if lib is None or selected is None:
            jobs.append((probe, None, lib, None, out, venvs, root))
            continue
        versions = [selected] + ([] if runs.get("pinned") else [v for v in LINES[lib] if v != selected])
        for v in versions:
            jobs.append((probe, v, lib, selected, out, venvs, root))
    rows = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=int(os.environ.get("ENTRY_ORACLE_JOBS", "4"))) as ex:
        for r in ex.map(lambda j: one(j) if j[1] else [{"id": j[0]["id"], "error": "no library pin and no oracle_runs.selected"}], jobs):
            rows.extend(r)
    rows.sort(key=lambda r: (r["id"], r.get("release", ""), r.get("entry", 0)))
    with open(os.path.join(out, "truth.jsonl"), "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r, sort_keys=True) + "\n")
    print(f"entry_py oracle: {len(rows)} rows in {os.path.join(out, 'truth.jsonl')}")


if __name__ == "__main__":
    main(sys.argv)
