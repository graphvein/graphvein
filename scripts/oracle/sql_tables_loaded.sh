#!/usr/bin/env bash
# The oracle of objects that were read (rows CT-P7 and CT-P8,
# docs/extract/table-access.md "Oracle"). Never run by CI.
#
# TestLoadedObjectClaims writes the claims of app/loaded.py of the
# table-access-sqlmodel and table-access-sqlalchemy fixtures;
# sql_tables_loaded.py runs each function with the given virtual
# environment's Python on in-memory sqlite and compares the tables of the
# INSERT, UPDATE and DELETE statements its session sends.
#
# Usage:
#   bash scripts/oracle/sql_tables_loaded.sh --scratch DIR --python VENV_PYTHON
#
# The virtual environment holds SQLModel 0.0.39, SQLAlchemy 2.0.51,
# Flask-SQLAlchemy 3.1.1 and Flask 3.1.3. Writes only under --scratch.
# Bash 3.2 compatible.
set -euo pipefail

die() { printf 'sql_tables_loaded: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
scratch="" python=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --python) python=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] && [ -n "$python" ] || die "--scratch and --python are required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
(cd "$repo_root" && GRAPHVEIN_LOADED_ORACLE_REQUESTS="$scratch/loaded-requests.json" \
  go test ./internal/extract/tableaccess -run '^TestLoadedObjectClaims$' -count=1) >"$scratch/loaded-requests.log" 2>&1 ||
  { cat "$scratch/loaded-requests.log" >&2; die "requests phase failed"; }
status=0
for fixture in table-access-sqlmodel table-access-sqlalchemy; do
  rm -rf "$scratch/$fixture"
  cp -R "$repo_root/testdata/fixtures/$fixture" "$scratch/$fixture"
  (cd "$scratch" && "$python" -I -B "$here/sql_tables_loaded.py" --root "$scratch/$fixture" --fixture "$fixture" \
    --requests "$scratch/loaded-requests.json" --out "$scratch/$fixture-loaded.json") || status=1
done
exit $status
