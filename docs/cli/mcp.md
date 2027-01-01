# graphvein mcp

`graphvein mcp` is a read-only [MCP](https://modelcontextprotocol.io) server
over the stored index, for coding agents ([ADR 0082](../adr/0082-mcp-server.md)).
It speaks MCP on standard input and output (newline-delimited JSON-RPC, the
stdio transport) and nothing else: it opens no listener and makes no
network connection. It never indexes: run `graphvein index` (or
`graphvein index --project`) first, and again when the answers report a
stale index.

```
graphvein mcp [path] [--repository ID] [--structured-only]
graphvein mcp --project MANIFEST [--structured-only]
```

- `path` is the repository (default `.`); the repository ID and storage are
  found as for `graphvein query` (`--repository`, `graphvein.yaml`, the
  directory name; `GRAPHVEIN_SQLITE_PATH` or `GRAPHVEIN_POSTGRES_URL`).
- `--project` serves a [project](project.md): every tool but `status`
  and `link_changes` takes a `repository` argument (required when the project has several
  members and the tool reads one member); `callers`, `impact` and
  `change_impact` cross repositories through the project's stored links,
  and `chain`, `endpoint`, `unresolved` and `overview` show the other
  members as the project views do. `link_changes` answers in project
  mode only (a single-repository server refuses it with `project_only`).
- `--structured-only` returns the answer as `structuredContent` with a
  one-line text summary instead of a second, identical JSON copy in the
  text block (for clients that pass both to the model).
- Diagnostics go to standard error; standard output carries only the
  protocol. The session ends when the client closes standard input; requests read
  before that are answered first.

## Tools

| tool | question | arguments |
|---|---|---|
| `status` | Is the index current, what can be trusted? Also whether `graphvein.yaml`'s index settings changed since the last run (`settings`, MC-33) | `limit`, `cursor` (the changed files) |
| `find` | Where is X defined? | `term`; `kind`, `file` (or a folder ending in `/`), `limit`, `cursor` |
| `search_text` | Which lines hold this text? | `text`; `regexp`, `case_sensitive`, `path` (a file, a folder or a pattern such as `web/**/*.ts`), `scope` (`production`, `test`, `documentation`, `generated`, `all`), `context` (0, at most 5), `limit` (30), `cursor` |
| `endpoints` | Which routes exist? | `transport` (`http`; `cli`, `mcp`), `tier` (`fact`, `inferred`, `all`; cli and mcp), `method`, `path_prefix` (any served path), `scope` (`production`), `uncalled` (`any` or a verdict; http only), `service` (a key of the summary's `services`, or `folder:*` for the rows whose service is not known), `detail` (`compact`, `full`), `limit`, `cursor` |
| `endpoint` | What does this route do, who calls it? | `target` (identity, `METHOD /path` as served, or a name), `scope`, `detail` (`compact`, `full`), `limit`, `cursor` (the callers) |
| `source` | Show me the lines | `target`, `context` (8, at most 50) |
| `callers` | Who calls this? | `target`, `depth` (1; a route 2; at most 10), `scope` (`production`, `all`), `limit`, `cursor`, `unknowns_limit`, `unknowns_cursor` |
| `impact` | What depends on this? | `target`, `depth` (3; at most 10), `scope` (`production`, `all`), `limit`, `cursor`, `unknowns_limit` (the possibly missing call sites, 20), `unknowns_cursor` |
| `chain` | The whole path from UI to table, up or down | `target` (identity, component directory or name), `direction` (`both`, `up`, `down`), `depth` (6, at most 10), `scope`, `limit`, `cursor` (the members) |
| `table` | A table's schema, and which code reads or writes it | `target` (a table), `include` (`both`, `schema`, `users`), `detail` (`compact`, `full`), `scope` (the users), `limit` (20), `cursor` (the users), `unknowns_limit`, `unknowns_cursor` (the sites that may also use it) |
| `changes` | What did my change do to the facts? | `base` (`previous`; `run:ID`, `pin:NAME`, a stored `ref:` snapshot), `group`, `change`, `scope`, `detail`, `limit`, `cursor` |
| `change_impact` | What does this changed item reach? | `id` or `group`, `base`, `depth` (3, at most 10), `limit`, `cursor`, `unknowns_limit`, `unknowns_cursor` |
| `unresolved` | What could Graphvein not link? | `transport` (`http`), `status` (every status but `linked`), `file` (a file or a folder), `scope`, `cause` (the whole list behind one cause of `not_read`), `detail` (`compact`, `full`), `limit`, `cursor` |
| `overview` | What is this repository made of? | `scope`, `detail` (`compact`, `full`), `limit`, `cursor` (the components), `unknowns_limit`, `unknowns_cursor` |
| `unknowns` | Which questions could the user answer so Graphvein reads more? (read-only; answers are confirmed in the web UI) | `kind`, `limit`, `cursor` |
| `decisions` | Why is it built this way? The decision records kept as files | `record` (one record by its path), `names` (records that name a file or route), `status` (`accepted`, ..., `as_written`, `not_read`), `folder`, `left_out` (the files that are no records, and why), `limit`, `cursor` |
| `security` | What do the code and the deployment files declare about security? What to look at first, in the order of the web UI's Security section; or the rows of one kind. Names, files and lines, never a value | `kind` (`login_checks`, `passwords`, `outside_systems`, `ports`, `uncalled_routes`), `state` (login checks: `none_seen` (default), `not_known`, `seen`, `declared`, `all`), `tests` (`false`), `detail` (`compact`, `full`), `limit`, `cursor` |
| `link_changes` | Which project links changed? (project mode) | `base` (`previous`, `pass:N`), `limit`, `cursor` |

Every answer is one envelope with the index freshness checked for that
call batch, the request after defaults, the caps that bound, paging ("N
more not shown; call again with cursor"), the results, unknowns,
assumptions, the meaning of each label it uses and every field it left
out with how to get it (`omitted`: `{field, how}`). The refusal, the caps
and the paging come before the results, so a client that cuts a long
answer keeps them. A list an unknown carries (possibly missing call
sites, sites that may also use a table, external stubs) shows its first
`unknowns_limit` items (20) with the exact total and `next_cursor`.

Freshness is checked once per call batch: a check serves the calls that
start within 2 seconds of it, unless a new index run was stored since,
and says `reused: true`. `status` always checks. When a node in an
answer says its file changed (`file_state`) while the freshness says
fresh, the answer is checked again, or the mismatch is listed as an
unknown; an answer never calls an index fresh next to a changed file.

A target is an identity, a name, or a qualified-name suffix that starts
at a name boundary (`save` for `User.save`), as for `graphvein callers`;
`request.match` says which. A suffix inside a name (`Items` for
`listItems`) is never chosen: it is offered as a near name. A remote
procedure is also found by the path that clients call (`post.byId`), unless
something has exactly that name. "METHOD /path" names the routes served at that path, under any
of the paths a route is mounted at in the tool's scope (a test-only
mount is not a production path), before any other node (an OpenAPI
operation of the same name is a candidate only). `table` looks up tables
only; `chain` also takes a component directory, and `component:DIR` when
a node has the same name.

A target may also be a place in the code: a file (`web/app.ts`,
`file:web/app.ts`), a line of it (`web/app.ts:120`, the function or route
around it) or a name in it (`web/app.ts:save`). `chain` takes a component by
the last part of its folder too (`orders` for `services/orders`).

When a name fits two to five nodes, `callers`, `source` and `table` answer
for each, apart and under its identity. The other tools, and more than five
nodes, are refused as ambiguous with every candidate.

When a target names nothing, the answer has no results and says so in the
unknown `no_match`. Its summary lists the nearest names in the index
(`nearest_names`) and, apart from them, up to five lines that hold the text
(`text_matches`).

`search_text` reads the indexed files as they are on disk
([ADR 0127](../adr/0127-text-search-over-the-source.md)). Each match has its
file, line and text, and in `in` the stored function, route or class around
it, whose identity the other tools take:

```
{"file": "server/middleware/auth.ts",
 "in": {"id": "function:server/middleware/auth.ts#checkUser", "lines": "9-41"},
 "matches": [{"line": 13, "text": "if (req.header('X-API-Key') === settings.main.apiKey) {"}]}
```

A match is a text match, not a fact about the code. The search looks at
production files; `omitted` counts the matching lines in test, documentation
and generated files. Credentials that Graphvein recognises are shown as `*`
and are never found. Without a match the answer says `"x" is not in the 925
indexed files searched`. It says so when a file changed since the index,
could not be read or was not reached within 10 seconds, and when a line is
longer than 4,096 bytes, of which only the start is searched. In project mode
every member is searched. `graphvein search` is the same search in the
[terminal](queries.md#text-search).

Answers are compact by default. `overview` and `unresolved` answer with at
most about 15,000 characters: a short line per component, link, call and
endpoint, and as many as fit on a page. In `unresolved`, `at` is the file and
line of a call, which every tool takes as a target. It also says when folders
with source code were left out because of their name, and which line of
`.graphveinignore` includes each ([configuration](../config.md#folders-graphvein-leaves-out)).
`endpoints` lists each route's method,
path, declaration file and line, caller count and flags without the
per-route shape summary; both carry the route's `login_check` (its state is
explained in the labels, and `not_known` never means that there is none), with
`front`, who calls the route from other services;
`endpoint` writes the request and response shape
as section states and item names with their types ("array<Item>",
"object{id: integer, note?: string}", "unknown (reason)", "not read");
`table` counts each column's claims by verification and names every
claim that is not oracle-verified, and lists 20 users per page (a table
whose source no code-to-table row covers says its users are not
extracted, never zero); `changes` names the changed fields.
`detail: "full"` returns the views' own detail; nothing is left out
silently.

A route without a linked caller carries a verdict, never a bare "0
callers" (rows MC-49 to MC-51 of the contract, ADR 0114):
`possible_callers` (calls that may reach it, each with the reason it is not
followed), `clients_not_read` (client code Graphvein does not read),
`address_not_known`, `not_checked` (the index is older than this check) or
`no_caller` (none among the client calls Graphvein reads). No verdict says
that nothing calls the route.
`endpoints` gives the verdict per row and filters by it (`uncalled`);
`endpoint`, `callers` and `impact` give the evidence.

CLI commands and MCP tools come in two tiers (ADR 0103 Revision 4): a
fact holds by the audited forms of the code alone, an inferred record
only under the assumptions it names. `endpoints` with `transport` `cli`
or `mcp` answers facts by default; that answer names in `omitted` what
it left out, only when there is any: `inferred_records` ("2 records hold
only under named assumptions: call endpoints with tier=all (each row
marked) or tier=inferred; ...") and `refinements` ("the inferred details
of 1 fact record (handler): call endpoints with tier=all ... or
tier=inferred ..."). `endpoint`, `chain`, `impact` and `change_impact`
answer both tiers, each inferred step marked "may" with its assumptions,
and their descriptions say so. `overview` names the role of each
component as the map does ("Server", "Web app", "Package"), with
`role_inferred` when it rests on an assumption. It lists a component whose
commands or tools are all inferred with `inferred_kinds` (architecture
rows CK10, CK11: "2 commands, all inferred", the assumptions and the
weakest evidence band), never in its `kinds` or counts (row MC-42).

`callers` and `impact` answer in production scope by default, as
`chain` and `table` do, by the same test-scope rule (the chain view's: a
node whose scope attribute is `test`, or in a file the repository's test
rules classify as test, built-in names and the `tests` section of
`graphvein.yaml`). The results and "? not modelled" ends in test code are
left out and counted in one unknown (`test_scope_hidden`) that says to
call again with `scope: "all"`; with `all`, a result in test code says
`test_code: true`. The filter applies to the results, not the walk: a
kept result whose stored shortest path passes through test code says
`via_test_code: true` (a longer production-only path may exist), and the
caps, blind spots, near misses and possible callers of other members
count test code too. Every production-scope answer says so in one
unknown (`test_scope_unfiltered`), and the near misses, possible callers
and possibly missing call sites in test code say `test_code: true`.
When results were left out, `impact`'s count of unresolved call sites
"in the files of these results" counts the shown results' files only.

`link_changes` compares two kept link passes of a project (the link
journal of `graphvein changes --project`, read through
`/api/v0/project/links/changes`): the links added, removed or changed
(same kind and ends, a different stored payload) with their kind and
ends, and in its summary the view's `state` (`compared`, `same_pass` or
`no_comparison`), the passes compared, the counts, whether the
manifest changed and the members and runs each pass linked. With fewer
than two kept passes, or with the newest pass as the base, nothing is
compared, which is an unknown (`no_comparison`, `same_pass`), never "no
change"; an unknown pass is refused (`base_unknown`). It never links or
indexes: run `graphvein index --project` for a new pass.

The change tools read only what is stored: a `ref:` base whose snapshot
is not stored is refused (`would_index`) with the command that stores it,
and a base that does not exist lists the stored bases as candidates. An
empty result with a bound cap means unknown beyond the cap, not none; no
result is ever proof of absence. What each tool and field may claim is the
[MCP claim contract](../contract/claims/mcp-server.md).

## Configuring a client

[`graphvein connect`](connect.md) sets up Claude Code, Codex, OpenCode, T3 Code,
Google Antigravity, VS Code, VS Code Insiders, Cline and Kilo Code: it shows the
change for your system and your folder, and makes it when you say yes.

By hand, replace `/path/to/repo` with the repository's absolute path (on
Windows, for example `C:/src/app`). An agent that does not find `graphvein` on
its `PATH` needs the program's full path.

**Claude Code** (tried with 2.1.346 and 2.1.358 on Linux: `claude mcp list` shows it
connected), in the repository's folder:

```
claude mcp add --scope local graphvein -- graphvein mcp /path/to/repo
```

or commit a project-scoped `.mcp.json` at the repository root:

```json
{
  "mcpServers": {
    "graphvein": {
      "command": "graphvein",
      "args": ["mcp", "/path/to/repo"]
    }
  }
}
```

**Codex** (tried with 0.177.4 on Linux: it starts the server and lists its
tools): in `~/.codex/config.toml`,

```toml
[mcp_servers.graphvein]
command = "graphvein"
args = ["mcp", "/path/to/repo"]
```

**OpenCode** (tried with 1.19.6 and the beta 0.0.0-beta-17823 of version 2 on
Linux: `opencode mcp list` shows it connected): in
`~/.config/opencode/opencode.json`,

```json
{
  "mcp": {
    "servers": {
      "graphvein": {
        "type": "local",
        "command": ["graphvein", "mcp", "/path/to/repo"]
      }
    }
  }
}
```

Before 1.19.6, the entry stands directly under `mcp`, without `servers`.

**T3 Code** (0.1.16 on Linux reads this entry; a session with an agent is
unverified here): in `~/.t3/userdata/settings.json`,

```json
{
  "mcpServers": {
    "graphvein": {
      "command": "graphvein",
      "args": ["mcp", "/path/to/repo"]
    }
  }
}
```

**Google Antigravity** (unverified here; the form is the one its
[documentation](https://antigravity.google/docs/mcp) gives): in
`~/.gemini/config/mcp_config.json`, the same `mcpServers` entry as for T3 Code.

**VS Code** and **VS Code Insiders** (tried with VS Code 1.151 in code-server on
Linux: `MCP: List Servers`, `Show locally configured servers...` shows it, and
starts it after the question of trust):
in `~/.copilot/mcp-config.json`, which GitHub Copilot CLI reads too,

```json
{
  "mcpServers": {
    "graphvein": {
      "type": "stdio",
      "command": "graphvein",
      "args": ["mcp", "/path/to/repo"],
      "tools": ["*"]
    }
  }
}
```

Before 1.142, use `MCP: Open User Configuration` in the Command Palette. There
the entry stands under `servers` and has no `tools`.

**Cline** (tried with the extension 4.1.30 in the same editor: it starts the
server): in `~/.cline/data/settings/cline_mcp_settings.json`, the same
`mcpServers` entry as for T3 Code.

**Kilo Code** (tried with the extension 7.9.1 in the same editor: its settings
show the server connected): in `~/.config/kilo/kilo.jsonc`,

```json
{
  "mcp": {
    "graphvein": {
      "type": "local",
      "command": ["graphvein", "mcp", "/path/to/repo"]
    }
  }
}
```

For a project, pass `--project /path/to/project` instead of the repository
path. Postgres storage is configured through `GRAPHVEIN_POSTGRES_URL` in
the environment the client starts the server with (most clients take an
`env` map next to `command`).

The server's `initialize` result carries short instructions for the
agent: which questions the tools answer (routes and their handlers,
callers, what a change reaches, tables and the code that uses them,
unresolved calls), to start with names and links and to use `search_text` for
texts and to check that a list is complete, that every answer carries freshness, labels, unknowns
and caps, and that for such questions the agent should look for and use
the Graphvein tools before reading files. They end with the layers of an
answer, one line each with its selector (row MC-43 of
[the claim contract](../contract/claims/mcp-server.md)): facts are the
default, and a step that is not a fact says "may" and names what it rests
on; inferred CLI commands and MCP tools, and the inferred details of fact
ones, come with `endpoints` `tier: "inferred"` or `"all"`, each naming its
assumptions and evidence band, to be verified with `source`. A later
layer adds one line. Whether a client shows them to its model is up to
the client.

### Codex and tool search

Codex 0.171.0 defers MCP tools behind its tool search when the model
supports that search: the model sees a search tool, not Graphvein's tools,
and may never look for them. In the [agent benchmark of
2026-11-24](../evidence/benchmark/results-2026-11-24.md), Codex with the
configuration above called a Graphvein tool in 2 of 63 runs; with the
tools visible, in 44 of 63; with the tools still deferred but the
server instructions above, in 26 of 63 (round 3). The deferral (feature
`tool_search_always_defer_mcp_tools`) is fixed on in that version, so
`--disable` does not turn it off.

An advanced setting makes the tools visible: a model catalog in which no
model supports the search tool. This is what the benchmark's
`codex-visible` agent does (`scripts/benchmark/agents.sh`). It relies on
Codex's model catalog format and was checked only with Codex 0.171.0; a
later version may change or remove it.

1. Write Codex's bundled catalog to a file (no network):
   `codex debug models --bundled > codex-models.json`.
2. Set `"supports_search_tool": false` on every entry of its `models`
   list and keep every other field (the benchmark does this with
   `gvbench codex-catalog --in codex-models.json --out codex-visible.json`,
   built from `scripts/benchmark/gvbench`).
3. Start Codex with the edited catalog:
   `codex -c model_catalog_json="/path/to/codex-visible.json"` (the same
   option works with `codex exec`).

To check whether Codex calls Graphvein, run it with `codex exec --json`
and look for `item.completed` events whose `item.type` is
`mcp_tool_call` and whose `item.server` is `graphvein` (the name in
`[mcp_servers.graphvein]`); calls to the server `codex` are Codex's own
built-in tools. An interactive session's transcript shows each MCP tool
call with its server and tool name.

## Security

The tools only read: the server answers from the same read-only views as
`graphvein serve` (through an in-process reader with no socket) and from
the query commands' code. Re-index, pins, ref snapshots, manifest edits and
"try it" are not reachable. Tests enforce the boundary: a static scan
allows only the SDK's stdio server API in Graphvein's own code, the
dependency review lists the SDK's network-capable packages with the reason
they are not reached, and a runtime test runs a whole session (initialize,
tool list, every tool) with tripwires on egress, the default resolver and
the default HTTP transport.
