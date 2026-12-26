#!/usr/bin/env bash
# The Express middleware oracle (ADR 0119, rows SH-E37..SH-E43 of
# docs/contract/claims/route-shape-express.md). Opt-in, never run by CI.
#
# Installs the pinned packages of express4/ and express5/ into the scratch
# directory (npm ci --ignore-scripts), links them beside a copy of
# testdata/fixtures/express-middleware and runs oracle.cjs under each
# Express major against the stored shapes: the golden, or --snapshot FILE
# (an NDJSON stream of `graphvein index --emit` on the fixture).
#
# Usage: bash scripts/oracle/express_shape/middleware/run.sh --scratch DIR [--snapshot FILE]
# Writes only under --scratch. Needs node 22 or later and npm on PATH.
# Bash 3.2 compatible.
set -euo pipefail

die() { printf 'express middleware oracle: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../../../.." && pwd)
scratch=""
claims="$repo_root/testdata/fixtures/express-middleware.golden.json"
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --snapshot) claims=$(cd "$(dirname "$2")" && pwd)/$(basename "$2"); shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
failed=0
for major in 4 5; do
  dir="$scratch/express$major"
  mkdir -p "$dir"
  if ! cmp -s "$here/express$major/package-lock.json" "$dir/package-lock.json" || [ ! -d "$dir/node_modules" ]; then
    cp "$here/express$major/package.json" "$here/express$major/package-lock.json" "$dir/"
    (cd "$dir" && npm ci --ignore-scripts --no-audit --no-fund >/dev/null)
  fi
  rm -rf "$dir/src" "$dir/v5"
  cp -R "$repo_root/testdata/fixtures/express-middleware/src" "$repo_root/testdata/fixtures/express-middleware/v5" "$dir/"
  # The one package the fixture names that is in no table.
  mkdir -p "$dir/node_modules/express-unlisted"
  echo 'module.exports = () => (req, res, next) => next();' > "$dir/node_modules/express-unlisted/index.js"
  for keys in "" 1; do
    ORACLE_KEYS=$keys NODE_ENV=test node "$here/oracle.cjs" --work "$dir" --claims "$claims" --cases "$here/cases.json" --out "$dir/result${keys:+-keys}.json" || failed=1
  done
done
exit $failed
