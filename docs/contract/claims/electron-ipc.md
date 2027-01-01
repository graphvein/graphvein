# Electron messages: claim contract

The contract of [Electron messages](../../extract/electron-ipc.md) (ADR 0155),
read by `internal/extract/electron`. The records are those of Tauri commands
(ADR 0038): `ipc_command`, `ipc_call`, `invokes_command`, `exposes_command`,
with `framework` `electron` and `transport` `electron_ipc`.
`TestElectronContract` checks that this table, the public one and the code list
the same rows and that a fixture reaches each of them.

Two principles stand above the rows. What is claimed rests on closed lists of
proof; everything else takes the careful reading.

1. **"No handler" says what Graphvein knows, not what the app does.** `unmatched`
   means that Graphvein found no handler. It is said only when every use of
   `ipcMain` (for a window: of `ipcRenderer`) in the indexed code of the app ends in
   one of a closed list of places that were read (EL-U1), and no import leads to
   code that is not there (EL-U3, EL-U4). Any other end opens the app: the message
   is `handler_unread`, and `unread_at` names the place. The code inside packages is
   not indexed: an app is open where a package gets the object, and a package that
   registers handlers by itself is not seen.
2. **A link to the main process is a fact only by proof.** From the registration to
   the top of a module that the app loads when it starts there is one way without a
   condition: statements of a module's top level, direct calls of functions of the
   project (at most five), and callbacks that always run once
   (`app.whenReady().then(f)`, `app.on("ready", f)`, code behind
   `await app.whenReady()`), in modules that the main file imports statically.
   Everything else is inferred (EL-L10 to EL-L12), and so is a link to a handler that
   the app removes again (EL-L13). The caller, the class field and the
   app on the way each have one value by reading, too.

The rules follow the documentation and the source of Electron 45.8.2:
`docs/api/ipc-main.md`, `ipc-renderer.md`, `web-contents.md`,
`web-frame-main.md` and `context-bridge.md`, `lib/browser/ipc-main-impl.ts` and
`shell/browser/api/electron_api_ipc_dispatch.cc`. What they say:

- `handle` keeps one handler per channel in a map of its own and refuses a
  second one. `on` is an event emitter: every listener of the channel runs.
- `invoke` asks the handlers of the page's frame, then of the page, then
  `ipcMain`, and calls the first one that is there. `send`, `sendSync` and
  `postMessage` reach the listeners of all of them.
- `exposeInMainWorld` puts a copy of the object on `window`. It refuses a name
  that is taken, and gives an empty object for `ipcRenderer` itself.

A test compares the links with what a released Electron (45.8.1) does with the
app fixture (`scripts/oracle/electron-ipc`), another one with small apps, one
for each form that was once said wrongly (`cases`).

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EL-M1 | `ipcMain.handle(channel, f)` and `handleOnce`, `ipcMain` from `electron`, `electron/main` or `electron/common`: imported by name, through the default or namespace import, `require`, also one made with `createRequire`, or an object pattern | an `ipc_command` at the call, `direction` `to_main`, `method` `handle` or `handleOnce` | - |
| EL-M2 | `ipcMain.on`, `once`, `addListener`, `prependListener`, `prependOnceListener` | as EL-M1; it answers `send`, `sendSync` and `postMessage` | - |
| EL-M3 | `ipcMain`, `ipcRenderer` or one of their methods under another name: a constant, a parameter, a property of an object argument, a parameter's default value, a field or method of a class or of one it extends, also of an instance that is given on; a parameter that no call gives and whose type is a class of the repository that is constructed at most once, as a container does | as the name itself, when a call outside tests gives it; a default value counts when a call gives nothing. For a channel that a caller gives, the same caller must give the object. A field has a value when its initializer or one plain statement of the constructor is all that sets it, and no class that extends this one has the name | an object of the project with methods of the same names: nothing. A field that something else may set, or that a subclass replaces: not known, and the use is not read (EL-U1) |
| EL-M4 | `<page>.ipc.handle(...)` and `.on(...)`, `<page>` as in EL-P1 | an `ipc_command` that answers one page only | no link (EL-L7) |
| EL-M5 | `ipcMain.emit(channel)` | an `ipc_call` with `method` `emit`, linked to the listeners of EL-M2 | - |
| EL-M6 | `<page>.on("ipc-message", ...)` and `"ipc-message-sync"`, which get every message of a page, also under an event name that is not read | no record | a `send` without a handler is then `handler_unread` |
| EL-S1 | `ipcRenderer.invoke(channel, ...)` | an `ipc_call`, `direction` `to_main` | - |
| EL-S2 | `ipcRenderer.send`, `sendSync`, `postMessage` | as EL-S1 | `sendToHost`: nothing, the main process does not get it |
| EL-P1 | `<page>.send(channel)`, `postMessage`, `sendToFrame(frame, channel)`, `event.reply(channel)`; a page is a member `webContents`, `event.sender`, `event.senderFrame`, `<page>.mainFrame`, `webContents.fromId(...)` or a name typed `WebContents` or `WebFrameMain`; also in a file that does not name Electron | an `ipc_call`, `direction` `to_window` | - |
| EL-P2 | `ipcRenderer.on`, `once`, `addListener` | an `ipc_command`, `direction` `to_window` | - |
| EL-N1 | a text | the channel | - |
| EL-N2 | a constant, a member of a constant object or an enum, also imported; texts and templates put together from these; what a function of the project returns | the channel | a name with several values; a list or object that a statement changes, in its file, in one that imports it or in a function it is given to (`push`, `add`, `set`, a member that is set): EL-N6 |
| EL-N3 | the element of a list in `for ... of`, `forEach` or `map`: an array, `Object.keys`, `values` and `entries`, `new Set([...])`, `...LIST`, `LIST.filter(...)` with a comparison | one record for each element; for an entry of an object, at that entry. An element that a condition inside the loop leaves out has none | a part of the list that is not read, an empty list, or a condition on the element that is not read: one record without a channel |
| EL-N4 | a parameter of a function of the project, or a property of one, also as part of a text, through up to five functions | one record for each call of the function, at that call; the message inside has the status `wrapper`. A function that another one makes keeps the arguments it was made with | the callers of two functions of which one holds the other are never put together: when the value does not say which call made it, and there is more than one, EL-N6. So is a site with more than 20,000 ways |
| EL-N5 | one of several texts (`a ? "x" : "y"`) | a message with one alternative for each | for a handler: EL-N6 |
| EL-N6 | any other expression | the record with `command` null; the message has the status `dynamic` | `electron_channel_unread` for a handler |
| EL-N7 | a function that takes the channel and that nothing calls, or whose object only a type names (`ipc: IpcMain`) | no record | a message without a handler is then `handler_unread` |
| EL-N8 | a function that takes the channel and the handler from two keys of one object, when no call of it was read: every object of the app that has both keys and a channel that is read, also one that a function makes | an `ipc_command` at the object; the link rests on `electron_descriptor` | - |
| EL-N9 | a member of a constant object, a list or an instance | it has the value that is written while every place that names the object only reads: a member, a list method such as `map` or `includes`, `Object.keys`, `values`, `entries` or `freeze`, `JSON.stringify`, a function of the project that only reads it, too, or a declaration that closes it (`as const`, `Object.freeze`), also under a name for one of several such lists | the object is handed on, written under a second name or by a computed name, given to `Object.assign`, `Object.define*` or `Reflect.set`: not known. Of a member that is handed on, that member alone |
| EL-H1 | a handler that is a function or method with a record | `handler` and an `exposes_command` edge from it | several functions, or one of several values that is not read: `handler` is null |
| EL-H2 | a handler written in place | `handler_inline`; `handler_file` and `handler_line` when it stands outside the record | - |
| EL-H3 | a handler that gives back or awaits the call of the one function its caller gives (`(event, ...args) => listener(event, ...args)`); for `on` also a call that stands alone | that function is the handler | several such functions, or one that is not read: the handler in place. A function that is only asked or told something (`if (!check(event))`, `report(error)`) is none |
| EL-B1 | `contextBridge.exposeInMainWorld(name, api)` | `window.<name>` in the pages of the app is `api` | `exposeInIsolatedWorld`, a computed name: nothing |
| EL-B2 | a page's call of a member of `window.<name>`, also through constants, patterns, functions that give it back, other modules: a function that leads to one channel, itself or through up to three functions | an `ipc_call` of form `bridge` at the page's call, with `bridge` `window.<name>.<member>`; its link rests on `electron_preload` | a member that sends nothing, or nothing for the text the page gives (`key === "locale" ? invoke(...) : config[key]`): nothing |
| EL-B3 | as EL-B2 for a function that takes the channel from the page | the channel the page gives | - |
| EL-B4 | as EL-B2 for a function that leads to several channels, that sends another message later from a function inside it, or that chooses by an argument that is not read | an `ipc_call` with the status `several_channels` or `bridge_unread`, no link | a `Proxy` as `api`: nothing, and the file counts as not read |
| EL-B5 | `electronAPI` of `@electron-toolkit/preload` as `api` or in it, and a method of `ipcRenderer` itself | `ipcRenderer.send`, `sendSync`, `invoke`, `postMessage`, `on` and `once` below it are those of Electron; several preload scripts that give the page the same method are one | the whole `ipcRenderer` as `api`: Electron gives the page an empty object |
| EL-B6 | the script of a `.vue`, `.svelte` or `.html` file | read as a page, with the file as owner | - |
| EL-B7 | a function that takes the channel and asks for it first: `if (LIST.includes(channel))`, `has`, a comparison, a function that answers for it, a `z.enum([...])` of zod, `? :`, an early `return` or `throw` | a channel that it lets through as in EL-N4 and EL-B3; one that it does not has the status `not_let_through`, with the condition in `condition_at` | a condition of the preload script that is not read: `bridge_unread`; a `switch` on the channel is one. One elsewhere: EL-L10 |
| EL-B8 | a name of `window` whose functions send messages, and no page's call of it was read | the diagnostic `electron_bridge_unread`, once for each name | - |
| EL-A1 | a folder with a manifest and code that starts Electron (`app.whenReady`, `app.on`, `new BrowserWindow`, also under another name), or with a preload script when no app without one stands beside it, whose code no other folder loads; or whose manifest names the script that starts Electron (`main`, or what it is built from) when no other folder loads that script | an app, with or without a handler of its own. A file belongs to the app whose manifest is nearest, a page's call to the app of the preload script; the pages of a folder without a preload script to the only app that sets the name | with Electron code in one folder only, that folder is the app |
| EL-A2 | another folder with a manifest and Electron code: it is proven for no app. Two folders of which one is not proven are never joined | `app_unknown` for its messages, and for a channel whose only handler stands there, or in another app of which this one loads code; a use there that is not read opens every app | always |
| EL-A3 | a folder of EL-A2 whose code only the code of one app loads | it belongs to that app | - |
| EL-A4 | a folder of EL-A2 when the repository has exactly one proven app | its handlers and messages are linked with those of the app; the link is inferred and rests on `electron_app`. A handler of the app itself comes first | a message of such a folder without a handler is `app_unknown`; with two or more proven apps EL-A2 holds |
| EL-L1 | an `invoke` whose channel has one handler of EL-M1 in the app | an `invokes_command` edge, a fact by proof (the second principle) | EL-L10, EL-L11 |
| EL-L2 | a `send`, `sendSync`, `postMessage` or `emit` | an `invokes_command` edge to every listener of the channel in the app, as Electron calls them all; a fact by the same proof | EL-L10, EL-L11 |
| EL-L3 | an `invoke` with two handlers of the channel, a message to a window with listeners in several files, or listeners of which only one is added (the branches of an `if` or `? :`, code behind an `if` that leaves) | `ambiguous` with the candidates, no link | always |
| EL-L4 | a channel that only the other kind handles: `invoke` and `on`, `send` and `handle`, when EL-L6 does not hold | `other_method` with the candidates, no link | always |
| EL-L5 | a channel for which no handler was found, when every use was read | `unmatched`: "Graphvein found no handler for this channel" | - |
| EL-L6 | as EL-L5 when a channel of a handler of the same kind in the app was not read, or a use or an import (EL-U1 to EL-U5, but for EL-U6) | `handler_unread`, with the first place in `unread_at` | - |
| EL-L7 | a channel with a handler of EL-M4 | `page_handler` with the candidates, no link | always |
| EL-L8 | a message to a window whose listeners stand in one file | an inferred link to each; it rests on `electron_window` | - |
| EL-L9 | a message outside tests whose only handlers are in test files | `test_only`, no link | always |
| EL-L10 | a condition that is written on the way to a registration, in its function or around a call of it: `if`, `? :`, `&&`, `switch`, a loop, code behind a statement that may leave, a value or function that `? :` or `&&` chooses; or one around a message or a listener | the link is inferred and rests on `electron_condition`, with the text of the condition | a branch that throws outside a `try` or ends the app (`app.quit()`, `app.exit()`, `process.exit()`), and a flag that keeps code from running twice, starts empty and is set nowhere else |
| EL-L11 | a way to the registration that was not read to the top of a module the app loads: a callback of an event, code behind another `await`, a function that nothing calls or that is given away, a module loaded by `import()` or by no file that was read, more than five calls | the link is inferred and rests on `electron_registered` (0.9, checked on 60 links) | an object that describes a handler (EL-N8) rests on `electron_descriptor`, which names the registering call |
| EL-L12 | a function on the way to the registration has a name, and outside of tests nothing names it but its declaration, imports and exports | the link is inferred and rests on `electron_uncalled` (0.3) | a function that is called or handed on somewhere, or has no name: EL-L11 |
| EL-L13 | `removeHandler`, `removeAllListeners`, `removeListener` or `off` of `ipcMain` or `ipcRenderer` for the channel, for none (all), or for one that is not read | the link to a handler or listener that it removes is inferred and rests on `electron_removed` (0.3). Where the channel is not read, the link is no fact but rests on `electron_registered` (0.9), and one that is inferred already keeps its confidence; the text names the place | the same function registers the channel after the removal; the removal runs only when the app ends (`will-quit`, `before-quit`, `window-all-closed`, `quit`); `removeListener` of another function; the removal stands in a function that the registering function makes for later, such as the one it returns to unsubscribe; where its channel is not read, such a function takes only what the same function registers |
| EL-U1 | a use of `ipcMain` or `ipcRenderer`, of one of their methods, of an object, instance or class that holds them, or of a function that takes a channel for them. It is read when it ends in: a call that was read; an argument whose parameter was followed; a constant, field, property or return value that holds it on; a member that was read and is none of them; `removeHandler`, `off` and the like; a statement of its own; a comparison, `!`, `typeof` or a condition; `extends` or a type; an export (EL-U3) | nothing | any other end opens the app for what the object can register (EL-L6) |
| EL-U2 | `<x>.handle("a", ...)`, `on`, `once` and the like in the app, `<x>` an object whose value is not read, for `handle` also one of a package | nothing; a message `a` without a handler is `handler_unread` | - |
| EL-U3 | a module of the app exports a use, and a script of the app has an import that leads to no file and is neither a dependency of its manifests nor a module of Node, or a `require`, `import()`, `import.meta.glob` or `require.context` whose text is not read | nothing; the app is open | - |
| EL-U4 | a relative import of a script that leads to no file of the index, such as one in an ignored folder | nothing; the app is open for all ways | styles, pictures, `.json` and the like |
| EL-U5 | a script that stands in a text and registers with `ipcMain` or listens with `ipcRenderer`, such as a page that the app writes to a file | nothing; the app is open for those messages | - |
| EL-U6 | the path of Electron's program: `require("electron")` as the command of `spawn`, `spawnSync`, `execFile` or `execFileSync` of `node:child_process`, or as `execPath` of `fork`; and any use or import in a script that Node runs beside the app: one in a folder `scripts`, `script` or `tools` outside of `src`, or a `*.config.*` file, that names no object of Electron, and that no other code loads or names | nothing, the app stays read | a script that a manifest starts with `electron` |
| EL-D | everything else: MessagePort traffic, class decorators, one channel that carries the name of another in its message | nothing | always |
