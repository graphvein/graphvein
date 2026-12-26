# Maven and Gradle build files

ADR 0117. The reader is `internal/extract/javabuild`; its table `Rows` is
kept equal to the table below by `TestJavaBuildsContract`, and the fixture
`testdata/fixtures/java-builds` reaches every row.

A `pom.xml`, `build.gradle` or `build.gradle.kts` is read as text. No build
runs, nothing is downloaded, and nothing outside the repository is
consulted. A version the repository does not write is unknown, and a
declaration that is not read is counted (row FN-P of
[frameworks-not-read.md](../extract/frameworks-not-read.md)).

Three passes read the result: the package nodes (rows CM-M6 and CM-M7 of
[architecture-graph.md](../contract/claims/architecture-graph.md)), the
"found, not read" notice (rows FN-M6 and FN-M7) and the Spring MVC routes
([spring-mvc.md](../contract/claims/spring-mvc.md), rows SM-P4 and SM-L2).

| Row | Form | Claim | Unknown |
|---|---|---|---|
| JB-M1 | project coordinates | `groupId:artifactId` and `version` of a `pom.xml`; `groupId` and `version` fall back to the `parent` element, as Maven's do | a property that is not read: no name |
| JB-M2 | dependency | each `dependency` directly under the project's `dependencies`, and those of its parents in the repository that it does not declare itself (group, artifact, type and classifier); of two declarations of one of these in a POM the last, as Maven takes it; the scope as written | a missing or unread `groupId` or `artifactId` |
| JB-M3 | property | `${name}` from the `properties` of the POM, then of its parents in the repository; `project.` and `pom.` names from the POM itself | a property nobody writes in the repository, or one a profile sets (JB-M7) |
| JB-M4 | parent in the repository | the POM at `relativePath` (default `../pom.xml`), when its group, artifact and version are those the `parent` element names, as Maven checks | an empty `relativePath`, or another POM there: a remote parent, of which only the coordinate is known |
| JB-M5 | managed version | a dependency without a version takes the `dependencyManagement` entry of its group, artifact, type and classifier, from the POM or the nearest parent in the repository that has one; the last of several in one POM | a range, `LATEST`, `RELEASE`: the text is kept as written; versions an imported BOM or a remote parent manages, or a profile may manage |
| JB-M6 | modules | the directories of the `modules` | a name with a property |
| JB-M7 | profile | - | dependencies, properties and managed versions of a profile: which profiles are active is not known |
| JB-G1 | settings | the project names and directories a `settings.gradle` or `settings.gradle.kts` writes: `rootProject.name`, `include` of literals | a settings script that writes `projectDir`: no included project is named |
| JB-G2 | string notation | `implementation 'g:a:v'` and the Kotlin call form, one per line, for the configurations of row FN-M7; a version that names no one version (`$`, `2.+`, a range, `latest.release`, a strict `1.15!!`) is not read, and kept as written | a group or artifact that is computed |
| JB-G3 | map notation | `group:`, `name:` and `version:` literals (Kotlin `=`) on one line | any other value |
| JB-G4 | version catalog | `libs.<alias>` and `libs.bundles.<alias>` through the build's `gradle/libs.versions.toml`, or the file a settings script names with `from(files(...))`, with the versions the script sets (`version('x', '1')`) over it | an alias the file does not define, another catalog; any other statement in the script's `versionCatalogs` block: no version of the catalog is read |
| JB-G5 | platform | `platform(...)` and `enforcedPlatform(...)` of a coordinate, and `mavenBom`: read for the Spring versions only | a computed coordinate |
| JB-G6 | plugin | the version of the `org.springframework.boot` plugin: in the project's `plugins` block, a catalog plugin, the build script class path, or, for a project that applies it by id, the root script or the settings file | a computed version |
| JB-P1 | project dependency | a module has another module of the repository on its class path at run time: a Maven dependency of type jar on its coordinates of scope `compile` or `runtime` (written or managed) that is neither optional nor excluded, or a Gradle `project(":a")` or `projects.a` in `implementation`, `api`, `runtimeOnly`, `compile` or `runtime`, directly or through modules of the repository | a `test`, `provided`, `system` or profile dependency, `compileOnly`, a declaration in another block |
| JB-S1 | Spring Boot major | the major of `spring-boot-starter-parent` or `spring-boot-dependencies` as the remote parent, of an imported `spring-boot-dependencies` that no other BOM stands before, of an explicit version on a `spring-boot*` dependency, or of the applied plugin | two declarations with different majors, a version that is not read |
| JB-S2 | Spring Framework major | the major of an explicit `spring-core`, `spring-context`, `spring-web`, `spring-webmvc`, `spring-webflux` or `spring-framework-bom` version, of the `spring-framework.version` property under `spring-boot-starter-parent`, else the one Spring Boot's major brings (1: 4, 2: 5, 3: 6, 4: 7) | as JB-S1; a major that does not belong to the proven Spring Boot major; a managed version of an artifact other than `spring-webmvc` and `spring-webflux`, which may be managed and not used; a Gradle build that names `spring-framework.version` |
| JB-D | unknown | nothing; a declaration is counted by form | every other form |

A Gradle dependency inside another block than the script's own
`dependencies` (`subprojects { ... }`, a condition) is not the project's: it
counts for the notice, which speaks about the file, and never for the
package node.

## Oracle

`scripts/oracle/java_builds.sh` (opt-in, never in CI) runs Maven
(`help:effective-pom`) and Gradle (declared dependencies, and the resolved
Spring version) on the fixture and compares names, versions and Spring
majors. Results are in ADR 0117.
