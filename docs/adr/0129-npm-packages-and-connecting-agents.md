# ADR 0129 - npm packages, and connecting a coding agent

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

Installing Graphvein meant choosing an archive, checking it, unpacking it and
putting it on the `PATH`; on Windows and macOS the system then warns about a
downloaded program that is not signed. Using it from a coding agent meant finding
the agent's settings file and its format. Most people who would use Graphvein
have Node.js, and each agent has a documented place for local MCP servers.

## Options considered

**How npm brings the program.** The published packages of esbuild 0.28.2, Biome
2.6.11, turbo 2.11.14, Codex 0.177.4, opencode 1.19.6, T3 Code 0.1.16 and Claude
Code 2.1.346 were read.

1. One main package with a launcher and one package per system as optional
   dependencies with `os` and `cpu`. All but T3 Code do this. Biome, turbo and
   Codex run no install script; esbuild, opencode and Claude Code add one that
   puts the program in the launcher's place, which is faster by one Node.js start.
2. A launcher that downloads the program from the GitHub release when it first
   runs (T3 Code). Small, but it needs a second host, and npm's checks do not
   cover the program.
3. All programs in one package: more than 250 MB to download for one of them.

**When npm publishes.** On the tag, together with the draft; on the publication
of the GitHub release; or in npm's staged form, where a maintainer approves every
package on npmjs.com.

**Connecting an agent.** Documentation only; a command that prints; a command
that also makes the change. And for the change: each agent's own command, or its
settings file.

## Decision

**Packages.**

- `graphvein` holds a launcher of a few lines without dependencies.
  `@graphvein/win32-x64`, `win32-arm64`, `darwin-x64`, `darwin-arm64`,
  `linux-x64` and `linux-arm64` hold the program with `LICENSE`, `NOTICE` and
  `THIRD_PARTY_NOTICES`. No install script, no download from another host. The
  program is static, so musl systems use the same Linux package.
- The launcher passes on arguments, standard input and output, the exit code and,
  on macOS and Linux, signals. On Windows Ctrl+C reaches the program directly,
  and passing a signal on would end it at once.
- `scripts/npm` makes all seven from the release's archives after checking
  `SHA256SUMS`. The program and the notices are the archive's bytes; a test
  compares them after a real install from a registry on the test computer.
- `.github/workflows/npm.yml` starts when the maintainer publishes the GitHub
  release, so publishing the release stays the one approval. It downloads the
  release's archives, checks their attestation, and publishes through npm's
  trusted publishing, without a token and with provenance: the system packages
  first, `graphvein` when npm shows them all. A repeated run skips what npm has.
  A pre-release gets the tag `next`, and a version older than npm's latest one
  gets `vMAJOR.MINOR-latest`. The job that checks and packs has no right to
  publish; only the job that runs `npm publish` holds `id-token`. When the
  scripts of a release's tag fail, the maintainer starts the workflow by hand on
  `main` with the tag; it uses the same archives and the same checks.
- A Graphvein installed with npm refuses portable mode: an update deletes the
  program's folder and everything in it.

**`graphvein connect`** ([connect](../cli/connect.md)).

- It shows the change and asks; only `y` or `yes` in a terminal makes it. There
  is no option that skips the question.
- It edits the settings file in place: the bytes of its own entry change, all
  others stay. The result is read again and compared before it is written. A file
  in a form the small readers for JSON, JSONC and TOML do not know is left alone,
  and the lines are shown for the user to add.
- One function decides which entry is Graphvein's for a target: by the program it
  starts, its first argument `mcp` and the folder it serves, never by its name.
  The forms it accepts are a closed list. Listing, connecting and removing use the
  same answer. An entry that may be Graphvein's but is not in the list is named
  and never changed; it stops a new entry only when its text holds the target's path.
- "Is connected" means what the agent itself would list. The agents' files in the
  repository are therefore read, never written, and joined in the agent's own order,
  as `claude mcp get`, `codex mcp list` and `opencode debug config` showed it.
  Trust, approval and switched-off entries count. After a change, the text names the
  entry and the file, and says nothing about files that were not read.
- Claude Code is the exception. It writes to `~/.claude.json` while it runs, so
  its own command (`claude mcp add`) makes the change. That command writes a whole
  entry, so an entry with other settings is shown, not changed.
- It starts two programs of the user, both named in the reviewed list of
  subprocesses (`internal/egress`): `opencode --version`, which decides the form
  of the entry, and after the yes `claude mcp add` or `remove`. What these
  programs do on the network is not under Graphvein's control. Indexing, serving
  and the MCP server start neither.
- They start with `NoDefaultCurrentDirectoryInExePath=1`, so that Windows does not
  take a `node.cmd` of the repository for Node.js.
- A file is left alone when a new file in its place would take something away: one
  of another user (as under `sudo`), a read-only one, one with a second name, or a
  link to a missing file.
- A copy of the old file is kept. Nothing is written into the repository, so the
  agents' project files are not used, and settings inside the repository are only
  shown.
- The entry names the program by its full path. Desktop apps often do not have
  the terminal's `PATH`, and on Windows a program installed with npm is a `.cmd`
  file there, which not every agent can start. From `npx`, `bunx` or `pnpm dlx`
  the entry starts that runner instead, because its folder is temporary. On
  Windows npx and pnpm are `.cmd` files, so the command asks for an installed
  Graphvein there.
- The path of the repository is in the entry. Settings that apply to every folder
  therefore give each connected repository an entry of its own.
- OpenCode 2 keeps servers under `mcp.servers`; version 1.19.6 reads that place
  too, older ones only `mcp`. The installed version decides.
- An environment variable without which the index would not be found is named in a
  note; the store resolver is asked with and without each. The value, which can
  hold a password, is not written; Codex, which passes on only named variables,
  gets the name.

## Consequences

- Seven packages are published per release, about 46 MB compressed and 105 MB on
  disk for one system.
- The npm names, the workflow's file name and the environment `npm` are bound
  together by npm's trust settings and must not be renamed alone.
- Agents change their formats. The golden texts and the versions named in
  [mcp](../cli/mcp.md#configuring-a-client) say what was tried.

## Known gaps

- The first release needs each package to exist on npm before npm can trust the
  workflow, so the maintainer creates the names once.
- npm writes no download mark on files (its code holds none), so SmartScreen and
  Gatekeeper have no reason to stop the program. Smart App Control on Windows 11
  judges every program and can block an unsigned one, however it was installed.
- Windows cannot replace a running program: an update fails while an agent runs
  Graphvein.
- Desktop versions of the agents, and a session that calls a tool, need an
  account and were not tried here.

## Revision 1 (2026-12-31): VS Code, VS Code Insiders, Cline and Kilo Code

**Status of this revision:** Accepted (delegated review, 2027-01-01)

### Context

The facts come from the products' documentation and source, read at these
commits: microsoft/vscode `23887b79a` (1.152.0) and its tags 1.99 to 1.143,
microsoft/vscode-docs `98fd20ed4`, cline/cline `9989d1432` (extension 4.1.30) and
its branch `legacy-extension` `776137024`, Kilo-Org/kilocode `509ebea14` (7.11.3).

| Product | File | Entry | Switched off |
|---|---|---|---|
| VS Code and Insiders, from 1.142 | `$COPILOT_HOME` or `~/.copilot`, `mcp-config.json`; JSON without comments | `mcpServers.NAME`: `type`, `command`, `args`, `env`, `cwd`, `tools` | in the editor, or by name in `disabledMcpServers` of `settings.json` beside it |
| the same, 1.102 to 1.141 | `User/mcp.json` of the profile; JSON with comments | `servers.NAME`: `type`, `command`, `args`, `env`, `envFile`, `cwd` | in the editor |
| Cline, from 4.1.21 | `~/.cline/data/settings/cline_mcp_settings.json` (`CLINE_MCP_SETTINGS_PATH`, `CLINE_DATA_DIR`, `CLINE_DIR`); JSON | `mcpServers.NAME`: `command`, `args`, `env`, `cwd`, or the same under `transport` | `disabled: true` |
| Cline, before 4.1 | `settings/cline_mcp_settings.json` in the extension's storage folder of each editor | the same, without `transport` | `disabled: true` |
| Kilo Code, from 7.0.28 | `$XDG_CONFIG_HOME` or `~/.config`, `kilo/kilo.jsonc` or the first of four other names that exists; JSON with comments | `mcp.NAME`: `type: "local"`, `command` as a list, `environment`, `cwd` | `enabled: false` |
| Kilo Code, before 7.0 | `settings/mcp_settings.json` in the storage folder; 7.x still reads the one of VS Code | `mcpServers.NAME` | `disabled: true` |

VS Code 1.140 offers `~/.copilot/mcp-config.json` as the place for servers of
all workspaces and calls the profile's file deprecated. From 1.143 its chats run
by default in the Copilot harness, which reads that file itself. GitHub Copilot
CLI and both editors read the same file.

The versions at which a file changed, each from the last source without the
change and the first with it:

| Change | Before | After |
|---|---|---|
| VS Code's own list holds `~/.copilot/mcp-config.json` by default | 1.141.2, `src/vs/workbench/contrib/chat/browser/chat.shared.contribution.ts:1896`: `allDiscoverySources.map(k => [k, false])` | 1.142.0, the same file, line 1967: `{ ...defaultDiscoverySourceEnablement }`, with `src/vs/workbench/contrib/mcp/common/mcpConfiguration.ts:50`: `[ExternalDiscoverySource.Copilot]: true` |
| VS Code reads `mcp.json` of the profile | 1.101.0, `src/vs/platform/userDataProfile/common/userDataProfile.ts`: no `mcpResource` | 1.102.0, the same file: `mcpResource` |
| VS Code reads `.mcp.json` of the folder | 1.117.0: no `workspaceDotMcpDiscovery.ts` | 1.118.0: `src/vs/workbench/contrib/mcp/common/discovery/workspaceDotMcpDiscovery.ts` |
| Cline reads one file only | 4.1.20: `claude-dev-4.1.20.vsix` holds `legacy/` and `next/`; only `next/dist/extension.js` holds `CLINE_MCP_SETTINGS_PATH` | 4.1.21: `cline-4.1.21.vsix` holds one `dist/extension.js`, with that text; from `.github/workflows/ext-vscode-publish.yml:3-7` |
| Kilo Code reads `kilo.jsonc` in `~/.config/kilo` | 7.0.27, `packages/opencode/src/config/config.ts`: only `config.json`, `opencode.json` and `opencode.jsonc` | 7.0.28, the same file: `Global.Path.config, "kilo.jsonc"` |

An Insiders build of 1.142.0 can be older than the change, so it gets the
profile's file, which every one of these versions reads.

VS Code and VS Code Insiders are one source. The settings folder is made of
`nameShort`, the extensions folder of `dataFolderName`, the command of
`applicationName` (`userDataPath.ts`, `environmentService.ts`,
`bootstrap-node.ts`): `%APPDATA%`, `~/Library/Application Support` or
`$XDG_CONFIG_HOME`, then `Code` or `Code - Insiders`. The code that reads and
writes MCP servers asks for no edition.

### Options considered

1. **The profile's `mcp.json` for every version.** Its servers still reach the
   Copilot harness, passed on by the editor. But the documentation advises
   against it for new servers, it holds for one profile only, and VS Code moves
   its entries to the other file when the user accepts a migration.
2. **`~/.copilot/mcp-config.json` where the installed version reads it, and the
   profile's file before.** Two places, and the version must be known.
3. **`code --add-mcp`.** It writes to the profile's file, starts the editor's
   program, cannot remove an entry, and does not show the exact change.

### Decision

- Option 2. The text says that the change applies to VS Code, VS Code Insiders
  and GitHub Copilot CLI.
- One code path serves both editors; a table holds the names that differ. Tests
  run each case for both, on Windows, macOS and Linux.
- The version comes from files: the editor's `package.json`, found through its
  command or its usual folder, and the name of the extension's folder. No program
  is started. Without a version, the change is shown and not made. `nameShort` in
  `product.json` must be the editor's, since other editors have a command `code`.
- "Done" and "connected" mean that the installed product will use the entry.
  Where a version, a relative path in a variable, `chat.mcp.access` or a byte
  order mark leaves that open, Graphvein says what is open and writes nothing.
- `disabledMcpServers` counts as switched off. `chat.mcp.discovery.enabled` is
  named with its file and never changed: chats in the Copilot harness use the
  server all the same.
- For an extension, the editor's `extensions.json` says which version runs. Its
  folders count only without that list, and a storage folder alone only when the
  extensions folder cannot be read.
- On a remote computer, an older editor's file is `data/User/mcp.json` of the
  server's folder.
- A removal leaves an entry in a file that the installed version does not read,
  and names it: other programs read it.
- An entry in `mcp-config.json` that names its folder by `cwd` is not certain:
  VS Code's own list starts it in the home folder.
- An old extension that keeps a file in each editor gets one change per editor,
  each shown and asked for by itself.
- Cline 4.1.0 to 4.1.20 held two extensions and chose one of them on each
  computer. For them the change is shown only.
- `.vscode/mcp.json`, `.mcp.json` and, without it, `.github/mcp.json` of the folder, and Kilo Code's files in the
  repository, are read and never changed. In `.vscode/mcp.json`,
  `${workspaceFolder}` is the folder.
- A path with text that the agent would replace (`$NAME` and `${NAME}` for VS
  Code, `${env:NAME}` for Cline, `{env:NAME}` and `{file:NAME}` for Kilo Code and
  OpenCode) gets no entry and no lines to add, which would not work either.
- On Windows, the `graphvein` of a global pnpm install is a `.cmd` file. For these
  four agents the command asks for an install with npm, as it does from `npx`.
- Before the new file takes the old one's place, the old one is read once more:
  these agents write to their files while they run. A write also deletes
  `FILE.graphvein-PID` files older than a day whose process is gone: a stopped
  run can leave one, with the whole settings in it.
- An editor is found by its program. Settings and extensions that an uninstalled
  one left behind say nothing (tried on Windows, 2027-01-01).
- The list names the editors it finds. VS Code stands there without being found
  only when VS Code Insiders is not found either.
- In WSL the command of the editor on Windows does not count, because it reads
  the settings on Windows.

### Tried

On Linux with the program built here: VS Code 1.151.0 (code-server 4.151.0)
lists the entry of both files, and starts the server of the first after the
question of trust. VS Code 1.141.0 (code-server 4.141.0) lists and starts the
entry of the profile's file, and does not list one in `mcp-config.json`. The extension Kilo Code 7.9.1 shows it as connected, and the
extension Cline 4.1.30 starts it. GitHub Copilot CLI 1.0.128, Kilo CLI 7.9.1 and
the package `@cline/core` 0.2.3 list it.

On Windows 11 (2027-01-01): VS Code Insiders starts the entry of the shared file and
finds 18 tools, the extension Cline 4.1.30 lists the same 18, and Kilo Code 7.11.3 shows
it as connected. `--remove` left Cline's file as it was, and an empty `mcp` in Kilo
Code's. npm replaced the program while VS Code Insiders ran it: it ended without an error and
warned that it could not delete the old one.

### Known gaps

- The normal VS Code of Microsoft and macOS were not tried.
- Whether the user switched the server off inside VS Code, or trusts a folder, is
  not visible in a file. For an entry in the folder the text says that VS Code
  needs the trust.
- Whether the five older agents can start the `.cmd` file of a pnpm install on
  Windows was not tried; they get it as before.
- Two runs at the same moment can both say "Done" while one entry is missing.
- An editor in another place than its installers use, without its command on the
  `PATH`, has no known version. `--user-data-dir` and `--extensions-dir` are not
  seen either.
- Cline Nightly and VSCodium are not looked for.
