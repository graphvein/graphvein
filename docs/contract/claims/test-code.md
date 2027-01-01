# Claim contract: files a repository shows to be test code

`internal/extract/testcode`. Package `testscope` sorts files by their names
(`*.test.ts`, `*_test.go`, `tests/`, ...) and by the lists `tests.include` and
`tests.exclude` of `graphvein.yaml`. These rows add files that the repository itself
shows to be test code whatever they are called. The Go table `Contract` lists the same
rows; `TestContractTable` keeps the two 1:1, and the fixture
`testdata/fixtures/test-code` has a file for each.

**The principle.** A file that holds a route, starts a server or holds a command is never
test code by a row here, in any language, unless

- it imports or calls the test runner itself (`vitest`, `it("...")`, `*testing.T`,
  `#[test]`),
- it lies in the folder that a runner of end-to-end tests has as its own, the `testDir`
  of Playwright or a folder `e2e` with the configuration of Playwright or Cypress in it, and
  no start command, Dockerfile, Compose file, page or framework loads it, or
- the compiler leaves it out of the program: a Rust module that is declared under
  `#[cfg(test)]` only (row TC-5), in a program whose files lead to that declaration
  from `main.rs`, `lib.rs` or `bin/`.

A stub server in a folder `testkit` is shown as production by this. That costs less than
an open route which the list of login checks leaves out. The code of a file decides, by
its text (`work.go`): any form that may be a route, a server or a command counts. Names
of `testscope` (`*.test.ts`, `tests/`) are not touched by it.

The files are stored in one node of kind `test_code` with the attribute `files`:
`[{"path", "because", "from"?, "line"?}]`. `from` and `line` are the place that says
so. Everything that asks whether a file is test code reads them, at the index run and
later on a page, so both sort a file the same way.

`tests.exclude` wins over every row. A list of the repository wins over a name: a file
that a list names counts although its name says nothing.

| Row | `because` | A file counts when | It does not when |
|---|---|---|---|
| TC-1 | `runner_list` | a literal entry of a test runner's configuration names it: `test.include` of vitest, also of its `projects`; `testMatch` and `testRegex` of jest, also in `package.json`; `testMatch` of Playwright. The last part of the entry has to tell tests from other files by a word (`*.servertest.{ts,tsx}`); under any other entry (`src/checks/**/*.ts`) only a file that itself imports or calls the runner counts | an entry that is put together while the runner starts; `includeSource`, `typecheck` and `coverage`; an entry that begins with `!`; a file with `import.meta.vitest`, which is production code with tests in it; an entry one of whose files code outside the tests imports: it names more than tests, and none of its files count |
| TC-2 | `test_folder` | it lies in the `testDir` of Playwright whose own name says test, or in a folder `e2e` or `__e2e__` that holds a test | a file of the folder is imported by code outside the tests: `src/e2e` of a program with end-to-end encryption; code in a language whose imports are not looked at here (Go, Python, Rust, ...); the manifest of a package, such as `package.json` |
| TC-3 | `name` | it is called `*.testkit.*`, `*.stories.*`, `*.story.*` or `*.e2e.*` in TypeScript or JavaScript, or it is a shell script called `test-*.sh`, `test_*.sh`, `*-test.sh` or `*_test.sh` | a script that starts a server, a container or a program of the repository (`docker compose up`, `npm start`, `go run`), one in a folder `templates`, and one that a program of the repository names |
| TC-4 | `used_by_tests` | it lies in a folder of helpers (`testkit`, `test-utils`, `test-helpers`, `testing`, `stories`, `e2e`) or in Playwright's `testDir`, and only test code imports it, one file at least | nothing imports it; a file that code outside the tests names in a way that gives no import edge, below |
| TC-5 | `cfg_test` | Rust: the module is declared `mod name;` under `#[cfg(test)]` or `#[cfg(all(test, ...))]`, or by a module that is | `any(test, ...)`; a module called `tests` without the attribute; a module that another file of the program declares without it |
| TC-6 | `go_package` | Go: a file of a package that imports `testing` outside its `_test.go` files, and that only test code imports, one file at least. An import means the module with the longest name that fits, of several with one name the one that holds the importing file; without that one, each of them | package `main`; a package nobody imports |
| TC-G |  | - | the guard of TC-1 to TC-4 and TC-6: a file that code outside the tests imports is production code |
| TC-E |  | - | no row by folder or by use (TC-2, TC-4) takes an entry point: a file that something else than an import loads, below |
| TC-D |  | - | every other form |

## Entry points

No import shows that these files are used, so a folder's name and the files that import
them say nothing. A file is one when

- a framework loads it by its place: `page`, `route`, `layout` and the like below `app/`,
  files that begin with `+`, `netlify/functions`, `supabase/functions`, and below the
  folder of a `package.json` that names a framework of this kind (Next.js, Nuxt, Remix,
  React Router, SvelteKit, Astro, Expo, ...) also `pages/`, `routes/`, `app/`,
  `server/api/` and the like;
- `package.json` names it in `main`, `module`, `browser`, `bin`, `exports` or a script,
  also by its output (`dist/cli.js` for `src/cli.ts`); a Dockerfile, a Compose file, a Makefile or the
  file of a host or bundler does so; a page loads it with `<script src>`. Scripts that
  test or check the code name none (`test:e2e`, `playwright ...`), nor does a file inside
  a folder `e2e` that has the configuration of Playwright or Cypress, or a package that
  depends on one of them, in it. Paths of a container are looked up in the folders that a
  Compose file builds or mounts and a Dockerfile copies.

A folder `e2e` or a `testDir` with an entry point is no suite: its other files count by
their own imports only. When the folder is the one of a runner of end-to-end tests, only
the entry point and what it imports are left out: a container for development that starts
a stub server of the suite.

## Uses without an import edge

A file is used by the program, too, when a file that is no test names it by a quoted path:
the import of a Vue, Svelte, Astro, MDX or HTML file, an import through an alias of a
bundler, the pattern of `import.meta.glob` or another call that lists files, the address of a worker. A path that begins with a dot is
looked up; of any other one the last two parts have to be those of the file. The
configurations of test runners, linters and Storybook name files that the program doesn't
use, and are left out.

## Rust tests inside a source file

A place of a password in a module or function under `#[cfg(test)]` counts in the group
`test` (`in_test`, row SO-8 of [security-overview.md](security-overview.md)). The file
stays production code.
