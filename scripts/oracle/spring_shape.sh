#!/usr/bin/env bash
# The Spring MVC route shape oracle (docs/contract/claims/route-shape-spring.md,
# ADR 0139). Never run by CI; opt-in like the other oracles.
#
# 1. TestSpringShapeOracle (phase probes) writes requests from the shapes of
#    the fixture application: one with every value, and one without each.
# 2. The fixture is built with Maven and started with Spring Boot;
#    SpringShapeOracle prints the fields Jackson reads and writes for the
#    types of its handlers and the answer to every request.
# 3. TestSpringShapeOracle (phase compare) compares both with the shapes.
#
# Usage:
#   bash scripts/oracle/spring_shape.sh --scratch DIR
#
# DIR must not exist yet: the script writes only there and removes nothing.
# Needs go, a JDK 21, Maven and Maven Central. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'spring_shape: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
[ "${1:-}" = "--scratch" ] && [ -n "${2:-}" ] || die "--scratch DIR is required"
[ ! -e "$2" ] || die "$2 exists already"
for tool in go javac java mvn; do
  command -v "$tool" >/dev/null || die "$tool not found"
done
mkdir -p "$2"
scratch=$(cd "$2" && pwd)

phase() {
  (cd "$repo_root" && GRAPHVEIN_SPRING_SHAPE_PHASE="$1" GRAPHVEIN_SPRING_SHAPE_DIR="$scratch" \
    go test -count=1 -v -run '^TestSpringShapeOracle$' ./internal/extract/routes) >"$scratch/$1.log" 2>&1 \
    || { cat "$scratch/$1.log" >&2; die "phase $1 failed"; }
}

phase probes
for app in shop custom; do
  cp -R "$repo_root/testdata/fixtures/route-shape-spring/$app" "$scratch/$app"
done
cp "$here/spring_shape/SpringShapeOracle.java" "$scratch/shop/src/main/java/com/example/shop/"
for app in shop custom; do
  (cd "$scratch/$app" && mvn -q -B compile dependency:build-classpath -Dmdep.outputFile=cp.txt >mvn.log 2>&1) || { cat "$scratch/$app/mvn.log" >&2; die "Maven could not build $app"; }
done
java -cp "$scratch/shop/target/classes:$(cat "$scratch/shop/cp.txt")" com.example.shop.SpringShapeOracle "$scratch/probes.tsv" "$scratch/spring.tsv" >"$scratch/run.log" 2>&1 \
  || { cat "$scratch/run.log" >&2; die "the fixture application did not run"; }
phase compare
grep -E 'compared|PASS' "$scratch/compare.log"
