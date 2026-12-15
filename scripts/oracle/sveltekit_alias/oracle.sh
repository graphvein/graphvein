#!/usr/bin/env bash
# Opt-in oracle for the SvelteKit generated configuration rows (SK-1..SK-6,
# docs/lang/typescript-sveltekit.md). It installs pinned SvelteKit releases
# into WORKDIR (never into the repository), copies each package of the
# fixture testdata/fixtures/sveltekit-alias into a case per release, runs
# `svelte-kit sync` there and keeps the configuration it writes. The Go test
# TestSvelteKitOracle (GRAPHVEIN_SVELTEKIT_ORACLE_DIR=WORKDIR) compares it
# with the configuration Graphvein writes for the same case.
#
#   bash scripts/oracle/sveltekit_alias/oracle.sh WORKDIR [VERSION...]
#
# Every installed package must be at least 14 days old: npm resolves with
# --before. Packages: @sveltejs/kit (MIT), vite 5.4.21 (MIT), svelte 4.2.19
# (MIT), @sveltejs/vite-plugin-svelte 3.1.2 (MIT). Install scripts are not
# run. Only the fixture's own svelte.config.js files are executed.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
work=${1:?usage: oracle.sh WORKDIR [VERSION...]}
shift
versions="$*"
if [ -z "$versions" ]; then
  versions="2.0.0 2.2.0 2.5.2 2.5.3 2.5.9 2.5.26 2.23.0 2.26.0 2.29.0 2.51.0 2.56.0 2.62.0 2.63.0 2.66.0 2.70.3 2.70.4"
fi
before=${SVELTEKIT_ORACLE_BEFORE:-2026-11-30T00:00:00Z}
fixture=testdata/fixtures/sveltekit-alias
mkdir -p "$work"
for v in $versions; do
  dir="$work/kit-$v"
  if [ ! -x "$dir/node_modules/.bin/svelte-kit" ]; then
    mkdir -p "$dir"
    printf '{ "name": "oracle-kit", "private": true, "type": "module" }\n' > "$dir/package.json"
    (cd "$dir" && npm install --silent --ignore-scripts --no-audit --no-fund --before="$before" \
      "@sveltejs/kit@$v" vite@5.4.21 svelte@4.2.19 @sveltejs/vite-plugin-svelte@3.1.2)
  fi
  for pkg in default custom-lib custom-alias custom-files; do
    case_dir="$dir/cases/$pkg"
    rm -rf "$case_dir"
    mkdir -p "$case_dir/repo"
    cp -R "$fixture/$pkg/." "$case_dir/repo/"
    # The case pins the release under test.
    sed -i.bak "s/\"version\": \"2\.70\.3\"/\"version\": \"$v\"/" "$case_dir/repo/package-lock.json"
    rm -f "$case_dir/repo/package-lock.json.bak"
    # svelte-kit sync runs in a copy, so the inventory stays the fixture's.
    cp -R "$case_dir/repo" "$case_dir/run"
    (cd "$case_dir/run" && "$dir/node_modules/.bin/svelte-kit" sync > ../sync.log 2>&1) || {
      echo "sync failed for $pkg at $v (see $case_dir/sync.log)" >&2
      continue
    }
    out=.svelte-kit; [ "$pkg" = custom-files ] && out=.out
    cp "$case_dir/run/$out/tsconfig.json" "$case_dir/generated.json"
    rm -rf "$case_dir/run"
    echo "kit $v $pkg: generated"
  done
done
