#!/usr/bin/env bash
# The URL join oracle of the Python outbound reader (T119, ADR 0107).
# Never run by CI.
#
# Writes the join cases with the pycalls package's test, installs httpx
# 0.28.1 (BSD-3-Clause, from PyPI) into a virtual environment under
# --scratch with uv (every package published before 2026-11-29), runs scripts/oracle/url_join/oracle.py on the cases
# (httpx's Client.build_request URL and CPython's urllib.parse.urljoin),
# then compares:
#
#   bash scripts/oracle/url_join.sh --scratch DIR
#
# The comparison is TestURLJoinOracle in internal/extract/pycalls; every
# disagreement is a precision stop. Writes only under --scratch. Bash 3.2
# compatible.
set -euo pipefail

die() { printf 'url_join: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
scratch=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "usage: --scratch DIR"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
cases="$scratch/cases.json"
(cd "$repo" && GRAPHVEIN_URL_JOIN_WRITE="$cases" go test ./internal/extract/pycalls -run TestURLJoinOracle -count=1 >/dev/null) || die "writing the cases failed"
venv="$scratch/venv"
[ -d "$venv" ] || uv venv --quiet "$venv" || die "creating the virtual environment failed"
VIRTUAL_ENV="$venv" uv pip install --quiet --exclude-newer "2026-11-29T00:00:00Z" "httpx==0.28.1" || die "installing httpx failed"
"$venv/bin/python" -I "$here/url_join/oracle.py" "$cases" > "$scratch/oracle.json" || die "the oracle failed"
(cd "$repo" && GRAPHVEIN_URL_JOIN_ORACLE="$scratch/oracle.json" go test ./internal/extract/pycalls -run TestURLJoinOracle -count=1 -v)
