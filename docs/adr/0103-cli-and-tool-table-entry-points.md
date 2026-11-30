# ADR 0103 - CLI commands and MCP tools as entry points

**Status:** Proposed
**Date:** 2026-11-29

## Context

Graphvein reads three kinds of entry point: HTTP routes (`route`), Tauri
commands (`ipc_command`, ADR 0038) and Next.js server actions
(`server_action`, ADR 0077). Many repositories have none of these and are
still entered from outside: command-line programs built with cobra (Go),
clap (Rust), click or typer (Python), and MCP servers whose tools an agent
calls by name. pdfcraft is one: no HTTP server or client, but a CLI with a
hand-written `match` over 15 command words and an MCP server whose
`tools/call` goes through a table of 217 tools and a `match` with 210
string arms. Today the API views show nothing for such a repository.

The question is whether these reuse the `ipc_command` kind (a named command
with a handler, like a Tauri command) or get kinds of their own. Existing
claims read `ipc_command` as Tauri: a component with a non-test
`ipc_command` is kind `tauri_core` (architecture graph, row CK2); the change
impact rows for commands and invokes name Tauri call statuses; the API
view's `tauri_ipc` transport pairs it with `ipc_call` and a Tauri status
set.

The frameworks' own source, read at cobra v1.10.2, clap 4.6.10
(clap_builder 4.6.10, clap_derive 4.6.9), click 8.5.1 (and 8.1.8, 8.2.0),
typer 0.29.3 and the Python MCP SDK 2.3.0 (and 1.30.0), fixes what a command
or tool name is:

- Names are matched exactly; prefix matching and case folding are opt-in
  (`cobra.EnablePrefixMatching`, `EnableCaseInsensitive`, clap
  `infer_subcommands`, a click `token_normalize_func`).
- Duplicate names resolve differently: cobra takes the first child of a list
  it sorts in place with an unstable sort; clap takes the first registered;
  click and typer keep the last (dictionary assignment); the MCP SDK keeps
  the first.
- Default names are derived: cobra from the first word of `Use`; clap derive
  from the variant ident in kebab case (the root from `CARGO_PKG_NAME`);
  click from the function name with `_` replaced by `-`, and from 8.2.0 a
  trailing `-command`, `-cmd`, `-group` or `-grp` removed; typer the same
  without the removal; the MCP SDK from `__name__`.
- Some commands are implicit: cobra adds `help` and `completion` at
  execution, clap adds `help`; a typer app with a single command and no
  callback is that command, with no command word.
- `ArgMatches::subcommand()` reports the canonical name even when an alias
  was typed, so a dispatch arm on an alias never runs.

## Options considered

- **Reuse `ipc_command` with a transport attribute.** Fewest new kinds, but
  every reader of `ipc_command` (component kinds, change impact, the API
  transport and its status set) would have to branch on the attribute, and
  existing records would change meaning: a CLI repository would read as a
  Tauri core to any consumer that does not know the attribute. Rejected.
- **One new kind `entry_command` with a `surface` attribute.** Shares one
  view for CLIs and MCP tools, but their invokers, attributes (command
  tree, aliases and program name against tool hints) and UI differ, so
  every consumer would branch on `surface`. Not selected.
- **One kind per entry-point family.** `cli_command` and `mcp_tool`, each a
  transport of its own in the API view. Selected. The same rule decides
  later families (tRPC and gRPC procedures are ADR 0104's question).

For the handler side of a hand-written tool table, which no library
describes, the options were a heuristic (any `match` on a string parameter
near the text `tools/call`) or a declaration. A heuristic would claim
handlers from guesses; a declaration in `graphvein.yaml`, as ADR 0097 does
for client wrappers, names the dispatch function and lets the source prove
the rest. Selected.

## Decision

- **Kinds.** Level-4 node kinds `cli_command` (one proven command of a
  command-line program at one command path; a command object registered
  under two parents is two nodes) and `mcp_tool` (one proven tool name of an
  MCP server). Edge kinds `exposes_cli_command` (handler function or method
  to `cli_command`), `has_subcommand` (parent to child `cli_command`) and
  `exposes_tool` (handler to `mcp_tool`), all facts at confidence 1, only
  when every part is proven.
- **Identity.** `cli_command:<file>#<owner>.CLI <path>`, the declaration's
  file, the enclosing symbol as for `ipc_command`, and the space-joined
  command names below the program (the root is `CLI` alone);
  `mcp_tool:<file>#<owner>.TOOL <name>` at the registration. Repeats in one
  file get `@2`, `@3`.
- **Attributes.** `cli_command`: `framework` (`cobra`, `clap`, `click`,
  `typer`, `declared`), `name`, `path`, `program` (when proven), `aliases`,
  `hidden`, `deprecated`, `runnable`, `handler` (`function`, `inline`,
  `none`, `unproven`), `conditional`, `scope`. `mcp_tool`: `library`
  (`mcp_python`, `declared`), `name`, `title`, `read_only` and
  `destructive` (only from literals), `handler`, `conditional`, `scope`.
  Flags and arguments are not modelled.
- **Recognition.** Each framework gets a claim contract table (draft rows
  CB for cobra, CL for clap derive and builder, CK for click, TY for typer,
  MC for the Python MCP SDK), objects proven only through imports that
  resolve to the framework, every other form in the table's unknown default.
  Duplicate names follow the framework: where the winner is not fixed by the
  source (cobra) neither duplicate gets a handler edge; where it is (click,
  typer, MCP SDK) the losing registration is `shadowed`. Implicit commands
  are not nodes; the root lists them in `default_commands`. Opt-in prefix or
  case matching marks the root `matching_unread`.
- **Declared dispatch.** `graphvein.yaml` `entry_points.dispatch` entries
  (`file`, `function`, `parameter`, `surface` `mcp` or `cli`, an optional
  `table` with a `constructor` whose first argument is the name) make every
  string-literal arm of a `match` on that parameter a node; an arm whose
  body is one call to a resolved function gives the handler edge, other
  bodies are `handler: inline`; a guarded arm before an unguarded one of
  the same name makes the node conditional; a later unguarded duplicate is
  a dead arm (diagnostic); the fallback arm claims nothing. The optional
  table is cross-checked against the arms by name. An unresolvable
  declaration is a warning and unused.
- **Contract.** The kinds are extensible kinds within contract v1 (no
  `contract_version` change), listed in `docs/contract/v1.md` with the
  other kinds Graphvein's indexer adds; identities in
  `docs/lang/identity.md`; claim tables under `docs/contract/claims/`.
- **Views.** The API view gains transports `cli` and `mcp` with no call
  kind (`calls_modelled: false`, rows without `caller_count`). The
  Overview's Interfaces card names their counts and frameworks with
  "invoked from outside the repository; callers not modelled" instead of
  linked and never-called numbers. The API page gets "CLI" (the command
  tree) and "MCP tools" tabs. Component kinds gain `cli` and `mcp_server`.
  Change impact gains rows for the new nodes and edges. Graphvein's MCP
  server accepts the new transports in `endpoints`, resolves the nodes by
  identity or name as today, and leaves them out of "endpoints without a
  stored caller", saying why.

## Consequences

- A repository whose only entry points are a CLI or an MCP server shows
  them, with handler links, instead of an empty API view.
- No existing record changes: `ipc_command`, `route` and their readers keep
  their meaning. Consumers that list transports must accept the two new
  ones; the web client's transport labels are a closed map today and are
  widened in the same change.
- Each framework needs its cached syntax to keep the forms its table
  reads (Go composite literal fields, Rust derive attributes and string
  `match` arms, Python decorator calls on non-route receivers); each
  widening is an extractor version change of its own task.
- Oracles run the frameworks' own listings on fixtures only (cobra
  `Commands()` and `Find`, clap `CommandFactory::command()` and
  `get_subcommands()`, click and typer `list_commands` / `get_command`, the
  MCP SDK's `list_tools()`); any disagreement is a precision stop.

## Known gaps

- Callers are not modelled: scripts, CI files and other repositories that
  run a command or call a tool are not linked.
- cobra handlers written as function literals (common in large CLIs) get no
  handler edge (`handler: inline`).
- clap builder dispatch links only when the `ArgMatches` come from
  `get_matches*` in the same function; matches carried in a struct field or
  passed from another function are unproven.
- Lazy-loading click groups (`get_command` overrides), custom `cls=` group
  classes, plugin entry points and Flask's `FlaskGroup` app commands are
  not read.
- Other MCP SDKs (the separate `fastmcp` package, the TypeScript SDK,
  Rust `rmcp`), urfave/cli and hand-written argument parsers without a
  declaration are not read; there is no "found, not read" area for them yet
  (ADR 0095's areas are `http_routes`, `rpc` and `orm`).
- Flags, arguments and tool input schemas are not part of the nodes.
