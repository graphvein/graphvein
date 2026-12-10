#!/usr/bin/env bash
# The TypeScript entry oracle of T104 (commander, @commander-js/extra-typings,
# yargs, @modelcontextprotocol/sdk 1.x, @modelcontextprotocol/server 2.x;
# docs in README.md next to this file). Opt-in, never run by CI; it needs
# the npm registry.
#
# Installs each library release the oracle runs (the behaviour lines'
# representatives, run.mjs LINES, and the releases probes pin) into
# OUT/libs/<lib>-<version>/node_modules with --ignore-scripts, then runs
# every probe of the manifest as real processes (run.mjs) and compares the
# observations with the manifest's truth (checkmanifest.mjs).
#
# Usage:
#   bash scripts/oracle/entry_ts/run.sh OUT MANIFEST
#
# MANIFEST is a round-0 manifest (one JSON object per probe: fixture,
# truth entries, oracle_runs). Writes only under OUT. Fixture code only,
# never corpus code. Bash 3.2 compatible. Needs Node.js 22 or later.
set -euo pipefail

die() { printf 'entry_ts oracle: %s\n' "$*" >&2; exit 1; }

[ $# -eq 2 ] || die "usage: run.sh OUT MANIFEST"
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
manifest=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
libs=$out/libs
mkdir -p "$libs"

# install DIR PACKAGE@VERSION...: one release (and what the oracle needs
# beside it) in its own node_modules.
install() {
	local dir=$libs/$1
	shift
	if [ -d "$dir/node_modules" ]; then
		return 0
	fi
	mkdir -p "$dir"
	(cd "$dir" && printf '{"name":"oracle-lib","version":"1.0.0","private":true}\n' > package.json &&
		npm install --ignore-scripts --no-audit --no-fund "$@" > install.log 2>&1) || die "npm install $* failed (see $dir/install.log)"
}

for v in 2.20.3 8.3.0 9.0.0 9.5.0 11.1.0 12.1.0 13.1.0 14.0.3 15.0.0 15.1.0; do
	install "commander-$v" "commander@$v"
done
install extra-14.0.0 @commander-js/extra-typings@14.0.0 commander@14.0.3
install extra-15.1.0 @commander-js/extra-typings@15.1.0 commander@15.1.0
for v in 17.7.2 18.2.0; do
	install "yargs-$v" "yargs@$v"
done
# The SDK releases with the command-line library a probe that starts its
# server from a command handler uses (yargs with v1, commander with v2).
for v in 1.24.3 1.27.1 1.32.1 1.32.2; do
	install "sdk-$v" "@modelcontextprotocol/sdk@$v" zod@3 yargs@18.2.0
done
# v2: the server package, and the v1 SDK whose client and in-memory
# transport the preload uses.
for v in 2.0.0 2.4.0; do
	install "server-$v" "@modelcontextprotocol/server@$v" @modelcontextprotocol/sdk@1.32.2 zod@4 commander@15.1.0
done

# The tools probes with a `build` or a `script` run beside the release
# under test (run.mjs): the TypeScript compiler, tsup and esbuild that
# write compiled output, ts-node, tsx and babel-node (with the Babel presets
# a probe's configuration names) that run a script, and a preload package.
install tools typescript@5.9.3 tsup@8.5.1 esbuild@0.27.0 ts-node@10.9.2 tsx@4.21.0 dotenv@16.6.1 @types/node@24.10.1 \
	@babel/node@7.28.0 @babel/core@7.28.5 @babel/preset-env@7.28.5 @babel/preset-typescript@7.28.5

node "$here/run.mjs" "$out" "$libs" "$manifest"
node "$here/checkmanifest.mjs" "$manifest" "$out/truth.jsonl"
