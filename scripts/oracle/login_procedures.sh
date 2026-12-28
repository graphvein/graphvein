#!/usr/bin/env bash
# The oracle of login checks of tRPC procedures and Next.js server actions
# (rows LC-13 and LC-28 of docs/contract/claims/login-checks.md). Opt-in, never
# run by CI.
#
# Serves the synthetic fixtures login-checks/trpcapp, trpcpages, trpcserver and
# actionsapp with the real tRPC and Next.js on 127.0.0.1, ports 48280 to 48283,
# sends each procedure and action a request without and with a login, and
# compares what happens with the golden. No corpus code is run.
#
# Usage: bash scripts/oracle/login_procedures.sh --scratch DIR
# Needs node and npm. Writes only under --scratch. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'login_procedures: %s\n' "$*" >&2; exit 1; }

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
fixture="$root/testdata/fixtures/login-checks"

# All MIT.
if [ ! -d "$scratch/trpc/node_modules/esbuild" ]; then
  mkdir -p "$scratch/trpc" "$scratch/trpc10"
  (cd "$scratch/trpc" && npm init -y >/dev/null && npm install --silent --ignore-scripts @trpc/server@11.4.3 typescript@5.9.2 cors@2.8.5 esbuild@0.25.9)
  (cd "$scratch/trpc10" && npm init -y >/dev/null && npm install --silent --ignore-scripts @trpc/server@10.45.2)
fi
if [ ! -d "$scratch/actions/node_modules/next" ]; then
  mkdir -p "$scratch/actions"
  (cd "$scratch/actions" && npm init -y >/dev/null && npm install --silent --ignore-scripts next@15.5.4 react@19.0.0 react-dom@19.0.0 zod@3.25.76 typescript@5.9.2 @types/react@19.0.0 @types/node@22.0.0)
fi

node "$here/login_procedures.mjs" "$scratch" "$fixture" "$fixture.golden.json"
