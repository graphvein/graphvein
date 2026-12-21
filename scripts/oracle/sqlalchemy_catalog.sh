#!/usr/bin/env bash
# The SQLAlchemy model fixture oracle of T101 (ADR 0110). Never run by CI.
#
# Creates the scratch database sa_oracle on the Postgres cluster at --pg
# (host:port, user graphvein), then runs sqlalchemy_catalog.py with each
# virtual environment's Python on every module of
# testdata/fixtures/sqlalchemy-models, compares with the contract's predicted
# facts (testdata/fixtures/sqlalchemy-models.oracle/expect.json) and writes
# catalog-<sqlalchemy version>.json under --scratch. The exit status is 1 on
# any disagreement.
#
# Usage:
#   bash scripts/oracle/sqlalchemy_catalog.sh --scratch DIR --pg 127.0.0.1:PORT \
#       --python VENV20_PYTHON --python VENV21_PYTHON
#
# Each virtual environment holds the pinned wheels installed with --no-deps:
# SQLAlchemy 2.0.59 (or 2.1.10), Flask-SQLAlchemy 3.1.1, Flask 3.1.3,
# Werkzeug 3.1.9, Jinja2 3.1.6, itsdangerous 2.2.0, click 8.5.1,
# blinker 1.9.0, MarkupSafe 3.0.4, typing_extensions 4.16.0, greenlet 3.5.6,
# psycopg 3.3.9, psycopg-binary 3.3.9, and for the SA-K4 modules Flask-Login
# 0.6.3 and SQLAlchemy-Utils 0.42.1 (the versions redash and microblog
# lock). Bash 3.2 compatible.
set -euo pipefail

die() { printf 'sqlalchemy_catalog: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
fixture="$repo_root/testdata/fixtures/sqlalchemy-models"
scratch="" pg="" pythons=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --pg) pg=$2; shift 2 ;;
    --python) pythons="$pythons $2"; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] && [ -n "$pg" ] && [ -n "$pythons" ] || die "--scratch, --pg and --python are required"
mkdir -p "$scratch"
modules=""
for f in "$fixture"/*.py; do
  m=$(basename "$f" .py)
  modules="$modules $m"
done
status=0
for py in $pythons; do
  "$py" -I -c "import psycopg
with psycopg.connect('postgresql://graphvein@$pg/postgres', autocommit=True) as c:
    c.execute('DROP DATABASE IF EXISTS sa_oracle')
    c.execute('CREATE DATABASE sa_oracle')"
  version=$("$py" -I -c 'import sqlalchemy; print(sqlalchemy.__version__)')
  dir="$scratch/sqlite-$version"
  rm -rf "$dir" && mkdir -p "$dir"
  # shellcheck disable=SC2086
  if ! "$py" -I -B "$here/sqlalchemy_catalog.py" --root "$fixture" --sqlite "$dir" \
      --postgres "postgresql+psycopg://graphvein@$pg/sa_oracle" \
      --expect "$fixture.oracle/expect.json" $modules > "$scratch/catalog-$version.json"; then
    status=1
    printf 'sqlalchemy_catalog: disagreements with SQLAlchemy %s, see %s\n' "$version" "$scratch/catalog-$version.json" >&2
  fi
done
exit $status
