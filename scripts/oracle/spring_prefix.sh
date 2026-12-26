#!/usr/bin/env bash
# The path prefix oracle (docs/contract/claims/spring-mvc.md, row SM-P6).
# Never run by CI; opt-in like the other oracles.
#
# TestSpringPrefixOracle (phase probes) writes one small application per way
# of setting a path prefix and place it can stand in, with the environment
# and arguments that place gives a run. Each is compiled and started on
# Spring Boot 2.7.18 and 3.5.7 with its real web server, and asked where it
# answers. Phase compare requires that no path read as a fact, or with a
# prefix, is answered anywhere else. Only our own generated code runs.
#
# Usage:
#   bash scripts/oracle/spring_prefix.sh --scratch DIR
#
# Writes only under --scratch. Needs go, a JDK 17 or later, Maven and Maven
# Central. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'spring_prefix: %s\n' "$*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
repo_root=$(cd "$here/../.." && pwd)
scratch=""
while [ $# -gt 0 ]; do
  case "$1" in
    --scratch) scratch=$2; shift 2 ;;
    *) die "unknown argument $1" ;;
  esac
done
[ -n "$scratch" ] || die "--scratch is required"
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)

phase() {
  (cd "$repo_root" && GRAPHVEIN_SPRING_PREFIX_PHASE="$1" GRAPHVEIN_SPRING_ORACLE_DIR="$scratch" \
    go test -count=1 -v -run '^TestSpringPrefixOracle$' ./internal/extract/routes) >"$scratch/$1.log" 2>&1 \
    || { cat "$scratch/$1.log" >&2; die "phase $1 failed"; }
}

phase probes
for version in 2.7.18 3.5.7; do
  dir="$scratch/boot-$version"
  mkdir -p "$dir"
  cat >"$dir/pom.xml" <<EOF
<project><modelVersion>4.0.0</modelVersion>
<parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId><version>$version</version><relativePath/></parent>
<groupId>oracle</groupId><artifactId>oracle</artifactId><version>1</version>
<dependencies><dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-web</artifactId></dependency></dependencies></project>
EOF
  (cd "$dir" && mvn -q -B dependency:build-classpath -Dmdep.outputFile=cp.txt >mvn.log 2>&1) || { cat "$dir/mvn.log" >&2; die "Maven could not resolve Spring Boot $version"; }
  cat >"$dir/one.sh" <<'EOF'
#!/usr/bin/env bash
# one.sh CLASSPATH CASE PROBE
cp=$1 case=$2 probe=$3
name=$(basename "$case")
work="$(dirname "$0")/work/$name"
rm -rf "$work"
mkdir -p "$work/app" "$work/lib"
if [ -d "$case/tree/lib/src/main/java" ]; then
  javac -nowarn -proc:none -d "$work/lib" -cp "$cp" $(find "$case/tree/lib/src/main/java" -name '*.java') 2>"$work/err" || { echo "$name !compile"; exit 0; }
fi
javac -parameters -nowarn -proc:none -d "$work/app" -cp "$work/lib:$cp" $(find "$case/tree/app/src/main/java" -name '*.java') "$probe" 2>"$work/err" || { echo "$name !compile"; exit 0; }
for m in app lib; do
  if [ -d "$case/tree/$m/src/main/resources" ]; then cp -R "$case/tree/$m/src/main/resources/." "$work/$m/"; fi
done
set --
while IFS= read -r line; do [ -n "$line" ] && set -- "$@" "$line"; done <"$case/jvm"
set -- "$@" -Dserver.port=0 -cp "$work/app:$work/lib:$cp" app.App
while IFS= read -r line; do [ -n "$line" ] && set -- "$@" "$line"; done <"$case/args"
while IFS= read -r line; do [ -n "$line" ] && export "$line"; done <"$case/env"
cd "$work"
answer=$(timeout 90 java "$@" 2>"$work/err" | sed -n 's/^PROBE //p')
echo "$name ${answer:-!start}"
rm -rf "$work"
EOF
  ls -d "$scratch"/cases/* | xargs -P "${JOBS:-3}" -I CASE bash "$dir/one.sh" "$(cat "$dir/cp.txt")" CASE "$here/spring_mvc/Probe.java" >"$scratch/prefix-$version.out"
done
phase compare
grep -E 'spring_prefix:|^ok' "$scratch/compare.log"
