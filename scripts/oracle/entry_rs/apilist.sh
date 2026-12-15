#!/usr/bin/env bash
# The Rust API audit's listing (T104, the Rust API audit, an internal record):
# downloads every admitted release of clap, clap_builder, clap_derive, rmcp
# and rmcp-macros (admitted.json) from static.crates.io, checks each
# archive against the crates.io index checksum, extracts it into scratch,
# builds the generator (apilist/, syn only) and prints the listing.
#
# Usage: scripts/oracle/entry_rs/apilist.sh <scratch> > listing.jsonl
#        GRAPHVEIN_RS_APILIST=listing.jsonl go test ./scripts/private/t104audit -run TestRSAPIAuditListing
#
# With FOLLOW=<file> it prints the per-release hashes of the functions the
# file names instead (apilist follow; the behaviour lines' change points).
# Opt-in, never run by CI; it needs crates.io. The crates are parsed, never
# built or run.
set -euo pipefail
if [ "$#" -ne 1 ]; then
	echo "usage: $0 <scratch>" >&2
	exit 2
fi
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1"
scratch=$(cd "$1" && pwd)
mkdir -p "$scratch/crates" "$scratch/src" "$scratch/index"
python3 -I - "$here/admitted.json" "$scratch" <<'PY'
import hashlib, json, os, sys, tarfile, urllib.request
admitted = json.load(open(sys.argv[1]))
scratch = sys.argv[2]
ua = {"User-Agent": "graphvein-audit (generic client)"}
for crate, versions in admitted.items():
    prefix = (crate[:2] + "/" + crate[2:4] if len(crate) > 3 else "3/" + crate[0]) + "/" + crate
    req = urllib.request.Request("https://index.crates.io/" + prefix, headers=ua)
    index = {}
    for line in urllib.request.urlopen(req).read().decode().splitlines():
        e = json.loads(line)
        index[e["vers"]] = e["cksum"]
    for v in versions:
        path = os.path.join(scratch, "crates", "%s-%s.crate" % (crate, v))
        if not os.path.exists(path):
            req = urllib.request.Request("https://static.crates.io/crates/%s/%s-%s.crate" % (crate, crate, v), headers=ua)
            data = urllib.request.urlopen(req).read()
            open(path, "wb").write(data)
        if hashlib.sha256(open(path, "rb").read()).hexdigest() != index[v]:
            sys.exit("checksum mismatch: %s %s" % (crate, v))
        out = os.path.join(scratch, "src", "%s-%s" % (crate, v))
        if not os.path.isdir(out):
            with tarfile.open(path) as t:
                t.extractall(os.path.join(scratch, "src"), filter="data")
PY
rm -rf "$scratch/apilist"
mkdir -p "$scratch/apilist"
cp -r "$here/apilist/src" "$scratch/apilist/"
cp "$here/apilist/Cargo.toml.in" "$scratch/apilist/Cargo.toml"
(cd "$scratch/apilist" && cargo build --release -q)
if [ -n "${FOLLOW:-}" ]; then
	"$scratch/apilist/target/release/entry-rs-apilist" follow "$scratch/src" "$here/admitted.json" "$FOLLOW"
else
	"$scratch/apilist/target/release/entry-rs-apilist" list "$scratch/src" "$here/admitted.json" | LC_ALL=C sort
fi
