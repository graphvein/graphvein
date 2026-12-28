#!/usr/bin/env bash
# The oracle of login checks whose helper gives the refusal back (rows LC-43
# to LC-45 of docs/contract/claims/login-checks.md). Opt-in, never run by CI.
#
# Serves the synthetic fixtures login-checks/nextreturn, nextglobal, nextlate,
# nextpages and nextapp with the real Next.js on 127.0.0.1, a free port from
# 48270 to 48279, sends each route a request without a login and compares what
# happens with the golden; then login-checks/trpcfront with the real tRPC and
# Express on port 4003, behind a middleware that signs every visitor in as a
# guest. No corpus code is run.
#
# Usage: bash scripts/oracle/login_returned.sh --scratch DIR
# Needs node and npm. Writes only under --scratch. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'login_returned: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
scratch=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)

# All MIT, next-auth ISC, typescript Apache-2.0.
if [ ! -d "$scratch/node_modules/@trpc/server" ]; then
  (cd "$scratch" && npm init -y >/dev/null && npm install --silent --ignore-scripts next@15.5.4 react@19.0.0 react-dom@19.0.0 zod@3.25.76 typescript@5.9.2 @types/react@19.0.0 @types/node@22.0.0 jsonwebtoken@9.0.2 next-auth@4.24.11 better-auth@1.3.34 cors@2.8.5 @trpc/server@11.4.3 express@4.21.2)
fi

node "$here/login_returned.mjs" "$scratch" "$root/testdata/fixtures/login-checks"
