# ADR 0146: Test code that the repository names

**Status:** Accepted (delegated review, 2027-01-01)

## Context

Whether a file is test code decides whose routes, calls and passwords count as the
program's own. ADR 0021 decides it by a fixed list of names. Projects have names of
their own: `*.servertest.ts`, `*.testkit.ts`, a Go package `contexttest`. In one
measured project 409 such files counted as production code, and most of the
passwords that were listed stood in them. The project says itself which files they
are: in the configuration of its test runner, by `#[cfg(test)]`, or by who imports
them.

## Options

1. **A longer list of names.** It never ends, and every name is an ordinary word
   somewhere: `e2e` is also end-to-end encryption, `stories` a feature.
2. **`tests.include` of `graphvein.yaml` only.** It exists and stays, but every user has
   to find out first that something is wrong.
3. **Read what the repository says** (selected), with names only where nothing
   outside the tests uses the file.

## Decision

- Package `testcode` finds the files after the imports are linked and before anything
  asks for a file's scope. Its rows are `docs/contract/claims/test-code.md`.
- **The principle:** a file that holds a route, starts a server or holds a command is no
  test code by any row, unless it uses the test runner itself or lies in the folder that a
  runner of end-to-end tests has as its own and nothing starts it. Code is loaded in more
  ways than imports show: by its place, by a folder scan, a start script, a container.
  Two attempts to list these ways left open routes out of the list of login checks. A
  stub server of a test kit is shown as production instead, which is the safe side.
- A runner's list counts where its last part tells tests from other files by a word.
  `src/**/*.ts` stands in lists for type tests and for tests inside production files;
  under such an entry only a file that itself calls the runner counts.
- **The guard:** a file that code outside the tests imports is production code. A list
  entry that names such a file names more than tests and counts for none.
- `tests.exclude` wins over everything.
- The files are stored in one node, `test_code`, because pages and agents ask for the
  scope of a file long after the run. Each reader joins them to the rules of
  `graphvein.yaml` where it loads them.

The alternative to the node was an attribute on each file's node. A page would then
read every file node to sort one call.

## Consequences

- Calls, routes and passwords of such files leave the production answers and appear
  under tests. Links between production files stay as they are.
- Reading an index of an older version finds no node and sorts by names, as before.
- The import edges have to be there first, so the search for passwords starts a little
  later in a run.

## Known gaps

- An entry that is put together while the runner starts is not read, nor are the lists
  of other runners (mocha, ava, Karma, pytest).
- Folders of end-to-end tests in Go, Python, Rust or Java are sorted by names alone.
- A Go package of test helpers that nothing in the repository imports stays production
  code.
