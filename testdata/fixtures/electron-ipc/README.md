# Electron messages (ADR 0155)

Three repositories and small cases for the rows of docs/contract/claims/electron-ipc.md.

- `app` is one app that runs: `scripts/oracle/electron-ipc` starts it with a
  released Electron and writes which handler answers each function of
  `src/page/app.ts` and `src/preload/index.ts` whose name starts with `call`
  (`oracle/app.json`).
- `workspace` has two apps with the same channel names, and a package that both
  may use.
- `unread` has what is not read: channels built when the code runs, an object
  that registers handlers by a description, a page's own handlers.
- `cases` has small apps, one text file each: a sentence, the folders to run when
  there are several apps, and the files below lines `-- name --`.
  `scripts/oracle/electron-ipc/cases.cjs` starts each with a released Electron;
  `oracle/cases.json` says which handlers and listeners ran for each function.
  `cases/said.txt` is what Graphvein says about the same functions; `TestCases`
  fails on a link to a handler that did not run (but under `electron_condition` or
  `electron_registered`) and on "no handler" where one ran. Files below `gen/` are
  left out of the index, as an ignored folder is.
