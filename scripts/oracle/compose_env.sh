#!/usr/bin/env bash
# The Compose environment oracle of the service identity reader (T119,
# ADR 0107). Never run by CI.
#
# Writes the oracle cases (the documented precedence cases and the
# outbound-identity fixture) under --scratch with the identity package's
# test, builds scripts/oracle/compose_env/main.go in a scratch module at
# compose-go v2.16.2 (Apache-2.0, from the Go module proxy), loads every
# case with and without its shell environment, then compares:
#
#   bash scripts/oracle/compose_env.sh --scratch DIR
#
# The comparison is TestComposeEnvOracle in internal/extract/identity;
# every disagreement is a precision stop. Writes only under --scratch.
# Bash 3.2 compatible.
set -euo pipefail

die() { printf 'compose_env: %s\n' "$*" >&2; exit 1; }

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
cases="$scratch/cases"
rm -rf "$cases"
mkdir -p "$cases"
(cd "$repo" && GRAPHVEIN_COMPOSE_ENV_WRITE="$cases" go test ./internal/extract/identity -run TestComposeEnvOracle -count=1 >/dev/null) || die "writing the cases failed"

mod="$scratch/compose_env"
mkdir -p "$mod"
sed '1{/^\/\/go:build ignore$/d;}' "$here/compose_env/main.go" > "$mod/main.go"
(
  cd "$mod"
  export GOPATH="$scratch/gopath" GOCACHE="$scratch/gocache" GOFLAGS=-modcacherw
  [ -f go.mod ] || go mod init composeenvoracle >/dev/null 2>&1
  go get github.com/compose-spec/compose-go/v2@v2.16.2 >/dev/null 2>&1
  go mod tidy >/dev/null 2>&1
  go build -o compose_env .
) || die "building the oracle failed"
"$mod/compose_env" "$cases/manifest.json" > "$scratch/oracle.json" || die "the oracle failed"
(cd "$repo" && GRAPHVEIN_COMPOSE_ENV_ORACLE="$scratch/oracle.json" GRAPHVEIN_COMPOSE_ENV_WRITE="$cases" go test ./internal/extract/identity -run TestComposeEnvOracle -count=1 -v)
