#!/usr/bin/env bash
# The Spring MVC oracle (docs/contract/claims/spring-mvc.md, ADR 0118).
# Never run by CI; opt-in like the other oracles.
#
# 1. TestSpringOracle (phase probes) indexes the fixture and writes, for
#    each module, one request per stored path, with and without a trailing
#    slash.
# 2. For each Spring version, the module's controllers are compiled with
#    javac and SpringMvcOracle starts Spring MVC on them: it prints the
#    mapping table and the method that answers each request. No controller
#    method runs.
# 3. TestSpringOracle (phase compare) compares both with the stored routes;
#    a mapping Spring has and Graphvein does not store must be listed as not
#    read.
#
# Usage:
#   bash scripts/oracle/spring_mvc.sh --scratch DIR
#
# Writes only under --scratch. Needs go, a JDK 17 or later, Maven and
# Maven Central. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'spring_mvc: %s\n' "$*" >&2; exit 1; }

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
for tool in go javac java mvn; do
  command -v "$tool" >/dev/null || die "$tool not found"
done
mkdir -p "$scratch"
scratch=$(cd "$scratch" && pwd)
fixture="$repo_root/testdata/fixtures/spring-mvc"

phase() {
  (cd "$repo_root" && GRAPHVEIN_SPRING_ORACLE_PHASE="$1" GRAPHVEIN_SPRING_ORACLE_DIR="$scratch" \
    go test -count=1 -v -run '^TestSpring(Config|Answer|Scan|Choice)?Oracle$' ./internal/extract/routes) >"$scratch/$1.log" 2>&1 \
    || { cat "$scratch/$1.log" >&2; die "phase $1 failed"; }
}

phase probes

# version, Spring Boot version, servlet API coordinates
classpath() {
  dir="$scratch/spring-$1"
  mkdir -p "$dir"
  cat >"$dir/pom.xml" <<EOF
<project><modelVersion>4.0.0</modelVersion><groupId>oracle</groupId><artifactId>oracle</artifactId><version>1</version>
<dependencyManagement><dependencies>
<dependency><groupId>org.springframework</groupId><artifactId>spring-framework-bom</artifactId><version>$1</version><type>pom</type><scope>import</scope></dependency>
</dependencies></dependencyManagement>
<dependencies>
<dependency><groupId>org.springframework</groupId><artifactId>spring-webmvc</artifactId></dependency>
<dependency><groupId>org.springframework</groupId><artifactId>spring-test</artifactId></dependency>
<dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-autoconfigure</artifactId><version>$2</version></dependency>
<dependency><groupId>org.yaml</groupId><artifactId>snakeyaml</artifactId><version>${6:-2.4}</version></dependency>
<dependency><groupId>$3</groupId><artifactId>$4</artifactId><version>$5</version></dependency>
</dependencies></project>
EOF
  (cd "$dir" && mvn -q -B dependency:build-classpath -Dmdep.outputFile=cp.txt >mvn.log 2>&1) || { cat "$dir/mvn.log" >&2; die "Maven could not resolve Spring $1"; }
}

run() { # version, module, base package, matcher
  dir="$scratch/spring-$1"
  cp=$(cat "$dir/cp.txt")
  classes="$dir/classes-$2"
  rm -rf "$classes"
  mkdir -p "$classes"
  find "$fixture/$2/src/main/java" -name '*.java' >"$dir/$2.files"
  javac -parameters -nowarn -proc:none -d "$classes" -cp "$cp" "$here/spring_mvc/SpringMvcOracle.java" @"$dir/$2.files"
  java -cp "$classes:$cp" SpringMvcOracle "$3" "$4" "$scratch/$2.probes" "$scratch/$2.$1.$4.out" 2>"$dir/$2.$4.err" \
    || { cat "$dir/$2.$4.err" >&2; die "Spring $1 did not run on $2"; }
}

classpath 5.3.39 2.7.18 javax.servlet javax.servlet-api 4.0.1 1.30
classpath 6.2.12 3.5.7 jakarta.servlet jakarta.servlet-api 6.0.0
for matcher in ant pattern; do
  run 5.3.39 shop com.example.shop "$matcher"
  run 5.3.39 inventory com.example.inventory "$matcher"
  run 5.3.39 moved com.example.moved "$matcher"
done
run 6.2.12 shop com.example.shop pattern
run 6.2.12 billing com.example.billing pattern
run 6.2.12 inventory com.example.inventory pattern
run 6.2.12 moved com.example.moved pattern
run 6.2.12 answers com.example.answers pattern

# The path prefix Spring Boot binds from generated configurations.
config() { # Spring version, Spring Boot version
  dir="$scratch/spring-$1"
  cp=$(cat "$dir/cp.txt")
  rm -rf "$dir/classes-config"
  mkdir -p "$dir/classes-config"
  javac -parameters -nowarn -proc:none --release "$3" -d "$dir/classes-config" -cp "$cp" "$here/spring_mvc/SpringBootConfigOracle.java"
  java -Dorg.springframework.boot.logging.LoggingSystem=none -cp "$dir/classes-config:$cp" SpringBootConfigOracle "$scratch/config-$2" "$scratch/config-$2.out" >"$dir/config.log" 2>&1 \
    || { tail -40 "$dir/config.log" >&2; die "Spring Boot $2 did not run on the configurations"; }
}
classpath 5.2.15.RELEASE 2.3.12.RELEASE javax.servlet javax.servlet-api 4.0.1 1.26
config 5.2.15.RELEASE 2.3.12.RELEASE 11
config 5.3.39 2.7.18 11
config 6.2.12 3.5.7 17

# What Spring does with generated controller methods, and which of several
# overlapping patterns it calls.
generated() { # Spring version
  dir="$scratch/spring-$1"
  cp=$(cat "$dir/cp.txt")
  classes="$dir/classes-answers"
  rm -rf "$classes"
  mkdir -p "$classes"
  find "$scratch/answers-$1/src" -name '*.java' >"$dir/answers.files"
  javac -parameters -nowarn -proc:none -d "$classes" -cp "$cp" "$here/spring_mvc/SpringAnswerOracle.java" @"$dir/answers.files"
  java -cp "$classes:$cp" SpringAnswerOracle gen "$scratch/answers-$1.paths" "$scratch/answers-$1.out" >"$dir/answers.log" 2>&1 \
    || { tail -40 "$dir/answers.log" >&2; die "Spring $1 did not run on the generated answers"; }
  for seed in 1 2 3; do
    classes="$dir/classes-choice-$seed"
    rm -rf "$classes"
    mkdir -p "$classes"
    find "$scratch/choice-$1-$seed/src" -name '*.java' >"$dir/choice.files"
    javac -parameters -nowarn -proc:none -d "$classes" -cp "$cp" "$here/spring_mvc/SpringMvcOracle.java" @"$dir/choice.files"
    for matcher in ant pattern; do
      java -cp "$classes:$cp" SpringMvcOracle gen "$matcher" "$scratch/choice-$1-$seed.probes" "$scratch/choice-$1-$seed.$matcher.out" >"$dir/choice.log" 2>&1 \
        || { tail -40 "$dir/choice.log" >&2; die "Spring $1 did not run on the generated patterns"; }
    done
  done
}
generated 5.3.39
generated 6.2.12

# Which controllers the generated applications register.
dir="$scratch/spring-6.2.12"
cp=$(cat "$dir/cp.txt")
rm -rf "$scratch/scan-classes" "$dir/classes-scan"
mkdir -p "$dir/classes-scan"
javac -nowarn -proc:none -d "$dir/classes-scan" -cp "$cp" "$here/spring_mvc/SpringScanOracle.java"
for case in "$scratch"/scan/*; do
  name=$(basename "$case")
  mkdir -p "$scratch/scan-classes/$name/app"
  find "$case/app" -name '*.java' >"$dir/scan.files"
  javac -nowarn -proc:none -d "$scratch/scan-classes/$name/app" -cp "$cp" @"$dir/scan.files"
  if grep -qx "$name" "$scratch/scan.depends"; then
    mkdir -p "$scratch/scan-classes/$name/lib"
    find "$case/lib" -name '*.java' >"$dir/scan.files"
    javac -nowarn -proc:none -d "$scratch/scan-classes/$name/lib" -cp "$cp" @"$dir/scan.files"
  fi
done
java -Dorg.springframework.boot.logging.LoggingSystem=none -cp "$dir/classes-scan:$cp" SpringScanOracle "$scratch/scan-classes" "$scratch/scan.out" >"$dir/scan.log" 2>&1 \
  || { tail -40 "$dir/scan.log" >&2; die "Spring Boot did not run on the generated applications"; }

phase compare
grep -E 'spring_oracle:|^ok' "$scratch/compare.log"
