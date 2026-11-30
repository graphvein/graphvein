#!/usr/bin/env bash
# Rust method-call oracle (T099): rust-analyzer's resolution of every
# function and method reference of a Cargo checkout, as JSON lines for
# TestRustMethodCallOracle (internal/lang/rust).
#
# Usage: scripts/oracle/rust_methods/run.sh <checkout-copy> <scratch> [packages]
#
# <checkout-copy> must be a writable copy (a rust-project.json is written
# into it). packages: comma-separated workspace packages to index (default
# all; rust-analyzer needs about 13 GB for all of pdfcraft, so index it in
# batches). Never run by CI or the default tests. Needs rustc, cargo and
# the rustup components rust-analyzer and rust-src (1.97.0), and crates.io
# for `cargo metadata --locked` (dependency sources into <scratch>/cargo-home).
# Nothing of the checkout or its dependencies runs: cargo metadata executes
# nothing, and rust-analyzer gets a rust-project.json without build scripts
# or proc-macro dylibs instead of the Cargo workspace (with the workspace,
# `rust-analyzer scip` runs `cargo check`, build scripts and proc macros).
set -euo pipefail
if [ "$#" -lt 2 ]; then
	echo "usage: $0 <checkout-copy> <scratch> [packages]" >&2
	exit 2
fi
checkout=$(cd "$1" && pwd)
scratch=$2
members=${3:-}
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$scratch/cargo-home"
go build -o "$scratch/rust-methods-oracle" "$here/main.go"
(cd "$checkout" && CARGO_HOME="$scratch/cargo-home" cargo metadata --format-version 1 --locked > "$scratch/metadata.json")
"$scratch/rust-methods-oracle" -phase project -sysroot "$(rustc --print sysroot)" -members "$members" \
	< "$scratch/metadata.json" > "$checkout/rust-project.json"
CARGO_HOME="$scratch/cargo-home" rust-analyzer scip "$checkout" --output "$scratch/index.scip"
"$scratch/rust-methods-oracle" -phase refs < "$scratch/index.scip" > "$scratch/refs.jsonl"
echo "$scratch/refs.jsonl"
