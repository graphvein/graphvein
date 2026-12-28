#!/usr/bin/env bash
# The oracle of login checks across services (rows LC-29 to LC-39 and LC-42 of
# docs/contract/claims/login-checks.md). Opt-in, never run by CI.
#
# Runs the synthetic fixtures login-check-services and login-check-gateway with
# the real clients and servers on 127.0.0.1, ports 48270 to 48277, sends each
# route a request without a login, with an empty, a wrong and a right one, and
# with the asked service switched off, and compares the answers with the
# goldens. No corpus code is run.
#
# Usage: bash scripts/oracle/login_services.sh --scratch DIR [--nginx NGINX]
# Needs python3, node, npm and go. Writes only under --scratch. Without --nginx
# the gateway is left out. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'login_services: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
scratch="" nginx=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --nginx) nginx=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)

if [ ! -x "$scratch/venv/bin/python" ]; then
  python3 -m venv "$scratch/venv"
  # Licences: MIT (fastapi), BSD-3-Clause (httpx, uvicorn), Apache-2.0
  # (requests, aiohttp).
  "$scratch/venv/bin/pip" install -q fastapi==0.115.0 httpx==0.27.0 uvicorn==0.30.0 requests==2.32.3 aiohttp==3.11.11
fi
if [ ! -d "$scratch/node/node_modules/axios" ]; then
  mkdir -p "$scratch/node"
  # Both MIT.
  (cd "$scratch/node" && printf '{"name":"login-services","private":true}\n' > package.json && npm install --ignore-scripts --no-audit --no-fund axios@1.7.9 express@4.21.2)
fi
rm -rf "$scratch/services" "$scratch/gateway"
cp -R "$root/testdata/fixtures/login-check-services" "$scratch/services"
cp -R "$root/testdata/fixtures/login-check-gateway" "$scratch/gateway"
ln -s "$scratch/node/node_modules" "$scratch/services/web/node_modules"
sed 's/":8080"/"127.0.0.1:48276"/' "$scratch/services/edge/main.go" > "$scratch/services/edge/main.go.new"
mv "$scratch/services/edge/main.go.new" "$scratch/services/edge/main.go"
(cd "$scratch/services/edge" && go build -o "$scratch/edge" .)
"$scratch/venv/bin/python" "$here/login_services.py" "$root" "$scratch" "$nginx"
