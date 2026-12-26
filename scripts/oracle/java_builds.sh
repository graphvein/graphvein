#!/usr/bin/env bash
# The Maven and Gradle oracle (docs/lang/java-builds.md, ADR 0117). Never
# run by CI; opt-in like the other oracles.
#
# Maven writes the effective POM of every module of the fixture's `maven`
# build; Gradle lists the declared dependencies of every project of its
# `gradle` build and resolves Spring's version. TestJavaBuildsOracle
# compares both with what the reader read. Only our own fixture is built.
#
# Usage:
#   bash scripts/oracle/java_builds.sh --scratch DIR
#
# Writes only under --scratch (a copy of the fixture). Needs go, a JDK,
# Maven, Gradle, Maven Central and the Gradle plugin portal. Bash 3.2
# compatible.
set -euo pipefail

die() { printf 'java_builds: %s\n' "$*" >&2; exit 1; }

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
for tool in go java mvn gradle; do
  command -v "$tool" >/dev/null || die "$tool not found"
done
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
rm -rf "$scratch/build"
cp -R "$repo_root/testdata/fixtures/java-builds" "$scratch/build"

(cd "$scratch/build/maven" && mvn -q -B help:effective-pom -Doutput="$scratch/effective.xml") >"$scratch/mvn.log" 2>&1 \
  || { cat "$scratch/mvn.log" >&2; die "Maven failed"; }

cat >"$scratch/list.gradle" <<'EOF'
gradle.projectsEvaluated { g ->
  def out = new File(System.getProperty('oracle.out'))
  out.text = ''
  g.rootProject.allprojects.each { p ->
    def dir = g.rootProject.projectDir.toPath().relativize(p.projectDir.toPath()).toString()
    out << "project\t${dir ?: '.'}\t${p.name}\n"
    p.configurations.each { c ->
      c.dependencies.each { d ->
        if (d instanceof org.gradle.api.artifacts.ExternalModuleDependency) {
          def platform = d.attributes.keySet().any { it.name == 'org.gradle.category' }
          out << "${platform ? 'platform' : 'dependency'}\t${dir ?: '.'}\t${c.name}\t${d.group}:${d.name}\t${d.version ?: ''}\n"
        }
      }
    }
    def path = p.configurations.findByName('runtimeClasspath')
    if (path != null) {
      path.incoming.resolutionResult.allComponents.each { c ->
        def m = c.moduleVersion
        if (m != null && m.group == 'org.springframework' && m.name == 'spring-core') {
          out << "spring\t${dir ?: '.'}\t${m.version}\n"
        }
      }
    }
  }
}
EOF
(cd "$scratch/build/gradle" && gradle --no-daemon --max-workers=1 -q -Doracle.out="$scratch/gradle.tsv" -I "$scratch/list.gradle" projects) >"$scratch/gradle.log" 2>&1 \
  || { cat "$scratch/gradle.log" >&2; die "Gradle failed"; }

cd "$repo_root"
GRAPHVEIN_JAVA_BUILDS_ORACLE_DIR="$scratch" go test -count=1 -v -run '^TestJavaBuildsOracle$' ./internal/extract/javabuild
