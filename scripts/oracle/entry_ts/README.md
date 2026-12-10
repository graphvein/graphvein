# TypeScript entry oracle (T104: commander, yargs, the TypeScript MCP SDK)

Opt-in, never run by CI; it needs the npm registry. It runs the real
libraries on fixture code only (never corpus code) and records what they
serve, so that every round-0 probe's truth is the libraries' own answer.

This oracle replaces the shelved one of the TypeScript entry branch
(`origin/wt/s42-ets2`: `commander.mjs`, `yargs.mjs`, `mcp.mjs`,
`compare.py`), which imported each fixture with `parse` and `parseAsync`
replaced by stubs and read the command tables directly. A stub cannot see
registrations made after the parse, argument vectors the program rewrites,
or what dispatch really runs; here nothing of the library is replaced:

- **commander and yargs**: every program runs as its own process,
  `node PROGRAM WORDS...`, once per command path the manifest names (the
  served paths, the paths that must not exist, the implicit `help` and
  `completion` commands, the empty path) and with `--help` at the parent
  of each hidden command. The program calls the real `parse`,
  `parseAsync`, `parseSync` or `.argv` itself. The fixture handlers print
  `ran <name>`; a run records the handlers it printed, its exit status and
  the error it ended with (a registration that throws ends every run).
- **MCP servers**: `node --import mcp-preload.mjs PROGRAM`. The preload
  replaces the transport the program passes to `connect` with one end of
  the SDK's in-memory transport (the real `connect` still runs, so a
  registration after it still throws), and once the program's own code
  has run it connects a real `Client` to the other end, lists the tools
  (name, title, annotations) and calls each with empty arguments,
  recording the `ran <name>` lines of each call.

Files:

| file | what |
|---|---|
| `run.sh OUT MANIFEST` | installs the releases below into `OUT/libs` (`npm install --ignore-scripts`), runs `run.mjs` and `checkmanifest.mjs` |
| `run.mjs OUT LIBS MANIFEST` | copies each probe's fixture to `OUT/work`, links the release under test as its `node_modules` (a probe that commits `_node_modules` runs with that instead), runs the programs, writes `OUT/truth.jsonl` |
| `mcp-preload.mjs` | the transport swap and the client run described above |
| `checkmanifest.mjs MANIFEST OUT/truth.jsonl` | compares the observations at each probe's selected release with the manifest's truth (exit 1 on a disagreement) and lists the other releases whose observations differ (to be explained by the behaviour lines) |
| `apilist.mjs`, `apieffect.mjs`, `apifollow.mjs` | the API audit's generators: the public API of each release from the npm tarballs (declaration files and JavaScript parsed with the TypeScript compiler API, never imported), the `this` fields each method may write, and the per-release hash of the functions behind the read rows |

Each probe runs at the release its `package.json` pins (or, for a range,
the manifest's `oracle_runs.selected`) and, unless the manifest marks it
`pinned`, at every representative release of the library's behaviour
lines:

| library | releases (licence) |
|---|---|
| commander | 15.1.0, 15.0.0, 14.0.3, 13.1.0, 12.1.0, 11.1.0, 9.5.0, 8.3.0; 9.0.0 and 2.20.3 for probes pinned to them (MIT) |
| @commander-js/extra-typings | 14.0.0 with commander 14.0.3, 15.1.0 with commander 15.1.0 (MIT) |
| yargs | 18.2.0, 17.7.2 (MIT) |
| @modelcontextprotocol/sdk | 1.32.2, 1.32.1, 1.27.1, 1.24.3 (MIT) |
| @modelcontextprotocol/server | 2.4.0, 2.0.0 (MIT to 2.2.0, Apache-2.0 from 2.3.0), with sdk 1.32.2 for the client and commander 15.1.0 for a probe whose server a command's action starts |
| @modelcontextprotocol/sdk (with yargs) | the sdk releases above are installed with yargs 18.2.0 for a probe whose server a yargs handler starts |
| tools (`LIBS/tools`) | typescript 5.9.3 (Apache-2.0), tsup 8.5.1 (MIT), esbuild 0.27.0 (MIT), ts-node 10.9.2 (MIT), tsx 4.21.0 (MIT), dotenv 16.6.1 (BSD-2-Clause), @types/node 24.10.1 (MIT), @babel/node 7.28.0, @babel/core 7.28.5, @babel/preset-env 7.28.5, @babel/preset-typescript 7.28.5 (MIT): only for probes with a `build` or a `script` |

Manifest format: per probe `fixture` (a directory with a `package.json`
whose dependencies name the library and its pin), `truth` (one entry per
program and environment: `kind` `commander`, `yargs` or `mcp`, `program`,
`env`, and `served`, `absent`, `defaults`, `attributes`, `throws` for a
command line program or `tools`, `absent`, `throws`, `server` for an MCP
server; `checkmanifest.mjs` documents each; optional `script`: run the
program through that package script, `sh -c "<script> words..."` with
`node_modules/.bin` on PATH, as `npm run` does; optional `argv` for an
MCP run: the words after the program, a command whose handler starts the
server; optional `stdin`), an optional probe-level `build` (a package
script run once per release before the programs: tsup, tsc, esbuild
writing the compiled output the programs import), `oracle_runs`
(`selected`, `pinned`). A probe with `build` or `script` gets a
`node_modules` holding links to the release under test and the tools. Every run has a time limit (`ENTRY_ORACLE_TIMEOUT` seconds,
default 20). Writes only under OUT.
