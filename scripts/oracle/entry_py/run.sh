#!/usr/bin/env bash
# The Python entry oracle of T104 (click, typer, the mcp SDK 1.x FastMCP and
# 2.x MCPServer, fastmcp / fastmcp-slim; docs in README.md next to this
# file). Opt-in, never run by CI; it needs uv and the PyPI registry.
#
# Makes one virtual environment per release the oracle runs (the behaviour
# lines' representatives, run.py LINES, and the releases probes select)
# with CPython 3.14 from uv, installs the release with `uv pip install`
# (dependencies resolved as of EXCLUDE_NEWER), then runs every probe of the
# manifest (run.py, `python -I` on fixture copies) and compares the
# observations with the manifest's truth (checkmanifest.py).
#
# Usage:
#   bash scripts/oracle/entry_py/run.sh OUT MANIFEST
#
# Environment: GRAPHVEIN_PYTHON_ORACLE (a CPython 3.14 interpreter; default
# `uv python find 3.14`), EXCLUDE_NEWER (default 2026-11-25, the day after
# the 14-day cut of the audit), ENTRY_ORACLE_JOBS, ENTRY_ORACLE_TIMEOUT.
# Writes only under OUT. Fixture code only, never corpus code. Bash 3.2
# compatible.
set -euo pipefail

die() { printf 'entry_py oracle: %s\n' "$*" >&2; exit 1; }

[ $# -eq 2 ] || die "usage: run.sh OUT MANIFEST"
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
manifest=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
venvs=$out/venvs
mkdir -p "$venvs"
py=${GRAPHVEIN_PYTHON_ORACLE:-$(uv python find 3.14)}
newer=${EXCLUDE_NEWER:-2026-11-25}

# venv NAME REQUIREMENT...: one release (and the pins it needs) in its own
# environment.
venv() {
	local name=$1
	shift
	if [ -x "$venvs/$name/bin/python" ]; then
		return 0
	fi
	uv venv -q --python "$py" "$venvs/$name" || die "uv venv $name failed"
	VIRTUAL_ENV="$venvs/$name" uv pip install -q --exclude-newer "$newer" "$@" > "$venvs/$name.log" 2>&1 ||
		die "uv pip install $* failed (see $venvs/$name.log)"
}

for v in 8.1.3 8.1.8 8.2.0 8.3.1 8.4.2 8.5.1; do
	venv "click-$v" "click==$v"
done
# typer before 0.26 builds on the installed click: each line with the
# newest click its own pins admit (0.15.4 pins click<8.2), plus 0.12.5
# with click 8.5.1 for the probe that depends on it (REVEPY3 H17).
venv typer-0.12.5 typer==0.12.5 click==8.1.8
venv typer-0.12.5-click-8.5.1 typer==0.12.5 click==8.5.1
venv typer-0.14.0 typer==0.14.0 click==8.1.8
venv typer-0.15.4 typer==0.15.4 click==8.1.8
venv typer-0.20.1 typer==0.20.1 click==8.3.1
venv typer-0.25.1 typer==0.25.1 click==8.4.2
venv typer-0.29.2 typer==0.29.2
# mcp up to 1.21.0 imports pydantic internals removed in pydantic 2.14.0
# (`eval_type_backport`): those lines run with pydantic 2.13.4.
venv mcp-1.17.0 mcp==1.17.0 pydantic==2.13.4
venv mcp-1.21.0 mcp==1.21.0 pydantic==2.13.4
for v in 1.22.0 1.30.0 2.0.0 2.2.0 2.3.0; do
	venv "mcp-$v" "mcp==$v"
done
for v in 2.14.7 3.0.2 3.1.1 3.2.3 3.4.11 4.0.10 4.1.8 4.2.5; do
	venv "fastmcp-$v" "fastmcp==$v"
done

python3 "$here/run.py" "$out" "$venvs" "$manifest"
python3 "$here/checkmanifest.py" "$manifest" "$out/truth.jsonl"
