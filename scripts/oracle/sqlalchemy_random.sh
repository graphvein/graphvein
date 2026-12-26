#!/usr/bin/env bash
# The random comparison of the SQLAlchemy front end and the Python table
# access rows with SQLAlchemy itself (docs/extract/table-access.md "Oracle",
# docs/extract/schema-sqlalchemy.md "Oracle"). Never run by CI.
#
# sqlalchemy_random/generate.py writes random models and queries from fixed
# seeds; with the hand-written cases beside it (queries, flask, columns,
# unread) each is indexed with `graphvein index` and compared, under every
# given Python, with the SQL SQLAlchemy sends (tables.py) or its metadata
# (columns.py). The exit status is 1 when a claim is wrong or a site or table
# is called complete and is not.
#
# Usage:
#   bash scripts/oracle/sqlalchemy_random.sh --scratch DIR --python VENV20_PYTHON [--python VENV21_PYTHON]
#
# Each virtual environment holds SQLAlchemy 2.0.59 (or 2.1.10),
# Flask-SQLAlchemy 3.1.1 and Flask 3.1.3. Writes only under --scratch.
# Takes about two minutes. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'sqlalchemy_random: %s\n' "$*" >&2; exit 1; }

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
cases="$here/sqlalchemy_random"
work="$scratch/work"
rm -rf "$work" && mkdir -p "$work"
cp -R "$cases/queries" "$cases/flask" "$cases/columns" "$cases/unread" "$work/"
first=${pythons# }
"${first%% *}" -I -B "$cases/generate.py" "$work"
for d in random_legacy random_statements; do cp "$cases/queries/app/m.py" "$work/$d/app/m.py"; done
(cd "$repo_root" && go build -o "$scratch/graphvein" ./cmd/graphvein)
export XDG_DATA_HOME="$scratch/data" XDG_CONFIG_HOME="$scratch/config"
status=0
for d in random_columns columns unread random_legacy random_statements queries flask; do
  for py in $pythons; do
    version=$("$py" -I -c 'import sqlalchemy; print(sqlalchemy.__version__)')
    printf 'SQLAlchemy==%s\nFlask-SQLAlchemy==3.1.1\n' "$version" > "$work/$d/requirements.txt"
    "$scratch/graphvein" index -repository "$d" -emit "$work/$d.ndjson" "$work/$d" > "$work/$d.log" 2>&1 || { cat "$work/$d.log" >&2; die "indexing $d failed"; }
    printf '== %s\n' "$d"
    case "$d" in
      *columns | unread) "$py" -I -B -W ignore "$cases/columns.py" "$work/$d" "$work/$d.ndjson" || status=1 ;;
      *)
        case "$d" in queries) modules="app.q app.h app.w" ;; flask) modules="app.f app.g" ;; *) modules="app.g" ;; esac
        for m in $modules; do "$py" -I -B -W ignore "$cases/tables.py" "$work/$d" "$m" "$work/$d.ndjson" || status=1; done ;;
    esac
  done
done
rm -rf "$scratch/data"
exit $status
