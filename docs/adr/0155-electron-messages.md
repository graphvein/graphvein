# ADR 0155 - Messages between the windows and the main process of Electron apps

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-31

## Context

Electron is found in many popular applications and was named as not read. Of 25
such projects 22 answer `ipcRenderer.invoke` with `ipcMain.handle`, and 88 % of the
2,369 channel names that windows call have a handler of the same name. 24 of the
25 also have functions of their own around these calls: a function that takes the
channel, `ipcMain` handed on under another name, tables and loops, an object that a
preload script gives the page.

ADR 0038 has records for the same thing in Tauri: a command, a call, an edge
between them.

## Options considered

**Records.**
1. New node kinds and a transport of their own. Every view, chain, impact rule and
   tool that knows Tauri commands would need them, too.
2. The kinds of Tauri commands, told apart by `framework` (chosen), as the remote
   procedures of tRPC and Effect RPC share theirs.

**Where the reading happens.**
1. In the cached payload of each file. Which files take part is known only when
   all are read: a page names `window.desktop`, a table of channels names nothing.
   The payload would hold most expressions of every TypeScript file.
2. At link time, on syntax trees parsed again (chosen): the files that import
   `electron`, those that `ipcMain` or a channel leads to, and those that name what
   a preload script gives the page. The trees are dropped after 12 MB of source.

**How a page's call finds its channel.**
1. By the member's name. `window.api.save()` and the channel `save` need not
   belong together. Rejected.
2. Through the preload script: the member leads to one message by reading (chosen).

**Functions that take the channel.**
1. A list of names, or T3 Code's `ipc.handle(...)`. Another project has others.
2. Follow the value (chosen). The object that registers must be Electron's for the
   same caller that gives the channel: a project may hand a function an object of
   its own with a method `handle`.

**Several handlers of a channel.** `handle` allows one per channel, so two in the
code are two ways to run the app: ambiguous. `on` runs every listener, so a message
is linked to each.

## Decision

- The rows of docs/contract/claims/electron-ipc.md, the same as in
  docs/extract/electron-ipc.md.
- `framework` `electron`, `transport` `electron_ipc`. In the API and the MCP tools
  the messages are listed under the existing transport `tauri_ipc`, whose name
  stays; the views name the framework.
- `direction` `to_main` or `to_window`. A message and a handler are only compared
  within one direction, and `invoke` only with `handle`.
- Identity: `ipc_command:<file>#<owner>.HANDLE <channel>` (`ON` and `LISTEN` for
  listeners) and `ipc_call:<file>#<owner>.INVOKE <channel>` (`SEND`, `EMIT`).
- Claims rest on closed lists of proof; everything else takes the careful reading.
  Two reviews found new forms each time that a list of what is open did not have, so
  the lists say what is read instead.
- `unmatched` says that Graphvein found no handler, and only when every use of
  `ipcMain` or `ipcRenderer` ends in the closed list of row EL-U1 and every import of
  the app leads somewhere (EL-U3, EL-U4). Anything else is `handler_unread` with the
  place.
- A link to the main process is a fact only when one way without a condition leads
  from the registration to the top of a module that the app's main file loads.
  A written condition on the way gives `electron_condition`, a way that was not read
  to the top `electron_registered`, a function that nothing calls
  `electron_uncalled`, and a handler that the app removes again `electron_removed`. A removal
  whose channel is not read takes the fact only: the judged links of
  `electron_registered` held such ones, and all were right.
- A folder is an app by proof: a manifest and code that starts one, or its preload
  script. One that other folders load code from is an app only when its manifest names
  the script that starts it and none of them loads that script. Folders of which one is not proven are not joined, unless the
  repository has one app only: then the link assumes that the folder runs in it
  (`electron_app`).
- A member of an object has its written value only while every place that names the
  object reads.
  Inferred: `electron_preload` with 0.6 (60 of 60 right, 5 preload scripts),
  `electron_window` with 0.6 (59 of 60, 11 files; the wrong one was a listener of
  which only one of two is added, now ambiguous), `electron_descriptor`,
  `electron_condition`, `electron_app`, `electron_uncalled` and `electron_removed`
  with 0.3 until they are judged, and
  `electron_registered` with 0.9 (60 of 60 right, 53 places that register in 14
  projects: a lower bound of 0.93, and 0.9 is the most an assumption gets).
- A function written in place of a registration belongs to the channel for what it
  calls (row CW-2 of docs/lang/callers.md).
- Electron messages give a component no kind on the map and no sign of a server; a
  component that handles them and has no other proof is a desktop app, inferred (row
  CR-A6 of the map).
- Electron stays in the table of what is not read for the files with a channel that
  was not read (row FN-I7).

### Runs that change a few files

The result of the pass is stored with what it rests on: the paths of all files and
which are tests, the content of every file that is no script (manifests,
`tsconfig.json`), the scripts whose tree or text was read, and the patterns that
were looked for in the text of all others. The next run takes the stored result
when none of these files changed, no file came or went, and no changed script
matches a pattern, names Electron or ipc, is a `*.config.*` file, or has other
imports than before that lead to a file that was read. A file that the main file loads
counts by its imports alone. At any doubt the pass runs. `TestElectronChanges`
compares runs after sixteen kinds of changes with runs from nothing.

### Trees of the run

The pass reads trees of files that the same run has just parsed for their facts. In a
repository whose manifests name Electron, the run keeps a packed form of each tree
(`parse.Pack`): kinds, fields and lengths, without any text. It takes a third to a
half of the room of the source, and reading it back costs about a sixtieth of parsing.
The trees that the pass used are stored for the next run, by the hash of the file and
at most 24 MB, so that a run after a change parses only what changed.

The pass follows at most 20,000 ways from one call and 200,000 in a repository,
6,000 steps for one expression and 40 values for one parameter. At a limit the
channel counts as not read, or the use as not followed, and the app is open.

## Consequences

- Chains, change impact and callers go from a page through the channel to the
  handler and what it calls.
- A run that changes a file that takes part parses all of them again. For a project
  with 1,000 such files that is a noticeable part of the run.
- `exposes_command` and `invokes_command` may now start and end in TypeScript, and
  an `invokes_command` edge may be inferred.

## Known gaps

- What a page listens to through the preload script is no record of its own.
- Class decorators, a `Proxy` as the page's object, one channel that carries the
  names of many requests, and MessagePort traffic are not read.
- A link to the one handler that was read stays when another registration has a
  channel that was not read.
- A page's object that is changed later is not followed.
