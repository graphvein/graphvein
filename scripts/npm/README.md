# Graphvein

Trace any route, call or table across your stack. Graphvein maps a codebase
from its architecture down to the exact line. It runs on your computer and
needs no LLM.

```bash
npx graphvein
```

opens Graphvein in your browser, where you add a repository. To keep it:

```bash
npm install -g graphvein
graphvein index .
graphvein serve .
```

Connect Claude Code, Codex, OpenCode, T3 Code, Google Antigravity, VS Code,
Cline or Kilo Code:

```bash
graphvein connect
```

This lists the agents it finds and the command that connects each. That command
shows the change and asks first.

To update, install the latest version and index each repository once:

```bash
npm install -g graphvein@latest
graphvein index
```

On Windows, first close your coding agents, and VS Code when it uses Graphvein,
and stop `graphvein serve`. Otherwise npm warns that it can't delete the old
program (`EPERM`), and they go on with the old version until they are started again.

This package holds a small launcher. The program for your system comes in a
package of its own, such as `@graphvein/linux-x64`: the same file as in the
archives of the [GitHub release](https://github.com/graphvein/graphvein/releases),
published by that repository's workflow with provenance. Nothing is downloaded
from another place, and no install script runs.

Windows, macOS and Linux, x64 and arm64. Node.js 18 or newer.

[Website](https://graphvein.com/) ·
[Guide](https://github.com/graphvein/graphvein/blob/main/docs/guide/1-start-here.md) ·
[Source](https://github.com/graphvein/graphvein) · Apache-2.0
