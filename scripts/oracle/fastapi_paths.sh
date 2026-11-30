#!/usr/bin/env bash
# The FastAPI router-factory path oracle of T083 (docs/extract/routes.md
# "Router factories", rows FR-1..FR-5) and of T092 Revision 3
# ("Application factory starts", rows FS-1..FS-3) and Revision 4 (row FS-4,
# command lines run with uvicorn's and gunicorn's own parsers). Opt-in,
# never run by CI.
#
# 1. Creates a scratch virtual environment with the pinned FastAPI 0.161.1,
#    Starlette 1.10.0 and uvicorn 0.54.0 (MIT, BSD-3-Clause, BSD-3-Clause)
#    and their pinned dependencies from PyPI (--no-deps, the exact list
#    below), unless --python names one already built from that list.
# 2. Copies testdata/fixtures/fastapi-router-factory to the scratch
#    directory and runs fastapi_paths.py there: FastAPI builds every app of
#    the modules oracle.json lists (uvicorn.run replaced by uvicorn's own
#    Config(...).load(), T092 Revision 3: no server, no socket) and reports
#    the method and path of every route it serves (a module whose import
#    raises serves nothing). No corpus code is ever imported.
# 3. Runs TestFastAPIRouterFactoryOracle, which indexes the fixture and
#    compares the stored paths with the served pairs.
#
# Usage: bash scripts/oracle/fastapi_paths.sh --scratch DIR [--python VENV_PYTHON]
# Writes only under --scratch. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'fastapi_paths: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
scratch="" py=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --python) py=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)

if [ -z "$py" ]; then
  python3 -m venv "$scratch/venv"
  # The pins of scripts/oracle/fastapi_shape.sh (published at least 14
  # days before 2026-11-20), and uvicorn 0.54.0 with click 8.5.1 and h11
  # 0.16.0 (BSD-3-Clause, BSD-3-Clause, MIT; published at least 14 days
  # before 2026-11-29, T092 Revision 3); gunicorn 27.0.1 (MIT, published
  # 2026-11-12, T092 Revision 4: its command line, row FS-4).
  "$scratch/venv/bin/python" -m pip install -q --no-deps \
    fastapi==0.161.1 starlette==1.10.0 pydantic==2.14.2 pydantic-core==2.50.2 \
    annotated-doc==0.0.5 annotated-types==0.8.0 anyio==4.16.0 idna==3.20 \
    typing-extensions==4.16.0 typing-inspection==0.4.4 opentelemetry-api==1.45.2 \
    python-multipart==0.0.33 uvicorn==0.54.0 click==8.5.1 h11==0.16.0 \
    gunicorn==27.0.1
  py="$scratch/venv/bin/python"
fi

work="$scratch/fastapi-router-factory"
rm -rf "$work"
mkdir -p "$work"
cp -R "$repo_root/testdata/fixtures/fastapi-router-factory/." "$work/"
(cd "$scratch" && "$py" -I "$here/fastapi_paths.py" "$work" "$scratch/fastapi-paths.json")
(cd "$repo_root" && GRAPHVEIN_FASTAPI_PATH_ORACLE="$scratch/fastapi-paths.json" \
  go test ./internal/extract/routes -run '^TestFastAPIRouterFactoryOracle$' -count=1 -v)
