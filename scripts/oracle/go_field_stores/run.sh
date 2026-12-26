#!/usr/bin/env bash
# The field store oracle of rows GR-F1 and GR-F2 (docs/extract/routes.md).
# Opt-in, never run by CI; it needs the Go module proxy (gorilla/mux v1.8.1,
# chi v5.2.3, gin v1.12.0) and Python 3. gen.py writes COUNT synthetic
# programs from SEED, each storing routers through another owner expression
# and store form; the real routers and `graphvein index` read the same
# programs, and a claimed path the router does not serve is an error (exit
# status 1). Deletes nothing: OUT must be new. Bash 3.2 compatible.
#
# Usage: bash scripts/oracle/go_field_stores/run.sh OUT GRAPHVEIN [SEED [COUNT]]
set -euo pipefail

die() { printf 'go_field_stores oracle: %s\n' "$*" >&2; exit 1; }

[ $# -ge 2 ] || die "usage: run.sh OUT GRAPHVEIN [SEED [COUNT]]"
[ ! -e "$1" ] || die "$1 exists, name a new directory"
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
gv=$2
seed=${3:-126}
count=${4:-400}
python3 "$here/gen.py" "$out" "$seed" "$count"
(cd "$out/run" && GOFLAGS=-mod=mod go run . > "$out/served.txt" 2> "$out/run.log") || { tail -40 "$out/run.log" >&2; die "the programs do not run"; }
XDG_DATA_HOME="$out/data" XDG_CONFIG_HOME="$out/config" "$gv" index -emit "$out/index.ndjson" "$out/src" > "$out/index.log" 2>&1 || { tail "$out/index.log" >&2; die "index failed"; }
printf 'seed %s: ' "$seed"
python3 "$here/compare.py" "$out"
