#!/usr/bin/env bash
# Rust entry oracle (T104 round 0): runs every probe of the round-0
# manifest with the real clap and rmcp (run.py) and compares the
# observations with the manifest's truth (checkmanifest.py).
#
# Usage: scripts/oracle/entry_rs/run.sh OUT MANIFEST [DIR...]
#   OUT       scratch directory (copies, build targets, obs.jsonl, summary.jsonl)
#   MANIFEST  the round-0 manifest (an internal record)
#   DIR...    only these probe directories
#
# Each probe runs as its own step; with ENTRY_ORACLE_LOCK=<file> each step
# holds that lock (flock), so that the builds share a machine with other
# heavy work. Opt-in, never run by CI; it needs crates.io. Only the
# fixtures of testdata/fixtures/entry-rs-round0 and this directory's code
# run.
set -euo pipefail
if [ "$#" -lt 2 ]; then
	echo "usage: $0 OUT MANIFEST [DIR...]" >&2
	exit 2
fi
here=$(cd "$(dirname "$0")" && pwd)
out=$1
manifest=$2
shift 2
mkdir -p "$out"
rm -f "$out/obs.jsonl"
if [ "$#" -gt 0 ]; then
	dirs="$*"
else
	dirs=$(python3 -I -c 'import json,sys; print(" ".join(json.loads(l).get("dir") or json.loads(l)["fixture"].split("/")[-1] for l in open(sys.argv[1])))' "$manifest")
fi
for d in $dirs; do
	if [ -n "${ENTRY_ORACLE_LOCK:-}" ]; then
		flock "$ENTRY_ORACLE_LOCK" python3 -I "$here/run.py" "$out" "$manifest" --probe "$d"
	else
		python3 -I "$here/run.py" "$out" "$manifest" --probe "$d"
	fi
done
python3 -I "$here/checkmanifest.py" "$manifest" "$out/obs.jsonl" > "$out/summary.jsonl"
