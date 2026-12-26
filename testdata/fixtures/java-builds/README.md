# Maven and Gradle builds

Synthetic builds for the rows JB-* of `docs/lang/java-builds.md`; the golden
is `../java-builds.golden.json`.

- `maven`: a build Maven accepts: a Spring Boot parent, modules, properties
  (a child's value wins), managed versions, a property a profile changes, an
  imported BOM.
- `unread`: a parent outside the repository, coordinates that are not
  written, a BOM behind another BOM, a file that is not XML.
- `gradle`: a build Gradle accepts: settings, a version catalog, string and
  map notation, a platform, a block for the subprojects, a condition, a
  Kotlin script.

`scripts/oracle/java_builds.sh` runs Maven and Gradle on `maven` and
`gradle` and compares.
