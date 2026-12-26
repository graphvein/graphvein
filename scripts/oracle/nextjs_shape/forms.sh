#!/usr/bin/env bash
# The Next.js route handler forms (rows SH-N4, SH-N8 and SH-N31 of
# docs/contract/claims/route-shape-nextjs.md): every handler of
# testdata/fixtures/nextjs-shape-forms runs in a built Next.js app and
# echoes what it reads of the query or the body; a section Graphvein stores
# as none_found or provably_none must not come back. Opt-in, never run by
# CI. Writes only under --scratch, the directory of nextjs_shape.sh.
#
#   bash scripts/oracle/nextjs_shape/forms.sh --scratch DIR \
#     [--sets "next14 next15 next16"] [--graphvein BINARY] [--port 54410]
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
scratch=""
sets="next14 next15 next16"
binary=""
port=54410
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --sets) sets=$2; shift 2 ;;
    --graphvein) binary=$(cd "$(dirname "$2")" && pwd)/$(basename "$2"); shift 2 ;;
    --port) port=$2; shift 2 ;;
    *) echo "unknown argument $1" >&2; exit 2 ;;
  esac
done
[ -n "$scratch" ] || { echo "--scratch is required" >&2; exit 2; }
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
export NEXT_TELEMETRY_DISABLED=1
if [ -z "$binary" ]; then
  binary="$scratch/graphvein"
  (cd "$repo" && go build -o "$binary" ./cmd/graphvein)
fi
rm -rf "$scratch/forms"
mkdir -p "$scratch/forms/data" "$scratch/forms/config"
cp -R "$repo/testdata/fixtures/nextjs-shape-forms" "$scratch/forms/fixture"
(cd "$scratch/forms/fixture" && XDG_DATA_HOME="$scratch/forms/data" XDG_CONFIG_HOME="$scratch/forms/config" "$binary" index --emit "$scratch/forms.ndjson" . > "$scratch/forms.log" 2>&1)

status=0
for set in $sets; do
  inst="$scratch/$set"
  mkdir -p "$inst"
  if [ ! -d "$inst/node_modules" ]; then
    cp "$here/$set/package.json" "$here/$set/package-lock.json" "$inst/"
    (cd "$inst" && npm ci --ignore-scripts --no-audit --no-fund > "$inst/npm.log" 2>&1)
  fi
  app="$inst/forms"
  rm -rf "$app"
  cp -R "$repo/testdata/fixtures/nextjs-shape-forms" "$app"
  rm -f "$app/package.json"
  echo "module.exports = { typescript: { ignoreBuildErrors: true } };" > "$app/next.config.js"
  mkdir -p "$app/app/oracle"
  printf "export default function Page() { return 'oracle'; }\n" > "$app/app/oracle/page.tsx"
  printf "export default function Layout({ children }: any) { return (<html><body>{children}</body></html>); }\n" > "$app/app/layout.tsx"
  # Handlers that pass the request on call the host x: the server answers
  # with the body it was sent.
  cat > "$app/fetch-x.cjs" <<'SHIM'
const real = globalThis.fetch;
globalThis.fetch = async (input, init) => {
  const url = typeof input === 'string' ? input : input.url;
  if (!/^http:\/\/x\/?$/.test(url)) return real(input, init);
  const body = typeof input === 'string' ? init && init.body : input.body;
  return new Response(body ? await new Response(body).text() : '');
};
SHIM
  echo "== $set: next build" >&2
  (cd "$app" && "$inst/node_modules/.bin/next" build > "$inst/forms-build.log" 2>&1) || { echo "$set: build failed, see $inst/forms-build.log" >&2; status=1; continue; }
  NODE_OPTIONS="--require $app/fetch-x.cjs" setsid bash -c 'cd "$1" && exec "$2" start -H 127.0.0.1 -p "$3"' _ "$app" "$inst/node_modules/.bin/next" "$port" > "$inst/forms-start.log" 2>&1 &
  pid=$!
  for _ in $(seq 1 60); do
    if curl -s -o /dev/null "http://127.0.0.1:$port/api/plain"; then break; fi
    sleep 1
  done
  node "$here/forms.mjs" "$scratch/forms.ndjson" "http://127.0.0.1:$port" "$set" || status=1
  kill -- "-$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
done
exit $status
