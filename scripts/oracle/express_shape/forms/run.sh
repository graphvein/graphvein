#!/usr/bin/env bash
# The Express forms oracle (rows SH-E23..SH-E51 and SH-V1 of
# docs/contract/claims/route-shape-express.md). Opt-in, never run by CI.
#
# Uses the pinned packages of ../middleware/express4 and express5 in the
# scratch directory (npm ci --ignore-scripts), copies
# testdata/fixtures/express-forms beside them, indexes each of its roots
# and runs forms.cjs under each Express major.
#
# It ends with random middleware (random.cjs, random-check.cjs): COUNT of
# them, 750 unless given, from SEED.
#
# Usage: bash scripts/oracle/express_shape/forms/run.sh --scratch DIR [--graphvein BINARY] [--random COUNT] [--seed SEED]
# Writes only under --scratch. Needs node 22 or later, npm, and go when no
# binary is given. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'express forms oracle: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../../../.." && pwd)
packages="$here/../middleware"
scratch=""
binary=""
count=750
seed=7
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --graphvein) binary=$(cd "$(dirname "$2")" && pwd)/$(basename "$2"); shift 2 ;;
    --random) count=$2; shift 2 ;;
    --seed) seed=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
if [ -z "$binary" ]; then
  binary="$scratch/graphvein"
  (cd "$repo_root" && go build -o "$binary" ./cmd/graphvein)
fi
failed=0
for root in main patched called built replacer onepatched tested spec; do
  rm -rf "$scratch/index"
  mkdir -p "$scratch/index/data" "$scratch/index/config"
  cp -R "$repo_root/testdata/fixtures/express-forms/$root" "$scratch/index/fixture"
  (cd "$scratch/index/fixture" && XDG_DATA_HOME="$scratch/index/data" XDG_CONFIG_HOME="$scratch/index/config" "$binary" index --emit "$scratch/$root.ndjson" . >"$scratch/$root.log" 2>&1) || die "indexing $root failed, see $scratch/$root.log"
done
rm -rf "$scratch/index" "$scratch/generated"
mkdir -p "$scratch/index/data" "$scratch/index/config"
node "$here/random.cjs" --seed "$seed" --count "$count" --out "$scratch/generated/random"
(cd "$scratch/generated/random" && XDG_DATA_HOME="$scratch/index/data" XDG_CONFIG_HOME="$scratch/index/config" "$binary" index --emit "$scratch/random.ndjson" . >"$scratch/random.log" 2>&1) || die "indexing the random middleware failed, see $scratch/random.log"
for major in 4 5; do
  dir="$scratch/express$major"
  mkdir -p "$dir"
  if ! cmp -s "$packages/express$major/package-lock.json" "$dir/package-lock.json" || [ ! -d "$dir/node_modules" ]; then
    cp "$packages/express$major/package.json" "$packages/express$major/package-lock.json" "$dir/"
    (cd "$dir" && npm ci --ignore-scripts --no-audit --no-fund >/dev/null)
  fi
  # The packages of the fixture that no table lists.
  mkdir -p "$dir/node_modules/express-unlisted"
  cp "$here/express-unlisted.js" "$dir/node_modules/express-unlisted/index.js"
  for root in main patched called built replacer onepatched tested spec; do
    rm -rf "${dir:?}/$root"
    cp -R "$repo_root/testdata/fixtures/express-forms/$root" "$dir/$root"
    if [ "$root" = built ]; then
      # The package's build: its CommonJS entry gives the source's exports.
      mkdir -p "$dir/built/packages/kit/dist" "$dir/built/node_modules/@forms"
      for entry in index extra; do
        printf 'module.exports = require("../src/%s.ts");\n' "$entry" >"$dir/built/packages/kit/dist/$entry.cjs"
      done
      ln -s ../../packages/kit "$dir/built/node_modules/@forms/kit"
    fi
    node "$here/forms.cjs" --work "$dir" --claims "$scratch/$root.ndjson" --root "$root" || failed=1
  done
  rm -rf "${dir:?}/random"
  cp -R "$scratch/generated/random" "$dir/random"
  node "$here/random-check.cjs" --work "$dir" --claims "$scratch/random.ndjson" 2>/dev/null || failed=1
done
exit $failed
