#!/usr/bin/env bash
# Offline check of the npm packages (scripts/npm, ADR 0129) on the host
# system: makes them from a release archive, serves them from a registry on
# this computer, installs graphvein with npm into empty folders, and runs it.
# The program must have the archive's bytes. Run by scripts/test.sh.
#
# Needs Node.js and npm; without them the check is skipped, except in CI.
# Usage: bash scripts/test-npm.sh [KEEPDIR]
#   KEEPDIR  keeps the made packages in this folder
#
# Bash 3.2 compatible; runs in Git Bash on Windows.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
if ! command -v node >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
  if [ "${GITHUB_ACTIONS:-}" = true ]; then
    echo 'test-npm: node and npm are needed in CI' >&2
    exit 1
  fi
  echo 'Skipped the npm package checks: node or npm is not installed.'
  exit 0
fi
tmp=$(mktemp -d)
registry=''
finish() {
  [ -z "$registry" ] || kill "$registry" 2>/dev/null || true
  rm -rf -- "$tmp" || true
}
trap finish EXIT
if command -v cygpath >/dev/null 2>&1; then
  tmp=$(cygpath -m "$tmp")
fi
goos=$(go env GOHOSTOS | tr -d '\r')
goarch=$(go env GOHOSTARCH | tr -d '\r')
version=v0.0.0-test
exe=graphvein
[ "$goos" = windows ] && exe=graphvein.exe
system=$(node -p 'process.platform + "-" + process.arch' | tr -d '\r')

# Without -trimpath the build reuses the packages the test run compiled.
RELEASE_TARGETS="$goos/$goarch" RELEASE_GOFLAGS='' BUILD_DATE=2026-11-20T10:00:00Z \
  bash scripts/release-archives.sh "$version" "$tmp/dist" >/dev/null
go run ./scripts/npm -version "$version" -archives "$tmp/dist" -out "$tmp/packages" -targets "$goos/$goarch" >/dev/null
[ $# -eq 0 ] || { mkdir -p "$1" && cp "$tmp/packages/"*.tgz "$1/"; }

node scripts/npm/registry.cjs "$tmp/packages" "$tmp/port" &
registry=$!
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
  [ -s "$tmp/port" ] && break
  sleep 0.5
done
# Nothing of the user's npm settings, cache or registry takes part.
: > "$tmp/npmrc"
export npm_config_userconfig="$tmp/npmrc" npm_config_globalconfig="$tmp/npmrc-global"
export npm_config_cache="$tmp/cache" npm_config_registry="http://127.0.0.1:$(cat "$tmp/port")/"
export npm_config_audit=false npm_config_fund=false npm_config_update_notifier=false npm_config_min_release_age=0
export npm_config_noproxy=127.0.0.1

mkdir "$tmp/project" "$tmp/npx" "$tmp/bare"
(cd "$tmp/project" && npm install --prefix . graphvein >/dev/null)
mkdir "$tmp/archive"
if [ "$goos" = windows ]; then
  # Not every Windows has unzip, and Git Bash's tar reads no zip files.
  cat > "$tmp/unpack.go" <<'GO'
package main

import (
	"archive/zip"
	"log"
	"os"
)

func main() {
	r, err := zip.OpenReader(os.Args[1])
	if err == nil {
		err = os.CopyFS(os.Args[2], r)
	}
	if err != nil {
		log.Fatal(err)
	}
}
GO
  go run "$tmp/unpack.go" "$tmp/dist/graphvein-$version-$goos-$goarch.zip" "$tmp/archive"
else
  tar -xzf "$tmp/dist/graphvein-$version-$goos-$goarch.tar.gz" -C "$tmp/archive"
fi
installed="$tmp/project/node_modules/@graphvein/$system"
cmp "$tmp/archive/graphvein-$version-$goos-$goarch/$exe" "$installed/$exe"
for f in LICENSE NOTICE THIRD_PARTY_NOTICES; do
  cmp "$tmp/archive/graphvein-$version-$goos-$goarch/$f" "$installed/$f"
done
node scripts/npm/check.cjs "$tmp/project/node_modules/graphvein/bin/graphvein.js" "$version" "$tmp/check"

# npx, from an empty folder.
first=$(cd "$tmp/npx" && npx -y graphvein version | tr -d '\r' | head -1)
[ "$first" = "graphvein $version" ] || { echo "test-npm: npx printed $first" >&2; exit 1; }

# Without the optional packages the launcher says what is missing.
(cd "$tmp/bare" && npm install --prefix . --omit=optional graphvein >/dev/null)
if said=$(node "$tmp/bare/node_modules/graphvein/bin/graphvein.js" version 2>&1); then
  echo 'test-npm: the launcher ran without a program' >&2
  exit 1
fi
case "$said" in
  *"@graphvein/$system"*--include=optional*) ;;
  *) echo "test-npm: the launcher said: $said" >&2; exit 1 ;;
esac

# scripts/npm-publish.sh with a stand-in for npm: the order, the tags, waiting for the system packages, and a repeated run. The npm
# workflow runs it on Linux; Git Bash cannot name a C:/ folder in PATH.
if [ "$goos" = windows ]; then
  printf 'npm package checks passed.\n'
  exit 0
fi
scripts=$PWD/scripts
mkdir "$tmp/fake" "$tmp/state"
cat > "$tmp/fake/npm" <<'FAKE'
#!/usr/bin/env bash
# view NAME@VERSION version | view graphvein dist-tags.latest | publish FILE ... :
# $STATE holds what is published, $LATEST the newest version ("" is an error).
set -eu
if [ "$1" = view ] && [ "$3" = dist-tags.latest ]; then
  [ -n "$LATEST" ] || exit 1
  printf '%s\n' "$LATEST"
  exit 0
fi
if [ "$1" = view ]; then
  file="$STATE/$(printf '%s' "$2" | tr '/' '+')"
  [ -f "$file" ] || exit 1
  printf '%s\n' "${2##*@}"
  exit 0
fi
case $2 in
  /* | ./* | ../*) ;;
  *) echo "npm would take $2 for a repository on GitHub" >&2; exit 1 ;;
esac
spec=$(tar -xOzf "$2" package/package.json | node -p "const p = JSON.parse(require('fs').readFileSync(0, 'utf8')); p.name + '@' + p.version")
printf '%s\n' "$spec" "$*" | sed "s|$PACKAGES/||" >> "$STATE/log"
: > "$STATE/$(printf '%s' "$spec" | tr '/' '+')"
FAKE
chmod +x "$tmp/fake/npm"
(cd "$tmp/packages" && ls ./*.tgz | sed 's|^\./||' | sort -r) > "$tmp/list"
LATEST=0.0.0
publish() { STATE="$tmp/state" LATEST="$LATEST" PACKAGES="$tmp/packages" NPM_PUBLISH_WAIT=0 PATH="$tmp/fake:$PATH" bash scripts/npm-publish.sh "$tmp/packages" "$1"; }
sort "$tmp/list" > "$tmp/wrong"
if publish "$tmp/wrong" >/dev/null 2>&1; then
  echo 'test-npm: graphvein was published before its programs' >&2
  exit 1
fi
LATEST=''
if publish "$tmp/list" >/dev/null 2>&1; then
  echo 'test-npm: published without knowing the latest version' >&2
  exit 1
fi
LATEST=0.0.0
[ ! -f "$tmp/state/log" ]
publish "$tmp/list" >/dev/null
{
  echo "@graphvein/$system@0.0.0-test"
  echo "publish graphvein-$system-0.0.0-test.tgz --access public --tag next --provenance"
  echo 'graphvein@0.0.0-test'
  echo 'publish graphvein-0.0.0-test.tgz --access public --tag next --provenance'
} > "$tmp/want"
diff "$tmp/want" "$tmp/state/log"
publish "$tmp/list" >/dev/null
diff "$tmp/want" "$tmp/state/log"

# The npm workflow names the folder without "./". npm itself, asked with the
# script's path, takes it for a file, and the plain path for a repository.
rm -rf "$tmp/state" && mkdir "$tmp/state"
(cd "$tmp" && STATE="$tmp/state" LATEST=0.0.0 PACKAGES=./packages NPM_PUBLISH_WAIT=0 PATH="$tmp/fake:$PATH" \
  bash "$scripts/npm-publish.sh" packages list >/dev/null)
diff "$tmp/want" "$tmp/state/log"
(cd "$tmp" && npm publish "./packages/graphvein-0.0.0-test.tgz" --dry-run --tag next >/dev/null 2>&1) || {
  echo 'test-npm: npm does not take the path of a package for a file' >&2
  exit 1
}

# The tag of a version: an older release does not take the newer one's place.
tag() { # VERSION LATEST PRERELEASE WANT
  rm -rf "$tmp/state" "$tmp/tagged"
  mkdir -p "$tmp/state" "$tmp/tagged/package"
  printf '{"name":"graphvein","version":"%s"}\n' "$1" > "$tmp/tagged/package/package.json"
  tar -czf "$tmp/tagged/one.tgz" -C "$tmp/tagged" package/package.json
  echo one.tgz > "$tmp/tagged/list"
  STATE="$tmp/state" LATEST="$2" PACKAGES="$tmp/tagged" NPM_PRERELEASE="$3" PATH="$tmp/fake:$PATH" \
    bash scripts/npm-publish.sh "$tmp/tagged" "$tmp/tagged/list" >/dev/null
  if ! grep -q -- "--tag $4 --provenance" "$tmp/state/log"; then
    echo "test-npm: $1 after $2 (pre-release: $3) is not published as $4:" >&2
    cat "$tmp/state/log" >&2
    exit 1
  fi
}
tag 0.4.4 0.0.0 false latest
tag 0.5.0 0.4.12 false latest
tag 0.10.0 0.9.1 false latest
tag 0.4.4 0.5.0 false v0.4-latest
tag 0.4.4 0.4.10 false v0.4-latest
tag 0.6.0 0.5.0 true next
tag 0.6.0-rc.1 0.5.0 false next
printf 'npm package checks passed.\n'
