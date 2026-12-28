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
