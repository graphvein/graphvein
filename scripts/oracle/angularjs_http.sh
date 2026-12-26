#!/usr/bin/env bash
# The AngularJS oracle of the `$http` reader (ADR 0113). Never run by CI.
#
# Installs AngularJS 1.6.7 and 1.8.3 and jsdom 31.0.1 (all MIT, install
# scripts off) under --scratch, writes the reader's own cases with
# TestAngularJSCalls, runs each case in the real framework with a recording
# $httpBackend, and starts the pages of
# internal/extract/angularjs/testdata/pages.json with AngularJS's own
# automatic start, and runs the pages of several scripts of scripts.json,
# each script as a page's script in one shared scope:
#
#   bash scripts/oracle/angularjs_http.sh --scratch DIR
#
# Every request the reader claims must be one the framework sends, and
# every page must start the module and injection mode the reader reads. A
# disagreement is a precision stop (exit 1). Writes only under --scratch.
# Bash 3.2 compatible.
set -euo pipefail

die() { printf 'angularjs_http: %s\n' "$*" >&2; exit 1; }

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

(cd "$repo" && GRAPHVEIN_ANGULARJS_WRITE="$scratch/calls.json" go test ./internal/lang/typescript -run 'TestAngularJSCalls$' -count=1 >/dev/null) || die "writing the cases failed"
if [ ! -d "$scratch/node_modules/jsdom" ]; then
  echo '{"private":true}' > "$scratch/package.json"
  (cd "$scratch" && npm install --ignore-scripts --no-audit --no-fund jsdom@31.0.1 \
    angular-1.6.7@npm:angular@1.6.7 angular-1.8.3@npm:angular@1.8.3) || die "installing the packages failed"
fi
node "$here/angularjs_http.mjs" "$scratch" "$repo/internal/extract/angularjs/testdata/pages.json" "$repo/internal/extract/angularjs/testdata/scripts.json"
