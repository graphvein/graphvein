# ADR 0117 - Maven and Gradle build files read as text

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

A Java repository's modules, dependencies and framework versions stand in
`pom.xml` and Gradle scripts. Graphvein read them only for the "framework
found, not read" notice (ADR 0095 Revision 2): direct coordinates, no
properties, no version catalog, no version. The architecture view had no
component for a Java module, and a reader of Spring routes cannot say
whether a path answers with a trailing slash without the Spring major
version. A Gradle script is a program, and most Maven versions come from a
parent that is not in the repository.

## Options considered

1. **Run the build tool.** Exact, but it executes the repository's code,
   downloads artifacts and needs a JDK. Against the principles.
2. **Resolve remote parents and BOMs from Maven Central.** Only
   `internal/egress` may open connections, and indexing works offline.
3. **Read what the repository writes, as text**, and say unknown for the
   rest.

## Decision

Option 3. One reader, `internal/extract/javabuild`, with the closed table
JB-* of `docs/lang/java-builds.md`:

- Maven: coordinates, direct dependencies, properties, parents in the
  repository under Maven's own check, managed versions, modules. Profiles
  are unknown, and a property a profile sets has no value.
- Gradle: settings names, string and map notation, version catalogs,
  platforms and the Spring Boot plugin, in both DSLs, one declaration per
  line. Anything computed is unknown.
- The Spring Boot and Spring Framework majors only where the declarations
  that prove them agree.

The reader feeds the package nodes (rows CM-M6, CM-M7; the attribute
`java_build` holds versions and majors), the not-read notice (rows FN-M6,
FN-M7, FN-P) and the Spring MVC routes (ADR 0118). Contract v1 is
unchanged: `package` nodes have an open `ecosystem` (`maven`, `gradle`) and
open attributes.

An aggregator POM, and a Gradle root script that only configures its
subprojects, is a workspace root, not a component, as a Cargo virtual
manifest is. In a folder with both builds the `pom.xml` is the manifest.

## Consequences

- A Java module is a component of the architecture view, so a Compose
  service built from it is that component, no longer an unread folder.
- The notice names frameworks behind properties, catalogs and map notation,
  and counts fewer declarations as not read.
- The package dependencies include what a module inherits from its parents
  in the repository; the notice names a declaration once, on the file that
  writes it.

## Oracle

`scripts/oracle/java_builds.sh` runs Maven (`help:effective-pom`) and Gradle
on the fixture `testdata/fixtures/java-builds`. Maven: 5 projects, 11
dependencies and 7 versions equal, 4 versions the reader leaves unknown, 5
Spring majors equal. Gradle: 5 projects, 10 dependencies and 8 versions
equal, 4 dependencies the `subprojects` block adds and the reader does not
give to the projects, the resolved Spring majors equal. 0 disagreements.

## Known gaps

- Remote parents, imported BOMs, profiles, Gradle convention plugins,
  `buildSrc`, `gradle.properties` values and multi-line declarations are
  unknown.
- `.gradle` files other than `build.gradle` and `settings.gradle` are not
  read, nor are Ant, Bazel or sbt builds.
- The Gradle rows read `gradle/libs.versions.toml` only; a catalog of
  another name is unknown.
