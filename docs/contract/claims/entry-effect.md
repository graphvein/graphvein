# Entry points: commands and tools of Effect

The commands of programs written with Effect's command line library (ADR 0153):
`@effect/cli`, `effect/unstable/cli` and `effect/cli`, and the tools of MCP servers
written with its tool library: `effect/ai` and `effect/unstable/ai`. The records are those of
[entry-points.md](entry-points.md). `internal/extract/effectrpc` follows the
commands as values, `internal/extract/entry` claims them.

Every record is inferred. It names EA-2 (`version_read` `effect@4.2.1` or
`@effect/cli@0.77.2`), EA-3 and EA-7, and EA-5, EA-8 or EA-9 where a row says so. No
claim of this family was adjudicated yet, so its evidence is `unchecked` and its
confidence 0.3. A tool names EA-4 besides, for the middleware of its server.

The rules follow the source of `@effect/cli` 0.77.2 and `effect` 4.2.1.
`scripts/oracle/effect-http` runs the fixtures of
`testdata/fixtures/effect-commands` with these releases, and `TestCommands`
compares every path, alias and hidden command with the library's own tree.
`TestTools` compares the tools of `testdata/fixtures/effect-tools` with the ones
`effect` 4.2.1 registers. `@effect/ai` was not run: its records follow the same
rows.

### Effect commands

| Row | Form | Claim | Refusal / unknown |
|---|---|---|---|
| EC-1 | `Command.make("<name>", ...)` or `Command.prompt("<name>", ...)` with a constant name, that `Command.run(C, ...)`, `Command.runWith(C, ...)` or `C.pipe(Command.run(...))` runs outside tests | the root command of a program with this name, `framework` `effect` | a name that is no constant: EC-D |
| EC-2 | `Command.withSubcommands(L)`: L an array of commands, of groups `{ group, commands }`, of spreads of such arrays, a constant that holds one, or a choice between two, and an array that is given to a function that is not followed (its elements, under EA-5) | one command per element, below its parent; of two with one name the last counts, and a second `withSubcommands` replaces the first; an element of a choice is `conditional` | an element that is not read is left out; a list that is not read: EC-4 |
| EC-3 | the handler: the third argument of `make`, or `Command.withHandler(F)` | a function of the repository handles the command; a function written in place is `inline` | none: the command runs nothing; any other value, or in Effect 4 a handler set after the subcommands, which runs for them too: `unproven` |
| EC-4 | a list of subcommands that is built when the code runs | the commands that the file of the parent imports by name or loads with `import("./file").then((m) => m.command)` are its subcommands, under EA-8 | - |
| EC-5 | a step of `.pipe(...)` that is a function of the repository or of another package | the command as it was before the step, under EA-5; without a handler, `unproven` | - |
| EC-6 | a function that runs the command it is given (`(root) => Command.runWith(root, ...)`, also through up to four functions) | the command of each call, as EC-1; where what a call gives is not read, of the commands that stand below no other and have one name the one with the most subcommands, under EA-9 | several such commands with different names, or two of one name where one has a subcommand the other lacks: EC-D |
| ET-1 | `Tool.make("<name>", ...)` with a constant name, in a set `Toolkit.make(...)` (also with spreads of constant arrays) or `Toolkit.merge(...)` that production code gives `McpServer.toolkit(K)` or `McpServer.registerToolkit(K)`, also through parameters of functions of the repository | an `mcp_tool` with `library` `effect`; `read_only` and `destructive` from `.annotate(Tool.Readonly, true)` and `.annotate(Tool.Destructive, false)` written with `true` or `false` | a part of a set that is not read is left out; a hint that is not written, or that a function of the repository may write, is not stored; a registration that only a condition leads to is `conditional` |
| ET-2 | `K.toLayer(H)`, H an object with the names as keys, also as an effect that gives one | the handler of each tool: a function of the repository, or `inline` | another H, a spread, or several handlers: `unproven` |
| ET-3 | a set that goes through a function that is not followed: `registerToolkit(f(K))` | the tools of K, under EA-5 | - |
| ET-4 | a tool that the code itself offers to some callers only: `.annotate(McpSchema.EnabledWhen, ...)` on the tool or its set, or a production server with `McpServer.visibility(...)` | `conditional`, and EA-4 is not assumed | - |
| ET-D | a tool that no server was found for | none; `entry_registrations_unread` counts them in their file | always |
| EC-D | a command that no program was found for | none; `entry_registrations_unread` counts them in their file | always |
