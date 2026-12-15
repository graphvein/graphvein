# Entry points in TypeScript and JavaScript: commander, yargs and MCP SDK tools

T104 (ADR 0103 and its Revisions 1 to 4). The shared record shapes,
identities and diagnostic codes are rows EF-1..EF-18 of
[entry-points.md](entry-points.md); this file is the TypeScript family's
claim table: `commander` with `@commander-js/extra-typings` (framework
`commander`), `yargs` (framework `yargs`), and the MCP TypeScript SDK v1
`@modelcontextprotocol/sdk` and v2 `@modelcontextprotocol/server` (library
`mcp_typescript`). Files of the languages `typescript`, `tsx` and
`javascript` (`.ts`, `.mts`, `.cts`, `.tsx`, `.js`, `.jsx`, `.mjs`,
`.cjs`) are read; the family declares both transports read
(`entrypoint.MarkTransportRead("typescript", cli, mcp)`), and the five
packages are on the read list of
[frameworks-not-read.md](../../extract/frameworks-not-read.md) (rows
FN-F70..FN-F74 retired).

Versions: the rows apply at the releases the library API audit read
(section "API audit": commander 8.0.0 to 15.1.0, extra-typings 9.4.0 to
15.1.0, yargs 17.7.0 to 18.2.0, sdk 1.24.0 to 1.32.2, server 2.0.0 to
2.4.0, every release in those ranges), selected per file by the nearest
`package.json` that declares the library (toolchain rows GTS-34, GTS-35):
an exact pin of an admitted release is a fact (in the fact-tier mode: as
shipped every record is inferred, section "Tiers and assumptions"); a range wholly inside one
behaviour line is inferred under EA-2 (the line's newest admitted release
is named in `version_read`); a range spanning a behaviour change, outside
every line, a tag, a URL, `file:`, `link:`, `workspace:`, `catalog:`, an
alias to another package, a peer-only declaration, an override or
resolution naming the library, or a committed patch of it: the version is
unknown and the program or server is not claimed. No npm lockfile is read
(design D4). A record whose rows depend on the version carries
`version_basis: manifest_range` (row EF-9: the npm manifest decided the
version), an exact pin included; whether the pin is exact shows in the
tier (a fact, or EA-2 with `version_read`).

Code: `internal/extract/entry/pass_typescript.go` (`TypeScriptTable`,
programs, files), `pass_typescript_eval.go` (the evaluator),
`pass_typescript_lib.go` (what the read library members do),
`pass_typescript_emit.go` (closed world and records),
`pass_typescript_versions.go` (version selection),
`pass_typescript_api.go` and `pass_typescript_runtime.go` (tables generated
from the API and runtime audits) over the cached entry syntax
(`TypeScriptFacts.Entry`, payload version 7, section "Payload"),
`pass_typescript_runner.go` (the scripts that run a program, toolchain
rows GTS-44, GTS-45, GTS-50), `pass_typescript_launch.go` (child
processes and workflow steps that run a file, GTS-50),
`pass_typescript_link.go` (ES module link errors, GTS-10),
`pass_typescript_pmconfig.go` (package manager configuration files,
GTS-24, GTS-27), `pass_typescript_guard.go` (process-entry
guards, GTS-43, GTS-47..GTS-49) and `pass_typescript_build.go` (compiled output
mapped to its source, GTS-46). Which
value is a library object, which file a program runs and what a call does
are decided at link time.

## Proof rules

- A program is one process (GTS-4..GTS-6): each file a `package.json`
  `bin` names (a missing compiled target maps to the source the package's
  build writes it from, GTS-46; where no build is read, to the source the
  tsconfig.json tsc finds maps it from, GTS-16; a target a read build does
  not write is no program), in a package without `bin`, each non-test file with
  a full capture that no non-test file loads (a tsup configuration file
  is none), and each non-test file with a full capture that the
  repository runs as a process entry (GTS-50): a package script runs it
  with ts-node, tsx, node or babel-node, a literal child process of a
  repository file runs `node <file>` (`execSync`, `exec`, `spawn`,
  `spawnSync`, `execFile`, `execFileSync` with `"node"`, `fork`), or a
  `run` step of a GitHub Actions workflow runs `node <file>`, also when
  another file loads it or its package has a `bin`. Each runs with
  its own module instances: a library object exported by a shared module
  is a different object in each program.
- The program runs in evaluation order (section "Rules of JavaScript and
  Node implemented by hand"): the static imports of a module are evaluated
  before its body, depth-first in source order, once per program; the body
  runs statement by statement with its hoisted declarations bound first; a
  call of a repository function runs its body at the call site with the
  arguments; a `require` of a repository module runs it where the call
  runs (in a branch or loop its body is conditional, as the call is); an `await import(<literal>)` in code that runs in sequence
  evaluates the module before what follows; a relative specifier naming
  compiled output the repository does not hold loads the source the
  package's build writes it from (GTS-46), as its own set of module
  instances. An async call nobody awaits
  runs up to its first `await` (its operand included: an `await` suspends
  once its operand is evaluated, so the first suspension is the await
  whose operand completes first); within the statement holding that
  await, ECMA-262 evaluation order decides for every expression kind: the
  operands to the left of the await, left to right, and the await's
  operand run before the suspension, the operation holding the await (the
  call `f` of `f(await g())`, a property store, an object literal) and
  the operands after it complete in the continuation. The rest is a
  continuation that runs
  after the program's synchronous code, in the order the continuations
  were left (two pending at once may interleave: their steps are
  conditional). In a program ts-node compiles to CommonJS (GTS-44) each
  import runs where it is written, as TypeScript's CommonJS emit places
  its `require` (GTS-51); `import x = require()` does so in every
  program. An ES module graph that does not link (a named import its
  module does not export, GTS-10) runs nothing. Nothing is executed: the evaluator reads the captured syntax and
  keeps abstract values (literals, functions, object literals, library
  objects, unknown).
- A `for ... of` loop over an array the evaluator knows completely is
  unrolled when the array is settled in the program and the body cannot
  leave an iteration early (no break, continue, return, throw, await or
  yield outside nested functions): the body runs once per element, in
  order, with the loop binding set to it, unconditionally (64 elements at
  most). Known means built from array literals and spreads of known
  arrays, with every element evaluated; settled means each module-level
  `const` the array is built from occurs, in every file of the program
  (through the local names of its imports too), only as a spread
  operand, a property read, the receiver of a method that only reads an
  array, under `typeof` or in a comparison, or inside the loop's own
  iterable. Any other loop is read as a loop: its registrations are
  conditional and a library object used in it is opaque (ECM-D, EYA-D,
  EMT-D).
- A step that always throws ends the path there: an unconditional one
  ends the program before anything after it (no later registration or
  root event is claimed, and a server whose `connect` ran before it never
  serves: its tools claim nothing, GTS-41), one in a branch makes what
  follows conditional unless it ends the process before every root event
  wherever it runs (next rule), and one a `try` block's body always
  reaches (no branch, loop or lazily evaluated operand between them) ends
  that body: what follows it in the body never runs, the program goes on
  after the catch clause. The steps:
  a read of a `let`, `const` or `class` binding in its temporal dead zone
  (also a `typeof`, a read in a condition, a read by a function called
  before the declaration), a property read or write of `null` or
  `undefined`, a call of a value that is no function (a literal, an object
  or array literal, `null`, `undefined`), a method a string, number or
  boolean does not have (runtime audit: the primitive prototypes and
  Object.prototype, unless a repository file writes a built-in prototype)
  or an object literal does not have (written in place, or bound to a
  `const` whose every occurrence is in code the evaluator ran and never
  handed to code it cannot follow), a read of a name no scope declares
  that the global object of Node v24.22.2 lacks and no repository file
  defines (not under `typeof`; not in compiled output a bundler may
  rewrite), and `require()` of an ES module that does not link (a tagged
  template is never read as such a throw: a tag that is no function is
  what a parser that lost its place in a template literal reads, so it
  stays a call the pass cannot follow). Where a
  runner would turn the throw into a value (a target below ES2015 makes a
  `let` a `var`), nothing after the read is claimed either.
- Work handed to the event loop or to a promise runs after the
  synchronous code, in the job order of the runtime audit (section
  "Runtime audit"): the `process.nextTick` queue and the microtask queue
  (promise reactions, `queueMicrotask`, the continuations of async
  functions) drain before the event loop polls for input; timers,
  `setImmediate` callbacks and input (a stdio transport's first message)
  come in later turns, in an order that depends on time and input. Such a
  callback is not evaluated (what it registers comes after the root
  events, TSG-205), but one that ends the process whenever it runs is
  read: its body's straight path (no branch, loop, `try` block or lazily
  evaluated operand around it, no `return` before it) reaches a `throw`,
  an exit (`process.exit`, `process.abort`, `process.reallyExit`,
  `process.execve`), a call of a name no scope declares and the global
  object lacks, or a call of a function declaration of its file whose body
  does so. Such a callback scheduled on every run (not in a branch or a
  loop) as a `process.nextTick`, `queueMicrotask`, `setImmediate`,
  `setTimeout` or `setInterval` callback, a promise's `then` or `finally`
  callback (a throw there counts unless a later `catch`, or a `then` with
  a rejection handler, handles the promise it rejects), or a listener of
  an event a module of the program emits itself (`emit` or
  `dispatchEvent` with its literal name, or a name that is no literal)
  ends every run before a server serves (a microtask: exactly) or may end
  it before (a timer, an immediate, a listener: undecided), so no tool of
  the program's servers is claimed; and it may end a run before a parse
  that runs in a later job (an async continuation), so that parse's
  commands are not claimed when the callback was scheduled before the
  parse ran. A parse in the synchronous code dispatches before any job
  runs: its commands stand. A throw does not count when a repository file
  names an `uncaughtException` or `unhandledRejection` listener (GTS-41);
  a `catch` callback (it runs only on a rejection), a listener of an
  event only the runtime or a library fires (`SIGINT`, `close`) and a
  callback that may return count as nothing. No assumption covers a run
  that ends before serving: neither tier claims these.
- A value is a library object only when it comes from a library import
  the module resolver proves to be the package (ADR 0014,
  `ModuleResolution.Package`), through the rows: `new Command()`,
  `createCommand()`, the `program` export, `yargs(...)`, `new
  McpServer(...)`, and what the read methods return. A method name alone
  proves nothing; a copy of a library imported by path is no library
  (GTS-23).
- Root events end registration: commander `parse`/`parseAsync`, yargs
  `parse`/`parseAsync`/`parseSync` and an `.argv` read, MCP `connect`
  (also the one the v2 stdio entry makes, EMT-K3). A
  program's commands are its root's registrations made before its first
  root event; a server's tools those made before `connect`, and after it
  when an earlier registration or the capabilities option set the tool
  handlers (EMT-P2).
- Closed world (rows ECM-U2, EYA-U2, EMT-U3): every binding that holds a
  library object, or a function whose body read one, is checked against
  every occurrence of its name in its file (`TSEntry.Funcs[].Uses`,
  resolved by lexical scope): each occurrence must be one the evaluator
  read in a modelled way (a receiver of a read or no-effect method, an
  argument of a read method, a `const` alias, a return), a comparison or
  `typeof`, an occurrence in code that never runs (a `never` block, an
  unreachable statement, a function no code names), an occurrence in a
  handler that runs only after the root event (a command's action, a tool
  callback: for a server it may change the tools at run time,
  `runtime_changed_unknown`), or a call of a member the API audit classes
  no-effect that returns no library object. Any other occurrence makes the
  object opaque: its command and the commands below it, or every tool of
  its server, are not claimed. A value handed to a call the pass cannot
  follow (outside the repository) is kept under EA-5 in the inferred tier
  and opaque in the fact tier; a value that may be one of two (a branch, a
  conditional write) is opaque. The occurrences of every file the program
  evaluates are checked, lite records included (payload version 3). A
  module of the program that is not evaluated (loaded by `import()`) and
  imports an object,
  or a `require`/`import()` whose specifier is no literal, makes the
  objects it may reach opaque.
- A branch on which file is the process's entry (a "run as main" guard)
  is decided per program (section "Process-entry guards"): in the
  module's own program and in a program that loads it, the closed list
  decides it exactly where Node does; a branch it leaves undecided is
  conditional in the module's own program, and in a program that loads
  the module nothing it registers is claimed (a library object it creates
  or uses is opaque): a registration no run of that program is proven to
  make is not claimed, as the Go family's registrations no entry point
  reaches.
- A registration is conditional (`conditional: true`) when it runs in a
  branch, a loop, a `try` or `catch` block, a lazily evaluated operand the
  evaluator cannot decide, after a step that may end the program (a
  conditional `throw` or exit, but not one its own `try` statement's
  `catch` clause catches: the program goes on after the `try` statement,
  as far as the catch clause's own steps let it), or below a conditional
  registration or root event. "Conditional" means some serving run lacks
  the registration: a run that ends before every root event is no serving
  run (the Go family's rule). So an exit, or a throw in a branch before
  every root event that nothing can catch (no `try` or `finally` block on
  the path, no async function, continuation or callback a library calls
  around it, no `uncaughtException` or `unhandledRejection` listener named
  in the repository, no call the pass cannot follow before it), makes no
  later registration conditional. `throw new Error(..)` (a native error
  constructor with primitive arguments) is no call the pass cannot
  follow. A `switch` whose discriminant and case
  tests are literals starts at the first case equal to the discriminant
  (else at the default clause): the clauses before it never run. In the
  fact tier it is also conditional when a call the pass
  cannot follow ran before it; the inferred tier states it unconditional
  under EA-5 (as the Go family).
- Dispatch (which function runs for a command path) rests on EA-6: the
  arguments the program parses are the ones its user gave. The fact tier
  states a command's existence, path, aliases, hidden and deprecated flags
  and conditionality, with `handler: unproven` and `runnable_unknown`; the
  inferred tier refines the record with its handler under EA-6 (round-0
  probe TS-C preload: a preload from `NODE_OPTIONS` rewrites the
  arguments). A write of `process.argv` in the program, or a parse of a
  vector that is not the program's arguments, leaves every handler
  unproven in both tiers (GTS-28): a write or writing method through
  process.argv or any binding, parameter, property or element holding
  it; process.argv rebound through `process`, an alias of it,
  `globalThis.process` or `global.process`, or the global `process`
  reassigned; process.argv or process handed to a runtime function that
  may write it, to code the pass cannot follow or stored where the pass
  does not read it; and an occurrence of them that may write in code of
  the program the evaluator did not run before the root event (a callback
  handed to a function the pass does not follow). Handlers that run after
  the root event may read or write it.
- A command whose handler is proven (inferred tier, EA-6) in a program
  that reaches an MCP SDK module is run once more (EMT-K4): the program is
  evaluated again and, at its root event, the parse calls that handler
  (commander calls the action inside `parse`, `parseAsync` awaits it;
  yargs runs the handler inside the parse), with unknown arguments. The
  servers the handler connects (EMT-K1 with `connect`, EMT-K3) are
  served by the process when that command runs: their tools carry
  `started_by` (the command record's identity), `conditional: true`, and
  rest on the command record's assumptions and EA-6. At most 64 commands
  of a program are run so; the rest start nothing the pass claims.
- A key an object literal lacks reads `undefined` (deciding `&&`, `||`,
  `??`, a conditional expression or a logical assignment, or a library
  option such as commander's `isDefault`) only when the prototype chain
  cannot supply it and no write the pass cannot exclude may have added
  it: no member of Object.prototype (runtime audit), no spread, computed
  key, `__proto__` or accessor in the literal, the literal never handed
  to code the pass cannot follow nor held by a value that escaped (an
  array, another literal), and no repository file that may write
  Object.prototype (a store through it or `__proto__`, `Object.prototype`
  handed to a call or bound to a name, `setPrototypeOf`); a write to
  Object.prototype by code outside the repository is EA-5. Otherwise the read is unknown.
- A program whose bin names compiled output mapped to its source (GTS-16,
  GTS-46) runs that output, in the format its build writes (GTS-51):
  tsc's CommonJS output (`module` commonjs; node16, node18, node20 or
  nodenext for a `.cts` file or a `.ts` file in a package without
  `"type": "module"`; no `module` with a `target` of es3 or es5) writes
  each import's `require` where the import is, so the program evaluates
  its imports in place, as a program ts-node compiles to CommonJS, with
  the configuration's `esModuleInterop` and a declared typescript in the
  majors the oracle ran (3 to 6; 4.7 to 6 for the node formats), else the
  program is not claimed; tsc's ES module output, and every bundle of
  tsup or esbuild in any format, keep the ES module order (the oracle ran
  tsup 8.5.1 with `cjs` and esbuild 0.27.0 with cjs, esm and iife
  output). When the format is not proven (no build or tsconfig the pass
  reads writes the target, a configuration the resolver does not read,
  neither `module` nor `target` set, files of two formats, two bins whose
  builds disagree) and a module of the program runs code (a call, a
  store, a throw, a binding with a value, a class definition) before one
  of its import or re-export declarations of a repository module, the
  two orders may differ: the program is not claimed. Mapped tsc output
  another program loads is held to the same test.
- The module format of a program is the standing reading (Node runs the
  entry; GTS-30) unless every package script that runs the entry runs it
  with ts-node 10 in CommonJS mode with esModuleInterop, as the scripts
  (with the `TS_NODE_*` variables they set: `TS_NODE_PROJECT` as
  `--project`; a variable that may change the compilation or the module
  resolution, such as `TS_NODE_COMPILER_OPTIONS`, `NODE_OPTIONS`,
  `NODE_PATH`, makes the run unread) and the tsconfig chain show (GTS-22,
  GTS-44; tsx and node scripts keep the standing reading, GTS-45), and
  the declared typescript lies in the majors 3 to 6 whose emit the oracle
  ran (else the program is not claimed, GTS-51). The configuration
  ts-node reads (its `--project` file or `TS_NODE_PROJECT`, whatever its
  name, else the nearest `tsconfig.json`) is read with its relative
  `extends` chain to files of any name; when every script runs the entry
  with ts-node 10 in a CommonJS package but that configuration is
  missing, unread, extends a package, has a "ts-node" section, sets
  another `module` or lacks `esModuleInterop`, the program is not claimed.
  A runner that compiles every file of the program with one configuration
  (ts-node; tsx with its `--tsconfig` file, else the `tsconfig.json` found
  from the package directory) must resolve every import specifier of each
  TypeScript file of the program to what the resolver reads for that file
  (with the governing configuration, TS-C1, or the inferred project's):
  the same file, refusal or none, else the program is not claimed
  (GTS-44). Then a default import of `yargs` is
  module.exports of its CommonJS entry, the 17.x singleton (EYA-K3; the
  default import of `yargs/yargs` is its factory there too), and
  a package preloaded by those scripts (`-r <package>`) is code the pass
  cannot follow before the program (EA-5, GTS-29). A `require("yargs")`
  in a CommonJS module is the singleton in any program; a
  `require("yargs/yargs")` is the factory (module.exports of the 17.x
  `yargs` file), never the singleton.
- Startup checks the library makes at registration (ECM-P1, ECM-P2,
  EYA-P3, EMT-P1..P3) are evaluated where every input is a literal: a
  proven throw is `entry_registration_error` and nothing of the program
  (or server) is claimed. A check the pass cannot decide may throw at a
  registration or the parse and end the program before it serves: every
  command of that command-line program (ECM-P1, ECM-P2, EYA-P3) and every
  tool of that MCP server (EMT-P1..P3, a schema outside the accepted
  shapes, a hand-written tools handler) is then an inferred record under
  EA-3, existence and handler (contract changes of 2026-12-09, first for
  the tools, then for the commands; the fact tier claims none of them).

## Claim contract

### commander

| id | form | claim | refusal / unknown |
|---|---|---|---|
| ECM-K1 | `new Command(<name>?)` or `createCommand(<name>?)` of `commander` or `@commander-js/extra-typings`, or a package's `program` export (one object per process and installed copy; extra-typings 9.4.0..14.0.0 exports its own program, 15.x commander's) | a command object; its name is the literal argument and literal `.name("<lit>")` calls | a name that is no literal, `.nameFromFilename()`: the name is unknown (a child is not claimed, `cli_name_dynamic`); a range of extra-typings spanning 14 and 15: its program is opaque |
| ECM-K2 | a command object with a root event (`parse`, `parseAsync`) that no registration made a child | the program's root `CLI`, at its creation (the `program` export: at the parse); `program` = the literal name, else the `bin` name whose target is the entry file; `program_file` = the entry file | no root event before the program ends: nothing; version unknown: nothing |
| ECM-K3 | a call of a repository function that creates or returns a command | the function runs at its call site: a new object per call | a recursive call, or a function with no captured occurrences given an object: not followed (opaque) |
| ECM-R1 | `x.command("<name> [args]", <opts>?)` on a command, the second argument absent, `null`, `undefined`, `""` or an object literal | a child named by the first run of non-space characters, `has_subcommand` from `x`; the call's value is the child | a name that is no literal: `cli_name_dynamic`, `x` keeps an unread child (its other children's handlers unproven); a second argument whose truthiness is not known: `cli_child_unproven`, the same |
| ECM-R2 | `x.command("<name>", <truthy description>, <opts>?)` | an executable subcommand: `handler: executable`, the call's value is `x` | as ECM-R1 |
| ECM-R3 | `x.addCommand(y, <opts>?)` with `y` a command object | a child named by `y`'s name at `y`'s creation, `has_subcommand` from `x`; `{hidden: true}` or `{noHelp: true}` hide it | `y` not a command object: the parent keeps an unread child; `y` without a name from 12.0.0: the registration throws (ECM-P2) |
| ECM-R4 | `.alias("<lit>")`, `.aliases([<lits>])`, `.name("<lit>")`; options `hidden`, `noHelp`, `isDefault` of a registration | `aliases` (an alias goes to the last child when it is executable, else to the receiver); `hidden` | a non-literal alias, or one in a conditional step: `aliases_unknown`; an options object with a spread, `__proto__`, a computed key or an accessor: `hidden_unknown` and the parent's default command unknown (its handler unproven) |
| ECM-R5 | `helpCommand(..)`, `addHelpCommand(..)` | nothing: the implicit help command is matched after the user's commands, so it never shadows one; `default_commands` is not claimed | a command object as argument: opaque |
| ECM-C1 | a conditional registration (proof rules) | `conditional: true` on the child and its subtree | - |
| ECM-H1 | the last `.action(f)` before the root event, `f` a repository function | inferred under EA-6: `handler: function` with `exposes_cli_command`; `runnable: true`; no action: `handler: none`, `runnable: false` | a conditional `.action`, a hook (ECM-U3), an unread sibling or default command, an argument write: `handler: unproven` |
| ECM-H2 | `.action(<function expression>)` | inferred under EA-6: `handler: inline` | as ECM-H1 |
| ECM-P1 | two siblings sharing a word (a name or an alias) | 8.0.0..11.1.0: the first registration wins (the later is not claimed when its name is taken; a taken alias makes its `aliases_unknown`); 12.0.0+: the registration throws (`entry_registration_error`, nothing of the program); an alias equal to its command's name throws at every release | a pair not proven to both run: both kept, handlers unproven; a range spanning 11 and 12: unknown (no claim) |
| ECM-P2 | startup checks: `option`, `requiredOption`, `version` flag clashes (12.0.0+), `argument`/`arguments` and the arguments of `command("x <a...> b")` (only the last argument may be variadic), `hook` events, `addHelpText` positions, `addCommand` of a nameless command (12.0.0+) | a literal clash or bad value: `entry_registration_error`, nothing of the program | a non-literal flag, an `Option` or `Argument` object, `passThroughOptions`: the check is undecided (EA-3) |
| ECM-U1 | `executableDir(..)` | nothing changes for the rows (executable children keep `handler: executable`) | - |
| ECM-U2 | an occurrence of a command that no row reads (closed world): a method the audit refuses or does not list (`on`, `emit`, `commands`, `copyInheritedSettings`, `configureHelp` outside ECM-U4, ...), a member read, an element of a literal, a destructuring, a write | the command is opaque: it and every command below it are not claimed; its parent's other children: handlers unproven | always |
| ECM-U3 | `.hook(event, f)` | the hooked command and every command below it: `handler: unproven` (a hook receives the commands before the action runs) | always |
| ECM-U4 | `.configureHelp(<object literal>)` without a `visibleCommands` key, `.configureOutput(<object literal>)` (accepted shapes, written at the call) | nothing changes for the rows: commander reads the object only when it prints help, a version, an error or its suggestion (during the parse); its functions run there, as handlers after the root event (closed world) | `configureHelp` with a `visibleCommands` key (which commands help lists: what `hidden` means), with another value or without an argument (it returns the configuration to change): ECM-U2; `configureOutput` with another value: output routing only, the value is handed on |
| ECM-D | anything else: other CLI libraries (oclif, cac, citty, meow, clipanion), commander below 8.0.0, commands built in loops the evaluator does not unroll (proof rules), subclasses of `Command` | nothing | always |

### yargs

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EYA-K1 | a call of the default export of `yargs` or `yargs/yargs` and the chain on it, with a root event (`parse`, `parseAsync`, `parseSync`, `.argv`, also read by a destructuring `const { argv } = y` whose every key is a plain name); its arguments `hideBin(process.argv)` (`yargs/helpers`) or `process.argv.slice(2)`, or a parse of those | the program's root `CLI` at the factory call; `program` = a literal `.scriptName("<lit>")`, else the `bin` name; `program_file` the entry file | methods on the default export itself outside EYA-K3: nothing; another vector: the tree is claimed with every handler unproven; a destructuring with another key, a default or a rest: the instance is opaque |
| EYA-K2 | an object literal with a `command` key (a CommandModule), bound to a `const`, imported, or in place | registered by EYA-R3 | - |
| EYA-K3 | the 17.x singleton: module.exports of `yargs`' CommonJS entry (`index.cjs`), read as the default import of `yargs` in a program ts-node runs as CommonJS with esModuleInterop or that runs tsc's CommonJS output (proof rules; GTS-22, GTS-44, GTS-51), as `require("yargs")` or `import y = require("yargs")` in a CommonJS module; never `yargs/yargs`, whose module.exports is the factory (EYA-K1) | an instance made at the first use, with the program's arguments (`Argv(processArgv.hideBin(process.argv))` at the require), to which the export's methods and `argv` are bound; a call of the export makes a new instance (EYA-K1) and binds the export to it (`singletonify`): what follows reads the new one | a version that may be 18.x (no CommonJS entry: `require("yargs")` gets the value of the ES module's `"module.exports"` export, the factory itself, whose `.default` is undefined, GTS-12): read as EYA-K1, methods on the export as EYA-D; a namespace import (`import * as y`): its copied methods are not read |
| EYA-R1 | `.command("<name> ...", <description>?, <builder>?, <handler>?, <middlewares>?, <deprecated>?)` or `.command([<names>], ...)`, `.commands(...)`; a builder definition `{builder, handler}` as third argument | a child named by the first token with brackets, angle brackets and leading dots removed (`parseCommand`), the other names aliases; description `false`: hidden; deprecated `true` or a string: `deprecated` | a name that is no literal or starts with white space: `cli_name_dynamic`, the level keeps an unread child; a non-literal description: `hidden_unknown`; a non-literal deprecated: `deprecated_unknown` |
| EYA-R3 | `.command(m)` with `m` a CommandModule (EYA-K2) or an array of them | a child named by `m.command` (string or array), `aliases` from `m.aliases`, hidden when `extractDesc` returns `false`: it takes the first of `describe`, `description`, `desc` whose value is a string or `false` and skips any other value (`undefined`, `null`, a number, an object), `false` when none is; `true` throws (EYA-P3); 17.7.x and 18.x alike | a module with a spread, computed key or `__proto__`, or one changed before registration (`Object.assign`): `cli_child_unproven`; an accessor key: that key unknown |
| EYA-R4 | a name or alias starting with `*` or `$0`, or `.usage("$0 ...", <description>, <builder>?, <handler>?)` | the level's default command: the marker is dropped; the last default registration's handler is the level's handler; another word names a child | a conditional default: the level's handler unproven |
| EYA-R5 | `.completion()` or `.completion("<word>", ...)` | a child named by the completion word never dispatches: not claimed | a non-literal word: every handler of the level unproven |
| EYA-R6 | the help option's long name (`help`, or the literal of `.help("<name>")`; none after `.help(false)`) as a command name | the command never runs when its name is the last word (help is shown): not claimed | a non-literal help name: every handler of the level unproven |
| EYA-C1 | a builder function (third argument, a builder definition's or a module's `builder`) | it runs with the child's level as its argument: its `.command` calls register the child's children | a builder that is no function or object: the child keeps unread children |
| EYA-C2 | a conditional registration (proof rules), or one made inside a builder or another function | `conditional: true` when conditional | - |
| EYA-H1 | the handler (fourth argument, a builder definition's or a module's `handler`) | inferred under EA-6: a repository function: `handler: function`, `exposes_cli_command`; a function expression: `handler: inline`; none: `handler: none`, `runnable: false` | middleware (EYA-U3), an unread sibling or default, an argument write: `handler: unproven` |
| EYA-P1 | two registrations of one name at one level | the last wins (`handlers[key] = ...`): the earlier are not claimed | not proven to both run: both kept, handlers unproven |
| EYA-P2 | an alias equal to a sibling's name, or the alias of several siblings | the name wins; the last registration of an alias wins (`aliasMap`): the losers carry `aliases_unknown` | - |
| EYA-P3 | startup checks: `describe: true` (`extractDesc` throws), a module without `command` (18.0.0+ throws; 17.x names it by its file: unknown) | `entry_registration_error`, nothing of the program | a name that `parseCommand` cannot read: undecided (EA-3) |
| EYA-U1 | `.commandDir(..)` | the level keeps unread children: its children's handlers unproven | always |
| EYA-U2 | an occurrence of an instance or module that no row reads (closed world, as ECM-U2), `getInternalMethods()`, a `usage` with a description whose message is not `$0` | opaque: not claimed | always |
| EYA-U3 | `.middleware(f)`, a registration's middlewares | the level and every command below it: `handler: unproven` | always |
| EYA-D | anything else: other parsers, the singleton outside EYA-K3 (a program tsx or node runs as an ES module, a namespace import), commands from loops the evaluator does not unroll | nothing | always |

### MCP TypeScript SDK

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EMT-K1 | `new McpServer(<info>, <options>?)` from `@modelcontextprotocol/sdk/server/mcp.js` (v1) or `@modelcontextprotocol/server` (v2) | a server object; it serves when `connect` is called on it in the program | a server never connected in the program: nothing; version unknown: nothing |
| EMT-K2 | a call of a repository function that creates or returns a server | the function runs at its call site: a new server per call | as ECM-K3 |
| EMT-K3 | v2 `serveStdio(<factory>, <options>?)` from `@modelcontextprotocol/server/stdio` with a repository function or function expression as factory | the program serves one stdio connection: at its first message (after the program's synchronous code, as a continuation) the SDK calls the factory with the connection's context (unknown: what depends on it is conditional), awaits the server it returns (EMT-K1, EMT-K2) and connects it there (EMT-P2): one server per factory call; the SDK may call the factory a second time on one connection (a 2025-era client after a modern probe), which builds the server the same function builds | a factory that is no function: EMT-U4; a factory whose result is not one proven server (a low-level `Server`: EMT-U2; anything else): nothing |
| EMT-K4 | a command whose handler is proven (ECM-H1, ECM-H2, EYA-H1: inferred under EA-6) in a program reaching an MCP SDK module, whose handler connects a server (EMT-K1 with `connect`, EMT-K2, EMT-K3) | the program runs again with the parse calling that handler (proof rules): each server it connects after the dispatch is claimed as EMT-K1..EMT-K3 claim it, its tools with `started_by` = the command record's identity, `conditional: true` (served only when that command runs), resting on the command record's assumptions and EA-6 (`version_read` the SDK's release when the server rests on EA-2, else the command's) | a handler that is unproven (fact tier, a hook, an unread sibling, an argument write) or not reached at the parse: nothing; a startup throw proven in the handler: `entry_registration_error`, no tool of it; past 64 commands of one program: nothing |
| EMT-R1 | `srv.registerTool(<name>, <config>, <cb>)` | an `mcp_tool` at the call; `<name>` a string literal or a `const` bound to one; `title` from a literal `config.title`; `read_only`, `destructive` from literal `config.annotations.readOnlyHint`/`destructiveHint` | a name that is no literal: `mcp_tool_name_dynamic`, the server's other tools' startup checks undecided; a config that is no object literal, or one with a spread, computed key or `__proto__`: `title_unknown`, no hints, the schema check undecided |
| EMT-R2 | `srv.tool(<name>, ..., <cb>)` on a v1 server | as EMT-R1 without title or hints; the middle arguments classified as `tool()` does (a description string, a raw shape: an object literal with no literal values, annotations: an object literal of literals) | an argument `tool()` cannot classify (a schema object such as `z.object(..)`): from 1.28.0 a startup throw (`entry_registration_error`), before 1.28.0 annotations; on a v2 server (no `tool()`): a `TypeError` at the call |
| EMT-R3 | `srv.experimental.tasks.registerToolTask(<name>, <config>, <handler>)` on a v1 server | as EMT-R1 with `task: true` | as EMT-R1 |
| EMT-C1 | a conditional registration (proof rules) | `conditional: true` | - |
| EMT-C2 | a registration in a function given the server as an argument | the function runs at each call site: each call registers its tools | - |
| EMT-H1 | `<cb>` | a repository function: `handler: function`, `exposes_tool`; a function expression: `handler: inline` | not a function: `handler: unproven` |
| EMT-P1 | two registrations of one name on one server | both run: `Tool <name> is already registered` (`entry_registration_error`, no tool of the server) | not proven to both run: both kept, conditional, handlers unproven, `mcp_tool_duplicate`; a `registerToolTask` involved: the same |
| EMT-P2 | a registration after `connect` | an earlier registration before `connect` or a truthy `capabilities.tools` option (sdk 1.32.2, server 2.x; before 1.32.2 the option sets no handler) set the handlers: the tool is served, `runtime_changed: true`; otherwise the capability registration throws (`entry_registration_error`; a conditional one ends the runs that reach it, so the server's tools are conditional), at every admitted release; `server.server.registerCapabilities(..)` never sets the handlers and throws after `connect` | a release, option or order not proven: the check undecided (EA-3: the server's tools inferred, existence included) |
| EMT-P3 | `registerPrompt`, `prompt`, `registerResource`, `resource` | a repeated prompt name or resource URI, or a first prompt or resource registration after `connect` without the capability: `entry_registration_error` | a name that is no literal: the check undecided (EA-3) |
| EMT-U1 | `.update(..)`, `.remove()`, `.enable()`, `.disable()` on the handle a registration returned | `runtime_changed: true`; `update` with `callback`, `handler` or `name`, or a non-literal argument: `handler: unproven` | the handle used any other way: `runtime_changed_unknown`, `handler: unproven` |
| EMT-U2 | `srv.server.setRequestHandler(<tools/call or tools/list>, h)` (a schema export named `CallTool...`/`ListTools...`, or the method string), or the same on a low-level `Server` | `mcp_tools_unread` (info); the server's tools: `handler: unproven`, `runtime_changed_unknown`; on a v1 server without the tools capability (no truthy option, no earlier `registerCapabilities` with tools, no earlier tool) it throws `Server does not support tools`; with the capability and no earlier tool, the first later tool registration throws (its handler already exists) | an unread schema: the same; a v2 server, a conditional step or an unread option: the check undecided (EA-3) |
| EMT-U3 | an occurrence of a server that no row reads (closed world), a member of `srv.server` other than EMT-U2's | the server is opaque: no tool of it is claimed | always |
| EMT-U4 | v2 `createMcpHandler(factory)`, `legacyStatelessFallback(factory)`, `serveStdio` with a factory that is no function, and the other exports the API audit refuses | nothing: `createMcpHandler` and `legacyStatelessFallback` return an HTTP handler that builds and connects one server per request it is called with; the program hands the handler to an HTTP server outside the repository, and no row states that such a handler is called (EA-5 states only that the call it is handed to returns and changes nothing), so no tool of their servers is claimed | always |
| EMT-D | anything else: other MCP frameworks (`fastmcp`, `mcp-framework`, `@mastra/mcp`, `xmcp`, `mcp-use`), tools from loops the evaluator does not unroll (a loop over a settled known array of definitions is unrolled, proof rules), registries | nothing | always |

### Family attributes

`program_file` (every record: the entry file of the program or server
process that serves it; one command or tool object reached by two
programs is a record per program), `started_by` (a tool a command's
handler serves, EMT-K4: the identity of that command's record; the
same tool started by two commands is a record per command, EF-3), and the
unknown markers the shared
builder reads (unknown is absent, EF-1): `runnable_unknown`,
`aliases_unknown`, `hidden_unknown`, `deprecated_unknown`,
`runtime_changed_unknown`; `title_unknown` on a tool whose config is not
read. `default_command`, `default_commands` and `shadowed` are not
claimed by this family.

### Tests

`TestEntryTables` keeps `TypeScriptTable` 1:1 with the section above.
`TestEntryRound0TS` (`internal/index/entryts`, run in four parts, the
test packages `entryts/shard1` to `shard4`) checks the round-0 probes
(`testdata/fixtures/entry-ts-round0`, truth confirmed by the oracle
`scripts/oracle/entry_ts`) in the fact tier, the inferred tier and the
table as shipped; `TestEntryOracleLinesTS` (`internal/index/entrytslines`,
run in four parts, the test packages `entrytslines/shard1` to `shard4`,
so that none runs near go test's time limit) re-pins every probe to each
behaviour line's representative release the oracle ran
(`testdata/fixtures/entry-ts-round0.oracle.jsonl`, 1480 observations) and
checks the claims there; a claim of a program whose every run throws is
wrong in either tier. `TestEntryGrammarAuditTSPrograms` runs one
generated program per read and refused grammar row and
`TestEntryAPIAuditTSPrograms` one per no-effect and refused member of the
tracked objects (claims unchanged, resp. the object unread);
`TestEntryTB3RowsTSPrograms` and `TestEntryTB4RowsTSPrograms` one per
form of the rows ECM-U4, EMT-K3, EMT-U4, GTS-13, GTS-39, TSG-197, EYA-K3,
EMT-K4, GTS-22, GTS-44, GTS-45 and GTS-46; `TestEntryTF1RowsTSPrograms` one
per process-entry guard form and near miss (GTS-43, GTS-47..GTS-50);
`TestEntryTF2RowsTSPrograms` one per form of the 2026-12-09 fixes the oracle does not
run (the package managers' configuration files, the environment a script
sets for ts-node, TypeScript majors, loops that must not be unrolled) and
`TestEntryReleasesReadTS` the releases a command-started tool lists;
`TestEntryAPIAuditTS` checks the member and export tables against the API
audit; `TestTSVersionSelection` the version rows; `TestEntryInferredTableTS`
the inferred tier table.

## Payload

`internal/lang/typescript/entry.go` (with `entry_flow.go`,
`entry_text.go`, `entry_grammar.go`) keeps `TypeScriptFacts.Entry`
(`facts.TSEntry`, payload version 7) on every TypeScript and JavaScript
file. A file that imports, requires or re-exports an admitted library,
starts with `#!`, or is a tsup configuration file (`tsup.config.ts` and
its other extensions, gate `build`, version 5: GTS-46 reads its object
literal keys; it is no program), is captured in full: per record (the module body,
functions, methods, accessors, field initialisers, static blocks,
namespace bodies) its blocks with spans (a branch on the process entry
marked with its guard, `entry_guard.go`, version 6), bindings with scopes, hoisting
and temporal dead zone, calls with their reduced trees and hashes, stores,
returns, throws, suspensions, the occurrences of names (`Uses`) and the
control-flow graph; per file its classes, object literals with their keys
and module records, and the grammar audit's refusal markers. Every other
file keeps a lite record, read when a program's evaluation loads it or
calls one of its functions: the same (since version 7 with its object
literal keys too, so a definition object a gated file reads from a lite
one is read; before, without them). Version 7 also keeps the iterable of
a `for ... of` loop on its binding (proof rules: loops over known
arrays).
Section "Lite records" says why.

### Lite records

Whether a file without a library import handles a library object (it
calls a function of a gated module that creates one, or is handed one) is
a link-time fact: a per-file cache cannot know it. So every lite record
keeps the occurrences of its names, and the closed world checks them as
it checks a full record's (an occurrence the evaluator did not read there,
an object literal value among them, makes the object it may hold opaque);
a registration in a lite file has its call's hash as its identity, and
its expression trees and call arguments are kept at full depth (version
4; version 3 cut them at depth 4 and kept call arguments one level
deep). Lite records keep their JSX elements, block spans, exit lists
and type-only module records too: payload version 2 had dropped them,
version 3 keeps them, as the developer decided
on 2026-12-08 (store size is accepted for data of the kind other
languages keep or later features may need). A lite record is kept for
every file with a function, call, store, throw, class or module record:
any of them may be reached by a program's evaluation, and a file without
a payload is read as running nothing.

Measured entry payload (JSON of `TSEntry`, every TypeScript and
JavaScript file outside `node_modules` and declaration files; version 1 /
version 2 / version 3): opencollective-api 46.3 / 45.0 / 70.7 MB,
gemini-cli 91.2 / 87.6 / 138.3 MB, shadcn 43.9 / 36.9 / 63.5 MB (the
lite records' occurrences 15.4, 27.4 and 13.7 MB of it, their call hashes
9.0, 19.7 and 5.9 MB; version 3 still cut lite trees). The depth cut was
removed after measuring each corpus alone with a fresh store, with the cut
(version 3) and without it (version 4):

| corpus | fresh store, cut | fresh store, uncut | peak RSS, cut | peak RSS, uncut |
|---|---|---|---|---|
| langflow | 999,817,276 B | 1,002,532,924 B (+0.3%) | 3,861,820 kB | 3,669,596 kB (-5.0%) |
| opencollective-api | 343,744,582 B | 346,411,078 B (+0.8%) | 2,254,428 kB | 2,350,688 kB (+4.3%) |
| shadcn | 388,767,772 B | 393,474,076 B (+1.2%) | 2,142,728 kB | 2,106,316 kB (-1.7%) |

Peak RSS stayed within a few percent (run-to-run noise of the same
order), so lite records keep full-depth trees. The fresh store sizes of
the other corpora are in the corpus notes.

## Tiers and assumptions

**TypeScript has no fact tier in v0.4.0** (developer decision
2026-12-10; ADR 0103 Revision 4). Every `cli_command` and `mcp_tool`
record of this family, and its `exposes_cli_command`, `exposes_tool` and
`has_subcommand` edges, is inferred: it names EA-3 and EA-7 always, plus
every other assumption the rows below name for it (EA-1, EA-2, EA-5,
EA-6). What the pass refuses still refuses (forms proven wrong, the
refusals of row TSS-B, link errors GTS-10, re-export cycles); what this
file calls a fact is shown as inferred with the same content; a fact
record's refinement (row EF-18) is folded into its record, so no record
of this family carries one. Why: review TV3 (2026-12-10) found programs
that load and run where the build, the loader or the launcher changes
which code runs (an import elided because only types use it, a module a
bundle drops, a `.js` file preferred beside a `.ts` file, a dependency a
bundler leaves external, Node's directory and URL rules for specifiers,
the format of compiled output); EA-7 was widened to cover module loading
for that. TypeScript CLI commands and MCP tools are shown as inferred
with their assumptions; a fact tier for TypeScript is not offered. The
fact tier's code stays in place behind a switch
(`entry.SetTypeScriptFactTier`, off as shipped): round 0
(`TestEntryRound0TS`) and the behaviour-line oracle check
(`TestEntryOracleLinesTS`) still run it in a "fact-tier" mode, so the
rows below keep their meaning and checks, and round 0 checks as shipped
that no record of this family is a fact and that every one names EA-3
and EA-7 (`TestEntryInferredOnlyTSPrograms` checks that each states
what the fact-tier mode states). The rest of this section and file
describes the two tiers as the fact-tier mode reads them.

Every record is a fact (no `tier` attribute) or inferred (`tier:
inferred`, row EF-13): it holds only under the assumptions it names in
`assumes`. A command the fact tier claims stays a fact record with
exactly the fact tier's parts, and what the inferred tier states beyond
them (a handler under EA-6, an unconditional registration under EA-5) is its refinement
(row EF-18); a program whose library version is a range inside a line
(EA-2) has no fact record at all, only inferred records. A form whose
violation is visible in the repository's code is never covered by an
assumption: it refuses in both tiers. Round 0
(`testdata/fixtures/entry-ts-round0`, `TestEntryRound0TS`) checks both
tiers and the table as shipped.

### Standing premise

Every record of this family, fact and inferred, rests on the standing
premise EP-1 (developer decision 2026-12-09; ADR 0103 Revision 4;
`entry.Premise`, API row EF-38): "Assumes the committed program is valid
for the runtime that starts it: it parses, its modules resolve and load,
and its build and launch options are valid." It is shown once per answer
(the CLI and MCP tabs, the API's `premise`, the MCP tools' envelope
assumptions), never per record, and no record names it in `assumes`. The
rows below are what Graphvein leaves to it: forms that make the runtime
reject the program before its code runs, which the pass does not check
(review TV2 found each as a wrong fact). A claim on such a program breaks
only the premise; its round-0 probes are tagged (`allowed.breaks` names
EP-1) so that a claim on them is accepted in either tier. The premise adds
no refusal and removes none: where the pass proves a program never loads
it still claims nothing (a link error GTS-10 proves, a re-export cycle, a
configuration ts-node would refuse, closed list 3f's `baseUrl` that
ts-node does not apply, a bin target no build writes). A program that does
run, but otherwise than the pass reads it, is never left to the premise:
Node's module resolution (GTS-52), the module format Node picks (TSS-8),
code a bundle drops (GTS-46) and code a console writer, a thenable, a
setter or a server's info runs (TSS-10, TSS-12, TSS-18, EMT-K1) are read
exactly or claimed under EA-3, or refused.

| id | what Graphvein does not check | examples (review TV2) | round-0 probe |
|---|---|---|---|
| TSP-1 | early errors of ECMA-262 the grammar accepts: a redeclared lexical binding, a legacy octal literal or escape in strict code (ES modules, classes, `"use strict"`), a reserved word of strict mode as a binding, a class field named `constructor` or two constructors, an `export` of a name the module does not declare, `const __dirname` or `let exports` in a CommonJS module (Node's ES module retry then fails) | A3: ee-redecl, ee-fn-let, ee-octal, ee-octal-str, ee-template-octal, ee-reserved, ee-class-ctor-field, ee-dup-ctor, ln-export-undeclared, ee-cjs-dirname, ee-cjs-exports | TS5 ep-redecl, TS5 ep-export-undeclared |
| TSP-2 | TypeScript syntax Node's type stripping refuses in a `.ts`, `.mts` or `.cts` file Node runs (parameter properties, `enum`, a `namespace` with values, `import x = require()`, a value import of a name that is only a type) | A7: nts-paramprop, nts-import-req; B: nts-type-import | TS5 ep-paramprop |
| TSP-3 | a module format Node cannot load: ES module syntax (`import`, `export`, `import.meta`) in a file Node runs as CommonJS (`.cjs`, `.cts`, a `"type": "commonjs"` package) | A6: fmt-cjs-import-meta | TS5 ep-cjs-import-meta |
| TSP-4 | a specifier Node does not resolve or load as written: an extensionless or directory relative import in an ES module, a `.js` specifier for a `.ts` file without a build, a `require` of a path only a `.ts` file has, a `paths` or `baseUrl` mapping (jsconfig.json or tsconfig.json) in a program node runs (where ts-node runs it, closed list 3f refuses instead) | A4: res-esm-extless, res-ts-only, res-esm-js-to-ts, nts-extless, nts-js-ext, js-paths, js-baseurl; B: res-esm-dir, nts-paths | TS5 ep-esm-extless, TS5 ep-require-ts-only |
| TSP-5 | the values of launch options: a listed node option (closed list 3d) with a value node refuses or that stops it (`--max-old-space-size=1`, `--stack-trace-limit` without a value, `--unhandled-rejections=bogus`) | A8: ro-heap-1, ro-stl-bad, ro-unhandled-bad | TS5 ep-option-value |
| TSP-6 | that a build the rows read succeeds: tsc with `noEmitOnError` and a type error, tsup with a target that needs a package it does not have | A10: bd-tsc-noemitonerror, bd-tsup-es5 | TS5 ep-build-fails |
| TSP-7 | that the output a read build writes loads in Node: tsc keeps specifiers as written (`paths`, `baseUrl`, extensionless imports under `"moduleResolution": "bundler"` in an ES module package) | A11: bd-tsc-paths, bd-tsc-paths-plain, bd-tsc-verbatim | TS5 ep-tsc-paths |

### Assumptions

| id | TypeScript detail | inferred claims |
|---|---|---|
| EA-1 | No code built at run time (`eval`, `Function`, grammar rows TSG-196, TSG-197) in the program's files, no new key it stores on a built-in prototype (closed list 3b, row TSS-B1) no prototype it sets on an object proven no prototype (row TSS-B2), no reflective write (setPrototypeOf, a `__proto__` store, a key written through getPrototypeOf or to a parameter's prototype, `assign` or `defineProperty`) on a value the pass cannot identify (row TSS-B3) and no built-in constructor handed to a function of a package outside the repository (row TSS-B4) changes the commands, tools or the library's objects. | every record of a program whose files contain such a call or store |
| EA-2 | The installed library behaves like the release named in `version_read`: the manifest range lies inside one behaviour line (GTS-34) and the line's newest admitted release was read. | every record of such a program or server |
| EA-3 | The program's own startup code runs without error and the startup checks the pass could not decide pass: a step outside the closed list of startup forms (section "Startup shapes", rows TSS-*) runs before the root event (a command) or anywhere in the program (a tool), or a check of ECM-P1, ECM-P2, EYA-P3, EMT-P1..P3 has non-literal inputs or a schema the accepted shapes do not cover. Starting means reaching the root event: startup code that ends the process (an exit, even with status 0) or leaves a top-level await unsettled before it breaks EA-3 as a throw does (review TV2 D3; the text of EA-3 is unchanged, "run without error" read as "run to the root event without ending the process"). Repository code the library runs while it builds or checks the commands counts as the program's own startup code: a yargs builder function (row EYA-C1, run when its command is selected, before the handler) and a schema value an MCP registration receives (rows EMT-P1..P3). The pass reads a builder function's registrations (EYA-C1) and the schema shapes the accepted shapes cover; any other code they run rests on EA-3. | every command of such a program and every tool of such a server, existence included; as shipped (no TypeScript fact tier, developer decision 2026-12-10) every record of the family |
| EA-5 | A call the pass cannot follow (a function of a package outside the repository, a function value, a runtime function the runtime audit does not class as returning) returns normally and registers, renames or replaces nothing; an object handed to one is not changed by it (also a built-in constructor handed to a package's function, row TSS-B4). | unconditional registrations after such a call; objects handed to such a call; every record of a program with a TSS-B4 call |
| EA-6 | Nothing outside the repository (a preload from `NODE_OPTIONS`, `--require`, `--import`, a wrapper) changes the arguments before the program parses them (GTS-28, GTS-29). | every CLI handler and `runnable`; every tool a command's handler starts (EMT-K4) |
| EA-7 | The build step that writes the output a bin names, when the rows do not read it (a repository script, a bundler or writer tool GTS-46 does not read, a tsup configuration it does not read completely), writes it from the source of the target's stem without changing the order or meaning of its code (closed list 3e); the ways of starting a program the rows do not read (a runner or runner option they do not read, babel-node, Bun, Deno) or a second runner run it in the order and format of the ways they read and change neither its order nor its meaning (closed list 3d). Developer decision 2026-12-09; a runner whose effect on the code's meaning the rows do not read names EA-7 on every claim, order-dependent or not (decision of the same day). | every record of a program whose bin is mapped by the stem; every record of a program a way of starting it the rows do not read starts (a runner, option, loader or environment they do not read); every record of a program whose order or format depends on a second runner; as shipped (no TypeScript fact tier, developer decision 2026-12-10) every record of the family |

EA-4 (middleware) is not used: the TypeScript SDKs have no tool
middleware the rows read; a hand-written request handler is EMT-U2.

### Inferred tier confidence

The evidence bands of [entry-go.md](entry-go.md) ("Inferred tier
confidence") apply, per family and assumption set
(`entry.TypeScriptInferred`, keyed as the Go table, design record D3):
30 or more adjudicated claims, all correct: `checked`, the Wilson lower
bound capped at 0.9; 5 to 29: `limited`, capped at 0.6; 0 to 4:
`unchecked`, 0.3; rounded down to 0.05. A set with an adjudicated wrong
claim whose assumption held is withheld. The counts are those of the
adjudication below.

| family | set | adjudicated | wrong | evidence | confidence |
|---|---|---|---|---|---|
| commander | EA-1 | 30 | 0 | checked | 0.85 |
| commander | EA-2 | 46 | 0 | checked | 0.90 |
| commander | EA-3 | 118 | 0 | checked | 0.90 |
| commander | EA-5 | 50 | 0 | checked | 0.90 |
| commander | EA-6 | 73 | 0 | checked | 0.90 |
| commander | EA-7 | 118 | 0 | checked | 0.90 |
| yargs | EA-1 | 36 | 0 | checked | 0.90 |
| yargs | EA-2 | 39 | 0 | checked | 0.90 |
| yargs | EA-3 | 82 | 0 | checked | 0.90 |
| yargs | EA-5 | 73 | 0 | checked | 0.90 |
| yargs | EA-6 | 28 | 0 | limited | 0.60 |
| yargs | EA-7 | 82 | 0 | checked | 0.90 |
| mcp-typescript | EA-1 | 0 | 0 | unchecked | 0.30 |
| mcp-typescript | EA-2 | 33 | 0 | checked | 0.85 |
| mcp-typescript | EA-3 | 75 | 0 | checked | 0.90 |
| mcp-typescript | EA-5 | 7 | 0 | limited | 0.60 |
| mcp-typescript | EA-6 | 7 | 0 | limited | 0.60 |
| mcp-typescript | EA-7 | 75 | 0 | checked | 0.90 |

### Inferred tier adjudication

Rule D3 of the resume design with the evidence bands, counted per family
and assumption set (a claim counts once in each set it names; sets are not
pooled across families: the startup checks EA-3 covers and the
registration patterns EA-5 covers differ by library). A claim is an
inferred-only record or the refinement of a fact record (row EF-18); its
inferred edges (`has_subcommand`, `exposes_cli_command`, `exposes_tool`)
are adjudicated with it and not counted again. The sample is every
inferred record, refinement and inferred edge of the eleven TypeScript
corpora as the table then shipped emits them (every set at 0.3), and of 20
further public repositories indexed at a pinned commit to grow the sets
below 30 (9 of them gave no inferred claim). No set needed a random
sample: every claim was read. Each claim was decided by reading the source
(never building, installing or running it): whether the record is what the
program does (the command exists at that path and is registered on the
runs that serve it, the handler handles it, the tool is served under that
name, the starting command starts it), and separately whether each named
assumption holds there (for EA-2 the release the committed lockfile
selects, or for a manifest without a lockfile the newest release of the
range, compared with the release read). The per-claim record (corpus, pin,
licence, identity, assumptions, verdict, whether the assumptions held,
file:line citations, reason) stays with the T104 task records, outside the
public tree: 275 claims (234 records, 41 refinements) and 114 edges from
19 repositories, all correct with their assumptions held (the 23 tools
of umami, 8 roots of gemini-cli's scripts and 3 roots of
opencollective-api's scripts added on 2026-12-09, the 12 commands of
context7's CLI readjudicated under EA-3, and the 42 tools of kaneo's MCP
server, which the startup shapes moved from the fact tier to EA-3). Two refinements
adjudicated wrong before the process-entry guards (roots under a
`module.parent` guard claimed in a program that loads the module; GTS-43,
GTS-47..GTS-50) left the sample with that fix; the module's own program
now holds the record, adjudicated correct. The adjudication of 2026-12-09 that added EA-7 read,
from source only: every yargs claim naming EA-3 (43: aqualink-app 15,
node-llama-cpp 17, gemini-cli's scripts 7, backlog-mcp-server,
postcss-cli, tavily-mcp and typed-css-modules one each); a seeded sample
of opencollective-api's 100 claims naming EA-1 (Python
`random.Random(43).sample` of the sorted identities, 30; the program's
one store on a built-in prototype is `Error.prototype['info']`, row
TSS-B1); and every claim naming EA-7 (33, fewer than 60: shadcn's 29, one
each of ms-365-mcp-server and typescript-language-server, two of
opencollective-api). Claims adjudicated before were readjudicated for the
claim and assumption set emitted now (a handler no longer claimed takes
the claim out of EA-6's set); all 105 were correct with their
assumptions held. The adjudication of the same day that moved
unidentified reflective writes to EA-1 (rows TSS-B3, TSS-B4) and every
claim of a program a way the rows do not read starts to EA-7 read every
claim it recovered or changed: the 36 claims of gemini-cli's
`packages/cli/index.ts` (35, under EA-1, EA-3, EA-5 and EA-7: the bin
`dist/index.js` written by the package's `tsc --build` script) and
`scripts/sandbox_command.js` (one, under EA-1, EA-3 and EA-5), 35 of
them readjudicated and one new; and the 29 claims of
opencollective-api's sample that now also name EA-7 (its `script`
package script runs any file it is given with babel-node and the
repository's `.babelrc`). All were correct with their assumptions held.
No claim of mcp-typescript names EA-1: that set is `unchecked` with no
evidence. With the decision of 2026-12-10 (no TypeScript fact tier, EA-7
widened to module loading) every adjudicated claim names EA-3 and EA-7:
the 238 claims and edges of the record that did not name both had them
added, and each was correct with them held (the verdicts read each
program as its source reads: its startup code reaches the root event and
no build, loader or launcher of the corpora changes which code runs or
in what order); no claim was added or removed. EA-3 and EA-7 now count
every adjudicated claim of a family: commander 118, yargs 82,
mcp-typescript 75, each `checked` at 0.90 (mcp-typescript EA-7 was
`limited` at 0.60 with 7 claims, commander EA-3 69, EA-7 55, yargs EA-3
79, EA-7 35, mcp-typescript EA-3 49, all `checked` before). The other
sets keep their counts and bands: every set of commander and yargs is
`checked` (0.85 to 0.90) but yargs EA-6 (`limited`, 0.60); of
mcp-typescript EA-2 is `checked` (0.85), EA-5 and EA-6 `limited` (0.60)
and EA-1 `unchecked` (0.30). A record takes the lowest of its sets.

| family | set | adjudicated | correct | wrong, assumption held | Wilson lower bound | evidence | confidence | corpora |
|---|---|---|---|---|---|---|---|---|
| commander | EA-1 | 30 | 30 | 0 | 0.8865 | checked | 0.85 | opencollective/opencollective-api |
| commander | EA-2 | 46 | 46 | 0 | 0.9229 | checked | 0.90 | Softeria/ms-365-mcp-server, mermaid-js/mermaid-cli, neon-solutions/add-mcp, shadcn-ui/ui, typescript-language-server/typescript-language-server, upstash/context7 |
| commander | EA-3 | 118 | 118 | 0 | 0.9685 | checked | 0.90 | Softeria/ms-365-mcp-server, hoppscotch/hoppscotch, mermaid-js/mermaid-cli, neon-solutions/add-mcp, opencollective/opencollective-api, shadcn-ui/ui, typescript-language-server/typescript-language-server, upstash/context7 |
| commander | EA-5 | 50 | 50 | 0 | 0.9287 | checked | 0.90 | Softeria/ms-365-mcp-server, neon-solutions/add-mcp, opencollective/opencollective-api, shadcn-ui/ui, typescript-language-server/typescript-language-server, upstash/context7 |
| commander | EA-6 | 73 | 73 | 0 | 0.9500 | checked | 0.90 | hoppscotch/hoppscotch, mermaid-js/mermaid-cli, neon-solutions/add-mcp, opencollective/opencollective-api, shadcn-ui/ui, upstash/context7 |
| commander | EA-7 | 118 | 118 | 0 | 0.9685 | checked | 0.90 | Softeria/ms-365-mcp-server, hoppscotch/hoppscotch, mermaid-js/mermaid-cli, neon-solutions/add-mcp, opencollective/opencollective-api, shadcn-ui/ui, typescript-language-server/typescript-language-server, upstash/context7 |
| yargs | EA-1 | 36 | 36 | 0 | 0.9036 | checked | 0.90 | google-gemini/gemini-cli |
| yargs | EA-2 | 39 | 39 | 0 | 0.9103 | checked | 0.90 | Quramy/typed-css-modules, aqualinkorg/aqualink-app, nulab/backlog-mcp-server, postcss/postcss-cli, supercorp-ai/supergateway, tavily-ai/tavily-mcp, withcatai/node-llama-cpp |
| yargs | EA-3 | 82 | 82 | 0 | 0.9552 | checked | 0.90 | Quramy/typed-css-modules, aqualinkorg/aqualink-app, google-gemini/gemini-cli, nulab/backlog-mcp-server, postcss/postcss-cli, supercorp-ai/supergateway, tavily-ai/tavily-mcp, withcatai/node-llama-cpp |
| yargs | EA-5 | 73 | 73 | 0 | 0.9500 | checked | 0.90 | Quramy/typed-css-modules, aqualinkorg/aqualink-app, google-gemini/gemini-cli, tavily-ai/tavily-mcp, withcatai/node-llama-cpp |
| yargs | EA-6 | 28 | 28 | 0 | 0.8794 | limited | 0.60 | Quramy/typed-css-modules, aqualinkorg/aqualink-app, google-gemini/gemini-cli, postcss/postcss-cli, supercorp-ai/supergateway, tavily-ai/tavily-mcp |
| yargs | EA-7 | 82 | 82 | 0 | 0.9552 | checked | 0.90 | Quramy/typed-css-modules, aqualinkorg/aqualink-app, google-gemini/gemini-cli, nulab/backlog-mcp-server, postcss/postcss-cli, supercorp-ai/supergateway, tavily-ai/tavily-mcp, withcatai/node-llama-cpp |
| mcp-typescript | EA-1 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| mcp-typescript | EA-2 | 33 | 33 | 0 | 0.8957 | checked | 0.85 | shadcn-ui/ui, sonoisa/tlaplus-mcp, umami-software/umami |
| mcp-typescript | EA-3 | 75 | 75 | 0 | 0.9513 | checked | 0.90 | shadcn-ui/ui, sonoisa/tlaplus-mcp, umami-software/umami, usekaneo/kaneo |
| mcp-typescript | EA-5 | 7 | 7 | 0 | 0.6457 | limited | 0.60 | shadcn-ui/ui |
| mcp-typescript | EA-6 | 7 | 7 | 0 | 0.6457 | limited | 0.60 | shadcn-ui/ui |
| mcp-typescript | EA-7 | 75 | 75 | 0 | 0.9513 | checked | 0.90 | shadcn-ui/ui, sonoisa/tlaplus-mcp, umami-software/umami, usekaneo/kaneo |

### Inferred tier families

commander (with `@commander-js/extra-typings`), yargs and
mcp-typescript (SDK v1 and v2) are counted separately: the startup checks
EA-3 covers and the registration patterns EA-5 covers differ by library.
EA-4 (middleware) is no set of any TypeScript family.

| family | sets its inferred records can name | withheld | adjudicated claims |
|---|---|---|---|
| commander | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 118 |
| yargs | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 82 |
| mcp-typescript | EA-1, EA-2, EA-3, EA-5, EA-6, EA-7 | - | 75 |

## Accepted shapes

Where reproducing a library check exactly is not feasible, the pass reads
a closed list of forms; every other form leaves the check undecided (the
program's commands or the server's tools are not claimed in the fact tier,
and rest on EA-3 in the inferred tier, existence included):

- registerTool `inputSchema` and `outputSchema`: absent or `undefined`; a
  value that is no literal (a call or member chain such as `z.object(..)`,
  an imported schema); an object literal whose values are none of them
  literals (a raw shape of `z.string()` and the like). A literal value, a
  spread or an accessor is outside the list.
- tool() middle arguments: a leading string; an object literal of
  literals (annotations); an object literal without literal values (a raw
  shape), optionally followed by an object literal (annotations). Anything
  else is a schema object `tool()` cannot classify (EMT-R2).
- commander and yargs option objects, CommandModules and tool configs:
  object literals whose keys are plain names, without spread (except of
  another such literal), `__proto__`, computed keys or accessors, and not
  handed to any other code before the row reads them.
- commander option flags: literal strings, split as commander splits them
  (`/[ |,]+/`, tokens starting with `-`; `--no-x` is `x`).

### Startup shapes

A command or tool, its existence and every attribute, is a fact only
when every statement and expression that can run before it on every
path from the program's start (module bodies in load order, the
repository functions it calls, the library calls up to the
registration; for a tool also everything after `connect` in the same
job and every continuation and callback the program schedules) is a
form of the closed list below. Any other step leaves the command or tool
unproven in the fact tier; the inferred tier claims it under EA-3 ("The
committed program starts: its own startup code and the library's checks
at startup run without error"), with whatever other assumptions apply.
The capture marks each statement whose own syntax no syntactic row
lists (`TSEntryFunc.Shapes`, payload version 8; `typescript.StartupShapes`,
1:1 with this table, `TestStartupShapesTS`); the evaluator checks the
rows marked "pass" on values (`pass_typescript_shape.go`) and tags
`TSS-U` where a record moves to EA-3.

| row | form | pass | why it cannot throw, end the program or change a claim |
|---|---|---|---|
| TSS-1 | `import` declarations and `import x = require()` of a resolved repository module or a read library (a declaration binding only types loads nothing); a `require(<literal>)` of the same; a module is resolved as the runtime that runs the program resolves it (GTS-52: Node's conditions, self-reference and file lookup), else as the shared resolver reads it under the standing premise | yes | the module's own body is checked by these rows; the link of each named import is decided exactly: a name the module exports by a declaration of its own or a named re-export, or a default import; a named import of a CommonJS module, a name only an `export *` provides, a data module, a built-in or another package is no startup form |
| TSS-2 | `export` declarations (of a listed declaration, `export { .. }`, `export .. from`, `export default <listed expression>`, `export = <listed expression>`) | | bindings only; the exported value is checked by its own row |
| TSS-3 | function and generator declarations | | hoisted bindings; the body runs only when called (then checked) |
| TSS-4 | class declarations and expressions without decorators, heritage, computed member names, static blocks or static fields with initialisers other than literals | | a class definition runs nothing else |
| TSS-5 | `const`, `let`, `var` declarations binding a name or a plain object pattern (`{ a, b: c }`) to a listed expression or nothing | yes | a pattern destructures only a library, a module namespace or an object literal the pass knows |
| TSS-6 | literals: strings, numbers, booleans, `null`, `undefined`, template literals whose substitutions are literals | | no operation |
| TSS-7 | array and object literals of listed expressions (no spread, no computed key, no `__proto__` key; methods and accessors are definitions) | | no operation beyond allocation; where the literal reaches code that converts, serialises or resolves it (a console writer, an async function's return, an MCP server's info), only plain data is listed: TSS-10, TSS-12 |
| TSS-8 | identifiers bound to listed values; the free names `undefined`, `console` (for TSS-10 only), `process` (for TSS-9 only) and, in a module Node runs as CommonJS, `require`, `module`, `exports` (the format as Node decides it in a program it runs as written: `.mjs`/`.mts` and `.cjs`/`.cts` by extension, ES module syntax, else the nearest package.json's `"type"`, else Node 24's syntax detection, `import.meta` or a top-level await; review TV2 A6) | yes | a read of a binding in its temporal dead zone or of any other free name is no startup form |
| TSS-9 | member reads `a.b` and `a["lit"]` of a library object the API audit lists, a module namespace, an object literal key the literal has (no accessor), `process.argv`, `module.exports`, `exports.<name>`, the console writers of TSS-10 | yes | a read of a key a literal lacks, of a global's member, of an array, a primitive or an unknown value, and a computed member are no startup form |
| TSS-10 | calls and `new` of the read library rows (API audit), repository functions the evaluator runs (their bodies checked by these rows), `require(<literal>)`, and the console writers `console.log`, `info`, `warn`, `error`, `debug` (runtime audit: they return) with plain data arguments only: primitives and object and array literals of them without methods, accessors, spreads or computed keys, and, after a first string argument that may hold a format specifier, primitives only (a format specifier calls `String`, `Number` or `JSON.stringify` on its value, `util.inspect` a custom inspect method: review TV2 A1); an MCP server's constructor (`new McpServer`, `new Server`) with a server info, `capabilities` and `instructions` of plain data (they are serialised when a client connects: a `toJSON` or getter there runs; review TV2 A12) | yes | a call the pass does not follow, any other runtime function, a method of a primitive, `fn.call`/`apply`, `new` of a repository function, `import()` and a tagged template are no startup form |
| TSS-11 | function and arrow expressions (a definition; parameters only plain names or a rest name) | | the body runs only when called |
| TSS-12 | `await` of a listed expression, outside an optional chain; the value an async function returns is resolved as its promise's value, so a value that may be a thenable (an object literal with a `then` key, an accessor, a spread or computed key, a module namespace that may export `then`, a function) makes the call no startup form, awaited or not (review TV2 A2) | yes | the operand is checked by its row; an await under `?.` is not read |
| TSS-13 | `if` whose condition is a process-entry guard of the closed list (section "Process-entry guards") or literals and names under `!`, `===`, `!==`, `&&`, `\|\|`, `??`, decided by the pass | yes | a branch, a lazy operand or a loop the pass does not decide makes what runs in and after it no startup form |
| TSS-14 | `!`, `===`, `!==`, `&&`, `\|\|`, `??` and `a ? b : c` over listed expressions | yes | no coercion that calls code; a lazy operand the pass does not decide is TSS-13's |
| TSS-15 | expression statements whose expression is a listed call, `new` or `await` of one (or a directive), blocks, empty statements, `return <listed expression>` | | an expression statement without a call is not evaluated on values: no startup form |
| TSS-16 | type-only declarations (`type`, `interface`, `declare`) | | erased |
| TSS-17 | `import.meta` | | a read of the module's own record |
| TSS-18 | in a CommonJS module, `module.exports = <listed>`, `exports.<name> = <listed>`, `module.exports.<name> = <listed>`; a store on `module.exports` after it was replaced by an object literal with an accessor for the key (or whose keys are not all known) runs that setter: no startup form (review TV2 A5) | yes | the module's exports object; no other store is a startup form, and none in an ES module |
| TSS-19 | the program's root event (commander `parse`/`parseAsync`, yargs `parse`/`parseAsync`/`parseSync`/`.argv`, MCP `connect`) | yes | the dispatch itself; callbacks it calls are handlers |

Everything else is no startup form: loops, `switch`, `try`, `throw`,
labels, `with`, `enum`, namespaces, `using`, any other operator, an
assignment other than TSS-18, `delete`, `typeof`, `void`, spread,
sequence, `yield`, JSX, decorators, a step the pass proves to throw or
exit, and any call it does not follow.

Closed lists that refuse (both tiers; rows TSS-B1 to TSS-B4 of 3b move
every claim of the program to the inferred tier under EA-1 instead, and
3d and 3e read what only an unread build step or way of starting the
program leaves open under EA-7):

- **3a, the arguments.** process.argv is read only in listed forms:
  handed directly to a library call (the parse, `hideBin`),
  `process.argv.slice(<literal>)`, `process.argv[<literal>]` or
  `.length` read (also handed to a call: a string or a number, through
  which no code reaches the vector), `require.main === module`. Any other reference to
  process.argv, `process` as a value or under a computed key,
  `globalThis.process`, a load of the `module` module or a load of the
  `process` module other than `import process from "node:process"` (its
  local name reads as the global `process`),
  `getBuiltinModule`, `module.require`, `Module._load` or
  `process.mainModule` in a module of the program leaves dispatch and
  every handler unproven in both tiers (EA-6 covers only writes outside
  the repository).
- **3b, built-ins.** A reference in a module of the program to a
  built-in prototype, constructor or well-known symbol is read by the
  rows below (`tsBuiltinRows`, `TestBuiltinRowsTS`); every other
  reference is read-only: `Builtin.prototype.m` read as a value,
  `Builtin.prototype.m.call(..)`, the arguments of
  `Object.prototype.hasOwnProperty.call(..)` and its kin, a built-in
  constructor as the second argument of `util.inherits` (an import
  declaration of `util` binding it; it reads that prototype and sets the
  prototype of the first argument's), an operand of `===` or `!==` (a
  strict equality calls no code: `proto === Object.prototype`), and the
  prototypes of repository classes and functions and of imported
  packages other than those TSS-B names.

| row | form | verdict |
|---|---|---|
| TSS-B | a reference the pass cannot prove read-only: a member chain through `prototype` of a built-in, of a value no repository name holds, or of a name bound to an export of a read library or of the Node modules `events`, `stream`, `net`, `tty`, `fs`, `readline` (commander's `Command` is an `EventEmitter`; the SDKs' stdio transports read the process's streams), `__proto__` other than a store of TSS-B2 or TSS-B3, `constructor.prototype`, a reflective write (`Object`/`Reflect` `setPrototypeOf`, a `__proto__` store, a key written through `getPrototypeOf` or `__proto__`, `defineProperty`, `defineProperties` or `assign`) on a value proven a refused target: a built-in, the global object, a name bound to an export of such a module or no declaration of the file binds (a global) or a member of one, such a member chain, what `getPrototypeOf` returns for a literal, a refused target, an object `new` of a built-in, of such an export or of a global makes, or a `getPrototypeOf` result (a prototype's prototype), or a `const` bound once in that function to one of these; a `getPrototypeOf` result kept or handed on (as TSS-B3 reads it) that is proven one of these; a write of TSS-B3 in a program that hands such an export (no module namespace) to a function a name of the file binds (`patch(Command)`: the export may be the value written); a store on a built-in, a built-in other than `Number`, `String` or `Boolean` bound to a name or handed to a call other than TSS-B4's; any store to `Object.prototype`, `Array.prototype` (`Symbol.iterator` included), `Function.prototype` or `Iterator.prototype` | the program claims nothing, in either tier |
| TSS-B1 | `B.prototype.k = v` or `B.prototype["k"] = v` (plain `=`), where `B` is the unshadowed global `String`, `Number`, `Boolean`, `Symbol`, `BigInt`, `Promise`, `RegExp`, `Date`, `Map`, `Set`, `WeakMap`, `WeakSet`, `ArrayBuffer`, `Error`, `TypeError`, `RangeError`, `SyntaxError` or `ReferenceError` and `k` is a key its prototype chain lacks (Node 24's keys of that prototype and of `Object.prototype`; for the errors also the instance keys `stack`, `cause`, `errors`, `code`, `errno`, `syscall`, `path`, `address`, `port`, `exitCode`, `nestedError` the engine, Node and commander set or read); `v` is checked as any other expression | every claim of the program is inferred under EA-1 ("The program does not change its commands, tools or the library's objects through reflection or code built at run time": a key the chain lacks is read only by code that asks for it); the stores are cited in the pass's trace and in the adjudication records |
| TSS-B2 | `Object.setPrototypeOf(v, p)` or `Reflect.setPrototypeOf(v, p)` where `v` is proven no prototype object: `this` in a class constructor (the instance being made), an object made there (an object literal, `new` of `Error` and the native errors, `Map`, `Set`, `WeakMap`, `WeakSet`, `Date`, `Object.create(null)` or of an object literal), `JSON.parse(..)`, or a `const` the file binds once, in that function, to one of these; `p` is checked as any other expression. A store `v.__proto__ = p` on such a `v` is read the same way. A `v` proven a refused target is TSS-B's; any other `v` is TSS-B3's | every claim of the program is inferred under EA-1 (the object whose prototype is set is the program's own); the calls are cited in the pass's trace |
| TSS-B3 | a reflective write on a value the pass cannot identify, neither proven no prototype (TSS-B2) nor proven a refused target (TSS-B): `Object.setPrototypeOf(v, p)`, `Reflect.setPrototypeOf(v, p)`, `v.__proto__ = p`, `v.__proto__.k = x`, `Object.getPrototypeOf(v).k = x`, `P.prototype.k = x` or `P.prototype = x` for a parameter `P` (not a built-in or such an export), or `Object.assign(v, ..)`, `Object.defineProperty(v, ..)`, `defineProperties`, `Reflect.set`, `Reflect.deleteProperty` on such a `v` that is no name, `this` or object made there (a field, a call's result, a spread); a `getPrototypeOf` result of such a `v` the program keeps or hands on (anywhere but an operand of `===` or `!==`, the classified argument of these calls, the object of a store's target, or a `const` whose every use in the file is a comparison); a reflective function of `Object` or `Reflect` read as a value (bound, handed on, `.call`, `.apply`); `p`, `x` and the parts of `v` are checked as any other expression (a `__proto__` read in them refuses) | every claim of the program is inferred under EA-1 (the program does not change its commands, tools or the library's objects through reflection: the value it writes is not one of them); the sites are cited in the pass's trace |
| TSS-B4 | a built-in constructor (`Array`, `Set`, `Map`, `Object`, `Function`, ...) handed to a call or `new` of a function a name binds that an import declaration or `require(<literal>)` binding takes from a package outside the repository (neither a read library nor a Node built-in module, and no other binding of the file shadows it): a call the pass does not follow (`new FixedDeque(Array, n)`, `new MultiMap(Set)`) | every claim of the program is inferred under EA-5 (the call does not change the built-in it is handed) and EA-1 (no reflection there changes the commands, tools or the library's objects); the calls are cited in the pass's trace |

- **3c, package managers.** Besides the settings toolchain rows GTS-24
  and GTS-27 read, a `.pnpmfile.cjs`/`.pnpmfile.mjs` hook, a Yarn 1
  `.yarnrc` and Bun's top-level `patchedDependencies` naming the library
  make its version unknown.
- **3d, runners.** Every way the repository starts the entry (package
  scripts with their `export`ed environment, the bin's `#!` line, run
  steps of GitHub Actions workflows, Dockerfiles, Procfiles) must use one
  runner with only listed options (node: `--enable-source-maps`,
  `--no-warnings`, `--no-deprecation`, `--trace-warnings`,
  `--trace-uncaught`, `--trace-deprecation`, `--inspect`,
  `--inspect-brk`, `--max-old-space-size`, `--stack-trace-limit`,
  `--unhandled-rejections`, each by its exact name: any other option,
  `--trace-nonexistent-option` or `--inspect-port` among them, is one the
  rows do not read, under EA-7 below, never EA-3 (review TV2 D2); a
  listed option's value is not checked, the standing premise's row
  TSP-5; ts-node: the options GTS-44 reads) and no
  environment that changes compilation, loading or NODE_OPTIONS;
  otherwise the program claims nothing in the fact tier (with several
  runners the rows read, only a program whose order depends on the module
  format, GTS-51, or whose TypeScript files import a library or module by
  a default or namespace import or `import x = require()`). The inferred
  tier reads it under EA-7 ("The program runs as its
  source reads: its build steps, module loading and launchers do not
  change which code runs or in what order") in
  the order and format of the ways the rows read (node, tsx and ts-node
  with read options; babel-node, Bun, Deno and any other interpreter are
  not read): ts-node's
  CommonJS reading (GTS-22, GTS-44) when every read way is ts-node in
  that mode, else the standing reading (GTS-45), the build's format when
  the bin runs mapped output (GTS-51); read ways that disagree (ts-node
  in CommonJS mode beside tsx or node, or beside a CommonJS build), a
  build of unproven format or a configuration ts-node would refuse keep
  the program unclaimed in both tiers. A way the rows do not read (a
  runner they do not read, an option, loader or environment outside the
  listed ones, and a package script that runs whatever file it is given,
  a shell parameter such as `$1`, with one: `"script": "babel-node
  --extensions .js,.ts $1"` may start every program of its package) puts
  every claim of the program on EA-7, also where its
  order and format do not matter: a fact needs ways the rows read
  completely (plain node with listed options, ts-node or tsx in their read
  modes). A preload of a repository file
  (`-r`, `--require`, `--import`, NODE_OPTIONS, an `.npmrc`
  `node-options` line) also makes dispatch unproven and every claim of
  the program rest on EA-3; EA-7 does not cover it.
- **3e, compiled output.** A bin naming output tsc writes is mapped only
  through a tsconfig.json with `outDir`, without `noEmit`,
  `emitDeclarationOnly` or `outFile`, and whose root is known: an explicit
  `rootDir`; under `composite` the configuration's directory (its default
  in every TypeScript release since 3.0); otherwise only where the
  program's common source directory is the configuration's directory
  (5.x's default and 6.0's agree there): the
  one tsc finds from the package directory when the package has no build
  script, or the one every writing `tsc` command of its scripts names
  (`-p`, `--project`, `-b`, `--build`; a `--noEmit` check writes nothing)
  when GTS-46 does not read its build completely; no other target is
  mapped in the fact tier (the stem of a missing target names no source).
  Under EA-7 the inferred tier maps a target no read build or
  configuration writes to the one TypeScript source of its stem at the
  package root or under `src/` (`dist/cli.js`: `cli.ts` or `src/cli.ts`,
  also `.mts`, `.cts`, `.tsx`), only when the package's own scripts run a
  build step the rows do not read (a repository script, a writer or
  bundler GTS-46 does not read, a tsup configuration it does not read
  completely); the program is read as its source reads and every claim of
  it rests on EA-7. A package without such a step (nothing writes the
  target: every run fails) and a read build that does not write the
  target keep it unmapped. A tsup `banner`
  whose `js` is only a `#!` line and comments changes nothing the output
  runs; nor does an `onSuccess` that only copies files that are no module
  (`copyFileSync` with literal paths); a function configuration whose body
  is one return of a configuration literal is read as that literal.
- **3f, ts-node's configuration.** A program ts-node compiles is read
  only with one configuration whose `extends` chain is of strings, and
  whose `paths` or `baseUrl`, if set, resolve no bare specifier of the
  program to a repository file (ts-node resolves as Node does), unless
  every run preloads `tsconfig-paths/register` (which applies them as
  tsc does); otherwise it claims nothing.

### Process-entry guards

The condition of an `if`, a conditional expression or the left operand of
`&&` or `||` is matched against this closed list (toolchain rows GTS-43,
GTS-47, GTS-48); each form is true exactly when the module is the
process's entry file. "Own" is the program whose entry file is the
module as written; "loading" any other program that evaluates it.
"CommonJS" is the module format the rows read (GTS-2; every module of a
program ts-node runs as CommonJS, GTS-44); in a module read as an ES
module `require`, `module` and `__filename` are not defined under Node
(the read throws) and defined under a runner that compiles the program to
CommonJS (babel-node, ts-node, tsx in a CommonJS package), so a branch is
decided only where both agree.

| form (either operand order; `!==`, `!=`, `!` and an else branch negate) | own program | loading program |
|---|---|---|
| `require.main === module` | CommonJS: true; ES module: the true branch may run, the false one never | false (CommonJS: the false branch runs; ES module: the true branch never runs, the false one undecided) |
| `!module.parent` (`module.parent` negates) | CommonJS: true; ES module: the true branch may run, the false one never | loaded first by `require()`: false (an ES module: the true branch never runs, the false one undecided); loaded first by `import` or `import()`: undecided |
| `import.meta.main` | undecided (Node 24.2.0 and later only) | false (ES module: the false branch runs; else undecided) |
| `import.meta.url` with `pathToFileURL(A).href` or `` `file://${A}` ``; `import.meta.filename` or `fileURLToPath(import.meta.url)` with `A`; `__filename` with `A`, where `A` is `process.argv[1]`, `path.resolve(A)` or `realpathSync(A)` | undecided (a symlinked bin's argv[1] is the link) | false (the false branch runs when the format defines the name read, else undecided) |

A form that is one operand of a `&&` condition decides its branch only
where it is false (the other operands may fail where it is true); the
other branch of such a condition, a form in a `||` condition, a form
whose free name the file binds (`const require = createRequire(..)`), any
other condition reading the process entry (`require.main`,
`module.parent`, `process.mainModule`, `import.meta.main`,
`process.argv[1]`, the module's location together with `process.argv`,
or a name the file binds to such a value or to a function returning one)
are undecided (GTS-49). Every form is undecided in a program whose entry
is compiled output mapped to its source (GTS-16, GTS-46) and in a module
loaded through mapped output: a bundle inlines the modules it imports
(in an ES module bundle `import.meta.url` of an inlined module is the
bundle's own URL, so its location guard holds there), and what a bundler
makes of the other forms is not read. An undecided branch is conditional in the own
program and refused in a loading program.

## Audits

### Grammar audit

The capture follows the grammar audit (a T104 task record, 194 kinds:
117 read, 2 refused, 75 inert). The pass reads the refusal
markers of every file of a program: TSG-193 (`with`), TSG-237 (a syntax
error), `unlisted` and `capture_failed` make the objects created in that
file, exported by it or imported by it unread; TSG-196 and TSG-197
(`eval`, `Function`, `(0, eval)`, an `eval` call on `globalThis`,
`global`, `window` or `self`) put every record of the program under
EA-1, as does an evaluated call of `eval` through a value the evaluator
proves to be the global object or of a `vm` module function; a method
named `eval` of any other value (a Redis client's) is an ordinary call
(EA-5 when the pass cannot follow it); TSG-43
(decorators) runs code at class definition the pass does not follow (EA-5
for the registrations); TSG-223 and TSG-224
(`__proto__` and computed keys) make that object literal unread.

TSG-237's "syntax error" is tree-sitter's: the grammar accepts programs
Node rejects before they run, the early errors of ECMA-262 (a redeclared
lexical binding, a legacy octal in strict code, an `export` of an
undeclared name, ...) and syntax Node's type stripping refuses. These are
not read: they are the standing premise EP-1's (rows TSP-1 and TSP-2,
section "Standing premise"). Which format a file has is not the grammar's
either: Node decides it by extension, the package's `"type"` and its
syntax detection (row TSS-8); a format Node cannot load is TSP-3's (review
TV2 D1).

### API audit

The API audit (a T104 task record, 2243 symbols) is
the table the pass reads: `pass_typescript_api.go` holds the class,
releases and whether it returns its receiver of every member of the
objects the pass tracks (commander `Command`, yargs `YargsInstance`, the
SDKs' `McpServer` and `RegisteredTool`) and of every export of the entry
modules; `TestEntryAPIAuditTS` checks it against the audit. A member
classed `read` runs the rows above; `no-effect` returns the receiver when
its signature says so, else a value that is no library object; `refuse`,
and any member the audit does not list, makes the object opaque (a member
no admitted release has is a `TypeError`: a startup throw at an exact
pin). A member missing in a release the version admits makes the object
opaque. After a program's root event, a commander or yargs member that no
row reads changes nothing the claims state (the dispatch has run) and is
ignored. The read rows by claim row:

| library | read members | rows |
|---|---|---|
| commander and extra-typings | `Command` constructor, `createCommand`, `program` | ECM-K1 |
| | `parse`, `parseAsync`, `ParseOptions.from` | ECM-K2 |
| | `command` | ECM-R1, ECM-R2 |
| | `addCommand` | ECM-R3 |
| | `alias`, `aliases`, `name`, `nameFromFilename`, `CommandOptions.hidden`, `.noHelp`, `.isDefault` | ECM-R4 |
| | `helpCommand`, `addHelpCommand` | ECM-R5 |
| | `executableDir` | ECM-U1 |
| | `configureHelp`, `configureOutput` | ECM-U4 |
| | `action` | ECM-H1, ECM-H2 |
| | `hook` | ECM-U3, ECM-P2 |
| | `option`, `requiredOption`, `addOption`, `version`, `argument`, `arguments`, `addArgument`, `addHelpText`, `passThroughOptions` | ECM-P2 |
| yargs | default export, `hideBin`, `argv`, `parse`, `parseAsync`, `parseSync`, `scriptName` | EYA-K1 |
| | the CommonJS entry's export as the singleton (its members are the `YargsInstance` members above, bound to the current instance) | EYA-K3 |
| | `command`, `commands`, CommandModule `command`, `aliases`, `describe`, `description`, `desc`, `deprecated` | EYA-R1, EYA-R3, EYA-P3 |
| | `usage` | EYA-R4 |
| | `completion` | EYA-R5 |
| | `help` | EYA-R6 |
| | CommandModule `builder` | EYA-C1 |
| | CommandModule `handler` | EYA-H1 |
| | `commandDir` | EYA-U1 |
| | `middleware`, CommandModule `middlewares` | EYA-U3 |
| sdk v1 and server v2 | `McpServer` constructor, `ServerOptions.capabilities` | EMT-K1, EMT-P2 |
| | `serveStdio` (v2) | EMT-K3 |
| | a server connected by a command's action or handler (commander `action`, yargs handlers, run inside the parse) | EMT-K4 |
| | `registerTool` and its config `title`, `annotations` (`title`, `readOnlyHint`, `destructiveHint`), `inputSchema`, `outputSchema` | EMT-R1, EMT-P1, EMT-P2 |
| | `tool` (v1) | EMT-R2, EMT-P1, EMT-P2 |
| | `experimental`, `registerToolTask` and its config (v1) | EMT-R3 |
| | `connect` (`McpServer`, `Protocol`, v2 `Server`), `registerCapabilities` | EMT-P2 |
| | `registerPrompt`, `prompt`, `registerResource`, `resource` | EMT-P3 |
| | `RegisteredTool` `update` (and its keys), `remove`, `enable`, `disable` | EMT-U1 |
| | `server`, `Server` constructor, `setRequestHandler` | EMT-U2 |

Behaviour lines (versions with the same behaviour for every row):
commander CM-L1 8.0.0..8.3.0, CM-L2 9.0.0..9.3.0, CM-L3 9.4.0..11.1.0,
CM-L4 12.0.0..12.1.0, CM-L5 13.0.0..13.1.0, CM-L6 14.0.0..15.1.0; yargs
YA-L1 17.7.0..17.7.3, YA-L2 18.0.0..18.2.0; sdk MS-L1 1.24.0..1.25.3,
MS-L2 1.26.0..1.27.1, MS-L3 1.28.0..1.32.1, MS-L4 1.32.2; server MV-L1
2.0.0..2.4.0. A line covers the releases from its first one up to the
next line's first one; the newest line of a major covers its major (a
later minor or patch of the same major is EA-2 territory until audited).

### Runtime audit

Calls of Node globals and built-in module functions by name are classed
by the runtime audit (a T104 task record;
`pass_typescript_runtime.go`): `exits` (`process.exit`, `process.abort`,
`process.kill`, `process.execve`, ...) end the program (conditionally in a
branch); `defers` (timers, `queueMicrotask`, `process.nextTick`,
`emitWarning`, ...) run their callbacks later, never before the root
event; `returns` (without synchronous callbacks) return normally;
everything else (`may-throw`, `may-block`, `unknown`, prototype methods,
names the audit does not list) is a call the pass cannot follow (EA-5).
Library objects handed to a runtime function other than `console` are
opaque. The audit's job order (Node v24.22.2) places the callbacks of
`defers`: after the synchronous code, the `process.nextTick` queue and
the microtask queue (promise reactions, `queueMicrotask`, async
continuations) drain before the event loop polls for input; timers,
`setImmediate` callbacks and input events follow in later turns. A
callback of them that always ends the process is read as the proof rules
say (`pass_typescript_jobs.go`).

### Toolchain rows

The rows of the toolchain audit (a T104 task record), as the pass
implements them:

| rows | pass |
|---|---|
| GTS-1, GTS-19 | the nearest `package.json` above a file decides its version and its package's bins |
| GTS-2, GTS-10, GTS-11, GTS-12, GTS-51 | static imports evaluate first, in order, once per program, except in a program ts-node compiles to CommonJS or that runs tsc's CommonJS output (GTS-46), where each import runs where it is written (GTS-51; a bundle of tsup or esbuild keeps the ES module order; output of an unproven format: not claimed where the orders may differ, proof rules); a static graph with a link error runs nothing (GTS-10), a cycle of named re-exports included (`export { x } from` and the export of an imported binding coming back to a name being resolved: "Detected cycle while resolving name", review TV2 X1); a module's format is Node's (TSS-8); `require()` of an admitted library has no `default` (GTS-12); `require` evaluates at the call; a cycle leaves the module being evaluated as it is (its bindings unknown) |
| GTS-3 | declaration files are skipped |
| GTS-4, GTS-5, GTS-6, GTS-15 | programs: bin targets, and in a package without `bin` each non-test file no non-test file loads; one process each |
| GTS-7, GTS-8, GTS-9, GTS-14 | module resolution is the shared resolver's (ADR 0014), except where the runtime's own resolution names another repository file (GTS-52) |
| GTS-52 | (review TV2 A4) a specifier resolves as the runtime that runs the program resolves it, where that names a repository file: package.json `"imports"` (`#name`) and `"exports"` with Node 24's conditions (`node`, `import` for an import, `require` for `require()` and `import x = require()` and for every import of a program ts-node compiles to CommonJS, `module-sync`, `node-addons`, `default`; in a tsup or esbuild bundle esbuild's: `node`, `import` or `require`, `module`, `default`), in the object's key order, with subpath patterns; a package's reference to itself through its `"exports"`; a workspace package found through node_modules (its `"exports"`, else its `"main"` and index file); and, in a program plain node runs as written (not ts-node, tsx, another runner or a bundle, whose resolution adds extensions its own way), relative specifiers: in an ES module the exact file, for `require()` the file, then `.js`, `.json`, `.node`, then the directory's package.json `"main"` and `index.js`. Where Node's rules name no repository file (a module Node does not find, a package outside the repository, output a build writes), the shared resolver's reading stands under the standing premise EP-1; a module loaded by both `import` and `require()` that resolve apart is unknown (EA-3) |
| GTS-13 | `import()` evaluates in a later job: awaited in code that runs in sequence, the module is evaluated before what follows; otherwise it is not evaluated with the program and an object it may reach is opaque; a name bound to a string literal is that literal; any other non-literal specifier makes every exported object opaque |
| GTS-16 | a missing bin target that no read build writes maps to the source the tsconfig.json tsc finds maps it from (`outDir`, `rootDir`, `include`, `files`) when the package's build is not read, in the format that configuration writes (GTS-51); otherwise, when the package runs a build step the rows do not read, to the source of its stem under EA-7 (closed list 3e); a target a read build does not write is no program |
| GTS-17, GTS-20, GTS-21 | not read: a program's files are read as written (type stripping limits and import elision do not change what the rows read here; a module imported only for types is still evaluated, the conservative direction for the closed world); a bundler build is read only through GTS-46, which refuses `define`, aliases and injected code |
| GTS-22 | read for a program ts-node runs (GTS-44): `module` (unset: ts-node's default CommonJS) and `esModuleInterop` of the configuration ts-node reads (its `--project` file whatever its name, else the nearest tsconfig.json), through its relative `extends` chain to files of any name (`CompilerFlags`, `CompilerFlagsOf`); a missing or unread configuration, a chain with a package `extends`, a "ts-node" section, another `module` or no `esModuleInterop` refuses the program; every other compiler option: not read, as above |
| GTS-44 | the package scripts that run a program's entry file (`<runner> [options] <file>`, after environment assignments and `npx`, `pnpm exec`, `yarn`): when every one runs it with ts-node 10 (declared in the package chain) without `--esm`, options the rows do not read or a preload of a repository file, the program is CommonJS per GTS-22, and a preloaded package is EA-5; the one configuration ts-node (or tsx, with `--tsconfig`) compiles every file with must resolve every import of each TypeScript file of the program to what the resolver reads for it (`SameResolution`, per specifier), else the program is not claimed |
| GTS-45 | tsx, node and any other runner named in a script, or two runners for one file: the standing reading (an ES module for a file with ESM syntax), so the singleton is not claimed; where the order or format matters, two runners leave the fact tier unclaimed and the inferred tier reads the program under EA-7 (closed list 3d); a runner, option, loader or environment the rows do not read (babel-node, Bun, Deno, `--loader`, an unread node, tsx or ts-node option) leaves it unclaimed in the fact tier and every claim of it rests on EA-7, whether or not the order or format matters |
| GTS-46 | a relative import or bin target naming compiled output the repository does not hold maps to its source when the package's own build writes it exactly: every script that may write files is `tsc` (with `-p`, through the resolver's configuration: no `noEmit`, `outFile`, `emitDeclarationOnly`; `outDir` and either `rootDir` or the program's common directory equal to the configuration's), `tsup` (entries on the command line, or the configuration file tsup finds with literal entries, `outDir`, `format` and only options that change neither what runs nor its name) or `esbuild --bundle` with literal entries and `--outfile` or `--outdir`; one source per output; another writer (rollup, webpack, vite, a repository script, `cp`, ...) leaves the package unmapped (GTS-39) in the fact tier; its bins map by their stem under EA-7 (GTS-16, closed list 3e). The output's modules are their own instances: a module of it the program also loads another way is a module the pass does not read; their format is the build's (tsc: its configuration's `module`, GTS-51; tsup and esbuild: a bundle, ES module order). A bundle may leave out code its sources run (review TV2 A9): esbuild drops a call annotated `/* @__PURE__ */` or `/* #__PURE__ */` whose value is unused and the calls of a function annotated `/* @__NO_SIDE_EFFECTS__ */`, and a module of a package whose package.json sets `"sideEffects"` (false or a list) that nothing it keeps uses; a bundled program whose files hold such an annotation, or that loads a module of such a package other than through an import whose binding the importing file reads (the bundle's entry is always kept), claims nothing |
| GTS-18 | test files (the index's test rules) are no programs; their registrations claim nothing |
| GTS-23 | a committed `node_modules` copy of a library resolves as a repository file: not the library (no claim) |
| GTS-24..GTS-27, GTS-34..GTS-36 | version selection (section "Versions" above), with the package managers' configuration files (`pnpm-workspace.yaml`, `.yarnrc.yml`, `.npmrc`, `bunfig.toml`) of the package's directory and those above it |
| GTS-28 | an argument write (through any alias the evaluator tracks, or by code it does not run, proof rules) or another parsed vector: handlers unproven in both tiers |
| GTS-29, GTS-30 | environment: EA-6 (preloads), EA-1 and EA-5 (loaders) |
| GTS-39 | a relative import, `require` or `import()` naming no repository file (a generated file the build writes): its code runs there unread, a call the pass cannot follow (EA-5): what follows is conditional in the fact tier, and the objects the program's modules export (and those their exported functions read) are opaque in the fact tier and kept under EA-5 in the inferred tier |
| GTS-31 | environment reads are run-time inputs: the branches they decide are conditional |
| GTS-32, GTS-33, GTS-37, GTS-38, GTS-40..GTS-42 | no effect on the rows, or (GTS-37 Deno and Bun, GTS-41 uncaught-exception listeners) branches the evaluator reads as conditional; GTS-41: an unconditional throw or exit after a server's `connect` ends it before it serves (its tools claim nothing), a throw or exit in a branch before every root event that nothing can catch makes no later registration conditional; a callback handed to the event loop or a promise that always ends the process (proof rules) leaves the program's servers, and a parse in a later job, unclaimed |
| GTS-43, GTS-47, GTS-48, GTS-49 | process-entry guards, decided per program by the closed list of section "Process-entry guards"; any other condition reading the process entry is refused in a program that loads the module and conditional in its own |
| GTS-50 | a non-test file with a full capture that a package script runs with ts-node, tsx, node or babel-node (GTS-44's split; babel-node's options per @babel/node 7.28.0), a literal child process runs with node, or a GitHub Actions `run` step runs with node, is its own program; babel-node programs keep the standing format (GTS-45) and every claim of them rests on EA-7 (closed list 3d) |

### Startup checks

ECM-P1, ECM-P2, EYA-P3, EMT-P1, EMT-P2 and EMT-P3 list the checks the pass
evaluates. A proven throw at an unconditional step ends the program
(`entry_registration_error`, nothing of the program or server is claimed);
at a conditional step it makes what follows conditional. An undecided
check makes every command of a command-line program and every tool of an
MCP server inferred under EA-3, existence included (proof rules; for the
commands since 2026-12-09, as the Go family's commands and the MCP
tools).

## Rules of JavaScript and Node implemented by hand

The evaluator reproduces these rules of the language (ECMA-262, the
current draft at tc39.es, clause ids verified on 2026-12-08) and of Node
v24.22.2; each rule has its round-0 probe.

| rule | reference | probe |
|---|---|---|
| A module's imported modules are evaluated before its body, depth-first in source order, each once; a module reached again during its own evaluation is left as it is | ECMA-262 `sec-innermoduleevaluation`, `sec-moduleevaluation`, `sec-source-text-module-record-initialize-environment` | TS-C order-esm, REVETS F3 |
| `require` evaluates the module where the call runs and returns the cached exports afterwards | Node `modules` "Caching", "All together" | TS-C cjs-cache |
| `import()` loads and evaluates the module in a later job | ECMA-262 `sec-import-calls`, `sec-hostenqueuepromisejob` | REVETS2 G5 |
| Function declarations are bound and initialised at the start of their scope; `var` bindings are `undefined` until assigned; `let`, `const` and `class` bindings throw before their declaration runs | ECMA-262 `sec-functiondeclarationinstantiation`, `sec-blockdeclarationinstantiation`, `sec-let-and-const-declarations` | TS-C hoist-await |
| A name is resolved in the innermost enclosing scope that declares it | ECMA-262 `sec-resolvebinding`, `sec-identifiers-runtime-semantics-evaluation` | TS-C ident |
| An identifier's Unicode escapes name the same binding as its decoded name (the capture decodes them) | ECMA-262 `sec-identifier-names-static-semantics-stringvalue` | TS-C ident |
| `&&`, `||` and `??` evaluate their right operand only when the left one does not decide; `a ? b : c` evaluates one branch; `&&=`, `||=`, `??=` assign only then | ECMA-262 `sec-binary-logical-operators-runtime-semantics-evaluation`, `sec-conditional-operator-runtime-semantics-evaluation`, `sec-assignment-operators-runtime-semantics-evaluation` | TS-C lazy |
| An optional chain stops at a nullish link: the rest (member reads, calls and their arguments) is not evaluated | ECMA-262 `sec-optional-chains`, `sec-optional-chaining-evaluation` | TS-C lazy |
| A parameter default is evaluated only when its argument is missing or `undefined` | ECMA-262 `sec-runtime-semantics-iteratorbindinginitialization` | TS-C lazy |
| Truthiness of literals (`""`, `0`, `null`, `undefined`, `false` are falsy) | ECMA-262 `sec-toboolean` | REVETS F1 |
| `if` evaluates its condition, then one branch | ECMA-262 `sec-if-statement-runtime-semantics-evaluation` | REVETS F16 |
| `return` and `throw` end the function; an uncaught throw ends the program (Node prints it and exits) | ECMA-262 `sec-return-statement-runtime-semantics-evaluation`, `sec-throw-statement-runtime-semantics-evaluation`; Node `process` "Event: 'uncaughtException'" | TS-C throw |
| An async function runs synchronously up to its first `await`; the rest runs in a later job unless the caller awaits it | ECMA-262 `sec-async-functions-abstract-operations-async-function-start`, `sec-asyncblockstart`, `await` | TS-C deferred |
| A generator call runs nothing of its body | ECMA-262 `sec-generator-function-definitions-runtime-semantics-evaluatebody`, `sec-generatorstart` | TS-C deferred |
| `then` callbacks, timers, `queueMicrotask` and `process.nextTick` run after the current synchronous code | ECMA-262 `sec-promise.prototype.then`, `sec-hostenqueuepromisejob`; Node `process` "process.nextTick()", `timers` | TS-C deferred |
| An object literal evaluates its values in order; `__proto__: v` sets the prototype; a getter runs at each read; a spread copies own properties | ECMA-262 `sec-object-initializer-runtime-semantics-evaluation`, `sec-runtime-semantics-propertydefinitionevaluation`, `sec-__proto__-property-names-in-object-initializers` | REVETS2 G11-c13, REVETS F17 |
| `Object.assign` writes the properties of its sources into its target | ECMA-262 `sec-object.assign` | REVETS2 G12 |
| A call evaluates its callee and receiver, then its arguments in order, then runs | ECMA-262 `sec-function-calls-runtime-semantics-evaluation`, `sec-evaluatecall`, `sec-evaluatenew` | REVETS F2 |
| `with` changes name resolution; `eval` and `Function` build code at run time | ECMA-262 `sec-with-statement`, `sec-performeval`, `sec-createdynamicfunction` | TS-C ident |
| `process.exit` ends the process at the call | Node `process` "process.exit([code])" | TS-C dead |
| `process.argv` is a writable array of the process's arguments | Node `process` "process.argv" | REVETS2 G10, TS-C preload, RT A2 |
| A read of a `let`, `const` or `class` binding before its declaration ran throws a `ReferenceError`, `typeof` included | ECMA-262 `sec-getvalue` (`GetBindingValue` of an uninitialized binding), `sec-typeof-operator-runtime-semantics-evaluation` | RT A1 c1, RT A1 c2, TS-C tdz |
| `await` evaluates its operand, then suspends | ECMA-262 `sec-await-operator-runtime-semantics-evaluation`, `sec-await` | RT A4 c21, RT A4 m1 |
| An expression evaluates its operands left to right before its own operation (a call after its callee and arguments, a property store after its target's object and the value, an object literal's values in order): around an `await`, the operands before it and its operand run before the suspension, the rest after it | ECMA-262 `sec-function-calls-runtime-semantics-evaluation`, `sec-evaluatecall`, `sec-assignment-operators-runtime-semantics-evaluation`, `sec-object-initializer-runtime-semantics-evaluation`, `sec-await` | TF3 await |
| A throw in a `try` block skips the rest of the block; the `catch` clause runs, then what follows the statement | ECMA-262 `sec-try-statement-runtime-semantics-evaluation` | TF3 end t1 |
| An uncaught exception ends the process at once, an unhandled rejection after the microtask queue drains (Node's default `--unhandled-rejections=throw`); the stdio transport reads its first message in a later turn of the event loop, so a server whose process ends in the code that connected it serves nothing | Node `process` "Event: 'uncaughtException'", "Event: 'unhandledRejection'", `cli` "`--unhandled-rejections=mode`" | TF3 end m1, TF3 end m2 |
| A property read of an object goes up its prototype chain: a key an object literal lacks reads Object.prototype's member of that name, or what a write added since | ECMA-262 `sec-ordinaryget`, `sec-properties-of-the-object-prototype-object` | TF3 absent, TF3 absent settled |
| `===` and `!==` compare their operands without calling any code (no conversion, no getter) | ECMA-262 `sec-equality-operators-runtime-semantics-evaluation`, `sec-isstrictlyequal` | TS3 b-compare |
| In a class constructor `this` is the object being made (in a derived class, the one `super()` returned, a new object for a constructor that does not return another); `Object.setPrototypeOf` changes only the prototype of the object it is given | ECMA-262 `sec-super-keyword-runtime-semantics-evaluation`, `sec-ordinarycreatefromconstructor`, `sec-object.setprototypeof` | TS3 b2-setproto, TS3 b2-setproto-lib |
| `Error(msg)` and the native error constructors create an error object (a primitive message runs no code) | ECMA-262 `sec-error-message`, `sec-nativeerror` | TF3 end c1 |
| A property read or write of `null` or `undefined`, and a call of a value that is not callable, throw a `TypeError`; a primitive value's methods are its prototype's and Object.prototype's | ECMA-262 `sec-evaluate-property-access-with-identifier-key` (`RequireObjectCoercible`), `sec-putvalue`, `sec-call` (`IsCallable`), `sec-properties-of-the-string-prototype-object`, `sec-properties-of-the-number-prototype-object`, `sec-properties-of-the-boolean-prototype-object` | RT A11, TS-C known-throw |
| A name no scope declares resolves to the global object; a read of one it lacks throws a `ReferenceError` (`typeof` returns `"undefined"`) | ECMA-262 `sec-resolvebinding`, `sec-getvalue`, `sec-typeof-operator-runtime-semantics-evaluation`; the global object of Node v24.22.2 (runtime audit) | RT A11, TS-C known-throw |
| An ES module graph is linked before it is evaluated; an import of a name its module does not export is a `SyntaxError` | ECMA-262 `sec-source-text-module-record-initialize-environment` (`ResolveExport` null), `sec-moduledeclarationlinking`; Node `esm` | RT A12, RT A12 n-imp |
| `require()` of an ES module returns its `"module.exports"` export when it has one, else its namespace | Node `modules` "Loading ECMAScript modules using `require()`" | RT A9 y8 |
| TypeScript's CommonJS emit writes each import's `require` where the import is | TypeScript CommonJS emit (`module: commonjs`), ts-node 10.9.2 with TypeScript 3.9.10, 4.9.5, 5.9.3, 6.0.3 (oracle) | RT A5 t1 |
| tsc writes CommonJS for `module` commonjs, for node16 and nodenext in a package without `"type": "module"` (`.ts`, `.cts`), and for no `module` with a `target` of es3 or es5 (else ES2015); its CommonJS output writes each import's `require` where the import is | TypeScript tsconfig reference `module` (its default by `target`), modules reference "Module format detection"; tsc 3.9.10, 4.9.5, 5.9.3 and 6.0.3 with commonjs, 4.9.5, 5.9.3 and 6.0.3 with node16 (oracle) | TF4 cjs tsc, TF4 cjs node16, TF4 cjs unproven |
| A bundle keeps the ES module evaluation order of its sources in every output format | esbuild API "Bundle", "Format"; tsup 8.5.1 (format `cjs` by default), esbuild 0.27.0 with cjs, esm and iife output (oracle) | TF4 cjs bundle |
| `require("yargs/yargs")` returns module.exports of the 17.x `yargs` file: the factory (`Yargs`), not the singleton of `index.cjs` | yargs 17.7.2 `package.json` `exports["./yargs"]`, `yargs` (module.exports = Yargs), `index.cjs` | TF4 yargs factory |
| The `process.nextTick` queue and the microtask queue (promise reactions, `queueMicrotask`, async continuations) drain after the synchronous code and before the event loop's next phase; timers, `setImmediate` callbacks and input events run in later turns of the loop; a promise rejection nothing handles ends the process once the microtask queue drains | ECMA-262 `sec-hostenqueuepromisejob`, `sec-promise.prototype.then`, `sec-promise.prototype.finally`; Node `process` "process.nextTick()", "Event: 'unhandledRejection'", `globals` "queueMicrotask(callback)", `timers`, the Node.js guide "The Node.js Event Loop" (phases: timers, poll, check) | TF4 jobs m1, TF4 jobs m2, TF4 jobs m3, TF4 jobs c1 |
| `EventEmitter.prototype.emit` calls the event's listeners synchronously, in order | Node `events` "emitter.emit(eventName[, ...args])" | TF4 jobs m1 |
| A destructuring binding reads each property of its value in pattern order (a getter runs at its read) | ECMA-262 `sec-runtime-semantics-propertybindinginitialization`, `sec-runtime-semantics-keyedbindinginitialization` | TS-C ts-node-singleton |
| A CommonJS module's `require` of a package takes the `require` condition of its `exports` | Node `packages` "Conditional exports" | TS-C ts-node-singleton |
| Node resolves `"imports"` and `"exports"` with its own condition set (`node`, `import` or `require`, `module-sync`, `node-addons`, `default`; never `types`), the first matching key of a conditions object in written order, and a package's reference to itself through its `"exports"`; `require()` adds `.js`, `.json`, `.node` and reads a directory's `"main"` and `index.js`, never a `.ts` file; an ES module's specifier names its file exactly | Node `packages` "Conditional exports", "Subpath imports", "Self-referencing a package using its name", `esm` "Resolution algorithm" (`PACKAGE_IMPORTS_EXPORTS_RESOLVE`, `PACKAGE_TARGET_RESOLVE`), `modules` "All together" (`LOAD_AS_FILE`, `LOAD_AS_DIRECTORY`) | TS5 imp-cond-node, TS5 imp-cond-import, TS5 self-cond-node, TS5 imp-cond-types, TS5 res-js-over-ts, TS5 res-cjs-dir-index, TS5 main-types |
| Node runs `.mjs`/`.mts` as ES modules and `.cjs`/`.cts` as CommonJS; any other file by the nearest package.json's `"type"`, and without one by its syntax (Node 24's detection: `import`, `export`, `import.meta`, a top-level await make it an ES module); `require`, `module` and `exports` are not defined in an ES module | Node `packages` "Determining module system", "Syntax detection"; `esm` "No `require`, `exports`, or `module.exports`" | TS5 fmt-type-module, TS5 fmt-import-meta |
| `ResolveExport` of a name that comes back to a module and name it is resolving is a `SyntaxError` at link | ECMA-262 `sec-resolveexport` (the resolveSet); Node v24.22.2 ("Detected cycle while resolving name") | TS5 ln-cycle-named |
| An async function's promise resolves with its return value: a thenable's `then` runs in a later job | ECMA-262 `sec-promise-resolve-functions` (a thenable: `NewPromiseResolveThenableJob`), `sec-asyncblockstart` | TS5 thenable-ret, TS5 mc-thenable-throw, TS5 async-plain |
| The console writers format with `util.format`: `%s` calls `String`, `%d`/`%i`/`%f` `Number`, `%j` `JSON.stringify` on their values; other values go through `util.inspect`, which calls a custom inspect method | Node `util` "util.format(format[, ...args])", "util.inspect(object[, options])", `console` | TS5 con-fmt, TS5 mc-con-fmt, TS5 con-plain |
| A property store runs a setter the object has for the key | ECMA-262 `sec-ordinaryset`, `sec-ordinarysetwithowndescriptor` | TS5 setter-export |
| esbuild (and tsup through it) drops an unused call annotated pure and a module of a package whose `"sideEffects"` says it has none when nothing uses it | esbuild API "Pure", "Ignore annotations" (`sideEffects`, `/* @__PURE__ */`, `/* @__NO_SIDE_EFFECTS__ */`); tsup 8.5.1, esbuild 0.27.0 (oracle) | TS5 bd-tsup-pure, TS5 bd-esbuild-sideeffects |
| TypeScript's CommonJS output of a default import reads `.default` of the required module, through `__importDefault` with esModuleInterop (module.exports itself when it has no `__esModule`) | TypeScript tsconfig reference `esModuleInterop`, `module`; ts-node 10.9.2 `dist/configuration.js` `fixConfig` (an unset `module` is CommonJS) | TS-C ts-node-singleton |
| `require.main` is the entry's module (`require.main === module` holds only in the file run as the entry: by node, ts-node, tsx and babel-node; under an ES module entry it is undefined) | Node `modules` "Accessing the main module", `esm` "No `require.main`"; @babel/node 7.28.0 `lib/_babel-node.js` (`Module.runMain()`) | TS-C main-guard, TS-C guard-cjs, TS-C guard-entry, TS-C guard-esm-load |
| `module.parent` is the module that first required this one, `null` in the entry (`undefined` after an `--import` preload), `undefined` in a module an ES `import` or `import()` loads; a `-r` preload's parent is set | Node `modules` "`module.parent`" (DEP0144), `cli` "`-r`, `--require module`", "`--import=module`" | TS-C module-parent, TS-C guard-cjs, TS-C guard-esm-load, TS-C guard-preload, TS-C guard-entry |
| `import.meta.main` is true in the entry module and false in a module another loads, from Node 24.2.0 | Node CHANGELOG 24.2.0 ("esm: implement import.meta.main"); `esm` "No `require.main`" | TS-C guard-esm |
| `process.argv[1]` is the absolute path of the entry script as invoked (a symlink's own path, not its target); `__filename`, `import.meta.url` and `import.meta.filename` name the module's real path | Node `process` "`process.argv`", `modules` "`__filename`", `esm` "`import.meta`" | TS-C guard-cjs, TS-C guard-esm |
| A bundle (tsup, esbuild `--bundle`) inlines the modules its entry imports: in an ES module bundle `import.meta.url` of an inlined module is the bundle's URL (a location guard holds there); an inlined CommonJS module gets a module object of its own (`require.main === module` is false there) | esbuild API "Bundle"; tsup 8.5.1 `normalizeOptions` (bundle by default) | TS-C guard-built |
| tsc writes `<outDir>/<path below rootDir>` with the source's output extension; tsup names an object entry's output by its key and a list entry's by its path below the entries' lowest common ancestor (esbuild's default outbase), with the extension of the format and package type | TypeScript tsconfig reference `outDir`, `rootDir`; esbuild API "outbase", "outfile"; tsup 8.5.1 `normalizeOptions` (outDir `dist`, format `cjs`), `defaultOutExtension`, `loadTsupConfig` | TS-C built-output |

## Corpus runs

The counts per corpus (fact, refined and inferred-only records against
the shelved branch's counts) are recorded with the T104 task records and
in the corpus notes.

The run of 2026-12-10 (no TypeScript fact tier) over the 22
TypeScript corpora of the adjudication gave 309 records, all inferred,
each naming EA-3 and EA-7; every record of the previous runs is kept
with the same content (no fact or refined record was left before: the
startup shapes had already moved them under EA-3), none is new, no
diagnostic changed; the `contains` edges stay facts, every
`has_subcommand` and `exposes_cli_command` edge is inferred.
