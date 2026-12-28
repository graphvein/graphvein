# graphvein connect

`graphvein connect` tells a coding agent how to start
[`graphvein mcp`](mcp.md) for one repository: Claude Code, Codex, OpenCode,
T3 Code or Google Antigravity.

```
graphvein connect [path]
graphvein connect AGENT [path] [--print] [--remove]
graphvein connect AGENT --project DIR [--print] [--remove]
```

- `AGENT` is `claude-code`, `codex`, `opencode`, `t3-code` or `antigravity`.
  Without one, the command lists the agents it finds on this computer, says
  which are connected, and shows the command for each.
- `path` is the repository (default `.`). Build its index first with
  `graphvein index`.
- `--project` connects a [project](project.md) of several repositories.
- `--print` shows the change and never asks.
- `--remove` takes the connection out again.

The command shows the exact change first: the file and the lines it adds, or
the command it runs. It makes the change only when you answer `y` in the
terminal. Without a terminal, for example in a script, it only shows it.

```
$ graphvein connect codex
Connect Codex to /src/shop.

Add to /home/ada/.codex/config.toml:

  [mcp_servers.graphvein]
  command = "/usr/local/bin/graphvein"
  args = ["mcp", "/src/shop"]

Codex then offers this index in every folder you work in.
Check:  /mcp in Codex, after a restart of Codex
Undo:   graphvein connect codex /src/shop --remove

Make this change now? A copy of the settings file is kept. [y/N]
```

## What it changes

| Agent | Settings | Offered in |
|---|---|---|
| Claude Code | `~/.claude.json`, through `claude mcp add --scope local` | this repository (`--project`: every folder) |
| Codex | `~/.codex/config.toml`, `[mcp_servers.NAME]` | every folder |
| OpenCode | `~/.config/opencode/opencode.json` or `.jsonc`, `mcp.servers.NAME`; before 1.19.6 `mcp.NAME` | every folder |
| T3 Code | `~/.t3/userdata/settings.json`, `mcpServers.NAME` | every folder, for the agents T3 Code runs |
| Google Antigravity | `~/.gemini/config/mcp_config.json`, `mcpServers.NAME` | every folder |

- `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `XDG_CONFIG_HOME` (OpenCode) and
  `T3CODE_HOME` are followed.
- In the files Graphvein edits (all but Claude Code's), everything else stays as
  it is, comments included. A copy of the file is kept next to it, with
  `.before-graphvein-` and the time in its name. The copy holds what the
  settings hold, so do not commit it when they contain keys.
- A file that Graphvein cannot read for certain, that belongs to another user, is
  read-only, has a second name (a hard link) or is a link to a missing file is not
  changed. The command then shows the lines for you to add.
- Nothing is written into the repository. Settings that stand inside it, or
  inside a repository of the project, are shown, not changed.
- `NAME` is `graphvein`. When another repository has that name already, it is
  `graphvein-` and the folder's name.
- Running the command again after Graphvein has moved, or after you installed
  it instead of using `npx`, updates the entry. Other settings of the entry
  stay; for Claude Code, whose own command would drop them, the change is shown
  for you to make.
- For OpenCode, the command first runs `opencode --version`, which decides the
  form of a new entry.
- Claude Code keeps one list of servers for a Git repository and all its
  worktrees, also those of a bare repository. Connecting a worktree therefore offers its index in all of them.

## Which entries are Graphvein's

The command recognises an entry by the program it starts, not by its name:
`graphvein` (by name or by path) or `npx`, `bunx` or `pnpm dlx` with the package
`graphvein`; then `mcp`; and the full path of the repository or project, also
behind options such as `--structured-only`, through a symbolic link, or as
Codex's `cwd`.

It also reads the agents' files in the repository, and never changes them:
`.mcp.json` for Claude Code, `.codex/config.toml` for Codex (used by Codex only
in a folder you trust), `opencode.json`, `opencode.jsonc` and `.opencode/` for
OpenCode. When one name stands in several files, it follows the agent: which one
wins, what is switched off, and what you have approved or rejected in Claude Code.

- `--remove` takes out the entries of the repository in your own settings, and
  names each one that it leaves.
- An entry that may be Graphvein's but does not say so for certain is named and
  never changed: one without a full path, or one that starts Graphvein through
  another program such as `sh -c`. A new entry is offered beside it, unless its
  text holds the path of the repository: then the lines are only shown.

The entry starts the program by its full path, so it also works in a desktop
app that does not know your terminal's `PATH`. A Graphvein run with `npx` is
started with `npx` by the agent too; that takes longer than an installed one. On
Windows, not every agent can start `npx`: there the command asks you to install
Graphvein first (`npm install -g graphvein`).

T3 Code also gives its agents the servers from their own settings. If you use
T3 Code with Claude Code and have connected Claude Code, that is enough.

If the index is found only through an environment variable, such as
`GRAPHVEIN_POSTGRES_URL` or `XDG_DATA_HOME`, the command names it. Set it where
the agent starts, too. Its value is never written to the settings.
