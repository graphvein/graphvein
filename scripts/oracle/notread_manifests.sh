#!/usr/bin/env bash
# The manifest oracle of T096 (docs/extract/frameworks-not-read.md, rows
# FN-M3 and FN-M5). Opt-in, never run by CI.
#
# 1. Copies testdata/fixtures/frameworks-not-read and
#    frameworks-not-read-forms to the scratch directory
#    and runs notread_manifests.py there with a Python that has pip (the
#    tested version is pip 26.1.2) and a cargo on PATH (tested: Cargo
#    1.97.0): pip parses each requirements*.txt, cargo metadata each
#    Cargo.toml (offline, no dependency resolved).
# 2. Runs TestNotReadManifestOracle, which compares the names of the
#    framework table each file declares with the pass's entries.
#
# Usage: bash scripts/oracle/notread_manifests.sh --scratch DIR --python PYTHON
# Writes only under --scratch. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'notread_manifests: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
scratch="" py=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    --python) py=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
[ -n "$py" ] || die "--python is required"
command -v cargo >/dev/null 2>&1 || die "cargo is not on PATH"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
for name in frameworks-not-read frameworks-not-read-forms; do
  rm -rf "$scratch/$name"
  mkdir -p "$scratch/$name"
  cp -R "$repo_root/testdata/fixtures/$name/." "$scratch/$name/"
done
(cd "$scratch" && "$py" -I "$here/notread_manifests.py" "$scratch/frameworks-not-read" \
  "$scratch/frameworks-not-read-forms" "$scratch/notread-manifests.json")
(cd "$repo_root" && GRAPHVEIN_NOTREAD_ORACLE="$scratch/notread-manifests.json" \
  go test ./internal/extract/notread -run '^TestNotReadManifestOracle$' -count=1 -v)
