#!/usr/bin/env bash
# The Spring Security oracle (rows LC-14 to LC-16 of
# docs/contract/claims/login-checks.md, ADR 0139). Never run by CI; opt-in
# like the other oracles.
#
# 1. TestSpringLoginOracle (phase probes) writes one request without a login
#    per route of the fixture, with and without a trailing slash.
# 2. Each application of the fixture is built with Maven and started on
#    127.0.0.1; curl sends the requests.
# 3. TestSpringLoginOracle (phase compare) compares the answers: a route with
#    a check refuses the request as listed, a route without one serves it.
#
# Usage:
#   bash scripts/oracle/spring_login.sh --scratch DIR [--port N]
#
# DIR must not exist yet: the script writes only there and removes nothing.
# Needs go, curl, a JDK 21, Maven and Maven Central. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'spring_login: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
scratch=""
port=18431
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --port) port=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch DIR is required"
[ ! -e "$scratch" ] || die "$scratch exists already"
for tool in go curl javac java mvn; do
  command -v "$tool" >/dev/null || die "$tool not found"
done
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)

phase() {
  (cd "$repo_root" && GRAPHVEIN_SPRING_LOGIN_PHASE="$1" GRAPHVEIN_SPRING_LOGIN_DIR="$scratch" \
    go test -count=1 -v -run '^TestSpringLoginOracle$' ./internal/extract/routes) >"$scratch/$1.log" 2>&1 \
    || { cat "$scratch/$1.log" >&2; die "phase $1 failed"; }
}

server=""
stop() { if [ -n "$server" ]; then kill "$server" 2>/dev/null || true; wait "$server" 2>/dev/null || true; server=""; fi; }
trap stop EXIT

phase probes
for app in chains:ChainsApplication older:OlderApplication nochain:NochainApplication forms:FormsApplication guest:GuestApplication library:LibraryApplication loose:LooseApplication twins:TwinsApplication lists:ListsApplication; do
  name=${app%%:*}
  cp -R "$repo_root/testdata/fixtures/login-check-spring/$name" "$scratch/$name"
  (cd "$scratch/$name" && mvn -q -B compile dependency:build-classpath -Dmdep.outputFile=cp.txt >mvn.log 2>&1) || { cat "$scratch/$name/mvn.log" >&2; die "Maven could not build $name"; }
  java -cp "$scratch/$name/target/classes:$(cat "$scratch/$name/cp.txt")" "com.example.$name.${app#*:}" --server.address=127.0.0.1 --server.port="$port" >"$scratch/$name/run.log" 2>&1 &
  server=$!
  up=""
  for _ in $(seq 1 90); do
    if curl -s --noproxy '*' -o /dev/null "http://127.0.0.1:$port/"; then up=1; break; fi
    kill -0 "$server" 2>/dev/null || break
    sleep 1
  done
  [ -n "$up" ] || { cat "$scratch/$name/run.log" >&2; die "$name did not start"; }
  while IFS='	' read -r id method path; do
    answer=$(curl -s --noproxy '*' -X "$method" -o "$scratch/$name/body" -w '%{http_code} %{redirect_url}' "http://127.0.0.1:$port$path")
    printf '%s\t%s\n' "$id" "$answer" >>"$scratch/$name.answers"
  done <"$scratch/$name.probes"
  stop
done
phase compare
grep -E 'compared|PASS' "$scratch/compare.log"
