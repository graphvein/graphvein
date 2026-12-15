# Python entry oracle (T104: click, typer, the Python MCP SDK, fastmcp)

Opt-in, never run by CI; it needs uv and the PyPI registry. It runs the
real libraries on fixture code only (never corpus code) and records what
they serve, so that every round-0 probe's truth is the libraries' own
answer. Every interpreter runs as `python -I` (isolated: no user site, no
`PYTHON*` variables, no current directory on `sys.path`), CPython 3.14
from uv.

This oracle replaces the shelved one of the Python entry branch
(`origin/wt/s42-epy2`: `driver.py`, `run.sh`), which imported each
fixture with the run entries patched and dumped the libraries' tables.
Here each program runs as production runs it:

- **click and typer**: one `walk` per program (import the console-script
  target `module:attr`, build the command, typer through
  `typer.main.get_command`, and walk it with `list_commands`/`get_command`:
  path, group, hidden, deprecated, `invoke_without_command`, the unwrapped
  callback) and one `run` per command path the manifest names (served,
  absent, the empty path), each its own process with `sys.argv` set as the
  entry form sets it: a console script (`sys.exit(attr())`), `python -m`
  (`runpy.run_module`), or a file. The fixture handlers print `ran
  <name>`; a run records the handlers it printed, its exit status and the
  last error line, so import-time errors, `SystemExit` at import,
  registrations after the program's own parse and argument rewrites are
  what production sees.
- **MCP servers** (mcp 1.x `FastMCP`, 2.x `MCPServer`, fastmcp `FastMCP`):
  the program runs as production runs it with every server run method
  (`run`, `run_async`, `run_stdio_async`, ...) replaced by an observer:
  at the program's own run call it connects an in-memory client (mcp 1.x
  `create_connected_server_and_client_session`, mcp 2.x `mcp.Client`,
  fastmcp `fastmcp.Client`; the lifespan runs), lists the tools, calls
  each once with placeholder arguments and lists again, prints the record
  and ends the process (a served program never returns from its run).
  `import:module:attr` observes a server a runner would start
  (`fastmcp run module:attr`) after importing the module.

Files:

| file | what |
|---|---|
| `run.sh OUT MANIFEST` | makes the virtual environments below in `OUT/venvs` (uv, CPython 3.14, dependencies as of `EXCLUDE_NEWER`), runs `run.py` and `checkmanifest.py` |
| `run.py OUT VENVS MANIFEST [ROOT] [ID...]` | copies each probe's fixture to `OUT/work`, runs its programs through `driver.py` at the probe's selected release and at every behaviour line's representative, writes `OUT/truth.jsonl` |
| `driver.py` | one observation (`walk`, `run`, `mcp`) inside a release's environment |
| `checkmanifest.py MANIFEST OUT/truth.jsonl [--update FILE]` | compares the observations at each probe's selected release with the manifest's truth (exit 1 on a disagreement) and lists the other releases whose observations differ (to be explained by the behaviour lines); `--update` writes the oracle record into the manifest |
| `apilist.py`, `apifollow.py` | the API audit's generators: the public API of each admitted release from the PyPI wheels (parsed with `ast`, never imported), and the per-release hash of the functions behind the read rows (`--semantic` without docstrings and annotations, `--diff` to read a change point) |
| `releases.json` | the admitted releases per library (version, distribution, wheel, sha256, upload date); `_metapackage` lists the releases whose code is in another distribution (typer 0.12.0 in typer-slim, fastmcp 3.3.0+ in fastmcp-slim) |

Releases the oracle runs (licences: click BSD-3-Clause, typer MIT, mcp
MIT, fastmcp and fastmcp-slim Apache-2.0):

| library | releases |
|---|---|
| click | 8.1.3, 8.1.8, 8.2.0, 8.3.1, 8.4.2, 8.5.1 |
| typer | 0.12.5 (click 8.1.8; also with click 8.5.1), 0.14.0 (click 8.1.8), 0.15.4 (click 8.1.8), 0.20.1 (click 8.3.1), 0.25.1 (click 8.4.2), 0.29.2 (its own click copy) |
| mcp | 1.17.0 and 1.21.0 (with pydantic 2.13.4: both import pydantic internals removed in 2.14.0), 1.22.0, 1.30.0, 2.0.0, 2.2.0, 2.3.0 |
| fastmcp | 2.14.7, 3.0.2, 3.1.1, 3.2.3, 3.4.11, 4.0.10, 4.1.8, 4.2.5 |

Manifest format (the project's internal round-0 manifest): per probe
`fixture` (a directory with a `pyproject.toml` naming the library), `truth`
(one entry per program and environment: `kind` `click`, `typer` or `mcp`,
`program`, `entry`, `env`, optionally `root` (the project directory inside
the fixture), `sys_path` (directories put first, a vendored copy that
shadows the installed library) and `walk`; `served`, `absent`,
`attributes`, `throws` for a command line program, `tools`, `absent`,
`after`, `attributes`, `throws` for an MCP server; `checkmanifest.py`
documents each) and `oracle_runs` (`selected`, `pinned`). Every run has a
time limit (`ENTRY_ORACLE_TIMEOUT` seconds, default 60). Writes only under
OUT.

    bash scripts/oracle/entry_py/run.sh /tmp/entry-py-oracle MANIFEST

The API listing:

    python3 -I scripts/oracle/entry_py/apilist.py scripts/oracle/entry_py/releases.json WHEELS OUT
    GRAPHVEIN_PY_APILIST=OUT go test ./scripts/private/t104audit -run TestPyAPIAuditListing

WHEELS holds the wheels `releases.json` names (downloaded from PyPI, sha256
checked by the generator).
