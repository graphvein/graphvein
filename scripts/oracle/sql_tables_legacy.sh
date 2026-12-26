#!/usr/bin/env bash
# The legacy query oracle (row CT-P6, docs/extract/table-access.md
# "Oracle"). Never run by CI.
#
# TestLegacyQueryClaims writes the claims of the table-access-sqlalchemy
# fixture's legacy query functions; sql_tables_legacy.py runs each function
# with every given virtual environment's Python on in-memory sqlite and
# compares the tables of the SQL it sends.
#
# Usage:
#   bash scripts/oracle/sql_tables_legacy.sh --scratch DIR --python VENV20_PYTHON [--python VENV21_PYTHON]
#
# Each virtual environment holds SQLAlchemy 2.0.59 (or 2.1.10),
# Flask-SQLAlchemy 3.1.1 and Flask 3.1.3. Writes only under --scratch.
# Bash 3.2 compatible.
set -euo pipefail

die() { printf 'sql_tables_legacy: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
scratch="" pythons=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --python) pythons="$pythons $2"; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] && [ -n "$pythons" ] || die "--scratch and --python are required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
rm -rf "$scratch/fixture"
cp -R "$repo_root/testdata/fixtures/table-access-sqlalchemy" "$scratch/fixture"
(cd "$repo_root" && GRAPHVEIN_LEGACY_ORACLE_REQUESTS="$scratch/legacy-requests.json" \
  go test ./internal/extract/tableaccess -run '^TestLegacyQueryClaims$' -count=1) >"$scratch/legacy-requests.log" 2>&1 ||
  { cat "$scratch/legacy-requests.log" >&2; die "requests phase failed"; }
status=0
n=0
for py in $pythons; do
  n=$((n + 1))
  (cd "$scratch" && "$py" -I -B "$here/sql_tables_legacy.py" --root "$scratch/fixture" \
    --requests "$scratch/legacy-requests.json" --out "$scratch/legacy-$n.json") || status=1
done
exit $status
